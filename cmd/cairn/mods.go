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
	flags := flag.NewFlagSet("mods", flag.ContinueOnError)
	flags.SetOutput(stderr)
	asJSON := flags.Bool("json", false, "print mods as JSON")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: cairn mods <instance ID> [--json]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
	}
	id, rest := flags.Arg(0), flags.Args()[1:]
	// Go's flag parser stops at the first positional argument.
	// Also accept --json after the instance ID, as shown in the usage.
	if err := flags.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	dataDir, err := prism.ResolveDataDir("")
	if err == nil {
		var mods []prism.Mod
		mods, err = prism.ListMods(dataDir, id)
		if err == nil {
			if *asJSON {
				err = json.NewEncoder(stdout).Encode(mods)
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
		if _, err := fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", tableField(m.Filename), tableField(m.ID), tableField(m.Version), state); err != nil {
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
