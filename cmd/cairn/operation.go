package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/ksoichiro/cairn/internal/prism"
)

func runOperation(operation string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cairn "+operation, flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("prism-dir", "", "Prism data directory")
	fs.Usage = func() { fmt.Fprintf(stderr, "Usage: cairn %s [flags] <instance ID>\n", operation); fs.PrintDefaults() }
	ids, err := parseInterspersed(fs, args)
	if err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if len(ids) != 1 {
		fs.Usage()
		return 2
	}
	dataDir, err := prism.ResolveDataDir(*dir)
	if err == nil {
		if operation == "launch" {
			err = prism.Launch(dataDir, ids[0])
		} else {
			err = prism.Stop(dataDir, ids[0])
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "cairn %s: %v\n", operation, err)
		return 1
	}
	if operation == "launch" {
		fmt.Fprintf(stdout, "Launch requested: %s\n", ids[0])
	} else {
		fmt.Fprintf(stdout, "Stopped: %s\n", ids[0])
	}
	return 0
}
