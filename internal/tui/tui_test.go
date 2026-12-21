package tui

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ksoichiro/cairn/internal/prism"
)

func fixture() []prism.Instance {
	t := func(s string) time.Time { v, _ := time.Parse("2006-01-02", s); return v }
	return []prism.Instance{
		{ID: "old", Name: "Old Pack", MinecraftVersion: "1.19.2", Loader: prism.LoaderForge, LastLaunch: t("2024-01-01")},
		{ID: "new", Name: "New Pack", Group: "Fun", MinecraftVersion: "1.20.1", Loader: prism.LoaderFabric, LastLaunch: t("2024-06-01"), Running: true, ModCount: 12},
		{ID: "van", Name: "Vanilla", Group: "Work", MinecraftVersion: "1.20.4", LastLaunch: t("2024-03-01")},
	}
}

func ids(m *model) []string {
	out := []string{}
	for _, i := range m.visible {
		out = append(out, i.ID)
	}
	return out
}

func press(m *model, keys ...string) action {
	var a action
	for _, k := range keys {
		a = m.update(k)
	}
	return a
}

func TestDefaultOrderIsLastLaunchNewestFirst(t *testing.T) {
	m := newModel()
	m.setInstances(fixture())
	if got, want := ids(m), []string{"new", "van", "old"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestFilters(t *testing.T) {
	cases := []struct {
		name string
		keys []string
		want []string
	}{
		{"name typed", []string{"/", "v", "a", "n", "enter"}, []string{"van"}},
		{"name cancelled", []string{"/", "v", "esc"}, []string{"new", "van", "old"}},
		{"name backspace", []string{"/", "x", "backspace", "o", "l", "enter"}, []string{"old"}},
		{"mc prefix", []string{"m", "1", ".", "2", "0", "enter"}, []string{"new", "van"}},
		{"loader cycle vanilla", []string{"l"}, []string{"van"}},
		{"loader cycle fabric", []string{"l", "l"}, []string{"new"}},
		{"group cycle", []string{"f"}, []string{"new"}},
		{"running only", []string{"r"}, []string{"new"}},
		{"clear", []string{"r", "l", "c"}, []string{"new", "van", "old"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := newModel()
			m.setInstances(fixture())
			press(m, c.keys...)
			if got := ids(m); !reflect.DeepEqual(got, c.want) {
				t.Errorf("visible = %v, want %v", got, c.want)
			}
		})
	}
}

func TestSortAndReverse(t *testing.T) {
	m := newModel()
	m.setInstances(fixture())
	press(m, "s")
	if got, want := ids(m), []string{"new", "old", "van"}; !reflect.DeepEqual(got, want) {
		t.Errorf("name order = %v, want %v", got, want)
	}
	press(m, "v")
	if got, want := ids(m), []string{"van", "old", "new"}; !reflect.DeepEqual(got, want) {
		t.Errorf("reversed = %v, want %v", got, want)
	}
}

func TestCursorFollowsInstanceAcrossRefresh(t *testing.T) {
	m := newModel()
	m.setInstances(fixture())
	press(m, "j", "j") // old
	list := fixture()
	list[0].LastLaunch = time.Now() // old moves to the top
	m.setInstances(list)
	if inst, _ := m.selected(); inst.ID != "old" {
		t.Errorf("selected = %q, want old", inst.ID)
	}
}

func TestCursorClamps(t *testing.T) {
	m := newModel()
	m.setInstances(fixture())
	press(m, "k")
	if m.cursor != 0 {
		t.Errorf("cursor = %d, want 0", m.cursor)
	}
	press(m, "G", "j")
	if m.cursor != 2 {
		t.Errorf("cursor = %d, want 2", m.cursor)
	}
}

func TestOperations(t *testing.T) {
	m := newModel()
	m.setInstances(fixture())
	// "new" is first and running: launch is refused, stop is allowed.
	if a := press(m, "enter"); a.kind != actNone || !strings.Contains(m.status, "already running") {
		t.Errorf("launch running = %+v, %q", a, m.status)
	}
	a := press(m, "x")
	if a.kind != actStop || a.id != "new" {
		t.Fatalf("stop = %+v", a)
	}
	m.opStarted(a.kind, a.id)
	if a := press(m, "x"); a.kind != actNone {
		t.Errorf("second stop while busy = %+v, want none", a)
	}
	if !strings.Contains(m.view(100, 12), "stopping...") {
		t.Error("view does not show stopping")
	}
	m.opDone(actStop, "new", errors.New("boom"))
	if !m.statusErr || !strings.Contains(m.status, "boom") || len(m.busy) != 0 {
		t.Errorf("after failure: %q err=%v busy=%v", m.status, m.statusErr, m.busy)
	}

	press(m, "j") // van, not running
	if a := press(m, "x"); a.kind != actNone || !strings.Contains(m.status, "not running") {
		t.Errorf("stop idle = %+v, %q", a, m.status)
	}
	if a := press(m, "enter"); a.kind != actLaunch || a.id != "van" {
		t.Errorf("launch = %+v", a)
	}
}

func TestQuit(t *testing.T) {
	m := newModel()
	for _, k := range []string{"q", "ctrl-c"} {
		if a := m.update(k); a.kind != actQuit {
			t.Errorf("%s = %+v, want quit", k, a)
		}
	}
	// In an input, q is text and ctrl-c cancels.
	press(m, "/")
	if a := m.update("q"); a.kind != actNone || m.name != "q" {
		t.Errorf("q in input: %+v name=%q", a, m.name)
	}
}

func TestViewFitsTerminal(t *testing.T) {
	m := newModel()
	m.setInstances(fixture())
	for _, size := range [][2]int{{80, 24}, {40, 8}, {200, 50}} {
		lines := strings.Split(m.view(size[0], size[1]), "\n")
		if len(lines) != max(size[1], chrome+1) {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		for _, l := range lines {
			if n := visibleLen(l); n > max(size[0], 20) {
				t.Errorf("%v: line of %d cells: %q", size, n, l)
			}
		}
	}
	v := m.view(100, 12)
	for _, want := range []string{"New Pack", "fabric", "● running", "3/3 instances", "filter: none"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q:\n%s", want, v)
		}
	}
}

func TestViewScrollsToCursor(t *testing.T) {
	var list []prism.Instance
	for i := 0; i < 30; i++ {
		list = append(list, prism.Instance{ID: string(rune('a' + i)), Name: strings.Repeat("n", i+1)})
	}
	m := newModel()
	m.setInstances(list)
	press(m, "G")
	if v := m.view(80, 10); !strings.Contains(v, reverseOn) || !strings.Contains(v, strings.Repeat("n", 30)) {
		t.Errorf("last row not shown:\n%s", v)
	}
}

func TestDecodeKeys(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"\x1b[A\x1b[B", []string{"up", "down"}},
		{"\x1bOA", []string{"up"}},
		{"\x1b", []string{"esc"}},
		{"\r", []string{"enter"}},
		{"\x7f", []string{"backspace"}},
		{"\x03", []string{"ctrl-c"}},
		{"ab", []string{"a", "b"}},
		{"あ", []string{"あ"}},
		{"\x1b[5~\x1b[6~", []string{"pgup", "pgdn"}},
		{"\x1b[1;5C", nil},
	}
	for _, c := range cases {
		if got := decodeKeys([]byte(c.in)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("decodeKeys(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// fakeOps counts calls and lets a test hold a stop open.
type fakeOps struct {
	mu       sync.Mutex
	launched []string
	stopped  []string
	release  chan struct{}
}

func (f *fakeOps) ops() Ops {
	return Ops{
		List: func(string) ([]prism.Instance, error) { return fixture(), nil },
		Running: func(list []prism.Instance) (map[string]bool, error) {
			return map[string]bool{"new": true}, nil
		},
		Launch: func(_, id string) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.launched = append(f.launched, id)
			return nil
		},
		Stop: func(_, id string) error {
			<-f.release
			f.mu.Lock()
			defer f.mu.Unlock()
			f.stopped = append(f.stopped, id)
			return nil
		},
	}
}

func TestLoopStopDoesNotBlockScreen(t *testing.T) {
	f := &fakeOps{release: make(chan struct{})}
	events := make(chan event, 32)
	send := func(ev event) { events <- ev }
	frames := make(chan string, 64)
	render := func(s string) { frames <- s }
	result := make(chan error, 1)
	go func() {
		result <- loop("/unused", f.ops(), events, send, func() (int, int) { return 100, 12 }, render, time.Hour)
	}()

	waitFrame := func(substr string) {
		t.Helper()
		timeout := time.After(5 * time.Second)
		for {
			select {
			case fr := <-frames:
				if strings.Contains(fr, substr) {
					return
				}
			case <-timeout:
				t.Fatalf("no frame containing %q", substr)
			}
		}
	}

	waitFrame("● running") // first refresh loaded the list
	events <- keyEvent("x")
	waitFrame("stopping...")
	events <- keyEvent("j") // the screen still reacts while the stop is pending
	waitFrame("stopping...")
	close(f.release)
	waitFrame("Stopped: New Pack")
	events <- keyEvent("q")
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.stopped, []string{"new"}) {
		t.Errorf("stopped = %v", f.stopped)
	}
}

func TestCellWidth(t *testing.T) {
	for s, want := range map[string]int{
		"abc":              3,
		"日本語":              6,
		"ｱｲｳ":              3, // halfwidth katakana
		"ＡＢ":               4, // fullwidth latin
		"한글":               4,
		"が":                2, // precomposed
		"か\u3099":          2, // base + combining dakuten
		"… ●":              3,
		"\x1b[1m名前\x1b[0m": 4,
	} {
		if got := visibleLen(s); got != want {
			t.Errorf("visibleLen(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestFitAndPadUseCells(t *testing.T) {
	for _, c := range []struct {
		in   string
		w    int
		want string
	}{
		{"日本語パック", 12, "日本語パック"},
		{"日本語パック", 7, "日本語…"},
		{"日本語パック", 6, "日本…"}, // a wide rune never straddles the edge
		{"日本", 1, ""},
		{"a日本", 1, "a"},
	} {
		got := fit(c.in, c.w)
		if got != c.want {
			t.Errorf("fit(%q, %d) = %q, want %q", c.in, c.w, got, c.want)
		}
		if visibleLen(got) > c.w {
			t.Errorf("fit(%q, %d) is %d cells", c.in, c.w, visibleLen(got))
		}
	}
	if got := pad("日本", 6); got != "日本  " {
		t.Errorf("pad = %q", got)
	}
}

func TestViewAlignsWideNames(t *testing.T) {
	m := newModel()
	m.setInstances([]prism.Instance{
		{ID: "a", Name: "Plain Pack", Group: "Fun", MinecraftVersion: "1.20.1"},
		{ID: "b", Name: "日本語のパック", Group: "遊び", MinecraftVersion: "1.20.1"},
	})
	for _, w := range []int{100, 30} {
		lines := strings.Split(m.view(w, 10), "\n")
		col := -1
		for _, l := range lines[2:5] { // header and the two rows
			i := strings.Index(l, "1.20.1")
			if i < 0 {
				i = strings.Index(l, "MC")
			}
			if i < 0 {
				t.Fatalf("w=%d: no MC column in %q", w, l)
			}
			c := visibleLen(l[:i])
			if col >= 0 && c != col {
				t.Errorf("w=%d: MC column at cell %d, want %d:\n%s", w, c, col, strings.Join(lines, "\n"))
			}
			col = c
		}
		for _, l := range lines {
			if n := visibleLen(l); n > w {
				t.Errorf("w=%d: line of %d cells: %q", w, n, l)
			}
		}
	}
}

func TestTerminalFrameErasesEachLine(t *testing.T) {
	got := terminalFrame("a\nb")
	want := "\x1b[Ha\x1b[K\r\nb\x1b[K\x1b[J"
	if got != want {
		t.Errorf("terminalFrame = %q, want %q", got, want)
	}
}
