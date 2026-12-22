package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ksoichiro/cairn/internal/mcpserver"
	"github.com/ksoichiro/cairn/internal/prism"
)

func runMCP(args []string, _, stderr io.Writer) int {
	fs := flag.NewFlagSet("cairn mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, `Usage: cairn mcp [flags]

Runs an MCP server on stdin and stdout. It offers list_instances, list_mods,
add_mod, remove_mod, launch_instance and stop_instance. Stdout carries the
protocol only, so messages go to stderr. Stop by closing stdin.

Flags:
`)
		fs.PrintDefaults()
	}
	prismDir := fs.String("prism-dir", "", "Prism data directory (default $"+prism.DataDirEnv+" or ~/Library/Application Support/PrismLauncher)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fs.Usage()
		return 2
	}
	dataDir, err := prism.ResolveDataDir(*prismDir)
	if err != nil {
		fmt.Fprintf(stderr, "cairn mcp: %v\n", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := mcpserver.New(dataDir, mcpserver.DefaultOps()).Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		fmt.Fprintf(stderr, "cairn mcp: %v\n", err)
		return 1
	}
	return 0
}
