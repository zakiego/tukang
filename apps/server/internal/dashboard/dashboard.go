// Package dashboard serves Tukang's HTTP endpoints: the read-only dashboard
// and its JSON, the health check, and the two internal endpoints the job
// hook calls.
package dashboard

import (
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/zakiego/tukang/apps/server/internal/hook"
	"github.com/zakiego/tukang/apps/server/internal/supervisor"
)

//go:embed index.html
var indexHTML []byte

// Source is the part of the supervisor the handlers use.
type Source interface {
	Snapshot(version string) supervisor.Snapshot
	Started(token string, info hook.RunInfo) error
	Decision(ctx context.Context, token string, wait time.Duration) (hook.GoAnswer, error)
}

// Options configure the handler.
type Options struct {
	Version string
	// Password turns on HTTP basic auth for the dashboard and its JSON. The
	// health check and the hook's endpoints never use it: the hook has its
	// own per-job token.
	Password string
	// DecisionWait is how long /internal/go holds a request open. Zero means 25 s.
	DecisionWait time.Duration
}

// Handler returns the HTTP handler.
func Handler(src Source, opts Options) http.Handler {
	if opts.DecisionWait == 0 {
		opts.DecisionWait = 25 * time.Second
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.Handle("GET /{$}", guard(opts.Password, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src data:")
		w.Header().Set("X-Frame-Options", "DENY")
		_, _ = w.Write(indexHTML)
	})))
	mux.Handle("GET /api/state", guard(opts.Password, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, src.Snapshot(opts.Version))
	})))
	mux.HandleFunc("POST /internal/started", func(w http.ResponseWriter, r *http.Request) {
		var info hook.RunInfo
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&info); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad JSON"})
			return
		}
		if err := src.Started(bearer(r), info); err != nil {
			writeJobError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"state": "reported"})
	})
	mux.HandleFunc("GET /internal/go", func(w http.ResponseWriter, r *http.Request) {
		answer, err := src.Decision(r.Context(), bearer(r), opts.DecisionWait)
		if err != nil {
			writeJobError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, answer)
	})
	return mux
}

func writeJobError(w http.ResponseWriter, err error) {
	if errors.Is(err, supervisor.ErrUnknownJob) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unknown job token"})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
}

func bearer(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return token
}

func guard(password string, next http.Handler) http.Handler {
	if password == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, given, ok := r.BasicAuth()
		if !ok || subtle.ConstantTimeCompare([]byte(given), []byte(password)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="tukang", charset="UTF-8"`)
			http.Error(w, "password required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
