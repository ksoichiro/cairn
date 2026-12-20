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
	Files         []struct {
		URL      string            `json:"url"`
		Filename string            `json:"filename"`
		Primary  bool              `json:"primary"`
		Hashes   map[string]string `json:"hashes"`
	} `json:"files"`
}

// AddModrinth installs the newest release of a Modrinth project (slug or ID)
// that matches the instance's Minecraft version and loader, and returns the
// installed file name. Dependencies are not resolved.
func AddModrinth(ctx context.Context, c *ModrinthClient, dataDir, instanceID, project string) (string, error) {
	inst, err := GetInstance(dataDir, instanceID)
	if err != nil {
		return "", err
	}
	if inst.MinecraftVersion == "" || inst.Loader == LoaderNone {
		return "", fmt.Errorf("instance %q needs a Minecraft version and a mod loader to pick a compatible mod", instanceID)
	}
	q := url.Values{}
	q.Set("loaders", fmt.Sprintf("[%q]", string(inst.Loader)))
	q.Set("game_versions", fmt.Sprintf("[%q]", inst.MinecraftVersion))
	resp, err := c.get(ctx, c.base()+"/project/"+url.PathEscape(project)+"/version?"+q.Encode())
	if err != nil {
		return "", err
	}
	var versions []modrinthVersion
	err = json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&versions)
	resp.Body.Close()
	if err != nil {
		return "", fmt.Errorf("modrinth: parse versions: %w", err)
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
		return "", fmt.Errorf("no %s version of %q for Minecraft %s on Modrinth", inst.Loader, project, inst.MinecraftVersion)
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
		return "", errors.New("modrinth: version has no files")
	}
	f := pick.Files[file]
	want := strings.ToLower(f.Hashes["sha512"])
	if want == "" {
		return "", errors.New("modrinth: file has no sha512 hash to verify")
	}
	if err := checkModFilename(f.Filename); err != nil {
		return "", err
	}
	dl, err := c.get(ctx, f.URL)
	if err != nil {
		return "", err
	}
	defer dl.Body.Close()
	// Verify before installing: buffer in memory (mods are small) and hash.
	const limit = 512 << 20
	data, err := io.ReadAll(io.LimitReader(dl.Body, limit+1))
	if err != nil {
		return "", err
	}
	if len(data) > limit {
		return "", errors.New("modrinth: file is too large")
	}
	sum := sha512.Sum512(data)
	if hex.EncodeToString(sum[:]) != want {
		return "", errors.New("modrinth: downloaded file does not match its sha512 hash")
	}
	return installMod(dataDir, instanceID, f.Filename, strings.NewReader(string(data)))
}
