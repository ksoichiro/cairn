package prism

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
)

func TestAddModLocalFile(t *testing.T) {
	data := newModInstance(t, LoaderFabric)
	src := filepath.Join(t.TempDir(), "example.jar")
	putModFixture(t, src, []byte("jar"))
	names, err := AddMod(context.Background(), ModSources{}, data, "inst", src)
	if err != nil || !slices.Equal(names, []string{"example.jar"}) {
		t.Fatalf("AddMod = %q, %v", names, err)
	}
	if names, err := AddMod(context.Background(), ModSources{}, data, "inst", src); err == nil || len(names) != 0 {
		t.Errorf("duplicate add = %q, %v", names, err)
	}
}

func TestAddModPicksRemoteSource(t *testing.T) {
	data := newModInstance(t, LoaderFabric)
	t.Setenv(CurseForgeKeyEnv, "from-env")
	var path, apiKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, apiKey = r.URL.Path, r.Header.Get("x-api-key")
		http.NotFound(w, r)
	}))
	defer srv.Close()
	sources := ModSources{
		Modrinth:   &ModrinthClient{BaseURL: srv.URL},
		CurseForge: &CurseForgeClient{BaseURL: srv.URL},
	}
	for _, tt := range []struct{ source, wantPath, wantAPIKey string }{
		{"modrinth:sodium", "/project/sodium/version", ""},
		{"curseforge:jei", "/mods/search", "from-env"},
	} {
		path, apiKey = "", ""
		if _, err := AddMod(context.Background(), sources, data, "inst", tt.source); err == nil {
			t.Errorf("%s: want error from the 404", tt.source)
		}
		if path != tt.wantPath || apiKey != tt.wantAPIKey {
			t.Errorf("%s: requested %q with API key %q", tt.source, path, apiKey)
		}
	}
	if sources.CurseForge.APIKey != "" {
		t.Error("the caller's client was changed")
	}
}
