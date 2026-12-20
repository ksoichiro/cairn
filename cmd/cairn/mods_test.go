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
