package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zakiego/tukang/apps/server/internal/hook"
	"github.com/zakiego/tukang/apps/server/internal/supervisor"
)

type fakeSource struct{ started []hook.RunInfo }

func (f *fakeSource) Snapshot(version string) supervisor.Snapshot {
	return supervisor.Snapshot{Version: version, Repos: []supervisor.RepoSnapshot{}}
}

func (f *fakeSource) Started(token string, info hook.RunInfo) error {
	if token != "tok" {
		return supervisor.ErrUnknownJob
	}
	f.started = append(f.started, info)
	return nil
}

func (f *fakeSource) Decision(_ context.Context, token string, _ time.Duration) (hook.GoAnswer, error) {
	if token != "tok" {
		return hook.GoAnswer{}, supervisor.ErrUnknownJob
	}
	return hook.GoAnswer{State: "go"}, nil
}

func do(h http.Handler, method, path, body string, set func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if set != nil {
		set(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPasswordGuardsTheDashboardOnly(t *testing.T) {
	h := Handler(&fakeSource{}, Options{Version: "1.2.3", Password: "pw"})

	if rec := do(h, "GET", "/", "", nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login?next=%2F" {
		t.Fatalf("/ signed out: %d to %q, want a redirect to the login page", rec.Code, rec.Header().Get("Location"))
	}
	if rec := do(h, "GET", "/api/state", "", func(r *http.Request) { r.SetBasicAuth("", "nope") }); rec.Code != http.StatusUnauthorized {
		t.Fatalf("/api/state with a wrong password: %d", rec.Code)
	}
	rec := do(h, "GET", "/api/state", "", func(r *http.Request) { r.SetBasicAuth("", "pw") })
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version":"1.2.3"`) {
		t.Fatalf("/api/state: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/health", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("/health: %d", rec.Code)
	}
	// The hook has no password, only its job token.
	if rec := do(h, "GET", "/internal/go", "", func(r *http.Request) { r.Header.Set("Authorization", "Bearer tok") }); rec.Code != http.StatusOK {
		t.Fatalf("/internal/go: %d", rec.Code)
	}
}

func TestHookEndpoints(t *testing.T) {
	src := &fakeSource{}
	h := Handler(src, Options{})
	auth := func(token string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
	}

	if rec := do(h, "POST", "/internal/started", `{"run_id":"9","job":"test"}`, auth("bad")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad token: %d", rec.Code)
	}
	if rec := do(h, "POST", "/internal/started", `not json`, auth("tok")); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad JSON: %d", rec.Code)
	}
	if rec := do(h, "POST", "/internal/started", `{"run_id":"9","job":"test"}`, auth("tok")); rec.Code != http.StatusOK {
		t.Fatalf("started: %d", rec.Code)
	}
	if len(src.started) != 1 || src.started[0].RunID != "9" {
		t.Fatalf("started = %+v", src.started)
	}
	rec := do(h, "GET", "/internal/go", "", auth("tok"))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"go"`) {
		t.Fatalf("go: %d %s", rec.Code, rec.Body)
	}
}

func TestIndexIsServed(t *testing.T) {
	rec := do(Handler(&fakeSource{}, Options{}), "GET", "/", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>Tukang</title>") {
		t.Fatalf("index: %d", rec.Code)
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("index has no CSP")
	}
}
