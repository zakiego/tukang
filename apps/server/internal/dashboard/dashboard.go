// Package dashboard serves Tukang's HTTP endpoints: the read-only dashboard
// and its JSON, the login page, the health check, and the two internal
// endpoints the job hook calls.
package dashboard

import (
	"bytes"
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/zakiego/tukang/apps/server/internal/hook"
	"github.com/zakiego/tukang/apps/server/internal/supervisor"
)

//go:embed index.html
var indexHTML []byte

//go:embed login.html
var loginHTML string

var loginPage = template.Must(template.New("login").Parse(loginHTML))

const pageCSP = "default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src data:; form-action 'self'; frame-ancestors 'none'"

// Source is the part of the supervisor the handlers use.
type Source interface {
	Snapshot(version string) supervisor.Snapshot
	Started(token string, info hook.RunInfo) error
	Decision(ctx context.Context, token string, wait time.Duration) (hook.GoAnswer, error)
}

// Options configure the handler.
type Options struct {
	Version string
	// Password puts the dashboard and its JSON behind a login page. Scripts
	// can send it with HTTP basic auth instead. The health check and the
	// hook's endpoints never use it: the hook has its own per-job token.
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
	a := newAuth(opts.Password)
	index := indexHTML
	if a != nil {
		// Shows the sign-out button.
		index = bytes.Replace(indexHTML, []byte(`<body>`), []byte(`<body data-auth="1">`), 1)
	}
	mux.Handle("GET /{$}", a.page(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", pageCSP)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(index)
	})))
	mux.Handle("GET /api/state", a.api(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, src.Snapshot(opts.Version))
	})))
	mux.HandleFunc("GET /login", a.showLogin)
	mux.HandleFunc("POST /login", a.login)
	mux.HandleFunc("POST /logout", a.logout)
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

// auth is the dashboard's login. A nil *auth means no password is set, and
// every method lets requests through.
type auth struct {
	password string
	sessions *sessions
	limiter  *limiter
	// pause slows each wrong password down. Tests set it to zero.
	pause time.Duration
}

func newAuth(password string) *auth {
	if password == "" {
		return nil
	}
	return &auth{password: password, sessions: newSessions(password), limiter: &limiter{now: time.Now}, pause: failureLatency}
}

func (a *auth) signedIn(r *http.Request) bool {
	if a == nil {
		return true
	}
	if c, err := r.Cookie(cookieName); err == nil && a.sessions.valid(c.Value) {
		return true
	}
	// Scripts and curl can still send the password with basic auth.
	if _, given, ok := r.BasicAuth(); ok && a.check(given) {
		return true
	}
	return false
}

func (a *auth) check(given string) bool {
	return subtle.ConstantTimeCompare([]byte(given), []byte(a.password)) == 1
}

// page sends a visitor who isn't signed in to the login page.
func (a *auth) page(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.signedIn(r) {
			http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// api answers 401 instead of redirecting, so the dashboard's fetch can tell.
func (a *auth) api(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.signedIn(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sign in at /login"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

type loginView struct {
	Next  string
	Error string
}

func (a *auth) render(w http.ResponseWriter, code int, v loginView) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", pageCSP)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = loginPage.Execute(w, v)
}

func (a *auth) showLogin(w http.ResponseWriter, r *http.Request) {
	next := safeNext(r.URL.Query().Get("next"))
	if a.signedIn(r) {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	a.render(w, http.StatusOK, loginView{Next: next})
}

func (a *auth) login(w http.ResponseWriter, r *http.Request) {
	if a == nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	next := safeNext(r.PostFormValue("next"))
	if wait := a.limiter.blocked(); wait > 0 {
		seconds := int(wait.Seconds()) + 1
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		a.render(w, http.StatusTooManyRequests, loginView{Next: next, Error: "Too many wrong passwords. Try again in " + strconv.Itoa((seconds+59)/60) + " min."})
		return
	}
	if !a.check(r.PostFormValue("password")) {
		a.limiter.fail()
		time.Sleep(a.pause)
		a.render(w, http.StatusUnauthorized, loginView{Next: next, Error: "Wrong password."})
		return
	}
	http.SetCookie(w, a.sessions.cookie(r, r.PostFormValue("remember") != ""))
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (a *auth) logout(w http.ResponseWriter, r *http.Request) {
	if a == nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	http.SetCookie(w, clearCookie(r))
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// safeNext keeps the redirect after login on this site: a path that starts
// with one slash, nothing else.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") || strings.HasPrefix(next, "/login") {
		return "/"
	}
	return next
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
