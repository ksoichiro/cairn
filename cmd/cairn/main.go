// Command cairn lists and operates Prism Launcher instances.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/ksoichiro/cairn/internal/version"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cairn", flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print version and exit")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if *showVersion {
		fmt.Fprintf(stdout, "cairn %s\n", version.Version)
		return 0
	}

	fs.Usage()
	return 0
}
