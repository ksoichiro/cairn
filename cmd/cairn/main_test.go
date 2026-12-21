package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/ksoichiro/cairn/internal/version"
)

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--version"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", code, stderr.String())
	}
	want := "cairn " + version.Version + "\n"
	if got := stdout.String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestRunUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--no-such-flag"}, &stdout, &stderr); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
}

func TestRunTUI(t *testing.T) {
	var gotDir string
	old := runTUIScreen
	runTUIScreen = func(dataDir string, _ *os.File, _ io.Writer) error { gotDir = dataDir; return nil }
	t.Cleanup(func() { runTUIScreen = old })

	var stdout, stderr bytes.Buffer
	if code := run([]string{"tui", "--prism-dir", "/some/dir"}, &stdout, &stderr); code != 0 || gotDir != "/some/dir" {
		t.Errorf("code = %d, dir = %q, stderr = %q", code, gotDir, stderr.String())
	}
	if code := run([]string{"tui", "extra"}, &stdout, &stderr); code != 2 {
		t.Errorf("extra arg: code = %d, want 2", code)
	}
	runTUIScreen = func(string, *os.File, io.Writer) error { return errors.New("not a terminal") }
	stderr.Reset()
	if code := run([]string{"tui", "--prism-dir", "/x"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "not a terminal") {
		t.Errorf("failure: code = %d, stderr = %q", code, stderr.String())
	}
}
