// Package tui is the terminal front end. The model and its view are plain
// values and strings so they can be tested without a terminal; run.go owns
// the terminal and the background work.
package tui

import (
	"sort"
	"strings"
	"time"

	"github.com/ksoichiro/cairn/internal/prism"
)

type inputMode int

const (
	modeNormal inputMode = iota
	modeName
	modeMC
)

// loaderCycle is the order of the loader filter key: all, then each loader.
var loaderCycle = []string{"", prism.LoaderVanilla, "fabric", "forge", "neoforge", "quilt", "liteloader"}

var sortCycle = []prism.SortKey{prism.SortLastLaunch, prism.SortName, prism.SortMC}

// actionKind says what the loop has to do after a key.
type actionKind int

const (
	actNone actionKind = iota
	actLaunch
	actStop
	actQuit
)

type action struct {
	kind actionKind
	id   string
}

// model is the state of the screen. It never touches Prism: the loop feeds it
// instance lists and operation results.
type model struct {
	all    []prism.Instance
	loaded bool

	name        string
	mc          string
	group       string
	loader      string // an entry of loaderCycle
	runningOnly bool

	sortKey prism.SortKey
	reverse bool

	mode      inputMode
	inputPrev string // field value to restore when an input is cancelled

	visible []prism.Instance
	cursor  int
	sel     string // ID under the cursor, kept across refreshes

	// busy maps an instance ID to the operation in flight ("launching",
	// "stopping"), so a slow stop does not block the screen or run twice.
	busy map[string]string

	status    string
	statusErr bool
	pageSize  int
}

func newModel() *model {
	return &model{sortKey: prism.SortLastLaunch, busy: map[string]string{}, pageSize: 10}
}

func (m *model) setStatus(s string, isErr bool) { m.status, m.statusErr = s, isErr }

// setInstances replaces the list after a refresh.
func (m *model) setInstances(list []prism.Instance) {
	m.all, m.loaded = list, true
	m.recompute()
}

func (m *model) filter() prism.Filter {
	f := prism.Filter{Name: m.name, MC: m.mc, Group: m.group}
	if m.loader != "" {
		l, _ := prism.ParseLoader(m.loader)
		f.Loader = &l
	}
	return f
}

func (m *model) recompute() {
	out := []prism.Instance{}
	for _, inst := range m.filter().Apply(m.all) {
		if m.runningOnly && !inst.Running {
			continue
		}
		out = append(out, inst)
	}
	prism.SortInstances(out, m.sortKey, m.reverse)
	m.visible = out
	for i, inst := range out {
		if inst.ID == m.sel {
			m.cursor = i
			return
		}
	}
	m.moveTo(m.cursor)
}

func (m *model) moveTo(i int) {
	if i >= len(m.visible) {
		i = len(m.visible) - 1
	}
	if i < 0 {
		i = 0
	}
	m.cursor = i
	m.sel = ""
	if i < len(m.visible) {
		m.sel = m.visible[i].ID
	}
}

func (m *model) selected() (prism.Instance, bool) {
	if m.cursor < 0 || m.cursor >= len(m.visible) {
		return prism.Instance{}, false
	}
	return m.visible[m.cursor], true
}

// update applies one key and returns what the loop must do.
func (m *model) update(key string) action {
	if m.mode != modeNormal {
		m.updateInput(key)
		return action{}
	}
	m.setStatus("", false)
	switch key {
	case "q", "ctrl-c":
		return action{kind: actQuit}
	case "up", "k":
		m.moveTo(m.cursor - 1)
	case "down", "j":
		m.moveTo(m.cursor + 1)
	case "pgup":
		m.moveTo(m.cursor - m.pageSize)
	case "pgdn":
		m.moveTo(m.cursor + m.pageSize)
	case "g", "home":
		m.moveTo(0)
	case "G", "end":
		m.moveTo(len(m.visible) - 1)
	case "/":
		m.mode, m.inputPrev = modeName, m.name
	case "m":
		m.mode, m.inputPrev = modeMC, m.mc
	case "l":
		m.loader = next(loaderCycle, m.loader)
		m.recompute()
	case "f":
		m.group = next(m.groups(), m.group)
		m.recompute()
	case "r":
		m.runningOnly = !m.runningOnly
		m.recompute()
	case "s":
		keys := make([]string, len(sortCycle))
		for i, k := range sortCycle {
			keys[i] = string(k)
		}
		m.sortKey = prism.SortKey(next(keys, string(m.sortKey)))
		m.recompute()
	case "v":
		m.reverse = !m.reverse
		m.recompute()
	case "c":
		m.name, m.mc, m.group, m.loader, m.runningOnly = "", "", "", "", false
		m.recompute()
	case "enter", "L":
		return m.operate(actLaunch)
	case "x":
		return m.operate(actStop)
	}
	return action{}
}

func (m *model) operate(kind actionKind) action {
	inst, ok := m.selected()
	if !ok {
		return action{}
	}
	switch {
	case m.busy[inst.ID] != "":
		m.setStatus(inst.Name+" is "+m.busy[inst.ID], true)
	case kind == actLaunch && inst.Running:
		m.setStatus(inst.Name+" is already running", true)
	case kind == actStop && !inst.Running:
		m.setStatus(inst.Name+" is not running", true)
	default:
		return action{kind: kind, id: inst.ID}
	}
	return action{}
}

func (m *model) updateInput(key string) {
	field := &m.name
	if m.mode == modeMC {
		field = &m.mc
	}
	switch key {
	case "enter":
		m.mode = modeNormal
	case "esc", "ctrl-c":
		*field = m.inputPrev
		m.mode = modeNormal
	case "backspace":
		if r := []rune(*field); len(r) > 0 {
			*field = string(r[:len(r)-1])
		}
	default:
		if r := []rune(key); len(r) == 1 && r[0] >= ' ' && r[0] != 0x7f {
			*field += key
		}
	}
	m.recompute()
}

// groups lists "" (all) followed by the group names present, sorted.
func (m *model) groups() []string {
	seen := map[string]bool{}
	names := []string{}
	for _, inst := range m.all {
		k := strings.ToLower(inst.Group)
		if inst.Group != "" && !seen[k] {
			seen[k] = true
			names = append(names, inst.Group)
		}
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	return append([]string{""}, names...)
}

// next returns the entry after cur in the cycle, wrapping around. An unknown
// cur (a group that disappeared) restarts at the first entry.
func next(cycle []string, cur string) string {
	for i, v := range cycle {
		if strings.EqualFold(v, cur) {
			return cycle[(i+1)%len(cycle)]
		}
	}
	return cycle[0]
}

// opDone records the end of a launch or stop.
func (m *model) opDone(kind actionKind, id string, err error) {
	name := id
	for _, inst := range m.all {
		if inst.ID == id {
			name = inst.Name
		}
	}
	delete(m.busy, id)
	verb := map[actionKind]string{actLaunch: "launch", actStop: "stop"}[kind]
	if err != nil {
		m.setStatus(verb+" "+name+": "+err.Error(), true)
		return
	}
	if kind == actLaunch {
		m.setStatus("Launch requested: "+name, false)
	} else {
		m.setStatus("Stopped: "+name, false)
	}
}

func (m *model) opStarted(kind actionKind, id string) {
	if kind == actLaunch {
		m.busy[id] = "launching"
	} else {
		m.busy[id] = "stopping"
	}
}

func lastLaunchLabel(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04")
}
