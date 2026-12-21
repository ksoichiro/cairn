package prism

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// szomb is SZOMB from <sys/proc.h>: the process exited but was not reaped.
// golang.org/x/sys/unix does not define it.
const szomb = 5

type gameProcess struct {
	pid     int
	started unix.Timeval
}

func processArgs(pid int) ([]string, error) {
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, err
	}
	if len(b) < 4 {
		return nil, errors.New("short process arguments")
	}
	n := int(binary.NativeEndian.Uint32(b[:4]))
	b = b[4:]
	if n < 1 || n > len(b) {
		return nil, errors.New("invalid process argument count")
	}
	i := bytes.IndexByte(b, 0)
	if i < 0 {
		return nil, errors.New("invalid process arguments")
	}
	b = bytes.TrimLeft(b[i+1:], "\x00")
	args := make([]string, 0, n)
	for len(args) < n {
		i = bytes.IndexByte(b, 0)
		if i < 0 {
			return nil, errors.New("truncated process arguments")
		}
		args = append(args, string(b[:i]))
		b = b[i+1:]
	}
	return args, nil
}

func matchesGame(args []string, dir string) bool {
	if len(args) == 0 || filepath.Base(args[0]) != "java" {
		return false
	}
	native := "-Djava.library.path=" + filepath.Join(dir, "natives")
	hasPath, hasEntry := false, false
	for _, a := range args[1:] {
		if a == native {
			hasPath = true
		}
		if a == "org.prismlauncher.EntryPoint" {
			hasEntry = true
		}
	}
	return hasPath && hasEntry
}

func findGames(instances []Instance) (map[string][]gameProcess, error) {
	dirs := make(map[string]string, len(instances))
	for _, inst := range instances {
		dir, err := filepath.Abs(inst.Dir)
		if err != nil {
			return nil, err
		}
		dirs[inst.ID] = dir
	}
	list, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	found := make(map[string][]gameProcess)
	for _, p := range list {
		if p.Eproc.Ucred.Uid != uint32(os.Getuid()) {
			continue
		}
		pid := int(p.Proc.P_pid)
		args, err := processArgs(pid)
		if err != nil {
			continue
		}
		for id, dir := range dirs {
			if matchesGame(args, dir) {
				found[id] = append(found[id], gameProcess{pid, p.Proc.P_starttime})
			}
		}
	}
	return found, nil
}

// RunningInstances returns IDs whose launcher Java process can be identified.
func RunningInstances(instances []Instance) (map[string]bool, error) {
	games, err := findGames(instances)
	if err != nil {
		return nil, err
	}
	result := make(map[string]bool, len(instances))
	for _, inst := range instances {
		result[inst.ID] = len(games[inst.ID]) > 0
	}
	return result, nil
}

// Launch starts Prism Launcher with the requested data directory and ID.
func Launch(dataDir, id string) error {
	if _, err := GetInstance(dataDir, id); err != nil {
		return err
	}
	dir, err := filepath.Abs(dataDir)
	if err != nil {
		return err
	}
	exe, err := exec.LookPath("prismlauncher")
	if err != nil {
		exe = "/Applications/Prism Launcher.app/Contents/MacOS/prismlauncher"
	}
	cmd := exec.Command(exe, "-d", dir, "--launch", id)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

const (
	launchPollInterval = 500 * time.Millisecond
	launchTimeout      = 30 * time.Second
)

// hasNewGame reports whether after holds a process that was not in before.
// The start time is compared too, so a reused pid does not hide a new game.
func hasNewGame(before, after []gameProcess) bool {
	for _, a := range after {
		seen := false
		for _, b := range before {
			if a == b {
				seen = true
				break
			}
		}
		if !seen {
			return true
		}
	}
	return false
}

// LaunchAndWait requests a launch, then waits for a new game process of the
// instance. Prism reports no launch result to the CLI, so the process is the
// only signal. It returns ErrLaunchNotConfirmed when none appears in time.
func LaunchAndWait(dataDir, id string) error {
	inst, err := GetInstance(dataDir, id)
	if err != nil {
		return err
	}
	// Snapshot first so a game that was already running is not counted.
	before, err := findGames([]Instance{inst})
	if err != nil {
		return err
	}
	if err := Launch(dataDir, id); err != nil {
		return err
	}
	appeared, err := waitAppear(func() (bool, error) {
		after, err := findGames([]Instance{inst})
		if err != nil {
			return false, err
		}
		return hasNewGame(before[id], after[id]), nil
	}, launchPollInterval, launchTimeout)
	if err != nil {
		return err
	}
	if !appeared {
		return ErrLaunchNotConfirmed
	}
	return nil
}

// waitAppear polls check until it reports true or timeout passes.
func waitAppear(check func() (bool, error), interval, timeout time.Duration) (bool, error) {
	deadline := time.Now().Add(timeout)
	for {
		time.Sleep(interval)
		ok, err := check()
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
	}
}

func sameGame(p gameProcess, dir string) (bool, error) {
	infos, err := unix.SysctlKinfoProcSlice("kern.proc.pid", p.pid)
	if errors.Is(err, syscall.ESRCH) || errors.Is(err, syscall.ENOENT) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if len(infos) == 0 || infos[0].Proc.P_starttime != p.started {
		return false, nil
	}
	// A game that exited stays a zombie until Prism reaps it, and
	// kern.procargs2 fails with EINVAL for zombies. It has stopped either way.
	if infos[0].Proc.P_stat == szomb {
		return false, nil
	}
	args, err := processArgs(p.pid)
	if errors.Is(err, syscall.ESRCH) || errors.Is(err, syscall.ENOENT) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return matchesGame(args, dir), nil
}

// Stop requests graceful termination, then kills the same process after a timeout.
func Stop(dataDir, id string) error {
	inst, err := GetInstance(dataDir, id)
	if err != nil {
		return err
	}
	dir, err := filepath.Abs(inst.Dir)
	if err != nil {
		return err
	}
	byID, err := findGames([]Instance{inst})
	if err != nil {
		return err
	}
	games := byID[id]
	if len(games) == 0 {
		return fmt.Errorf("instance %q is not running", id)
	}
	if len(games) != 1 {
		return fmt.Errorf("instance %q has multiple matching processes", id)
	}
	p := games[0]
	ok, err := sameGame(p, dir)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("process changed before stop")
	}
	if err = syscall.Kill(p.pid, syscall.SIGTERM); err != nil {
		return err
	}
	gone, err := waitGone(func() (bool, error) { return sameGame(p, dir) }, 200*time.Millisecond, 10*time.Second)
	if err != nil || gone {
		return err
	}
	if err = syscall.Kill(p.pid, syscall.SIGKILL); errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

// waitGone polls check until it reports the game gone or timeout passes.
// It reports whether the game is gone.
func waitGone(check func() (bool, error), interval, timeout time.Duration) (bool, error) {
	deadline := time.Now().Add(timeout)
	for {
		time.Sleep(interval)
		ok, err := check()
		// While a process exits, kern.procargs2 can fail with EINVAL before
		// the process turns into a zombie. Treat it as still exiting.
		if errors.Is(err, syscall.EINVAL) {
			ok, err = true, nil
		}
		if err != nil {
			return false, err
		}
		if !ok {
			return true, nil
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
	}
}
