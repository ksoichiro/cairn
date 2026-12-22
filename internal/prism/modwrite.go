package prism

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// markerFile marks an instance folder that CreateInstance made. Only its
// presence matters. It lives in the folder so that it follows a rename in Prism.
const markerFile = ".cairn.json"

// ErrNotManaged is returned when a mod change targets an instance without the
// marker file.
var ErrNotManaged = errors.New("instance is not managed by cairn")

// managedInstance reads an instance whose mods cairn may change. Every
// function that writes to an existing instance must get it from here, and
// before any network access.
func managedInstance(dataDir, instanceID string) (Instance, error) {
	inst, err := GetInstance(dataDir, instanceID)
	if err != nil {
		return inst, err
	}
	fi, err := os.Lstat(filepath.Join(inst.Dir, markerFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return inst, err
	}
	if err != nil || !fi.Mode().IsRegular() {
		return inst, fmt.Errorf("%w: %q has no %s file, so its mods are left unchanged. Only instances made by `cairn create` have it: create a new one to change mods with cairn", ErrNotManaged, instanceID, markerFile)
	}
	return inst, nil
}

// modsDir returns the path of the mods folder of an instance whose mods cairn
// may change. The folder may not exist yet.
func modsDir(dataDir, instanceID string) (Instance, string, error) {
	inst, err := managedInstance(dataDir, instanceID)
	if err != nil {
		return inst, "", err
	}
	game := inst.GameDir
	if game == "" {
		game = filepath.Join(inst.Dir, "minecraft")
	}
	return inst, filepath.Join(game, "mods"), nil
}

// ErrModExists is returned when a mod file of the same name is already installed.
var ErrModExists = errors.New("mod already exists")

// checkModFilename accepts a plain mod archive file name.
func checkModFilename(name string) error {
	if name == "" || name != filepath.Base(name) || name == "." || name == ".." || strings.ContainsAny(name, "\x00") {
		return fmt.Errorf("invalid mod filename %q", name)
	}
	if _, ok := modFileState(name); !ok {
		return fmt.Errorf("%q is not a mod archive (.jar, .zip or .litemod)", name)
	}
	return nil
}

// AddModFile copies the local archive at src into the instance's mods folder
// and returns the installed file name. An existing file with the same name is
// never replaced.
func AddModFile(dataDir, instanceID, src string) (string, error) {
	name := filepath.Base(src)
	if err := checkModFilename(name); err != nil {
		return "", err
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	if fi, err := in.Stat(); err != nil {
		return "", err
	} else if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", src)
	}
	return installMod(dataDir, instanceID, name, in)
}

// installMod writes r to mods/name through a temporary file, so a failed
// copy never leaves a truncated archive that Prism would try to load.
func installMod(dataDir, instanceID, name string, r io.Reader) (string, error) {
	if err := checkModFilename(name); err != nil {
		return "", err
	}
	_, dir, err := modsDir(dataDir, instanceID)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, name)
	for _, existing := range []string{dst, dst + ".disabled"} {
		if _, err := os.Lstat(existing); err == nil {
			return "", fmt.Errorf("%w: %q in instance %q", ErrModExists, filepath.Base(existing), instanceID)
		}
	}
	tmp, err := os.CreateTemp(dir, ".cairn-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return "", err
	}
	// Link then drop the temp name: unlike Rename it fails if dst appeared meanwhile.
	if err := os.Link(tmp.Name(), dst); err != nil {
		return "", err
	}
	return name, nil
}

// RemoveMod deletes one mod archive from the instance's mods folder. The
// name is the file name as ListMods shows it (including a ".disabled" suffix).
func RemoveMod(dataDir, instanceID, filename string) error {
	if err := checkModFilename(filename); err != nil {
		return err
	}
	_, dir, err := modsDir(dataDir, instanceID)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, filename)
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("mod %q not found in instance %q", filename, instanceID)
	}
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return fmt.Errorf("%q is a folder", filename)
	}
	return os.Remove(path)
}
