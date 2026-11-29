package hook

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWaitRetriesThenGoes(t *testing.T) {
	var calls, reports atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/internal/started":
			reports.Add(1)
			_, _ = w.Write([]byte(`{"state":"reported"}`))
		case "/internal/go":
			n := calls.Add(1)
			switch {
			case n == 1:
				w.WriteHeader(http.StatusBadGateway) // serve restarting
			case n == 2:
				_, _ = w.Write([]byte(`{"state":"unknown"}`)) // forgot us: report again
			case n < 5:
				_, _ = w.Write([]byte(`{"state":"wait"}`))
			default:
				_, _ = w.Write([]byte(`{"state":"go"}`))
			}
		}
	}))
	defer srv.Close()

	c := &Client{URL: srv.URL, Token: "tok", HTTP: srv.Client(), Pause: time.Millisecond}
	var out strings.Builder
	if _, err := c.Wait(context.Background(), RunInfo{RunID: "1"}, time.Minute, &out); err != nil {
		t.Fatal(err)
	}
	if reports.Load() != 2 {
		t.Fatalf("reported %d times, want 2", reports.Load())
	}
	if !strings.Contains(out.String(), "waiting for the gate") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestWaitStopsOnRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/internal/go" {
			_, _ = w.Write([]byte(`{"state":"refused","reason":"only 3 GB free"}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := &Client{URL: srv.URL, Token: "tok", HTTP: srv.Client()}
	_, err := c.Wait(context.Background(), RunInfo{}, time.Minute, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "only 3 GB free") {
		t.Fatalf("err = %v", err)
	}
}

func TestWaitGivesUp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	c := &Client{URL: srv.URL, Token: "tok", HTTP: srv.Client(), Pause: 5 * time.Millisecond}
	_, err := c.Wait(context.Background(), RunInfo{}, 50*time.Millisecond, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "gave up") {
		t.Fatalf("err = %v", err)
	}
}
