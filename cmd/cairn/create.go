package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/ksoichiro/cairn/internal/prism"
)

func runCreate(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cairn create", flag.ContinueOnError)
	flags.SetOutput(stderr)
	prismDir := flags.String("prism-dir", "", "Prism data directory (default $"+prism.DataDirEnv+" or ~/Library/Application Support/PrismLauncher)")
	mc := flags.String("mc", "", "Minecraft version (required)")
	loader := flags.String("loader", "", "mod loader: fabric, quilt, forge or neoforge (default vanilla)")
	loaderVersion := flags.String("loader-version", "", "loader version (required with --loader)")
	id := flags.String("id", "", "instance folder name (default: derived from the name)")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: cairn create [flags] <name>")
		flags.PrintDefaults()
	}
	names, err := parseInterspersed(flags, args)
	if err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if len(names) != 1 {
		flags.Usage()
		return 2
	}
	dataDir, err := prism.ResolveDataDir(*prismDir)
	if err == nil {
		var inst prism.Instance
		inst, err = prism.CreateInstance(dataDir, prism.CreateOptions{
			Name:             names[0],
			ID:               *id,
			MinecraftVersion: *mc,
			Loader:           prism.Loader(*loader),
			LoaderVersion:    *loaderVersion,
		})
		if err == nil {
			fmt.Fprintf(stdout, "Created: %s\n", inst.ID)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "cairn create: %v\n", err)
		return 1
	}
	return 0
}
