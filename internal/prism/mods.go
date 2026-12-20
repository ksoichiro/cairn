package prism

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Mod represents one declared mod in an installed archive. An archive with
// missing or unreadable metadata still has one row, with empty ID and Version.
type Mod struct {
	Filename string `json:"filename"`
	ID       string `json:"modId"`
	Version  string `json:"version"`
	Enabled  bool   `json:"enabled"`
}

// ListMods lists installed archives in filename order without changing them.
func ListMods(dataDir, instanceID string) ([]Mod, error) {
	inst, err := GetInstance(dataDir, instanceID)
	if err != nil {
		return nil, err
	}
	mods := []Mod{}
	if inst.GameDir == "" {
		return mods, nil
	}
	dir := filepath.Join(inst.GameDir, "mods")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return mods, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read mods folder: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		enabled, ok := modFileState(entry.Name())
		if !ok {
			continue
		}
		row := Mod{Filename: entry.Name(), Enabled: enabled}
		// Special files and links are listed, but aren't opened as archives.
		var metadata []modMetadata
		if entry.Type().IsRegular() {
			metadata = readModArchive(filepath.Join(dir, entry.Name()), inst.Loader)
		}
		if len(metadata) == 0 {
			mods = append(mods, row)
		}
		for _, m := range metadata {
			row.ID, row.Version = m.ID, m.Version
			mods = append(mods, row)
		}
	}
	return mods, nil
}

// modFileState follows the same archive extensions as the instance mod count.
func modFileState(filename string) (enabled, ok bool) {
	name := strings.ToLower(filename)
	trimmed := strings.TrimSuffix(name, ".disabled")
	switch filepath.Ext(trimmed) {
	case ".jar", ".zip", ".litemod":
		return name == trimmed, true
	default:
		return false, false
	}
}

type modMetadata struct {
	ID      string `json:"id" toml:"modId"`
	Version string `json:"version" toml:"version"`
}

type modFormat struct {
	loader Loader
	path   string
}

var modFormats = [...]modFormat{
	{LoaderQuilt, "quilt.mod.json"},
	{LoaderFabric, "fabric.mod.json"},
	{LoaderNeoForge, "META-INF/neoforge.mods.toml"},
	{LoaderForge, "META-INF/mods.toml"},
}

func readModArchive(path string, loader Loader) []modMetadata {
	archive, err := zip.OpenReader(path)
	if archive != nil {
		defer archive.Close()
	}
	if err != nil {
		return nil
	}
	// Multi-loader JARs can declare the same mod more than once. Prefer the
	// instance's format, then try alternatives (e.g. Fabric on Quilt).
	for _, format := range modFormats {
		if format.loader == loader {
			if mods := readModFormat(&archive.Reader, format); len(mods) != 0 {
				return mods
			}
			break
		}
	}
	for _, format := range modFormats {
		if format.loader != loader {
			if mods := readModFormat(&archive.Reader, format); len(mods) != 0 {
				return mods
			}
		}
	}
	return nil
}

func readModFormat(archive *zip.Reader, format modFormat) []modMetadata {
	data := readZipMetadata(archive, format.path)
	if len(data) == 0 {
		return nil
	}
	switch format.loader {
	case LoaderQuilt:
		var metadata struct {
			Mod modMetadata `json:"quilt_loader"`
		}
		if json.Unmarshal(data, &metadata) == nil && metadata.Mod.ID != "" {
			return []modMetadata{metadata.Mod}
		}
	case LoaderFabric:
		var metadata modMetadata
		if json.Unmarshal(data, &metadata) == nil && metadata.ID != "" {
			return []modMetadata{metadata}
		}
	case LoaderForge, LoaderNeoForge:
		var metadata struct {
			Mods []modMetadata `toml:"mods"`
		}
		if err := toml.Unmarshal(data, &metadata); err != nil {
			return nil
		}
		mods := metadata.Mods[:0]
		for _, m := range metadata.Mods {
			if m.ID == "" {
				continue
			}
			if m.Version == "${file.jarVersion}" {
				m.Version = implementationVersion(readZipMetadata(archive, "META-INF/MANIFEST.MF"))
			}
			mods = append(mods, m)
		}
		return mods
	}
	return nil
}

func readZipMetadata(archive *zip.Reader, path string) []byte {
	// These are small text entries. Never extract or expand other entries.
	const limit = 1 << 20
	for _, member := range archive.File {
		if member.Name != path || member.UncompressedSize64 > limit {
			continue
		}
		reader, err := member.Open()
		if err != nil {
			return nil
		}
		defer reader.Close()
		data, err := io.ReadAll(io.LimitReader(reader, limit+1))
		if err == nil && len(data) <= limit {
			return data
		}
		return nil
	}
	return nil
}

// implementationVersion reads the main section of a JAR manifest. An
// attribute can span several lines, each continuation starting with a space.
func implementationVersion(data []byte) string {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var version strings.Builder
	found := false
	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			break
		}
		if strings.HasPrefix(line, " ") {
			if found {
				version.WriteString(line[1:])
			}
			continue
		}
		if found {
			break
		}
		key, value, ok := strings.Cut(line, ": ")
		if ok && strings.EqualFold(key, "Implementation-Version") {
			found = true
			version.WriteString(value)
		}
	}
	return version.String()
}
