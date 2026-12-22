package prism

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newModInstance(t *testing.T, loader Loader) (data string) {
	t.Helper()
	data = t.TempDir()
	if _, err := CreateInstance(data, CreateOptions{Name: "inst", MinecraftVersion: "1.21.1", Loader: loader, LoaderVersion: "1"}); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAddAndRemoveModFile(t *testing.T) {
	data := newModInstance(t, LoaderFabric)
	src := filepath.Join(t.TempDir(), "example.jar")
	putModFixture(t, src, []byte("jar"))

	name, err := AddModFile(data, "inst", src)
	if err != nil || name != "example.jar" {
		t.Fatalf("AddModFile = %q, %v", name, err)
	}
	if _, err := AddModFile(data, "inst", src); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("duplicate add: %v", err)
	}
	mods, err := ListMods(data, "inst")
	if err != nil || len(mods) != 1 || mods[0].Filename != "example.jar" {
		t.Fatalf("ListMods = %v, %v", mods, err)
	}
	entries, _ := os.ReadDir(filepath.Join(data, "instances", "inst", "minecraft", "mods"))
	if len(entries) != 1 {
		t.Errorf("leftover files: %v", entries)
	}
	if _, err := AddModFile(data, "inst", filepath.Join(t.TempDir(), "notes.txt")); err == nil {
		t.Error("non-archive accepted")
	}

	for _, bad := range []string{"../x.jar", "missing.jar", "x.txt", ""} {
		if err := RemoveMod(data, "inst", bad); err == nil {
			t.Errorf("RemoveMod(%q): want error", bad)
		}
	}
	if err := RemoveMod(data, "inst", "example.jar"); err != nil {
		t.Fatal(err)
	}
	if mods, _ := ListMods(data, "inst"); len(mods) != 0 {
		t.Errorf("mods after remove: %v", mods)
	}
}

func TestAddModrinth(t *testing.T) {
	data := newModInstance(t, LoaderFabric)
	jar := []byte("downloaded jar")
	sum := sha512.Sum512(jar)
	hash := hex.EncodeToString(sum[:])
	bad := false
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/project/sodium/version":
			query = r.URL.RawQuery
			h := hash
			if bad {
				h = strings.Repeat("0", 128)
			}
			w.Write([]byte(`[{"version_type":"beta","files":[{"url":"http://x/beta.jar","filename":"beta.jar","primary":true,"hashes":{"sha512":"` + h + `"}}]},` +
				`{"version_type":"release","files":[{"url":"http://` + r.Host + `/files/sodium.jar","filename":"sodium.jar","primary":true,"hashes":{"sha512":"` + h + `"}}]}]`))
		case "/files/sodium.jar":
			w.Write(jar)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &ModrinthClient{BaseURL: srv.URL}

	names, err := AddModrinth(context.Background(), c, data, "inst", "sodium")
	if err != nil || len(names) != 1 || names[0] != "sodium.jar" {
		t.Fatalf("AddModrinth = %q, %v", names, err)
	}
	if !strings.Contains(query, "fabric") || !strings.Contains(query, "1.21.1") {
		t.Errorf("query = %q", query)
	}
	got, err := os.ReadFile(filepath.Join(data, "instances", "inst", "minecraft", "mods", "sodium.jar"))
	if err != nil || string(got) != string(jar) {
		t.Errorf("installed = %q, %v", got, err)
	}

	// Hash mismatch installs nothing.
	bad = true
	if err := RemoveMod(data, "inst", "sodium.jar"); err != nil {
		t.Fatal(err)
	}
	if _, err := AddModrinth(context.Background(), c, data, "inst", "sodium"); err == nil || !strings.Contains(err.Error(), "sha512") {
		t.Errorf("bad hash: %v", err)
	}
	if mods, _ := ListMods(data, "inst"); len(mods) != 0 {
		t.Errorf("installed despite bad hash: %v", mods)
	}
	if _, err := AddModrinth(context.Background(), c, data, "inst", "unknown"); err == nil {
		t.Error("unknown project: want error")
	}
}

func TestAddModrinthNeedsLoader(t *testing.T) {
	data := newModInstance(t, LoaderNone)
	if _, err := AddModrinth(context.Background(), &ModrinthClient{BaseURL: "http://127.0.0.1:1"}, data, "inst", "x"); err == nil {
		t.Error("vanilla instance: want error")
	}
}

func TestAddModrinthDependencies(t *testing.T) {
	data := newModInstance(t, LoaderFabric)
	jar := []byte("jar")
	sum := sha512.Sum512(jar)
	hash := hex.EncodeToString(sum[:])
	version := func(host, file, deps string) string {
		return `[{"version_type":"release","dependencies":[` + deps + `],"files":[{"url":"http://` + host + `/files/` + file +
			`","filename":"` + file + `","primary":true,"hashes":{"sha512":"` + hash + `"}}]}]`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/project/main/version":
			w.Write([]byte(version(r.Host, "main.jar", `{"project_id":"lib","dependency_type":"required"},`+
				`{"project_id":"opt","dependency_type":"optional"},{"project_id":"main","dependency_type":"required"}`)))
		case "/project/lib/version":
			// Depends back on main: the cycle must end.
			w.Write([]byte(version(r.Host, "lib.jar", `{"project_id":"main","dependency_type":"required"}`)))
		case "/files/main.jar", "/files/lib.jar":
			w.Write(jar)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &ModrinthClient{BaseURL: srv.URL}
	names, err := AddModrinth(context.Background(), c, data, "inst", "main")
	if err != nil || len(names) != 2 || names[0] != "main.jar" || names[1] != "lib.jar" {
		t.Fatalf("AddModrinth = %q, %v", names, err)
	}
	// A dependency that is already installed is skipped, the main mod is not.
	if err := RemoveMod(data, "inst", "main.jar"); err != nil {
		t.Fatal(err)
	}
	names, err = AddModrinth(context.Background(), c, data, "inst", "main")
	if err != nil || len(names) != 1 || names[0] != "main.jar" {
		t.Fatalf("second AddModrinth = %q, %v", names, err)
	}
	if _, err := AddModrinth(context.Background(), c, data, "inst", "main"); err == nil {
		t.Error("main mod already installed: want error")
	}
}

func TestModChangesNeedMarker(t *testing.T) {
	data := newModInstance(t, LoaderFabric)
	dir := filepath.Join(data, "instances", "inst")
	if err := os.Remove(filepath.Join(dir, markerFile)); err != nil {
		t.Fatal(err)
	}
	mods := filepath.Join(dir, "minecraft", "mods")
	putModFixture(t, filepath.Join(mods, "old.jar"), []byte("jar"))
	src := filepath.Join(t.TempDir(), "new.jar")
	putModFixture(t, src, []byte("jar"))

	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		http.NotFound(w, r)
	}))
	defer srv.Close()
	ctx := context.Background()

	for name, change := range map[string]func() error{
		"AddModFile": func() error { _, err := AddModFile(data, "inst", src); return err },
		"AddModrinth": func() error {
			_, err := AddModrinth(ctx, &ModrinthClient{BaseURL: srv.URL}, data, "inst", "sodium")
			return err
		},
		"AddCurseForge": func() error {
			_, err := AddCurseForge(ctx, &CurseForgeClient{BaseURL: srv.URL, APIKey: "k"}, data, "inst", "jei")
			return err
		},
		"RemoveMod": func() error { return RemoveMod(data, "inst", "old.jar") },
	} {
		if err := change(); !errors.Is(err, ErrNotManaged) || !strings.Contains(err.Error(), "cairn create") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if requests != 0 {
		t.Errorf("made %d requests", requests)
	}
	entries, err := os.ReadDir(mods)
	if err != nil || len(entries) != 1 || entries[0].Name() != "old.jar" {
		t.Errorf("mods folder changed: %v, %v", entries, err)
	}
}
