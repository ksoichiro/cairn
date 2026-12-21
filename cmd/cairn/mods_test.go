package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunMods(t *testing.T) {
	data := t.TempDir()
	t.Setenv("CAIRN_PRISM_DIR", t.TempDir())
	instance := filepath.Join(data, "instances", "Example (1)")
	dir := filepath.Join(instance, "minecraft", "mods")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{filepath.Join(instance, "instance.cfg"), filepath.Join(dir, "broken.jar.disabled")} {
		if err := os.WriteFile(file, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"mods", "Example (1)", "--prism-dir", data, "--json"},
		{"mods", "--prism-dir", data, "--json", "Example (1)"},
	} {
		var out, errs bytes.Buffer
		if code := run(args, &out, &errs); code != 0 || errs.Len() != 0 {
			t.Fatalf("run(%q) = %d, stderr %q", args, code, errs.String())
		}
		want := `[
  {
    "filename": "broken.jar.disabled",
    "modId": "",
    "version": "",
    "enabled": false
  }
]` + "\n"
		if got := out.String(); got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
	}
	t.Setenv("CAIRN_PRISM_DIR", data)
	var out, errs bytes.Buffer
	if code := run([]string{"mods", "Example (1)"}, &out, &errs); code != 0 {
		t.Fatalf("human output: exit %d, stderr %q", code, errs.String())
	}
	_, row, _ := strings.Cut(out.String(), "\n")
	if got := strings.Join(strings.Fields(row), " "); got != "broken.jar.disabled - - disabled" {
		t.Errorf("table row = %q", got)
	}
	out.Reset()
	errs.Reset()
	if code := run([]string{"mods", "missing", "--prism-dir", data, "--json"}, &out, &errs); code != 1 || out.Len() != 0 || !strings.Contains(errs.String(), "not found") {
		t.Fatalf("missing instance: exit %d, stdout %q, stderr %q", code, out.String(), errs.String())
	}
}

func TestRunCreateAndModsWrite(t *testing.T) {
	data := t.TempDir()
	var out, errs bytes.Buffer
	if code := run([]string{"create", "--prism-dir", data, "--mc", "1.21.1", "--loader", "fabric", "--loader-version", "0.16.5", "Test Pack"}, &out, &errs); code != 0 || out.String() != "Created: Test Pack\n" {
		t.Fatalf("create: %d %q %q", code, out.String(), errs.String())
	}
	src := filepath.Join(t.TempDir(), "a.jar")
	if err := os.WriteFile(src, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"mods", "add", "--prism-dir", data, "Test Pack", src}, &out, &errs); code != 0 || out.String() != "Added: a.jar\n" {
		t.Fatalf("add: %d %q %q", code, out.String(), errs.String())
	}
	out.Reset()
	if code := run([]string{"mods", "remove", "Test Pack", "a.jar", "--prism-dir", data}, &out, &errs); code != 0 || out.String() != "Removed: a.jar\n" {
		t.Fatalf("remove: %d %q %q", code, out.String(), errs.String())
	}
	errs.Reset()
	if code := run([]string{"mods", "remove", "--prism-dir", data, "Test Pack", "a.jar"}, &out, &errs); code != 1 || !strings.Contains(errs.String(), "not found") {
		t.Fatalf("second remove: %d %q", code, errs.String())
	}
	if code := run([]string{"create", "--prism-dir", data}, &out, &errs); code != 2 {
		t.Errorf("create without name: %d", code)
	}
}

func TestRunModsAddCurseForgeNeedsKey(t *testing.T) {
	t.Setenv("CAIRN_CURSEFORGE_API_KEY", "")
	data := t.TempDir()
	var out, errs bytes.Buffer
	if code := run([]string{"create", "--prism-dir", data, "--mc", "1.21.1", "--loader", "fabric", "--loader-version", "0.16.5", "Test Pack"}, &out, &errs); code != 0 {
		t.Fatalf("create: %d %q", code, errs.String())
	}
	errs.Reset()
	if code := run([]string{"mods", "add", "--prism-dir", data, "Test Pack", "curseforge:jei"}, &out, &errs); code != 1 || !strings.Contains(errs.String(), "CAIRN_CURSEFORGE_API_KEY") {
		t.Fatalf("add: %d %q", code, errs.String())
	}
}
