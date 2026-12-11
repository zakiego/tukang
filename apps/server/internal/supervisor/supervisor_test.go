package supervisor

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zakiego/tukang/apps/server/internal/config"
	"github.com/zakiego/tukang/apps/server/internal/docker"
	"github.com/zakiego/tukang/apps/server/internal/github"
	"github.com/zakiego/tukang/apps/server/internal/hook"
)

// fakeGitHub has one run (100) with one job for the tukang label.
type fakeGitHub struct {
	mu        sync.Mutex
	jobStatus string // queued, in_progress, completed
	// hidden leaves run 100 out of the status=queued filter while the run
	// itself still says queued, as GitHub sometimes does
	hidden     bool
	runnerName string
	deleted    []string
}

func (f *fakeGitHub) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/acme/web/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		status := r.URL.Query().Get("status")
		if status == "queued" && f.jobStatus == "queued" && !f.hidden {
			_, _ = w.Write([]byte(`{"workflow_runs":[{"id":100,"status":"queued"}]}`))
			return
		}
		if status == "" {
			_ = json.NewEncoder(w).Encode(map[string]any{"workflow_runs": []any{map[string]any{"id": 100, "status": f.jobStatus}, map[string]any{"id": 99, "status": "completed"}}})
			return
		}
		_, _ = w.Write([]byte(`{"workflow_runs":[]}`))
	})
	mux.HandleFunc("GET /repos/acme/web/actions/runs/100/jobs", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		job := map[string]any{"id": 1, "name": "test", "status": f.jobStatus, "labels": []string{"self-hosted", "tukang"}, "html_url": "https://example.test/job/1"}
		if f.jobStatus != "queued" {
			job["runner_name"] = f.runnerName
		}
		if f.jobStatus == "completed" {
			job["conclusion"] = "success"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jobs": []any{job}})
	})
	mux.HandleFunc("GET /repos/acme/web/actions/runs/100", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]string{"status": f.jobStatus})
	})
	mux.HandleFunc("POST /repos/acme/web/actions/runners/generate-jitconfig", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.runnerName = body.Name
		f.mu.Unlock()
		_, _ = w.Write([]byte(`{"runner":{"id":7},"encoded_jit_config":"jit"}`))
	})
	mux.HandleFunc("DELETE /repos/acme/web/actions/runners/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.deleted = append(f.deleted, r.PathValue("id"))
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected GitHub call %s %s", r.Method, r.URL)
		http.NotFound(w, r)
	})
	return mux
}

// fakeDocker runs one container at a time; exit() makes it stop.
type fakeDocker struct {
	mu      sync.Mutex
	env     []string
	labels  map[string]string
	running bool
	exited  chan struct{}
	removed int
}

func (f *fakeDocker) exit() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running {
		f.running = false
		close(f.exited)
	}
}

func (f *fakeDocker) token() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, kv := range f.env {
		if v, ok := strings.CutPrefix(kv, "TUKANG_JOB_TOKEN="); ok {
			return v
		}
	}
	return ""
}

func (f *fakeDocker) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_ping", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("OK")) })
	mux.HandleFunc("POST /containers/create", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Env    []string
			Labels map[string]string
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.env, f.labels = body.Env, body.Labels
		f.mu.Unlock()
		_, _ = w.Write([]byte(`{"Id":"c1"}`))
	})
	mux.HandleFunc("POST /containers/{id}/start", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		f.running, f.exited = true, make(chan struct{})
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /containers/{id}/wait", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		ch := f.exited
		f.mu.Unlock()
		if ch != nil {
			<-ch
		}
		_, _ = w.Write([]byte(`{"StatusCode":0}`))
	})
	mux.HandleFunc("POST /containers/{id}/stop", func(w http.ResponseWriter, _ *http.Request) {
		f.exit()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /containers/{id}/json", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != "c1" {
			http.Error(w, `{"message":"No such container"}`, http.StatusNotFound)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"Id": "c1", "State": map[string]any{"Running": f.running, "ExitCode": 0}})
	})
	mux.HandleFunc("DELETE /containers/{id}", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		f.removed++
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /containers/json", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	mux.HandleFunc("GET /containers/{id}/stats", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"memory_stats":{"usage":104857600,"stats":{}}}`))
	})
	return mux
}

func unixServer(t *testing.T, h http.Handler) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "tk")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "d.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(h)
	srv.Listener = ln
	srv.Start()
	t.Cleanup(func() { srv.Close(); _ = os.RemoveAll(dir) })
	return path
}

func setup(t *testing.T, gateCmd string, tweak ...func(*config.Config)) (*Supervisor, *fakeGitHub, *fakeDocker, context.CancelFunc, chan error) {
	t.Helper()
	return setupWith(t, &fakeGitHub{jobStatus: "queued"}, gateCmd, tweak...)
}

func setupWith(t *testing.T, gh *fakeGitHub, gateCmd string, tweak ...func(*config.Config)) (*Supervisor, *fakeGitHub, *fakeDocker, context.CancelFunc, chan error) {
	t.Helper()
	ghSrv := httptest.NewServer(gh.handler(t))
	t.Cleanup(ghSrv.Close)
	dk := &fakeDocker{}
	sock := unixServer(t, dk.handler())

	cfg := config.Config{
		Repos:        []config.Repo{{FullName: "acme/web", Short: "web"}},
		Label:        "tukang",
		Image:        "tukang:test",
		AdvertiseURL: "http://serve.test:8080",
		DataDir:      t.TempDir(),
		Poll:         20 * time.Millisecond,
		SweepEvery:   10,
		IdleTimeout:  time.Minute,
		Cooldown:     10 * time.Millisecond,
		MaxJobs:      2,
		ToolCache:    "tukang_toolcache",
		RunnerGroup:  1,
		Gate:         gateCmd,
		GateWait:     5 * time.Second,
	}
	for _, f := range tweak {
		f(&cfg)
	}
	sup := New(cfg, github.New(ghSrv.URL, "t"), docker.New(sock), slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- sup.Run(ctx) }()
	return sup, gh, dk, cancel, done
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestJobRunsThroughTheGate(t *testing.T) {
	sup, gh, dk, cancel, done := setup(t, `echo go; cat >/dev/null`)
	defer stop(t, cancel, done)

	eventually(t, "the job container", func() bool { return dk.token() != "" })
	dk.mu.Lock()
	if dk.labels[labelRepo] != "acme/web" || dk.labels[labelRunnerID] != "7" {
		t.Errorf("labels = %v", dk.labels)
	}
	if !slicesContains(dk.env, "RUNNER_JITCONFIG=jit") || !slicesContains(dk.env, "TUKANG_URL=http://serve.test:8080") {
		t.Errorf("env = %v", dk.env)
	}
	dk.mu.Unlock()

	if _, err := sup.Decision(context.Background(), "wrong", time.Millisecond); err != ErrUnknownJob {
		t.Fatalf("wrong token: %v", err)
	}
	answer, _ := sup.Decision(context.Background(), dk.token(), time.Millisecond)
	if answer.State != "unknown" {
		t.Fatalf("before the hook reports, answer = %+v, want unknown", answer)
	}

	gh.mu.Lock()
	gh.jobStatus = "in_progress"
	gh.mu.Unlock()
	if err := sup.Started(dk.token(), hook.RunInfo{RunID: "100", Workflow: "CI", Job: "test"}); err != nil {
		t.Fatal(err)
	}
	answer, err := sup.Decision(context.Background(), dk.token(), 5*time.Second)
	if err != nil || answer.State != "go" {
		t.Fatalf("answer = %+v, %v; want go", answer, err)
	}
	snap := sup.Snapshot("test")
	if len(snap.Repos) != 1 || snap.Repos[0].Slot == nil || snap.Repos[0].Slot.State != StateRunning {
		t.Fatalf("snapshot repos = %+v", snap.Repos)
	}

	gh.mu.Lock()
	gh.jobStatus = "completed"
	gh.mu.Unlock()
	dk.exit()
	eventually(t, "the history record", func() bool { return len(sup.Snapshot("test").History) == 1 })
	rec := sup.Snapshot("test").History[0]
	if rec.Outcome != "done" || rec.Conclusion != "success" || rec.JobURL != "https://example.test/job/1" {
		t.Fatalf("record = %+v", rec)
	}
	gh.mu.Lock()
	if len(gh.deleted) != 0 {
		t.Errorf("deleted runners %v; a runner that took its job deletes itself", gh.deleted)
	}
	gh.mu.Unlock()
	eventually(t, "the slot to clear", func() bool { return !sup.busy("web") })

	// The history survives a restart.
	data, err := os.ReadFile(filepath.Join(sup.cfg.DataDir, "state.json"))
	if err != nil || !strings.Contains(string(data), `"conclusion": "success"`) {
		t.Fatalf("state.json = %s, %v", data, err)
	}
}

// GitHub's status=queued filter sometimes leaves out a run that is queued.
// The sweep's unfiltered read still finds it, so the job gets a runner.
func TestSweepFindsAQueuedRunTheFilterMisses(t *testing.T) {
	sup, gh, dk, cancel, done := setupWith(t, &fakeGitHub{jobStatus: "queued", hidden: true}, `echo go; cat >/dev/null`)
	defer stop(t, cancel, done)
	eventually(t, "a runner for the hidden run", func() bool { return dk.token() != "" })

	// let the job finish, so serve can stop cleanly
	gh.mu.Lock()
	gh.jobStatus = "completed"
	gh.mu.Unlock()
	dk.exit()
	eventually(t, "the slot to clear", func() bool { return !sup.busy("web") })
}

func TestGateRefusalReachesTheHook(t *testing.T) {
	sup, gh, dk, cancel, done := setup(t, `echo "disk is full" >&2; exit 1`)
	defer stop(t, cancel, done)

	eventually(t, "the job container", func() bool { return dk.token() != "" })
	gh.mu.Lock()
	gh.jobStatus = "in_progress"
	gh.mu.Unlock()
	if err := sup.Started(dk.token(), hook.RunInfo{RunID: "100"}); err != nil {
		t.Fatal(err)
	}
	answer, _ := sup.Decision(context.Background(), dk.token(), 5*time.Second)
	if answer.State != "refused" || answer.Reason != "disk is full" {
		t.Fatalf("answer = %+v", answer)
	}
	dk.exit()
	eventually(t, "the history record", func() bool { return len(sup.Snapshot("test").History) == 1 })
	if rec := sup.Snapshot("test").History[0]; rec.Outcome != "refused" || rec.Reason != "disk is full" {
		t.Fatalf("record = %+v", rec)
	}
}

func TestIdleRunnerIsRemovedAndUnregistered(t *testing.T) {
	sup, gh, dk, cancel, done := setup(t, "", func(c *config.Config) { c.IdleTimeout = 100 * time.Millisecond })
	defer stop(t, cancel, done)

	eventually(t, "the job container", func() bool { return dk.token() != "" })
	gh.mu.Lock()
	gh.jobStatus = "completed" // cancelled before the runner got it
	gh.mu.Unlock()
	eventually(t, "the idle record", func() bool { return len(sup.Snapshot("test").History) == 1 })
	if rec := sup.Snapshot("test").History[0]; rec.Outcome != "idle" {
		t.Fatalf("record = %+v", rec)
	}
	gh.mu.Lock()
	defer gh.mu.Unlock()
	if len(gh.deleted) != 1 || gh.deleted[0] != "7" {
		t.Fatalf("deleted = %v, want runner 7", gh.deleted)
	}
}

// stop ends Run and fails the test if it returned an error.
func stop(t *testing.T, cancel context.CancelFunc, done chan error) {
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func slicesContains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
