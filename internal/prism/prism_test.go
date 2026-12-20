package prism

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func pack(components ...string) string {
	return `{"components":[` + strings.Join(components, ",") + `],"formatVersion":1}`
}

func comp(uid, version string) string {
	return `{"uid":"` + uid + `","version":"` + version + `"}`
}

// newDataDir builds a minimal Prism data directory with a few instances.
func newDataDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	inst := filepath.Join(root, "instances")

	writeFile(t, filepath.Join(inst, "fab", "instance.cfg"), strings.Join([]string{
		"[General]",
		"InstanceType=OneSix",
		"name=Fabric 1.21",
		"lastLaunchTime=1774742878880",
		"totalTimePlayed=180",
		"",
		"[UI]",
		"name=not this one",
		`mods_Page\Columns=@ByteArray(AAAA/wAAAAAAAAAB)`,
	}, "\n"))
	writeFile(t, filepath.Join(inst, "fab", "mmc-pack.json"), pack(
		comp("org.lwjgl3", "3.3.3"),
		comp("net.minecraft", "1.21.1"),
		comp("net.fabricmc.intermediary", "1.21.1"),
		comp("net.fabricmc.fabric-loader", "0.16.9"),
	))
	writeFile(t, filepath.Join(inst, "fab", "minecraft", "mods", "a.jar"), "")
	writeFile(t, filepath.Join(inst, "fab", "minecraft", "mods", "b.JAR"), "")
	writeFile(t, filepath.Join(inst, "fab", "minecraft", "mods", "c.jar.disabled"), "")
	writeFile(t, filepath.Join(inst, "fab", "minecraft", "mods", "notes.txt"), "")
	if err := os.MkdirAll(filepath.Join(inst, "fab", "minecraft", "mods", "memory_repo"), 0o755); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(inst, "neo", "instance.cfg"), "[General]\nname=\"  Neo, test \"\n")
	writeFile(t, filepath.Join(inst, "neo", "mmc-pack.json"), pack(
		comp("net.minecraft", "1.21.1"),
		comp("net.neoforged", "21.1.77"),
	))
	writeFile(t, filepath.Join(inst, "neo", ".minecraft", "mods", "x.jar"), "")

	writeFile(t, filepath.Join(inst, "vanilla", "instance.cfg"), "[General]\n")
	writeFile(t, filepath.Join(inst, "vanilla", "mmc-pack.json"), pack(comp("net.minecraft", "1.20.1")))

	writeFile(t, filepath.Join(inst, "broken", "instance.cfg"), "[General]\nname=Broken\n")
	writeFile(t, filepath.Join(inst, "broken", "mmc-pack.json"), "{not json")

	// Not instances: no instance.cfg, or a plain file.
	if err := os.MkdirAll(filepath.Join(inst, "_MMC_TEMP"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(inst, ".DS_Store"), "")

	writeFile(t, filepath.Join(inst, "instgroups.json"),
		`{"formatVersion":"1","groups":{"Mods":{"hidden":false,"instances":["fab","neo","gone"]}}}`)
	return root
}

func TestListInstances(t *testing.T) {
	root := newDataDir(t)
	list, err := ListInstances(root)
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	byID := map[string]Instance{}
	for _, in := range list {
		ids = append(ids, in.ID)
		byID[in.ID] = in
	}
	if got, want := strings.Join(ids, ","), "broken,fab,neo,vanilla"; got != want {
		t.Fatalf("ids = %s, want %s", got, want)
	}

	fab := byID["fab"]
	if fab.Name != "Fabric 1.21" || fab.Group != "Mods" {
		t.Errorf("fab name/group = %q/%q", fab.Name, fab.Group)
	}
	if fab.MinecraftVersion != "1.21.1" || fab.Loader != LoaderFabric || fab.LoaderVersion != "0.16.9" {
		t.Errorf("fab versions = %q %q %q", fab.MinecraftVersion, fab.Loader, fab.LoaderVersion)
	}
	if want := time.UnixMilli(1774742878880); !fab.LastLaunch.Equal(want) {
		t.Errorf("fab LastLaunch = %v, want %v", fab.LastLaunch, want)
	}
	if fab.TotalPlayed != 180*time.Second {
		t.Errorf("fab TotalPlayed = %v", fab.TotalPlayed)
	}
	if fab.ModCount != 2 || fab.DisabledModCount != 1 {
		t.Errorf("fab mods = %d enabled, %d disabled", fab.ModCount, fab.DisabledModCount)
	}
	if fab.GameDir != filepath.Join(root, "instances", "fab", "minecraft") {
		t.Errorf("fab GameDir = %q", fab.GameDir)
	}
	if len(fab.Problems) != 0 {
		t.Errorf("fab Problems = %v", fab.Problems)
	}

	neo := byID["neo"]
	if neo.Name != "  Neo, test " {
		t.Errorf("neo name = %q", neo.Name)
	}
	if neo.Loader != LoaderNeoForge || neo.LoaderVersion != "21.1.77" {
		t.Errorf("neo loader = %q %q", neo.Loader, neo.LoaderVersion)
	}
	if neo.ModCount != 1 || filepath.Base(neo.GameDir) != ".minecraft" {
		t.Errorf("neo mods/gamedir = %d %q", neo.ModCount, neo.GameDir)
	}

	van := byID["vanilla"]
	if van.Name != "vanilla" || van.Group != "" || van.Loader != LoaderNone || van.MinecraftVersion != "1.20.1" {
		t.Errorf("vanilla = %+v", van)
	}
	if !van.LastLaunch.IsZero() || van.TotalPlayed != 0 || van.GameDir != "" || van.ModCount != 0 {
		t.Errorf("vanilla zero fields = %+v", van)
	}

	br := byID["broken"]
	if br.Name != "Broken" || len(br.Problems) != 1 || !strings.HasPrefix(br.Problems[0], "mmc-pack.json:") {
		t.Errorf("broken = %+v", br)
	}
}

func TestLoaderDetection(t *testing.T) {
	tests := []struct {
		uid  string
		want Loader
	}{
		{"net.fabricmc.fabric-loader", LoaderFabric},
		{"net.minecraftforge", LoaderForge},
		{"net.neoforged", LoaderNeoForge},
		{"org.quiltmc.quilt-loader", LoaderQuilt},
		{"com.mumfrey.liteloader", LoaderLiteLoader},
	}
	for _, tt := range tests {
		path := filepath.Join(t.TempDir(), "mmc-pack.json")
		writeFile(t, path, pack(comp("net.minecraft", "1.12.2"), comp(tt.uid, "1.0")))
		var inst Instance
		if err := readComponents(path, &inst); err != nil {
			t.Fatal(err)
		}
		if inst.Loader != tt.want || inst.LoaderVersion != "1.0" {
			t.Errorf("%s: loader = %q %q, want %q", tt.uid, inst.Loader, inst.LoaderVersion, tt.want)
		}
	}
}

func TestInstancesDirFromConfig(t *testing.T) {
	root := t.TempDir()
	if got, _ := InstancesDir(root); got != filepath.Join(root, "instances") {
		t.Errorf("default = %q", got)
	}

	writeFile(t, filepath.Join(root, "prismlauncher.cfg"), "InstanceDir=custom\nLanguage=en_US\n")
	if got, _ := InstancesDir(root); got != filepath.Join(root, "custom") {
		t.Errorf("relative = %q", got)
	}

	abs := t.TempDir()
	writeFile(t, filepath.Join(root, "prismlauncher.cfg"), "[General]\nInstanceDir="+abs+"\n")
	if got, _ := InstancesDir(root); got != abs {
		t.Errorf("absolute = %q, want %q", got, abs)
	}

	writeFile(t, filepath.Join(abs, "one", "instance.cfg"), "[General]\nname=One\n")
	list, err := ListInstances(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "One" || len(list[0].Problems) != 1 {
		t.Errorf("list = %+v", list)
	}
}

func TestListInstancesMissingFolder(t *testing.T) {
	if _, err := ListInstances(t.TempDir()); err == nil {
		t.Error("want error for missing instances folder")
	}
}

func TestGetInstance(t *testing.T) {
	root := newDataDir(t)
	inst, err := GetInstance(root, "neo")
	if err != nil {
		t.Fatal(err)
	}
	if inst.Group != "Mods" || inst.Loader != LoaderNeoForge {
		t.Errorf("neo = %+v", inst)
	}
	for _, id := range []string{"", "..", "../x", "_MMC_TEMP", "missing"} {
		if _, err := GetInstance(root, id); err == nil {
			t.Errorf("GetInstance(%q): want error", id)
		}
	}
}

func TestResolveDataDir(t *testing.T) {
	t.Setenv(DataDirEnv, "/from/env")
	if got, _ := ResolveDataDir("/from/flag"); got != "/from/flag" {
		t.Errorf("flag = %q", got)
	}
	if got, _ := ResolveDataDir(""); got != "/from/env" {
		t.Errorf("env = %q", got)
	}
	t.Setenv(DataDirEnv, "")
	t.Setenv("HOME", "/home/u")
	if got, _ := ResolveDataDir(""); got != "/home/u/Library/Application Support/PrismLauncher" {
		t.Errorf("default = %q", got)
	}
}

func TestUnescapeCfgValue(t *testing.T) {
	tests := map[string]string{
		`plain`:            "plain",
		`"a, b"`:           "a, b",
		`say \"hi\"`:       `say "hi"`,
		`C:\\path`:         `C:\path`,
		`line\nnext`:       "line\nnext",
		`\x3042`:           "あ",
		`"x;y" and "z=w"`:  "x;y and z=w",
		`Alex's Caves`:     "Alex's Caves",
		`trailing\`:        `trailing\`,
		`\xzz`:             "xzz",
		`@ByteArray(AA/=)`: "@ByteArray(AA/=)",
	}
	for in, want := range tests {
		if got := unescapeCfgValue(in); got != want {
			t.Errorf("unescape(%q) = %q, want %q", in, got, want)
		}
	}
}
