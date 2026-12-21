package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ksoichiro/cairn/internal/prism"
)

// modrinthClient is replaced in tests to avoid the network.
var modrinthClient = &prism.ModrinthClient{}

// curseForgeClient is replaced in tests to avoid the network. Its API key is
// read from the environment when it is empty.
var curseForgeClient = &prism.CurseForgeClient{}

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
		if slug, ok := strings.CutPrefix(rest[1], "modrinth:"); ok {
			names, err = prism.AddModrinth(context.Background(), modrinthClient, dataDir, rest[0], slug)
		} else if slug, ok := strings.CutPrefix(rest[1], "curseforge:"); ok {
			cf := *curseForgeClient
			if cf.APIKey == "" {
				cf.APIKey = os.Getenv(prism.CurseForgeKeyEnv)
			}
			names, err = prism.AddCurseForge(context.Background(), &cf, dataDir, rest[0], slug)
		} else {
			var name string
			name, err = prism.AddModFile(dataDir, rest[0], rest[1])
			if err == nil {
				names = []string{name}
			}
		}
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
