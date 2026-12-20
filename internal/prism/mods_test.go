package prism

import (
	"archive/zip"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestListMods(t *testing.T) {
	data := t.TempDir()
	putModFixture(t, filepath.Join(data, "prismlauncher.cfg"), []byte("InstanceDir=custom\n"))
	instance := filepath.Join(data, "custom", "example")
	putModFixture(t, filepath.Join(instance, "instance.cfg"), nil)
	mods := filepath.Join(instance, ".minecraft", "mods")

	writeModJar(t, mods, "01-fabric.jar", map[string]string{
		"fabric.mod.json": `{"id":"fabric_example","version":"1.2.3"}`,
	})
	writeModJar(t, mods, "02-quilt.jar.disabled", map[string]string{
		"quilt.mod.json": `{"quilt_loader":{"id":"quilt_example","version":"2.0"}}`,
	})
	writeModJar(t, mods, "03-forge.jar", map[string]string{
		"META-INF/mods.toml":   "[[mods]]\nmodId = 'forge_example'\nversion = '${file.jarVersion}'\n[[mods]]\nmodId = 'second_mod'\nversion = '2.1#test' # comment\n",
		"META-INF/MANIFEST.MF": "Manifest-Version: 1.0\r\nImplementation-Version: 3.0-beta\r\n +1\r\n\r\n",
	})
	writeModJar(t, mods, "04-neoforge.JAR", map[string]string{
		"META-INF/neoforge.mods.toml": "[[mods]]\nmodId = 'neo_example'\nversion = '4.0'\n",
	})
	putModFixture(t, filepath.Join(mods, "05-broken.jar.disabled"), []byte("not a ZIP"))
	writeModJar(t, mods, "06-malformed.jar", map[string]string{"fabric.mod.json": "{"})
	putModFixture(t, filepath.Join(mods, "readme.txt"), nil)
	if err := os.Mkdir(filepath.Join(mods, "directory.jar"), 0700); err != nil {
		t.Fatal(err)
	}

	got, err := ListMods(data, "example")
	if err != nil {
		t.Fatal(err)
	}
	want := []Mod{
		{Filename: "01-fabric.jar", ID: "fabric_example", Version: "1.2.3", Enabled: true},
		{Filename: "02-quilt.jar.disabled", ID: "quilt_example", Version: "2.0", Enabled: false},
		{Filename: "03-forge.jar", ID: "forge_example", Version: "3.0-beta+1", Enabled: true},
		{Filename: "03-forge.jar", ID: "second_mod", Version: "2.1#test", Enabled: true},
		{Filename: "04-neoforge.JAR", ID: "neo_example", Version: "4.0", Enabled: true},
		{Filename: "05-broken.jar.disabled", Enabled: false},
		{Filename: "06-malformed.jar", Enabled: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListMods = %#v, want %#v", got, want)
	}
}

func TestListModsNoModsDirectory(t *testing.T) {
	data := t.TempDir()
	putModFixture(t, filepath.Join(data, "instances", "empty", "instance.cfg"), nil)
	got, err := ListMods(data, "empty")
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("ListMods = %#v, %v; want empty slice", got, err)
	}
	if _, err := ListMods(data, "missing"); err == nil {
		t.Fatal("unknown instance did not return an error")
	}
}

func putModFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func writeModJar(t *testing.T, dir, name string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for path, data := range files {
		member, err := z.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := member.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestListModsPrefersInstanceLoaderForUniversalJar(t *testing.T) {
	data := t.TempDir()
	instance := filepath.Join(data, "instances", "neo")
	putModFixture(t, filepath.Join(instance, "instance.cfg"), nil)
	putModFixture(t, filepath.Join(instance, "mmc-pack.json"), []byte(`{"components":[{"uid":"net.neoforged","version":"21.1"}]}`))
	dir := filepath.Join(instance, "minecraft", "mods")
	writeModJar(t, dir, "universal.jar", map[string]string{
		"fabric.mod.json":             `{"id":"example_fabric","version":"1.0"}`,
		"META-INF/neoforge.mods.toml": "[[mods]]\nmodId = 'example_neo'\nversion = '2.0'\n",
	})
	got, err := ListMods(data, "neo")
	if err != nil {
		t.Fatal(err)
	}
	want := []Mod{{Filename: "universal.jar", ID: "example_neo", Version: "2.0", Enabled: true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListMods = %#v, want %#v", got, want)
	}
}
