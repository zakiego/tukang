package docker

import (
	"context"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func frame(stream byte, s string) []byte {
	h := make([]byte, 8)
	h[0] = stream
	binary.BigEndian.PutUint32(h[4:], uint32(len(s)))
	return append(h, s...)
}

func TestDemux(t *testing.T) {
	data := append(frame(1, "out line\n"), frame(2, "err line\n")...)
	if got := Demux(data); got != "out line\nerr line\n" {
		t.Fatalf("got %q", got)
	}
	if got := Demux([]byte("plain text")); got != "plain text" {
		t.Fatalf("unframed: got %q", got)
	}
}

// socketServer serves handler on a Unix socket, the way dockerd does.
func socketServer(t *testing.T, handler http.Handler) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "dk")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "d.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(handler)
	srv.Listener = ln
	srv.Start()
	t.Cleanup(func() { srv.Close(); _ = os.RemoveAll(dir) })
	return path
}

func TestClientOverSocket(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_ping", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("OK")) })
	mux.HandleFunc("GET /containers/{id}/stats", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"memory_stats":{"usage":3000,"stats":{"inactive_file":1000}}}`))
	})
	mux.HandleFunc("DELETE /containers/{id}", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"No such container"}`, http.StatusNotFound)
	})
	mux.HandleFunc("GET /containers/{id}/json", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"No such container"}`, http.StatusNotFound)
	})
	c := New(socketServer(t, mux))
	ctx := context.Background()

	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	usage, err := c.MemoryUsage(ctx, "abc")
	if err != nil || usage != 2000 {
		t.Fatalf("usage = %d, %v; want 2000", usage, err)
	}
	if err := c.Remove(ctx, "gone"); err != nil {
		t.Fatalf("removing a missing container: %v", err)
	}
	if _, err := c.Inspect(ctx, "gone"); !IsNotFound(err) {
		t.Fatalf("inspect: %v, want not found", err)
	}
}
