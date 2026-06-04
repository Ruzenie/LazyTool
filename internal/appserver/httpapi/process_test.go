package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

type fakeProcessBackend struct {
	pid    int
	force  bool
	signal string
}

func (b *fakeProcessBackend) SignalProcess(pid int, force bool) (string, error) {
	b.pid = pid
	b.force = force
	if b.signal == "" {
		return "terminated", nil
	}
	return b.signal, nil
}

func TestKillProcessHandler(t *testing.T) {
	backend := &fakeProcessBackend{signal: "killed"}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/process/123/kill?signal=kill", nil)
	req = withRouteParam(req, "pid", "123")

	KillProcessHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.pid != 123 || !backend.force {
		t.Fatalf("backend pid=%d force=%v", backend.pid, backend.force)
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["status"] != "sent" || resp["signal"] != "killed" {
		t.Fatalf("resp = %#v", resp)
	}
}

func withRouteParam(req *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}
