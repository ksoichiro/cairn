package prism

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateInstance(t *testing.T) {
	data := t.TempDir()
	inst, err := CreateInstance(data, CreateOptions{
		Name: `My: "Pack"; v1`, MinecraftVersion: "1.21.1", Loader: LoaderFabric, LoaderVersion: "0.16.5",
	})
	if err != nil {
		t.Fatal(err)
	}
	if inst.ID != `My_ _Pack_; v1` {
		t.Errorf("ID = %q", inst.ID)
	}
	if inst.Name != `My: "Pack"; v1` || inst.MinecraftVersion != "1.21.1" || inst.Loader != LoaderFabric || inst.LoaderVersion != "0.16.5" {
		t.Errorf("instance = %+v", inst)
	}
	if len(inst.Problems) != 0 {
		t.Errorf("problems: %v", inst.Problems)
	}
	if fi, err := os.Stat(filepath.Join(inst.Dir, "minecraft", "mods")); err != nil || !fi.IsDir() {
		t.Errorf("mods folder missing: %v", err)
	}
	if fi, err := os.Stat(filepath.Join(inst.Dir, markerFile)); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("marker file missing: %v", err)
	}
	// Listed like any other instance.
	list, err := ListInstances(data)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListInstances = %v, %v", list, err)
	}
}

func TestCreateInstanceErrors(t *testing.T) {
	data := t.TempDir()
	cases := map[string]CreateOptions{
		"no name":        {MinecraftVersion: "1.21"},
		"no version":     {Name: "x"},
		"loader version": {Name: "x", MinecraftVersion: "1.21", Loader: LoaderForge},
		"bad loader":     {Name: "x", MinecraftVersion: "1.21", Loader: "liteloader", LoaderVersion: "1"},
		"bad id":         {Name: "x", ID: "../x", MinecraftVersion: "1.21"},
		"newline":        {Name: "a\nb", MinecraftVersion: "1.21"},
	}
	for name, opts := range cases {
		if _, err := CreateInstance(data, opts); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	if _, err := CreateInstance(data, CreateOptions{Name: "dup", MinecraftVersion: "1.21"}); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateInstance(data, CreateOptions{Name: "dup", MinecraftVersion: "1.20"}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("duplicate: %v", err)
	}
}
