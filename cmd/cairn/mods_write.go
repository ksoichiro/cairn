package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/ksoichiro/cairn/internal/prism"
)

func runModsAdd(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cairn mods add", flag.ContinueOnError)
	flags.SetOutput(stderr)
	prismDir := flags.String("prism-dir", "", "Prism data directory")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: cairn mods add [flags] <instance ID> <jar file | modrinth:slug | curseforge:slug>")
		flags.PrintDefaults()
	}
	rest, err := parseInterspersed(flags, args)
	if err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if len(rest) != 2 {
		flags.Usage()
		return 2
	}
	dataDir, err := prism.ResolveDataDir(*prismDir)
	if err == nil {
		var names []string
		names, err = prism.AddMod(context.Background(), prism.ModSources{}, dataDir, rest[0], rest[1])
		for _, name := range names {
			fmt.Fprintf(stdout, "Added: %s\n", name)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "cairn mods add: %v\n", err)
		return 1
	}
	return 0
}

func runModsRemove(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cairn mods remove", flag.ContinueOnError)
	flags.SetOutput(stderr)
	prismDir := flags.String("prism-dir", "", "Prism data directory")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: cairn mods remove [flags] <instance ID> <filename>")
		flags.PrintDefaults()
	}
	rest, err := parseInterspersed(flags, args)
	if err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if len(rest) != 2 {
		flags.Usage()
		return 2
	}
	dataDir, err := prism.ResolveDataDir(*prismDir)
	if err == nil {
		err = prism.RemoveMod(dataDir, rest[0], rest[1])
	}
	if err != nil {
		fmt.Fprintf(stderr, "cairn mods remove: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Removed: %s\n", rest[1])
	return 0
}
