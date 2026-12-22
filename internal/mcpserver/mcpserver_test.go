package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ksoichiro/cairn/internal/prism"
)

type calls struct{ launched, stopped, added, removed []string }

func fakeOps(c *calls) Ops {
	return Ops{
		List: func(dir string) ([]prism.Instance, error) {
			if dir != "data" {
				return nil, errors.New("unexpected dir " + dir)
			}
			return []prism.Instance{
				{ID: "a", Name: "Alpha", MinecraftVersion: "1.20.1", Loader: prism.LoaderFabric},
				{ID: "b", Name: "Beta", MinecraftVersion: "1.21", Loader: prism.LoaderForge},
			}, nil
		},
		Running: func([]prism.Instance) (map[string]bool, error) { return map[string]bool{"b": true}, nil },
		ListMods: func(_, id string) ([]prism.Mod, error) {
			if id == "none" {
				return nil, nil
			}
			return []prism.Mod{{Filename: "x.jar", ID: "x", Version: "1", Enabled: true}}, nil
		},
		AddMod: func(_ context.Context, dir, id, source string) ([]string, error) {
			c.added = append(c.added, dir+" "+id+" "+source)
			switch id {
			case "unmanaged":
				return nil, prism.ErrNotManaged
			case "partial":
				return []string{"main.jar"}, errors.New("dependency lib: not found")
			}
			return []string{"main.jar", "lib.jar"}, nil
		},
		RemoveMod: func(dir, id, filename string) error {
			if id == "unmanaged" {
				return prism.ErrNotManaged
			}
			c.removed = append(c.removed, dir+" "+id+" "+filename)
			return nil
		},
		Launch: func(_, id string) error { c.launched = append(c.launched, id); return nil },
		Stop: func(_, id string) error {
			if id == "a" {
				return errors.New("not running")
			}
			c.stopped = append(c.stopped, id)
			return nil
		},
	}
}

func connect(t *testing.T, ops Ops) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()
	ss, err := New("data", ops).Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func decode[T any](t *testing.T, res *mcp.CallToolResult) T {
	t.Helper()
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestToolsAreListed(t *testing.T) {
	cs := connect(t, fakeOps(&calls{}))
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		if tool.Name == "add_mod" || tool.Name == "remove_mod" {
			a := tool.Annotations
			if a == nil || a.ReadOnlyHint || a.DestructiveHint == nil || *a.DestructiveHint != (tool.Name == "remove_mod") {
				t.Errorf("%s annotations = %+v", tool.Name, a)
			}
		}
	}
	slices.Sort(names)
	want := []string{"add_mod", "launch_instance", "list_instances", "list_mods", "remove_mod", "stop_instance"}
	if !slices.Equal(names, want) {
		t.Fatalf("tools = %v, want %v", names, want)
	}
}

func TestListInstancesFiltersAndMarksRunning(t *testing.T) {
	cs := connect(t, fakeOps(&calls{}))
	all := decode[ListInstancesOutput](t, call(t, cs, "list_instances", map[string]any{"sort": "name"}))
	if len(all.Instances) != 2 || all.Instances[0].ID != "a" || !all.Instances[1].Running {
		t.Fatalf("instances = %+v", all.Instances)
	}
	got := decode[ListInstancesOutput](t, call(t, cs, "list_instances", map[string]any{"loader": "forge"}))
	if len(got.Instances) != 1 || got.Instances[0].ID != "b" {
		t.Fatalf("instances = %+v", got.Instances)
	}
}

func TestListInstancesRejectsBadLoader(t *testing.T) {
	cs := connect(t, fakeOps(&calls{}))
	if res := call(t, cs, "list_instances", map[string]any{"loader": "nope"}); !res.IsError {
		t.Fatal("want tool error for unknown loader")
	}
}

func TestListMods(t *testing.T) {
	cs := connect(t, fakeOps(&calls{}))
	out := decode[ListModsOutput](t, call(t, cs, "list_mods", map[string]any{"instance": "a"}))
	if len(out.Mods) != 1 || out.Mods[0].ID != "x" {
		t.Fatalf("mods = %+v", out.Mods)
	}
	empty := decode[ListModsOutput](t, call(t, cs, "list_mods", map[string]any{"instance": "none"}))
	if empty.Mods == nil || len(empty.Mods) != 0 {
		t.Fatalf("want empty non-nil mods, got %#v", empty.Mods)
	}
}

func errorText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if !res.IsError || len(res.Content) == 0 {
		t.Fatalf("want tool error, got %+v", res)
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content = %+v", res.Content)
	}
	return text.Text
}

func TestAddMod(t *testing.T) {
	c := &calls{}
	cs := connect(t, fakeOps(c))
	out := decode[AddModOutput](t, call(t, cs, "add_mod", map[string]any{"instance": "a", "source": "modrinth:main"}))
	if !slices.Equal(out.Added, []string{"main.jar", "lib.jar"}) || !slices.Equal(c.added, []string{"data a modrinth:main"}) {
		t.Fatalf("added = %v, calls = %v", out.Added, c.added)
	}
	if got := errorText(t, call(t, cs, "add_mod", map[string]any{"instance": "unmanaged", "source": "/x.jar"})); got != prism.ErrNotManaged.Error() {
		t.Errorf("unmanaged: %q", got)
	}
	got := errorText(t, call(t, cs, "add_mod", map[string]any{"instance": "partial", "source": "modrinth:main"}))
	if !strings.Contains(got, "not found") || !strings.Contains(got, "main.jar") {
		t.Errorf("partial failure must name the installed files: %q", got)
	}
}

func TestRemoveMod(t *testing.T) {
	c := &calls{}
	cs := connect(t, fakeOps(c))
	decode[ActionOutput](t, call(t, cs, "remove_mod", map[string]any{"instance": "a", "filename": "x.jar.disabled"}))
	if !slices.Equal(c.removed, []string{"data a x.jar.disabled"}) {
		t.Fatalf("calls = %v", c.removed)
	}
	if got := errorText(t, call(t, cs, "remove_mod", map[string]any{"instance": "unmanaged", "filename": "x.jar"})); got != prism.ErrNotManaged.Error() {
		t.Errorf("unmanaged: %q", got)
	}
}

func TestLaunchAndStop(t *testing.T) {
	c := &calls{}
	cs := connect(t, fakeOps(c))
	call(t, cs, "launch_instance", map[string]any{"instance": "a"})
	call(t, cs, "stop_instance", map[string]any{"instance": "b"})
	if !slices.Equal(c.launched, []string{"a"}) || !slices.Equal(c.stopped, []string{"b"}) {
		t.Fatalf("calls = %+v", c)
	}
	if res := call(t, cs, "stop_instance", map[string]any{"instance": "a"}); !res.IsError {
		t.Fatal("want tool error when stop fails")
	}
}
