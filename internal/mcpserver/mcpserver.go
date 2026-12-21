// Package mcpserver exposes the cairn core as MCP tools. Every tool calls
// internal/prism and holds no logic of its own, so the CLI, the web UI and
// MCP behave alike.
package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ksoichiro/cairn/internal/prism"
	"github.com/ksoichiro/cairn/internal/version"
)

// Ops are the core operations the tools call. Tests replace them so that no
// Prism process is looked up, started or stopped.
type Ops struct {
	List     func(dataDir string) ([]prism.Instance, error)
	Running  func([]prism.Instance) (map[string]bool, error)
	ListMods func(dataDir, id string) ([]prism.Mod, error)
	Launch   func(dataDir, id string) error
	Stop     func(dataDir, id string) error
}

// DefaultOps uses the real core functions.
func DefaultOps() Ops {
	return Ops{
		List:     prism.ListInstances,
		Running:  prism.RunningInstances,
		ListMods: prism.ListMods,
		Launch:   prism.Launch,
		Stop:     prism.Stop,
	}
}

// ListInstancesInput mirrors the flags of "cairn list".
type ListInstancesInput struct {
	Name    string `json:"name,omitempty" jsonschema:"keep instances whose name or ID contains this text (case-insensitive)"`
	Loader  string `json:"loader,omitempty" jsonschema:"keep instances with this loader: vanilla, fabric, forge, neoforge, quilt or liteloader"`
	MC      string `json:"mc,omitempty" jsonschema:"keep instances of this Minecraft version (1.20 also matches 1.20.x)"`
	Group   string `json:"group,omitempty" jsonschema:"keep instances in this group"`
	Sort    string `json:"sort,omitempty" jsonschema:"order: last-launch (default), name or mc"`
	Reverse bool   `json:"reverse,omitempty" jsonschema:"reverse the order"`
}

// ListInstancesOutput is the result of list_instances.
type ListInstancesOutput struct {
	Instances []prism.Instance `json:"instances"`
}

// InstanceInput names one instance.
type InstanceInput struct {
	Instance string `json:"instance" jsonschema:"instance ID (the instance folder name, as shown by list_instances)"`
}

// ListModsOutput is the result of list_mods.
type ListModsOutput struct {
	Mods []prism.Mod `json:"mods"`
}

// ActionOutput is the result of launch_instance and stop_instance.
type ActionOutput struct {
	Message string `json:"message"`
}

// New returns an MCP server whose tools read the Prism data directory dataDir.
//
// Only listing, launching and stopping are offered. Nothing here writes to an
// instance folder, so existing instances stay untouched.
func New(dataDir string, ops Ops) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "cairn", Version: version.Version}, nil)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_instances",
		Description: "List Prism Launcher instances with their Minecraft version, loader, mod counts and running state.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in ListInstancesInput) (*mcp.CallToolResult, ListInstancesOutput, error) {
		filter := prism.Filter{Name: in.Name, MC: in.MC, Group: in.Group}
		if in.Loader != "" {
			l, err := prism.ParseLoader(in.Loader)
			if err != nil {
				return nil, ListInstancesOutput{}, err
			}
			filter.Loader = &l
		}
		sortBy := prism.SortLastLaunch
		if in.Sort != "" {
			key, err := prism.ParseSortKey(in.Sort)
			if err != nil {
				return nil, ListInstancesOutput{}, err
			}
			sortBy = key
		}
		all, err := ops.List(dataDir)
		if err != nil {
			return nil, ListInstancesOutput{}, err
		}
		running, err := ops.Running(all)
		if err != nil {
			return nil, ListInstancesOutput{}, err
		}
		for i := range all {
			all[i].Running = running[all[i].ID]
		}
		list := filter.Apply(all)
		prism.SortInstances(list, sortBy, in.Reverse)
		return nil, ListInstancesOutput{Instances: list}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_mods",
		Description: "List the mod archives installed in one instance, with mod ID, version and enabled state.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in InstanceInput) (*mcp.CallToolResult, ListModsOutput, error) {
		mods, err := ops.ListMods(dataDir, in.Instance)
		if err != nil {
			return nil, ListModsOutput{}, err
		}
		if mods == nil {
			mods = []prism.Mod{}
		}
		return nil, ListModsOutput{Mods: mods}, nil
	})

	destructive := false
	mcp.AddTool(s, &mcp.Tool{
		Name:        "launch_instance",
		Description: "Ask Prism Launcher to launch an instance. Returns once the request is made, not when the game is up.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &destructive},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in InstanceInput) (*mcp.CallToolResult, ActionOutput, error) {
		if err := ops.Launch(dataDir, in.Instance); err != nil {
			return nil, ActionOutput{}, err
		}
		return nil, ActionOutput{Message: fmt.Sprintf("Launch requested: %s", in.Instance)}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "stop_instance",
		Description: "Stop a running instance: ask the game to quit, then kill it after a timeout. Unsaved game state can be lost.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in InstanceInput) (*mcp.CallToolResult, ActionOutput, error) {
		if err := ops.Stop(dataDir, in.Instance); err != nil {
			return nil, ActionOutput{}, err
		}
		return nil, ActionOutput{Message: fmt.Sprintf("Stopped: %s", in.Instance)}, nil
	})

	return s
}
