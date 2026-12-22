package prism

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ModrinthAPI is the public Modrinth API root. It needs no API key.
const ModrinthAPI = "https://api.modrinth.com/v2"

// ModrinthClient talks to Modrinth. The zero value uses the public API.
type ModrinthClient struct {
	BaseURL string
	HTTP    *http.Client
}

func (c *ModrinthClient) base() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return ModrinthAPI
}

func (c *ModrinthClient) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 2 * time.Minute}
}

func (c *ModrinthClient) get(ctx context.Context, rawURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ksoichiro/cairn")
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("modrinth: %s: %s", rawURL, resp.Status)
	}
	return resp, nil
}

type modrinthVersion struct {
	ID            string `json:"id"`
	VersionNumber string `json:"version_number"`
	VersionType   string `json:"version_type"`
	Dependencies  []struct {
		ProjectID      string `json:"project_id"`
		DependencyType string `json:"dependency_type"`
	} `json:"dependencies"`
	Files []struct {
		URL      string            `json:"url"`
		Filename string            `json:"filename"`
		Primary  bool              `json:"primary"`
		Hashes   map[string]string `json:"hashes"`
	} `json:"files"`
}

// AddModrinth installs the newest release of a Modrinth project (slug or ID)
// that matches the instance's Minecraft version and loader, and returns the
// installed file names: the mod first, then its required dependencies. On
// error the names installed so far are still returned.
func AddModrinth(ctx context.Context, c *ModrinthClient, dataDir, instanceID, project string) ([]string, error) {
	return addModrinth(ctx, c, dataDir, instanceID, project, map[string]bool{}, false)
}

// addModrinth installs one project and, recursively, its required
// dependencies. A dependency whose file is already installed is skipped.
func addModrinth(ctx context.Context, c *ModrinthClient, dataDir, instanceID, project string, seen map[string]bool, isDep bool) ([]string, error) {
	if seen[project] {
		return nil, nil
	}
	seen[project] = true
	name, deps, err := installModrinth(ctx, c, dataDir, instanceID, project)
	var names []string
	if err != nil {
		if isDep && errors.Is(err, ErrModExists) {
			err = nil
		} else {
			return nil, err
		}
	} else {
		names = append(names, name)
	}
	for _, dep := range deps {
		got, err := addModrinth(ctx, c, dataDir, instanceID, dep, seen, true)
		names = append(names, got...)
		if err != nil {
			return names, fmt.Errorf("dependency %s: %w", dep, err)
		}
	}
	return names, nil
}

// installModrinth installs the newest matching release of project and returns
// the file name with the project IDs of its required dependencies.
func installModrinth(ctx context.Context, c *ModrinthClient, dataDir, instanceID, project string) (string, []string, error) {
	inst, err := managedInstance(dataDir, instanceID)
	if err != nil {
		return "", nil, err
	}
	if inst.MinecraftVersion == "" || inst.Loader == LoaderNone {
		return "", nil, fmt.Errorf("instance %q needs a Minecraft version and a mod loader to pick a compatible mod", instanceID)
	}
	q := url.Values{}
	q.Set("loaders", fmt.Sprintf("[%q]", string(inst.Loader)))
	q.Set("game_versions", fmt.Sprintf("[%q]", inst.MinecraftVersion))
	resp, err := c.get(ctx, c.base()+"/project/"+url.PathEscape(project)+"/version?"+q.Encode())
	if err != nil {
		return "", nil, err
	}
	var versions []modrinthVersion
	err = json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&versions)
	resp.Body.Close()
	if err != nil {
		return "", nil, fmt.Errorf("modrinth: parse versions: %w", err)
	}
	// The API lists newest first. Prefer a release, then any version.
	var pick *modrinthVersion
	for i := range versions {
		if versions[i].VersionType == "release" {
			pick = &versions[i]
			break
		}
	}
	if pick == nil && len(versions) > 0 {
		pick = &versions[0]
	}
	if pick == nil {
		return "", nil, fmt.Errorf("no %s version of %q for Minecraft %s on Modrinth", inst.Loader, project, inst.MinecraftVersion)
	}
	file := -1
	for i, f := range pick.Files {
		if f.Primary {
			file = i
			break
		}
	}
	if file < 0 && len(pick.Files) > 0 {
		file = 0
	}
	if file < 0 {
		return "", nil, errors.New("modrinth: version has no files")
	}
	f := pick.Files[file]
	want := strings.ToLower(f.Hashes["sha512"])
	if want == "" {
		return "", nil, errors.New("modrinth: file has no sha512 hash to verify")
	}
	if err := checkModFilename(f.Filename); err != nil {
		return "", nil, err
	}
	dl, err := c.get(ctx, f.URL)
	if err != nil {
		return "", nil, err
	}
	defer dl.Body.Close()
	// Verify before installing: buffer in memory (mods are small) and hash.
	const limit = 512 << 20
	data, err := io.ReadAll(io.LimitReader(dl.Body, limit+1))
	if err != nil {
		return "", nil, err
	}
	if len(data) > limit {
		return "", nil, errors.New("modrinth: file is too large")
	}
	sum := sha512.Sum512(data)
	if hex.EncodeToString(sum[:]) != want {
		return "", nil, errors.New("modrinth: downloaded file does not match its sha512 hash")
	}
	name, err := installMod(dataDir, instanceID, f.Filename, strings.NewReader(string(data)))
	if err != nil {
		return "", nil, err
	}
	var deps []string
	for _, d := range pick.Dependencies {
		if d.DependencyType == "required" && d.ProjectID != "" {
			deps = append(deps, d.ProjectID)
		}
	}
	return name, deps, nil
}
