package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/ksoichiro/cairn/internal/prism"
	"github.com/ksoichiro/cairn/internal/server"
	"github.com/ksoichiro/cairn/internal/webui"
)

// defaultPort is fixed so the UI keeps one URL across runs (bookmarks).
const defaultPort = 3840

func runServe(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cairn serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, `Usage: cairn serve [flags]

Serves the web UI and its API on 127.0.0.1 only. Stop with Ctrl-C.

Flags:
`)
		fs.PrintDefaults()
	}
	prismDir := fs.String("prism-dir", "", "Prism data directory (default $"+prism.DataDirEnv+" or ~/Library/Application Support/PrismLauncher)")
	port := fs.Int("port", defaultPort, "port to listen on (0 picks a free port)")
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
		fmt.Fprintf(stderr, "cairn serve: %v\n", err)
		return 1
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		fmt.Fprintf(stderr, "cairn serve: %v\n", err)
		return 1
	}

	ui, ok := webui.FS()
	if !ok {
		fmt.Fprintln(stderr, "cairn serve: built without the web UI; only the API is served")
	}
	srv := &http.Server{
		Handler:           server.New(dataDir, ui, server.DefaultOps()),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	fmt.Fprintf(stdout, "Serving on http://%s/\n", ln.Addr())
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintf(stderr, "cairn serve: %v\n", err)
		return 1
	}
	return 0
}
