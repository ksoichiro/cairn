// Package prism reads Prism Launcher data (instances, groups, components)
// and writes only what instance creation and mod add/remove need: a new
// instance folder and files in an instance's mods folder.
package prism

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

// DataDirEnv names the environment variable that overrides the Prism data
// directory, like Prism's own -d option.
const DataDirEnv = "CAIRN_PRISM_DIR"

// Loader is a mod loader found in an instance's components.
type Loader string

// Known loaders. LoaderNone means vanilla (or a loader cairn does not know).
const (
	LoaderNone       Loader = ""
	LoaderFabric     Loader = "fabric"
	LoaderForge      Loader = "forge"
	LoaderNeoForge   Loader = "neoforge"
	LoaderQuilt      Loader = "quilt"
	LoaderLiteLoader Loader = "liteloader"
)

// Component uids in mmc-pack.json.
const (
	uidMinecraft = "net.minecraft"
)

// loaderUIDs is ordered by precedence for instances that list several.
var loaderUIDs = []struct {
	uid    string
	loader Loader
}{
	{"net.neoforged", LoaderNeoForge},
	{"net.minecraftforge", LoaderForge},
	{"org.quiltmc.quilt-loader", LoaderQuilt},
	{"net.fabricmc.fabric-loader", LoaderFabric},
	{"com.mumfrey.liteloader", LoaderLiteLoader},
}

// Instance is what cairn knows about one Prism instance.
type Instance struct {
	// ID is the instance folder name.
	ID string `json:"id"`
	// Name is the display name (falls back to ID when unset).
	Name string `json:"name"`
	// Group is the Prism group name, empty when ungrouped.
	Group string `json:"group,omitempty"`
	// Dir is the absolute instance folder.
	Dir string `json:"dir"`
	// GameDir is the game folder (minecraft or .minecraft), empty if absent.
	GameDir string `json:"gameDir,omitempty"`

	MinecraftVersion string `json:"minecraftVersion,omitempty"`
	Loader           Loader `json:"loader,omitempty"`
	LoaderVersion    string `json:"loaderVersion,omitempty"`

	// Running indicates whether the instance is running.
	Running bool `json:"running"`

	// LastLaunch is zero when the instance was never launched.
	LastLaunch time.Time `json:"lastLaunch,omitzero"`
	// TotalPlayed is the total play time.
	TotalPlayed time.Duration `json:"totalPlayed"`

	// ModCount counts enabled mod files, DisabledModCount disabled ones.
	ModCount         int `json:"modCount"`
	DisabledModCount int `json:"disabledModCount"`

	// Problems lists files of this instance that could not be read.
	// The other fields still hold what was readable.
	Problems []string `json:"problems,omitempty"`
}

// DefaultDataDir returns the Prism data directory on macOS.
func DefaultDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Application Support", "PrismLauncher"), nil
}

// ResolveDataDir picks the data directory: override (a flag value) first,
// then $CAIRN_PRISM_DIR, then the default.
func ResolveDataDir(override string) (string, error) {
	if override != "" {
		return override, nil
	}
	if env := os.Getenv(DataDirEnv); env != "" {
		return env, nil
	}
	return DefaultDataDir()
}

// InstancesDir returns the instances folder of dataDir, honoring
// InstanceDir in prismlauncher.cfg (relative paths are relative to dataDir).
func InstancesDir(dataDir string) (string, error) {
	cfg, err := readCfgSection(filepath.Join(dataDir, "prismlauncher.cfg"), "")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("read prismlauncher.cfg: %w", err)
	}
	dir := cfg["InstanceDir"]
	if dir == "" {
		dir = "instances"
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(dataDir, dir)
	}
	return dir, nil
}

// ListInstances reads every instance under dataDir, sorted by ID.
// Only folders that hold instance.cfg count as instances. Per-instance read
// failures go to Instance.Problems; the error is only for failures that stop
// the whole listing.
func ListInstances(dataDir string) ([]Instance, error) {
	instDir, err := InstancesDir(dataDir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(instDir)
	if err != nil {
		return nil, fmt.Errorf("read instances folder: %w", err)
	}
	groups, err := readGroups(instDir)
	if err != nil {
		return nil, err
	}

	var list []Instance
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(instDir, e.Name())
		if _, err := os.Stat(filepath.Join(dir, "instance.cfg")); err != nil {
			continue
		}
		inst := readInstance(dir)
		inst.Group = groups[inst.ID]
		list = append(list, inst)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list, nil
}

// GetInstance reads one instance by ID.
func GetInstance(dataDir, id string) (Instance, error) {
	if id == "" || id != filepath.Base(id) || id == "." || id == ".." {
		return Instance{}, fmt.Errorf("invalid instance id %q", id)
	}
	instDir, err := InstancesDir(dataDir)
	if err != nil {
		return Instance{}, err
	}
	dir := filepath.Join(instDir, id)
	if _, err := os.Stat(filepath.Join(dir, "instance.cfg")); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Instance{}, fmt.Errorf("instance %q not found", id)
		}
		return Instance{}, err
	}
	groups, err := readGroups(instDir)
	if err != nil {
		return Instance{}, err
	}
	inst := readInstance(dir)
	inst.Group = groups[id]
	return inst, nil
}

func readInstance(dir string) Instance {
	id := filepath.Base(dir)
	inst := Instance{ID: id, Name: id, Dir: dir}

	cfg, err := readCfgSection(filepath.Join(dir, "instance.cfg"), "")
	if err != nil {
		inst.Problems = append(inst.Problems, fmt.Sprintf("instance.cfg: %v", err))
	}
	if name := cfg["name"]; name != "" {
		inst.Name = name
	}
	if ms, err := strconv.ParseInt(cfg["lastLaunchTime"], 10, 64); err == nil && ms > 0 {
		inst.LastLaunch = time.UnixMilli(ms)
	}
	if sec, err := strconv.ParseInt(cfg["totalTimePlayed"], 10, 64); err == nil && sec > 0 {
		inst.TotalPlayed = time.Duration(sec) * time.Second
	}

	if err := readComponents(filepath.Join(dir, "mmc-pack.json"), &inst); err != nil {
		inst.Problems = append(inst.Problems, fmt.Sprintf("mmc-pack.json: %v", err))
	}

	for _, name := range []string{"minecraft", ".minecraft"} {
		if fi, err := os.Stat(filepath.Join(dir, name)); err == nil && fi.IsDir() {
			inst.GameDir = filepath.Join(dir, name)
			break
		}
	}
	if inst.GameDir != "" {
		inst.ModCount, inst.DisabledModCount = countMods(filepath.Join(inst.GameDir, "mods"))
	}
	return inst
}

type mmcPack struct {
	Components []struct {
		UID     string `json:"uid"`
		Version string `json:"version"`
	} `json:"components"`
}

func readComponents(path string, inst *Instance) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var pack mmcPack
	if err := json.Unmarshal(data, &pack); err != nil {
		return err
	}
	versions := map[string]string{}
	for _, c := range pack.Components {
		versions[c.UID] = c.Version
	}
	inst.MinecraftVersion = versions[uidMinecraft]
	for _, l := range loaderUIDs {
		if v, ok := versions[l.uid]; ok {
			inst.Loader = l.loader
			inst.LoaderVersion = v
			break
		}
	}
	return nil
}

// countMods counts mod files (jar, zip, litemod) in the mods folder.
// Prism disables a mod by appending ".disabled" to the file name.
func countMods(dir string) (enabled, disabled int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		on, ok := modFileState(e.Name())
		if !ok {
			continue
		}
		if on {
			enabled++
		} else {
			disabled++
		}
	}
	return enabled, disabled
}

type instGroups struct {
	Groups map[string]struct {
		Instances []string `json:"instances"`
	} `json:"groups"`
}

// readGroups maps instance ID to group name. A missing instgroups.json means
// no groups.
func readGroups(instDir string) (map[string]string, error) {
	data, err := os.ReadFile(filepath.Join(instDir, "instgroups.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read instgroups.json: %w", err)
	}
	var g instGroups
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, fmt.Errorf("parse instgroups.json: %w", err)
	}
	byID := map[string]string{}
	for name, grp := range g.Groups {
		for _, id := range grp.Instances {
			byID[id] = name
		}
	}
	return byID, nil
}
