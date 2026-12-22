package prism

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddCurseForge(t *testing.T) {
	data := newModInstance(t, LoaderFabric)
	jar := []byte("cf jar")
	sum := sha1.Sum(jar)
	hash := hex.EncodeToString(sum[:])
	var query, key, dlKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mods/search":
			if r.URL.Query().Get("slug") != "jei" {
				w.Write([]byte(`{"data":[]}`))
				return
			}
			key = r.Header.Get("x-api-key")
			w.Write([]byte(`{"data":[{"id":10}]}`))
		case "/mods/10/files":
			query = r.URL.RawQuery
			w.Write([]byte(`{"data":[` +
				`{"id":3,"fileName":"alpha.jar","fileDate":"2024-03-01T00:00:00Z","releaseType":3,"downloadUrl":"http://x/a","hashes":[{"value":"` + hash + `","algo":1}]},` +
				`{"id":2,"fileName":"new.jar","fileDate":"2024-02-01T00:00:00Z","releaseType":1,"downloadUrl":"","hashes":[{"value":"` + hash + `","algo":1}],` +
				`"dependencies":[{"modId":20,"relationType":3},{"modId":30,"relationType":2}]},` +
				`{"id":1,"fileName":"old.jar","fileDate":"2024-01-01T00:00:00Z","releaseType":1,"downloadUrl":"http://x/o","hashes":[{"value":"` + hash + `","algo":1}]}]}`))
		case "/mods/10/files/2/download-url":
			w.Write([]byte(`{"data":"http://` + r.Host + `/dl/new.jar"}`))
		case "/mods/20/files":
			w.Write([]byte(`{"data":[{"id":5,"fileName":"dep.jar","fileDate":"2024-01-01T00:00:00Z","releaseType":1,"downloadUrl":"http://` + r.Host + `/dl/dep.jar","hashes":[{"value":"` + hash + `","algo":1}]}]}`))
		case "/dl/new.jar", "/dl/dep.jar":
			dlKey = r.Header.Get("x-api-key")
			w.Write(jar)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &CurseForgeClient{BaseURL: srv.URL, APIKey: "secret"}

	names, err := AddCurseForge(context.Background(), c, data, "inst", "jei")
	if err != nil || len(names) != 2 || names[0] != "new.jar" || names[1] != "dep.jar" {
		t.Fatalf("AddCurseForge = %q, %v", names, err)
	}
	if !strings.Contains(query, "gameVersion=1.21.1") || !strings.Contains(query, "modLoaderType=4") {
		t.Errorf("query = %q", query)
	}
	if key != "secret" {
		t.Errorf("api key header = %q", key)
	}
	if dlKey != "" {
		t.Errorf("api key sent to the download host: %q", dlKey)
	}
	got, err := os.ReadFile(filepath.Join(data, "instances", "inst", "minecraft", "mods", "new.jar"))
	if err != nil || string(got) != string(jar) {
		t.Errorf("installed = %q, %v", got, err)
	}
	if _, err := AddCurseForge(context.Background(), c, data, "inst", "nope"); err == nil {
		t.Error("unknown slug: want error")
	}
}

func TestAddCurseForgeBadHash(t *testing.T) {
	data := newModInstance(t, LoaderFabric)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mods/7/files":
			w.Write([]byte(`{"data":[{"id":1,"fileName":"a.jar","releaseType":1,"downloadUrl":"http://` + r.Host + `/dl","hashes":[{"value":"` + strings.Repeat("0", 40) + `","algo":1}]}]}`))
		case "/dl":
			w.Write([]byte("x"))
		}
	}))
	defer srv.Close()
	c := &CurseForgeClient{BaseURL: srv.URL, APIKey: "k"}
	if _, err := AddCurseForge(context.Background(), c, data, "inst", "7"); err == nil || !strings.Contains(err.Error(), "sha1") {
		t.Errorf("bad hash: %v", err)
	}
	if mods, _ := ListMods(data, "inst"); len(mods) != 0 {
		t.Errorf("installed despite bad hash: %v", mods)
	}
}

func TestAddCurseForgeNeedsKey(t *testing.T) {
	data := newModInstance(t, LoaderFabric)
	_, err := AddCurseForge(context.Background(), &CurseForgeClient{BaseURL: "http://127.0.0.1:1"}, data, "inst", "jei")
	if err == nil || !strings.Contains(err.Error(), CurseForgeKeyEnv) {
		t.Errorf("no key: %v", err)
	}
	vanilla := newModInstance(t, LoaderNone)
	if _, err := AddCurseForge(context.Background(), &CurseForgeClient{BaseURL: "http://127.0.0.1:1", APIKey: "k"}, vanilla, "inst", "7"); err == nil {
		t.Error("vanilla instance: want error")
	}
}

func TestAddCurseForgeRejectedKey(t *testing.T) {
	data := newModInstance(t, LoaderFabric)
	for _, tc := range []struct {
		status int
		hint   bool
	}{
		{http.StatusUnauthorized, true},
		{http.StatusForbidden, true},
		{http.StatusInternalServerError, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
		}))
		c := &CurseForgeClient{BaseURL: srv.URL, APIKey: "secret"}
		_, err := AddCurseForge(context.Background(), c, data, "inst", "jei")
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), http.StatusText(tc.status)) {
			t.Errorf("%d: error = %v, want the status", tc.status, err)
			continue
		}
		if got := strings.Contains(err.Error(), CurseForgeKeyEnv); got != tc.hint {
			t.Errorf("%d: error = %v, key hint = %v, want %v", tc.status, err, got, tc.hint)
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("%d: error leaks the key: %v", tc.status, err)
		}
	}
}

func TestAddCurseForgeForbiddenDownload(t *testing.T) {
	data := newModInstance(t, LoaderFabric)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/dl" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte(`{"data":[{"id":1,"fileName":"a.jar","releaseType":1,"downloadUrl":"http://` + r.Host + `/dl","hashes":[{"value":"` + strings.Repeat("0", 40) + `","algo":1}]}]}`))
	}))
	defer srv.Close()
	c := &CurseForgeClient{BaseURL: srv.URL, APIKey: "k"}
	// The download host never gets the key, so its 403 says nothing about it.
	if _, err := AddCurseForge(context.Background(), c, data, "inst", "7"); err == nil || strings.Contains(err.Error(), CurseForgeKeyEnv) {
		t.Errorf("forbidden download: %v", err)
	}
}
