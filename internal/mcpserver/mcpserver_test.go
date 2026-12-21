package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ksoichiro/cairn/internal/prism"
)

type calls struct{ launched, stopped []string }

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
	}
	slices.Sort(names)
	want := []string{"launch_instance", "list_instances", "list_mods", "stop_instance"}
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
