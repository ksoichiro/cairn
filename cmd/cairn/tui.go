package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/ksoichiro/cairn/internal/prism"
	"github.com/ksoichiro/cairn/internal/tui"
)

// runTUIScreen is replaced in tests so no terminal is taken over.
var runTUIScreen = func(dataDir string, in *os.File, out io.Writer) error {
	return tui.Run(dataDir, tui.DefaultOps(), in, out)
}

func runTUI(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cairn tui", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, `Usage: cairn tui [flags]

Shows the instances in the terminal. Filter, sort, launch and stop from the
keyboard; press q to quit. The list refreshes every few seconds.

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
		fmt.Fprintf(stderr, "cairn tui: %v\n", err)
		return 1
	}
	if err := runTUIScreen(dataDir, os.Stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "cairn tui: %v\n", err)
		return 1
	}
	return 0
}
