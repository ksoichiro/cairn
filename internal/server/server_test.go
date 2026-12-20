package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ksoichiro/cairn/internal/prism"
)

type call struct{ op, dataDir, id string }

func fakeOps(calls *[]call) Ops {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return Ops{
		List: func(dataDir string) ([]prism.Instance, error) {
			return []prism.Instance{
				{ID: "old", Name: "Old", LastLaunch: now.Add(-time.Hour)},
				{ID: "new", Name: "New", LastLaunch: now},
			}, nil
		},
		Running: func(list []prism.Instance) (map[string]bool, error) {
			return map[string]bool{"new": true}, nil
		},
		Get: func(dataDir, id string) (prism.Instance, error) {
			if id != "old" && id != "new" {
				return prism.Instance{}, errors.New("instance not found")
			}
			return prism.Instance{ID: id}, nil
		},
		Launch: func(dataDir, id string) error {
			*calls = append(*calls, call{"launch", dataDir, id})
			return nil
		},
		Stop: func(dataDir, id string) error {
			*calls = append(*calls, call{"stop", dataDir, id})
			if id == "old" {
				return errors.New(`instance "old" is not running`)
			}
			return nil
		},
	}
}

func do(t *testing.T, h http.Handler, method, target string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	req.Host = "127.0.0.1:3840"
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

var jsonHeader = map[string]string{"Content-Type": "application/json"}

func TestListInstances(t *testing.T) {
	var calls []call
	h := New("/data", nil, fakeOps(&calls))
	rec := do(t, h, "GET", "/api/instances", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	var got []prism.Instance
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "new" || got[1].ID != "old" {
		t.Fatalf("order = %+v, want new then old", got)
	}
	if !got[0].Running || got[1].Running {
		t.Errorf("running = %v, %v; want true, false", got[0].Running, got[1].Running)
	}
}

func TestListInstancesEmptyIsArray(t *testing.T) {
	ops := fakeOps(new([]call))
	ops.List = func(string) ([]prism.Instance, error) { return nil, nil }
	rec := do(t, New("/data", nil, ops), "GET", "/api/instances", nil)
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Errorf("body = %q, want []", got)
	}
}

func TestOperations(t *testing.T) {
	var calls []call
	h := New("/data", nil, fakeOps(&calls))

	if rec := do(t, h, "POST", "/api/instances/new/launch", jsonHeader); rec.Code != http.StatusNoContent {
		t.Errorf("launch status = %d, body %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "POST", "/api/instances/new/stop", jsonHeader); rec.Code != http.StatusNoContent {
		t.Errorf("stop status = %d, body %s", rec.Code, rec.Body)
	}
	rec := do(t, h, "POST", "/api/instances/old/stop", jsonHeader)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "not running") {
		t.Errorf("failed stop: status = %d, body %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "POST", "/api/instances/missing/launch", jsonHeader); rec.Code != http.StatusNotFound {
		t.Errorf("unknown instance status = %d", rec.Code)
	}

	want := []call{{"launch", "/data", "new"}, {"stop", "/data", "new"}, {"stop", "/data", "old"}}
	if len(calls) != len(want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Errorf("call %d = %v, want %v", i, calls[i], want[i])
		}
	}
}

func TestGuard(t *testing.T) {
	var calls []call
	h := New("/data", nil, fakeOps(&calls))

	tests := []struct {
		name   string
		method string
		host   string
		header map[string]string
		want   int
	}{
		{"localhost name", "GET", "localhost:3840", nil, http.StatusOK},
		{"ipv6 loopback", "GET", "[::1]:3840", nil, http.StatusOK},
		{"rebinding host", "GET", "evil.example:3840", nil, http.StatusForbidden},
		{"cross origin", "GET", "127.0.0.1:3840", map[string]string{"Origin": "http://evil.example"}, http.StatusForbidden},
		{"same origin", "GET", "127.0.0.1:3840", map[string]string{"Origin": "http://127.0.0.1:3840"}, http.StatusOK},
		{"form post", "POST", "127.0.0.1:3840", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, http.StatusUnsupportedMediaType},
		{"post without type", "POST", "127.0.0.1:3840", nil, http.StatusUnsupportedMediaType},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := "/api/instances"
			if tt.method == "POST" {
				target = "/api/instances/new/launch"
			}
			req := httptest.NewRequest(tt.method, target, nil)
			req.Host = tt.host
			for k, v := range tt.header {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d (body %s)", rec.Code, tt.want, rec.Body)
			}
		})
	}
	if len(calls) != 0 {
		t.Errorf("rejected requests reached operations: %v", calls)
	}
}

func TestUI(t *testing.T) {
	ui := fstest.MapFS{"index.html": {Data: []byte("<title>cairn</title>")}}
	rec := do(t, New("/data", ui, fakeOps(new([]call))), "GET", "/", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "cairn") {
		t.Errorf("status = %d, body %s", rec.Code, rec.Body)
	}

	rec = do(t, New("/data", nil, fakeOps(new([]call))), "GET", "/", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "without the web UI") {
		t.Errorf("no UI: status = %d, body %s", rec.Code, rec.Body)
	}

	rec = do(t, New("/data", nil, fakeOps(new([]call))), "GET", "/api/nope", nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown api status = %d", rec.Code)
	}
}
