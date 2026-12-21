// Command cairn lists and operates Prism Launcher instances.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ksoichiro/cairn/internal/version"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "list":
			return runList(args[1:], stdout, stderr)
		case "launch", "stop":
			return runOperation(args[0], args[1:], stdout, stderr)
		case "create":
			return runCreate(args[1:], stdout, stderr)
		case "mods":
			return runMods(args[1:], stdout, stderr)
		case "serve":
			return runServe(args[1:], stdout, stderr)
		case "tui":
			return runTUI(args[1:], stdout, stderr)
		case "mcp":
			return runMCP(args[1:], stdout, stderr)
		default:
			fmt.Fprintf(stderr, "cairn: unknown command %q\n", args[0])
			usage(stderr)
			return 2
		}
	}

	fs := flag.NewFlagSet("cairn", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { usage(stderr) }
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

	usage(stderr)
	return 0
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Usage: cairn <command> [flags]

Commands:
  list    list Prism Launcher instances
  create  create an instance
  mods    list, add and remove an instance's mods
  launch  launch an instance
  stop    stop an instance
  serve   serve the web UI on 127.0.0.1
  tui     browse and operate instances in the terminal
  mcp     run an MCP server on stdin and stdout

Flags:
  -version    print version and exit

Run "cairn <command> -h" for the flags of a command.
`)
}
