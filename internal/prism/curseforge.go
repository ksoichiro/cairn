package prism

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CurseForgeAPI is the CurseForge API root. It needs an API key.
const CurseForgeAPI = "https://api.curseforge.com/v1"

// CurseForgeKeyEnv names the environment variable that holds the API key.
const CurseForgeKeyEnv = "CAIRN_CURSEFORGE_API_KEY"

const (
	curseForgeGameMinecraft = 432
	curseForgeClassMods     = 6
	curseForgeRelRequired   = 3
	curseForgeHashSHA1      = 1
	curseForgeReleaseStable = 1
)

// CurseForgeClient talks to CurseForge. The zero value uses the public API
// with no key, which makes every call fail with a hint to set one.
type CurseForgeClient struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

func (c *CurseForgeClient) base() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return CurseForgeAPI
}

func (c *CurseForgeClient) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 2 * time.Minute}
}

// get requests rawURL. The API key is sent only to the API itself, never to
// the download host that a file's URL points to.
func (c *CurseForgeClient) get(ctx context.Context, rawURL string, withKey bool) (*http.Response, error) {
	if withKey && c.APIKey == "" {
		return nil, fmt.Errorf("curseforge needs an API key: set %s (get one at https://console.curseforge.com/)", CurseForgeKeyEnv)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ksoichiro/cairn")
	if withKey {
		req.Header.Set("x-api-key", c.APIKey)
		req.Header.Set("Accept", "application/json")
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		err := fmt.Errorf("curseforge: %s: %s", req.URL.Path, resp.Status)
		if withKey && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) {
			return nil, fmt.Errorf("%w: check that %s is a Core API key from https://console.curseforge.com/ (an Upload API token does not work) and that the shell did not expand the $ in it (put the key in single quotes)", err, CurseForgeKeyEnv)
		}
		return nil, err
	}
	return resp, nil
}

func (c *CurseForgeClient) getJSON(ctx context.Context, rawURL string, out any) error {
	resp, err := c.get(ctx, rawURL, true)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(out); err != nil {
		return fmt.Errorf("curseforge: parse response: %w", err)
	}
	return nil
}

type curseForgeFile struct {
	ID          int    `json:"id"`
	FileName    string `json:"fileName"`
	FileDate    string `json:"fileDate"`
	ReleaseType int    `json:"releaseType"`
	DownloadURL string `json:"downloadUrl"`
	Hashes      []struct {
		Value string `json:"value"`
		Algo  int    `json:"algo"`
	} `json:"hashes"`
	Dependencies []struct {
		ModID        int `json:"modId"`
		RelationType int `json:"relationType"`
	} `json:"dependencies"`
}

// curseForgeLoaderType maps a loader to CurseForge's ModLoaderType value.
func curseForgeLoaderType(l Loader) int {
	switch l {
	case LoaderForge:
		return 1
	case LoaderLiteLoader:
		return 3
	case LoaderFabric:
		return 4
	case LoaderQuilt:
		return 5
	case LoaderNeoForge:
		return 6
	}
	return 0
}

// AddCurseForge installs the newest release of a CurseForge mod (slug or
// numeric ID) that matches the instance's Minecraft version and loader. It
// returns the installed file names: the mod first, then its required
// dependencies. On error the names installed so far are still returned.
func AddCurseForge(ctx context.Context, c *CurseForgeClient, dataDir, instanceID, mod string) ([]string, error) {
	// Resolving a slug already uses the network, so check the instance first.
	if _, err := managedInstance(dataDir, instanceID); err != nil {
		return nil, err
	}
	id, err := c.resolveMod(ctx, mod)
	if err != nil {
		return nil, err
	}
	return addCurseForge(ctx, c, dataDir, instanceID, id, mod, map[int]bool{}, false)
}

// resolveMod turns a numeric ID or a slug into a mod ID.
func (c *CurseForgeClient) resolveMod(ctx context.Context, mod string) (int, error) {
	if n, err := strconv.Atoi(mod); err == nil && n > 0 {
		return n, nil
	}
	q := url.Values{}
	q.Set("gameId", strconv.Itoa(curseForgeGameMinecraft))
	q.Set("classId", strconv.Itoa(curseForgeClassMods))
	q.Set("slug", mod)
	var res struct {
		Data []struct {
			ID int `json:"id"`
		} `json:"data"`
	}
	if err := c.getJSON(ctx, c.base()+"/mods/search?"+q.Encode(), &res); err != nil {
		return 0, err
	}
	if len(res.Data) == 0 {
		return 0, fmt.Errorf("no CurseForge mod with slug %q", mod)
	}
	return res.Data[0].ID, nil
}

func addCurseForge(ctx context.Context, c *CurseForgeClient, dataDir, instanceID string, id int, label string, seen map[int]bool, isDep bool) ([]string, error) {
	if seen[id] {
		return nil, nil
	}
	seen[id] = true
	name, deps, err := installCurseForge(ctx, c, dataDir, instanceID, id, label)
	var names []string
	if err != nil {
		if !(isDep && errors.Is(err, ErrModExists)) {
			return nil, err
		}
	} else {
		names = append(names, name)
	}
	for _, dep := range deps {
		got, err := addCurseForge(ctx, c, dataDir, instanceID, dep, strconv.Itoa(dep), seen, true)
		names = append(names, got...)
		if err != nil {
			return names, fmt.Errorf("dependency %d: %w", dep, err)
		}
	}
	return names, nil
}

func installCurseForge(ctx context.Context, c *CurseForgeClient, dataDir, instanceID string, id int, label string) (string, []int, error) {
	inst, err := managedInstance(dataDir, instanceID)
	if err != nil {
		return "", nil, err
	}
	lt := curseForgeLoaderType(inst.Loader)
	if inst.MinecraftVersion == "" || lt == 0 {
		return "", nil, fmt.Errorf("instance %q needs a Minecraft version and a known mod loader to pick a compatible mod", instanceID)
	}
	q := url.Values{}
	q.Set("gameVersion", inst.MinecraftVersion)
	q.Set("modLoaderType", strconv.Itoa(lt))
	q.Set("pageSize", "50")
	var res struct {
		Data []curseForgeFile `json:"data"`
	}
	if err := c.getJSON(ctx, fmt.Sprintf("%s/mods/%d/files?%s", c.base(), id, q.Encode()), &res); err != nil {
		return "", nil, err
	}
	files := res.Data
	// Newest first (RFC 3339 timestamps sort as text), then prefer a release.
	sort.SliceStable(files, func(i, j int) bool { return files[i].FileDate > files[j].FileDate })
	var pick *curseForgeFile
	for i := range files {
		if files[i].ReleaseType == curseForgeReleaseStable {
			pick = &files[i]
			break
		}
	}
	if pick == nil && len(files) > 0 {
		pick = &files[0]
	}
	if pick == nil {
		return "", nil, fmt.Errorf("no %s file of %q for Minecraft %s on CurseForge", inst.Loader, label, inst.MinecraftVersion)
	}
	var want string
	for _, h := range pick.Hashes {
		if h.Algo == curseForgeHashSHA1 {
			want = strings.ToLower(h.Value)
		}
	}
	if want == "" {
		return "", nil, errors.New("curseforge: file has no sha1 hash to verify")
	}
	if err := checkModFilename(pick.FileName); err != nil {
		return "", nil, err
	}
	dlURL := pick.DownloadURL
	if dlURL == "" {
		// Authors can disallow third-party distribution, which hides the URL.
		var u struct {
			Data string `json:"data"`
		}
		if err := c.getJSON(ctx, fmt.Sprintf("%s/mods/%d/files/%d/download-url", c.base(), id, pick.ID), &u); err != nil || u.Data == "" {
			return "", nil, fmt.Errorf("curseforge: %q cannot be downloaded through the API (the author disallows it): get it from the CurseForge site and use a local file", pick.FileName)
		}
		dlURL = u.Data
	}
	dl, err := c.get(ctx, dlURL, false)
	if err != nil {
		return "", nil, err
	}
	defer dl.Body.Close()
	const limit = 512 << 20
	data, err := io.ReadAll(io.LimitReader(dl.Body, limit+1))
	if err != nil {
		return "", nil, err
	}
	if len(data) > limit {
		return "", nil, errors.New("curseforge: file is too large")
	}
	sum := sha1.Sum(data)
	if hex.EncodeToString(sum[:]) != want {
		return "", nil, errors.New("curseforge: downloaded file does not match its sha1 hash")
	}
	name, err := installMod(dataDir, instanceID, pick.FileName, strings.NewReader(string(data)))
	if err != nil {
		return "", nil, err
	}
	var deps []int
	for _, d := range pick.Dependencies {
		if d.RelationType == curseForgeRelRequired && d.ModID > 0 {
			deps = append(deps, d.ModID)
		}
	}
	return name, deps, nil
}
