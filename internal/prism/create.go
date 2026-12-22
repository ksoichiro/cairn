package prism

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// CreateOptions describes a new instance.
type CreateOptions struct {
	// Name is the display name. The folder name (the ID) is derived from it
	// unless ID is set.
	Name string
	ID   string

	MinecraftVersion string
	Loader           Loader
	// LoaderVersion is required for every loader except LoaderNone.
	LoaderVersion string
}

// loaderComponents lists the mmc-pack.json components a loader needs besides
// net.minecraft, in Prism's order.
func loaderComponents(l Loader, mc, loaderVersion string) ([][2]string, error) {
	switch l {
	case LoaderNone:
		return nil, nil
	case LoaderFabric:
		return [][2]string{{"net.fabricmc.intermediary", mc}, {"net.fabricmc.fabric-loader", loaderVersion}}, nil
	case LoaderQuilt:
		return [][2]string{{"net.fabricmc.intermediary", mc}, {"org.quiltmc.quilt-loader", loaderVersion}}, nil
	case LoaderForge:
		return [][2]string{{"net.minecraftforge", loaderVersion}}, nil
	case LoaderNeoForge:
		return [][2]string{{"net.neoforged", loaderVersion}}, nil
	}
	return nil, fmt.Errorf("cannot create an instance with loader %q", l)
}

// CreateInstance writes a new instance folder (instance.cfg, mmc-pack.json
// and an empty minecraft/mods folder) and returns the instance. It also writes
// the marker file that lets cairn change the instance's mods later. Prism picks
// it up while running, and on its next start otherwise. It never overwrites
// an existing folder.
func CreateInstance(dataDir string, opts CreateOptions) (Instance, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		return Instance{}, errors.New("instance name is required")
	}
	if strings.ContainsAny(name, "\r\n") {
		return Instance{}, errors.New("instance name must be one line")
	}
	if opts.MinecraftVersion == "" {
		return Instance{}, errors.New("Minecraft version is required")
	}
	if strings.ContainsAny(opts.MinecraftVersion+opts.LoaderVersion, "\"\\\r\n") {
		return Instance{}, errors.New("invalid version")
	}
	if opts.Loader != LoaderNone && opts.LoaderVersion == "" {
		return Instance{}, fmt.Errorf("loader version is required for %s", opts.Loader)
	}
	extra, err := loaderComponents(opts.Loader, opts.MinecraftVersion, opts.LoaderVersion)
	if err != nil {
		return Instance{}, err
	}
	id := opts.ID
	if id == "" {
		id = folderName(name)
	}
	if id == "" || id != filepath.Base(id) || id == "." || id == ".." {
		return Instance{}, fmt.Errorf("invalid instance id %q", id)
	}
	instDir, err := InstancesDir(dataDir)
	if err != nil {
		return Instance{}, err
	}
	dir := filepath.Join(instDir, id)
	if err := os.MkdirAll(instDir, 0o755); err != nil {
		return Instance{}, err
	}
	// Mkdir (not MkdirAll) fails when the folder exists, so nothing is overwritten.
	if err := os.Mkdir(dir, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return Instance{}, fmt.Errorf("instance %q already exists", id)
		}
		return Instance{}, err
	}
	fail := func(err error) (Instance, error) {
		os.RemoveAll(dir)
		return Instance{}, err
	}

	type component struct {
		UID     string `json:"uid"`
		Version string `json:"version"`
	}
	comps := []component{{uidMinecraft, opts.MinecraftVersion}}
	for _, c := range extra {
		comps = append(comps, component{c[0], c[1]})
	}
	data, err := json.MarshalIndent(map[string]any{"components": comps, "formatVersion": 1}, "", "    ")
	if err != nil {
		return fail(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mmc-pack.json"), append(data, '\n'), 0o644); err != nil {
		return fail(err)
	}
	// Before instance.cfg, so a folder that counts as an instance always has it.
	if err := os.WriteFile(filepath.Join(dir, markerFile), []byte("{\"createdBy\": \"cairn\"}\n"), 0o644); err != nil {
		return fail(err)
	}
	cfg := "[General]\nInstanceType=OneSix\nname=" + quoteCfgValue(name) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "instance.cfg"), []byte(cfg), 0o644); err != nil {
		return fail(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "minecraft", "mods"), 0o755); err != nil {
		return fail(err)
	}
	return GetInstance(dataDir, id)
}

// folderName turns a display name into a folder name, like Prism does:
// characters that are unsafe in file names become underscores.
func folderName(name string) string {
	s := strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	s = strings.Trim(strings.TrimSpace(s), ".")
	return s
}

// quoteCfgValue quotes a Qt INI value when it holds characters that would
// otherwise be read back differently (readCfgSection's unescapeCfgValue is
// the reverse).
func quoteCfgValue(s string) string {
	if !strings.ContainsAny(s, `"\;,=#`) {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
