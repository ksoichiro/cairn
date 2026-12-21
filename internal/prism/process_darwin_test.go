package prism

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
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

// A stopped game lingers as a zombie until its parent reaps it; sameGame
// must report it gone instead of failing on kern.procargs2.
func TestSameGameTreatsZombieAsGone(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Wait() }()
	pid := cmd.Process.Pid
	infos, err := unix.SysctlKinfoProcSlice("kern.proc.pid", pid)
	if err != nil || len(infos) == 0 {
		t.Fatalf("read process: %v", err)
	}
	p := gameProcess{pid, infos[0].Proc.P_starttime}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		infos, err = unix.SysctlKinfoProcSlice("kern.proc.pid", pid)
		if err == nil && len(infos) > 0 && infos[0].Proc.P_stat == szomb {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child did not become a zombie")
		}
		time.Sleep(10 * time.Millisecond)
	}
	ok, err := sameGame(p, t.TempDir())
	if err != nil || ok {
		t.Errorf("sameGame(zombie) = %t, %v; want false, nil", ok, err)
	}
}

// kern.procargs2 can fail with EINVAL while a process exits but is not a
// zombie yet; waitGone must keep polling instead of failing.
func TestWaitGoneRetriesEINVAL(t *testing.T) {
	results := []error{syscall.EINVAL, syscall.EINVAL, nil}
	calls := 0
	check := func() (bool, error) {
		err := results[calls]
		calls++
		return false, err
	}
	gone, err := waitGone(check, time.Millisecond, time.Second)
	if err != nil || !gone {
		t.Errorf("waitGone = %t, %v; want true, nil", gone, err)
	}
	if calls != 3 {
		t.Errorf("check called %d times, want 3", calls)
	}
}

func TestWaitGoneTimesOutWhileEINVAL(t *testing.T) {
	check := func() (bool, error) { return false, syscall.EINVAL }
	gone, err := waitGone(check, time.Millisecond, 20*time.Millisecond)
	if err != nil || gone {
		t.Errorf("waitGone = %t, %v; want false, nil", gone, err)
	}
}

func TestWaitGoneReturnsOtherErrors(t *testing.T) {
	check := func() (bool, error) { return false, syscall.EPERM }
	if _, err := waitGone(check, time.Millisecond, time.Second); !errors.Is(err, syscall.EPERM) {
		t.Errorf("waitGone error = %v, want EPERM", err)
	}
}

func TestHasNewGame(t *testing.T) {
	old := gameProcess{pid: 10, started: unix.Timeval{Sec: 100}}
	reused := gameProcess{pid: 10, started: unix.Timeval{Sec: 200}}
	cases := []struct {
		name          string
		before, after []gameProcess
		want          bool
	}{
		{"none", nil, nil, false},
		{"already running", []gameProcess{old}, []gameProcess{old}, false},
		{"new pid", []gameProcess{old}, []gameProcess{old, {pid: 11}}, true},
		{"reused pid", []gameProcess{old}, []gameProcess{reused}, true},
		{"first game", nil, []gameProcess{old}, true},
	}
	for _, tc := range cases {
		if got := hasNewGame(tc.before, tc.after); got != tc.want {
			t.Errorf("%s: hasNewGame = %t, want %t", tc.name, got, tc.want)
		}
	}
}

func TestWaitAppear(t *testing.T) {
	calls := 0
	ok, err := waitAppear(func() (bool, error) { calls++; return calls == 3, nil }, time.Millisecond, time.Second)
	if err != nil || !ok || calls != 3 {
		t.Fatalf("ok=%t err=%v calls=%d", ok, err, calls)
	}
	ok, err = waitAppear(func() (bool, error) { return false, nil }, time.Millisecond, 20*time.Millisecond)
	if err != nil || ok {
		t.Fatalf("timeout: ok=%t err=%v", ok, err)
	}
	want := errors.New("boom")
	if _, err = waitAppear(func() (bool, error) { return false, want }, time.Millisecond, time.Second); err != want {
		t.Fatalf("err = %v, want %v", err, want)
	}
}
