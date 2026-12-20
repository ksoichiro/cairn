package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ksoichiro/cairn/internal/prism"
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

// newDataDir builds a minimal Prism data directory with two instances.
func newDataDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	inst := filepath.Join(root, "instances")
	writeFile(t, filepath.Join(inst, "fab", "instance.cfg"), "[General]\nname=Fabric Fun\nlastLaunchTime=1774742878880\n")
	writeFile(t, filepath.Join(inst, "fab", "mmc-pack.json"),
		`{"components":[{"uid":"net.minecraft","version":"1.21.1"},{"uid":"net.fabricmc.fabric-loader","version":"0.16.9"}]}`)
	writeFile(t, filepath.Join(inst, "fab", "minecraft", "mods", "a.jar"), "")
	writeFile(t, filepath.Join(inst, "fab", "minecraft", "mods", "b.jar"), "")
	writeFile(t, filepath.Join(inst, "van", "instance.cfg"), "[General]\nname=Vanilla\n")
	writeFile(t, filepath.Join(inst, "van", "mmc-pack.json"), `{"components":[{"uid":"net.minecraft","version":"1.20.1"}]}`)
	writeFile(t, filepath.Join(inst, "instgroups.json"), `{"groups":{"Mods":{"instances":["fab"]}}}`)
	return root
}

func runCLI(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	previous := runningInstances
	runningInstances = func([]prism.Instance) (map[string]bool, error) { return map[string]bool{}, nil }
	t.Cleanup(func() { runningInstances = previous })
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestListTable(t *testing.T) {
	dir := newDataDir(t)
	code, out, errOut := runCLI(t, "list", "--prism-dir", dir)
	if code != 0 {
		t.Fatalf("exit code = %d (stderr: %q)", code, errOut)
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want header + 2:\n%s", len(lines), out)
	}
	if f := strings.Fields(lines[0]); strings.Join(f, " ") != "ID GROUP MC LOADER MODS LAST LAUNCH RUNNING" {
		t.Errorf("header = %q", lines[0])
	}
	// Default order is last launch first; "van" was never launched.
	fab := strings.Fields(lines[1])
	if len(fab) < 7 || fab[0] != "fab" || fab[1] != "Mods" || fab[2] != "1.21.1" ||
		fab[3] != "fabric" || fab[4] != "0.16.9" || fab[5] != "2" {
		t.Errorf("fab row = %q", lines[1])
	}
	if got := strings.Fields(lines[2]); strings.Join(got, " ") != "van - 1.20.1 vanilla 0 - false" {
		t.Errorf("van row = %q", lines[2])
	}
}

func TestListJSONWithFilters(t *testing.T) {
	dir := newDataDir(t)
	// Flags after the name must still be parsed.
	code, out, errOut := runCLI(t, "list", "--prism-dir", dir, "fun", "--loader", "fabric", "--json")
	if code != 0 {
		t.Fatalf("exit code = %d (stderr: %q)", code, errOut)
	}
	var got []struct {
		ID       string `json:"id"`
		ModCount int    `json:"modCount"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if len(got) != 1 || got[0].ID != "fab" || got[0].ModCount != 2 {
		t.Errorf("got %+v", got)
	}
}

func TestListJSONEmpty(t *testing.T) {
	dir := newDataDir(t)
	code, out, _ := runCLI(t, "list", "--prism-dir", dir, "--group", "none", "--json")
	if code != 0 || strings.TrimSpace(out) != "[]" {
		t.Errorf("code = %d, out = %q; want 0, []", code, out)
	}
}

func TestListSortByName(t *testing.T) {
	dir := newDataDir(t)
	code, out, _ := runCLI(t, "list", "--prism-dir", dir, "--sort", "name", "--reverse")
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[1], "van ") || !strings.HasPrefix(lines[2], "fab ") {
		t.Errorf("unexpected order:\n%s", out)
	}
}

func TestListBadArgs(t *testing.T) {
	dir := newDataDir(t)
	for _, args := range [][]string{
		{"list", "--prism-dir", dir, "--loader", "rift"},
		{"list", "--prism-dir", dir, "--sort", "size"},
		{"list", "--prism-dir", dir, "a", "b"},
		{"nosuch"},
	} {
		if code, _, _ := runCLI(t, args...); code != 2 {
			t.Errorf("%v: exit code = %d, want 2", args, code)
		}
	}
}

func TestListMissingDataDir(t *testing.T) {
	code, _, errOut := runCLI(t, "list", "--prism-dir", filepath.Join(t.TempDir(), "missing"))
	if code != 1 || errOut == "" {
		t.Errorf("code = %d, stderr = %q; want 1 with a message", code, errOut)
	}
}
