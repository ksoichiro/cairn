package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/ksoichiro/cairn/internal/prism"
)

func runMods(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "add":
			return runModsAdd(args[1:], stdout, stderr)
		case "remove":
			return runModsRemove(args[1:], stdout, stderr)
		}
	}
	flags := flag.NewFlagSet("cairn mods", flag.ContinueOnError)
	flags.SetOutput(stderr)
	prismDir := flags.String("prism-dir", "", "Prism data directory (default $"+prism.DataDirEnv+" or ~/Library/Application Support/PrismLauncher)")
	asJSON := flags.Bool("json", false, "print mods as JSON")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: cairn mods [flags] <instance ID>")
		fmt.Fprintln(stderr, "       cairn mods add [flags] <instance ID> <jar file | modrinth:slug | curseforge:slug>")
		fmt.Fprintln(stderr, "       cairn mods remove [flags] <instance ID> <filename>")
		flags.PrintDefaults()
	}
	ids, err := parseInterspersed(flags, args)
	if err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if len(ids) != 1 {
		flags.Usage()
		return 2
	}
	dataDir, err := prism.ResolveDataDir(*prismDir)
	if err == nil {
		var mods []prism.Mod
		mods, err = prism.ListMods(dataDir, ids[0])
		if err == nil {
			if *asJSON {
				enc := json.NewEncoder(stdout)
				enc.SetIndent("", "  ")
				err = enc.Encode(mods)
			} else {
				err = writeModTable(stdout, mods)
			}
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "cairn mods: %v\n", err)
		return 1
	}
	return 0
}

func writeModTable(out io.Writer, mods []prism.Mod) error {
	if len(mods) == 0 {
		_, err := fmt.Fprintln(out, "No mods installed.")
		return err
	}
	table := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "FILE\tMOD ID\tVERSION\tSTATE")
	for _, m := range mods {
		state := "enabled"
		if !m.Enabled {
			state = "disabled"
		}
		if _, err := fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", tableField(m.Filename), orDash(tableField(m.ID)), orDash(tableField(m.Version)), state); err != nil {
			return err
		}
	}
	return table.Flush()
}

// Keep archive metadata from inserting control characters into the terminal
// or additional columns into the table. JSON preserves the original values.
func tableField(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '�'
		}
		return r
	}, s)
}
