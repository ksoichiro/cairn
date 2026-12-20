package prism

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMatchesGame(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Instance with spaces")
	native := "-Djava.library.path=" + filepath.Join(dir, "natives")
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"/jdk/bin/java", native, "-cp", "launcher.jar", "org.prismlauncher.EntryPoint"}, true},
		{[]string{"/jdk/bin/java", native + "-other", "org.prismlauncher.EntryPoint"}, false},
		{[]string{"/jdk/bin/java", native}, false},
		{[]string{"/bin/other", native, "org.prismlauncher.EntryPoint"}, false},
		{nil, false},
	}
	for _, tc := range cases {
		if got := matchesGame(tc.args, dir); got != tc.want {
			t.Errorf("matchesGame(%q) = %t, want %t", tc.args, got, tc.want)
		}
	}
}

func TestLaunchPassesInstanceAndDataDir(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "prism data")
	if err := os.MkdirAll(filepath.Join(dir, "instances", "example"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "instances", "example", "instance.cfg"), []byte("[General]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "args")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$CAIRN_TEST_ARGS\"\n"
	if err := os.WriteFile(filepath.Join(root, "prismlauncher"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	t.Setenv("CAIRN_TEST_ARGS", output)
	if err := Launch(dir, "example"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(output)
		if err == nil && string(b) == "-d\n"+dir+"\n--launch\nexample\n" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("launcher did not receive expected arguments")
}
