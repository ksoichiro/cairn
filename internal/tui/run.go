package tui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ksoichiro/cairn/internal/prism"
)

// RefreshInterval is how often the instance list and running state reload.
const RefreshInterval = 3 * time.Second

// Ops are the core operations the screen calls. Tests replace them so that no
// Prism process is looked up, started or stopped.
type Ops struct {
	List    func(dataDir string) ([]prism.Instance, error)
	Running func([]prism.Instance) (map[string]bool, error)
	Launch  func(dataDir, id string) error
	Stop    func(dataDir, id string) error
}

// DefaultOps uses the real core functions.
func DefaultOps() Ops {
	return Ops{
		List:    prism.ListInstances,
		Running: prism.RunningInstances,
		Launch:  prism.Launch,
		Stop:    prism.Stop,
	}
}

type event interface{}

type (
	keyEvent    string
	resizeEvent struct{}
	inputClosed struct{}
	refreshDone struct {
		list []prism.Instance
		err  error
	}
	opFinished struct {
		kind actionKind
		id   string
		err  error
	}
)

// Run shows the screen on the terminal in until the user quits. in must be a
// terminal.
func Run(dataDir string, ops Ops, in *os.File, out io.Writer) error {
	fd := int(in.Fd())
	restore, err := makeRaw(fd)
	if err != nil {
		return err
	}
	defer restore()
	fmt.Fprint(out, "\x1b[?1049h\x1b[?25l") // alternate screen, hide cursor
	defer fmt.Fprint(out, "\x1b[?25h\x1b[?1049l")

	events := make(chan event, 16)
	done := make(chan struct{})
	defer close(done)
	send := func(ev event) {
		select {
		case events <- ev:
		case <-done:
		}
	}

	go func() {
		buf := make([]byte, 64)
		for {
			n, err := in.Read(buf)
			for _, k := range decodeKeys(buf[:n]) {
				send(keyEvent(k))
			}
			if err != nil {
				send(inputClosed{})
				return
			}
		}
	}()
	winch := make(chan os.Signal, 1)
	signal.Notify(winch, syscall.SIGWINCH)
	defer signal.Stop(winch)
	go func() {
		for {
			select {
			case <-winch:
				send(resizeEvent{})
			case <-done:
				return
			}
		}
	}()

	render := func(frame string) { fmt.Fprint(out, terminalFrame(frame)) }
	return loop(dataDir, ops, events, send, func() (int, int) { return termSize(fd) }, render, RefreshInterval)
}

// terminalFrame turns a rendered screen into the bytes that repaint it over
// the previous one. Raw mode turns off output post-processing, so "\n" alone
// would not return to column 0. Every line also erases to its end: the
// previous frame may have drawn more there (the full-width highlight of the
// row the cursor just left), and lines are written without trailing padding.
func terminalFrame(frame string) string {
	return "\x1b[H" + strings.ReplaceAll(frame, "\n", "\x1b[K\r\n") + "\x1b[K\x1b[J"
}

// loop is the event loop: it applies events to the model, runs launches,
// stops and refreshes in the background and renders after every event. send
// must deliver into events, which loop reads.
func loop(dataDir string, ops Ops, events <-chan event, send func(event), size func() (int, int), render func(string), interval time.Duration) error {
	m := newModel()
	refreshing := false
	refresh := func() {
		if refreshing {
			return
		}
		refreshing = true
		go func() { send(load(dataDir, ops)) }()
	}
	redraw := func() {
		w, h := size()
		render(m.view(w, h))
	}

	tick := time.NewTicker(interval)
	defer tick.Stop()
	refresh()
	redraw()
	for {
		select {
		case ev := <-events:
			switch ev := ev.(type) {
			case keyEvent:
				act := m.update(string(ev))
				switch act.kind {
				case actQuit:
					return nil
				case actLaunch, actStop:
					m.opStarted(act.kind, act.id)
					go func() {
						op := ops.Launch
						if act.kind == actStop {
							op = ops.Stop
						}
						send(opFinished{act.kind, act.id, op(dataDir, act.id)})
					}()
				}
			case inputClosed:
				return nil
			case refreshDone:
				refreshing = false
				if ev.err != nil {
					m.setStatus("refresh: "+ev.err.Error(), true)
				} else {
					m.setInstances(ev.list)
				}
			case opFinished:
				m.opDone(ev.kind, ev.id, ev.err)
				refresh()
			}
		case <-tick.C:
			refresh()
		}
		redraw()
	}
}

// load reads the list and marks the running instances.
func load(dataDir string, ops Ops) refreshDone {
	list, err := ops.List(dataDir)
	if err != nil {
		return refreshDone{err: err}
	}
	running, err := ops.Running(list)
	if err != nil {
		return refreshDone{err: err}
	}
	for i := range list {
		list[i].Running = running[list[i].ID]
	}
	return refreshDone{list: list}
}

var errNotTerminal = errors.New("the terminal UI needs an interactive terminal")
