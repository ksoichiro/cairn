// Package server serves the cairn web UI and its JSON API on a loopback
// address. It reads and operates instances only through internal/prism.
package server

import (
	"encoding/json"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/ksoichiro/cairn/internal/prism"
)

// Ops are the core operations the server calls. Tests replace them so that
// no Prism process is looked up, started or stopped.
type Ops struct {
	List    func(dataDir string) ([]prism.Instance, error)
	Running func([]prism.Instance) (map[string]bool, error)
	Get     func(dataDir, id string) (prism.Instance, error)
	Launch  func(dataDir, id string) error
	Stop    func(dataDir, id string) error
}

// DefaultOps uses the real core functions.
func DefaultOps() Ops {
	return Ops{
		List:    prism.ListInstances,
		Running: prism.RunningInstances,
		Get:     prism.GetInstance,
		Launch:  prism.Launch,
		Stop:    prism.Stop,
	}
}

// New returns the handler for the API and the UI. ui is the built web UI, or
// nil when it was not built; the root then shows a short note instead.
func New(dataDir string, ui fs.FS, ops Ops) http.Handler {
	s := &server{dataDir: dataDir, ops: ops}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/instances", s.listInstances)
	mux.HandleFunc("POST /api/instances/{id}/launch", s.operate(ops.Launch))
	mux.HandleFunc("POST /api/instances/{id}/stop", s.operate(ops.Stop))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})
	if ui != nil {
		mux.Handle("/", http.FileServerFS(ui))
	} else {
		mux.HandleFunc("/", noUI)
	}
	return guard(mux)
}

type server struct {
	dataDir string
	ops     Ops
}

func (s *server) listInstances(w http.ResponseWriter, r *http.Request) {
	list, err := s.ops.List(s.dataDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	running, err := s.ops.Running(list)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for i := range list {
		list[i].Running = running[list[i].ID]
	}
	prism.SortInstances(list, prism.SortLastLaunch, false)
	if list == nil {
		list = []prism.Instance{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *server) operate(op func(dataDir, id string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if _, err := s.ops.Get(s.dataDir, id); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if err := op(s.dataDir, id); err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// guard rejects requests that a page on another site could make through the
// user's browser. A Host other than a loopback name means DNS rebinding.
// Writes must be JSON: a cross-site form cannot send that content type, and
// fetch() from another origin needs a CORS preflight this server never allows.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHost(r.Host) {
			writeError(w, http.StatusForbidden, "host not allowed")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host {
				writeError(w, http.StatusForbidden, "origin not allowed")
				return
			}
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mt != "application/json" {
				writeError(w, http.StatusUnsupportedMediaType, "content type must be application/json")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func isLoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func noUI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("cairn: this binary was built without the web UI. Run \"make build\" to include it.\nThe API is available under /api/.\n"))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
