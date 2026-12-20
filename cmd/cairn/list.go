package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/ksoichiro/cairn/internal/prism"
)

var runningInstances = prism.RunningInstances

func runList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cairn list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, `Usage: cairn list [flags] [name]

Lists Prism Launcher instances, one per line. [name] keeps instances whose
name or ID contains it (case-insensitive).

Flags:
`)
		fs.PrintDefaults()
	}
	prismDir := fs.String("prism-dir", "", "Prism data directory (default $"+prism.DataDirEnv+" or ~/Library/Application Support/PrismLauncher)")
	loader := fs.String("loader", "", "keep instances with this loader: vanilla, fabric, forge, neoforge, quilt, liteloader")
	mc := fs.String("mc", "", `keep instances of this Minecraft version ("1.20" also matches 1.20.x)`)
	group := fs.String("group", "", "keep instances in this group")
	sortBy := fs.String("sort", string(prism.SortLastLaunch), "order: last-launch, name or mc")
	reverse := fs.Bool("reverse", false, "reverse the order")
	asJSON := fs.Bool("json", false, "print JSON instead of a table")

	names, err := parseInterspersed(fs, args)
	if err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if len(names) > 1 {
		fmt.Fprintln(stderr, "cairn list: give at most one name")
		return 2
	}

	filter := prism.Filter{MC: *mc, Group: *group}
	if len(names) == 1 {
		filter.Name = names[0]
	}
	if *loader != "" {
		l, err := prism.ParseLoader(*loader)
		if err != nil {
			fmt.Fprintf(stderr, "cairn list: %v\n", err)
			return 2
		}
		filter.Loader = &l
	}
	key, err := prism.ParseSortKey(*sortBy)
	if err != nil {
		fmt.Fprintf(stderr, "cairn list: %v\n", err)
		return 2
	}

	dataDir, err := prism.ResolveDataDir(*prismDir)
	if err != nil {
		fmt.Fprintf(stderr, "cairn list: %v\n", err)
		return 1
	}
	all, err := prism.ListInstances(dataDir)
	if err != nil {
		fmt.Fprintf(stderr, "cairn list: %v\n", err)
		return 1
	}
	running, err := runningInstances(all)
	if err != nil {
		fmt.Fprintf(stderr, "cairn list: %v\n", err)
		return 1
	}
	for i := range all {
		all[i].Running = running[all[i].ID]
	}
	list := filter.Apply(all)
	prism.SortInstances(list, key, *reverse)

	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(list); err != nil {
			fmt.Fprintf(stderr, "cairn list: %v\n", err)
			return 1
		}
		return 0
	}

	if err := writeTable(stdout, list); err != nil {
		fmt.Fprintf(stderr, "cairn list: %v\n", err)
		return 1
	}
	if n := countWithProblems(list); n > 0 {
		fmt.Fprintf(stderr, "cairn list: %d instance(s) could not be fully read; see \"problems\" in --json output\n", n)
	}
	return 0
}

// parseInterspersed parses flags that may come before or after positional
// arguments ("cairn list foo --loader fabric"); the flag package alone stops
// at the first positional argument.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var rest []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return rest, nil
		}
		if args[0] == "--" {
			return append(rest, args[1:]...), nil
		}
		rest = append(rest, args[0])
		args = args[1:]
	}
}

func writeTable(w io.Writer, list []prism.Instance) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tGROUP\tMC\tLOADER\tMODS\tLAST LAUNCH\tRUNNING")
	for _, inst := range list {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%s\t%t\n",
			inst.ID,
			orDash(inst.Group),
			orDash(inst.MinecraftVersion),
			loaderLabel(inst),
			inst.ModCount,
			lastLaunchLabel(inst.LastLaunch),
			inst.Running,
		)
	}
	return tw.Flush()
}

func loaderLabel(inst prism.Instance) string {
	if inst.Loader == prism.LoaderNone {
		return prism.LoaderVanilla
	}
	if inst.LoaderVersion == "" {
		return string(inst.Loader)
	}
	return string(inst.Loader) + " " + inst.LoaderVersion
}

func lastLaunchLabel(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04")
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func countWithProblems(list []prism.Instance) int {
	n := 0
	for _, inst := range list {
		if len(inst.Problems) > 0 {
			n++
		}
	}
	return n
}
