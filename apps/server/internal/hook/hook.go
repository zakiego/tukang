// Package hook is the job container's side of Tukang. `tukang job` hands the
// runner its just-in-time config, and `tukang hook` runs as the runner's
// job-started hook: it tells `tukang serve` which job the runner got and
// waits until serve says it may start.
package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"
)

// CredentialsFile holds serve's URL and the job token. `tukang job` writes
// it and the hook deletes it once the job may start, so the job's own steps
// never see the token (a self-hosted runner passes its environment on to
// every step).
const CredentialsFile = "/home/runner/.tukang-hook"

// RunInfo is what the hook reports about the job, read from the GITHUB_*
// variables the runner sets for hooks.
type RunInfo struct {
	RunID    string `json:"run_id"`
	Attempt  string `json:"attempt"`
	Workflow string `json:"workflow"`
	Job      string `json:"job"`
	Ref      string `json:"ref"`
	SHA      string `json:"sha"`
	Actor    string `json:"actor"`
	Event    string `json:"event"`
}

// GoAnswer is serve's answer to "may I start?".
type GoAnswer struct {
	// State is "go", "wait", "refused", or "unknown" when serve restarted
	// and hasn't heard of this job yet.
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

// Exec replaces the process with the runner, taking one job. It moves the
// hook credentials from the environment into CredentialsFile first.
func Exec() error {
	jit := os.Getenv("RUNNER_JITCONFIG")
	if jit == "" {
		return errors.New("RUNNER_JITCONFIG is not set; `tukang job` only runs in a container `tukang serve` started")
	}
	creds := os.Getenv("TUKANG_URL") + "\n" + os.Getenv("TUKANG_JOB_TOKEN") + "\n"
	if err := os.WriteFile(CredentialsFile, []byte(creds), 0o600); err != nil {
		return err
	}
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "RUNNER_JITCONFIG=") || strings.HasPrefix(kv, "TUKANG_URL=") || strings.HasPrefix(kv, "TUKANG_JOB_TOKEN=") {
			continue
		}
		env = append(env, kv)
	}
	if err := os.Chdir("/home/runner"); err != nil {
		return err
	}
	return syscall.Exec("/home/runner/run.sh", []string{"run.sh", "--jitconfig", jit}, env)
}

// Run is the job-started hook. It returns an error (a failed job, with the
// reason in the job log) when serve refuses the job or can't be reached.
func Run(ctx context.Context, out io.Writer, maxWait time.Duration) error {
	data, err := os.ReadFile(CredentialsFile)
	if err != nil {
		return fmt.Errorf("no hook credentials (%w); this runner wasn't started by tukang serve", err)
	}
	parts := strings.SplitN(strings.TrimSpace(string(data)), "\n", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return errors.New("hook credentials are incomplete")
	}
	c := &Client{URL: parts[0], Token: parts[1], HTTP: &http.Client{Timeout: 40 * time.Second}}
	info := RunInfo{
		RunID:    os.Getenv("GITHUB_RUN_ID"),
		Attempt:  os.Getenv("GITHUB_RUN_ATTEMPT"),
		Workflow: os.Getenv("GITHUB_WORKFLOW"),
		Job:      os.Getenv("GITHUB_JOB"),
		Ref:      os.Getenv("GITHUB_REF_NAME"),
		SHA:      os.Getenv("GITHUB_SHA"),
		Actor:    os.Getenv("GITHUB_ACTOR"),
		Event:    os.Getenv("GITHUB_EVENT_NAME"),
	}
	waited, err := c.Wait(ctx, info, maxWait, out)
	if err != nil {
		return err
	}
	_ = os.Remove(CredentialsFile)
	_, _ = fmt.Fprintf(out, "Tukang: starting after %s.\n", waited.Round(time.Second))
	return nil
}

// Client calls serve's internal endpoints for one job.
type Client struct {
	URL   string
	Token string
	HTTP  *http.Client
	// Pause is how long to wait after a failed call. Zero means 2 s.
	Pause time.Duration
}

// Wait reports the job, then asks until serve answers go or refused, or
// maxWait passes. Network errors are retried, because serve may be
// restarting.
func (c *Client) Wait(ctx context.Context, info RunInfo, maxWait time.Duration, out io.Writer) (time.Duration, error) {
	start := time.Now()
	pause := c.Pause
	if pause == 0 {
		pause = 2 * time.Second
	}
	reported, told := false, false
	for {
		if time.Since(start) > maxWait {
			return 0, fmt.Errorf("gave up after %s waiting for tukang serve", maxWait)
		}
		if !reported {
			if err := c.post(ctx, "/internal/started", info); err != nil {
				if err := sleep(ctx, pause); err != nil {
					return 0, err
				}
				continue
			}
			reported = true
		}
		var answer GoAnswer
		if err := c.get(ctx, "/internal/go", &answer); err != nil {
			if err := sleep(ctx, pause); err != nil {
				return 0, err
			}
			continue
		}
		switch answer.State {
		case "go":
			return time.Since(start), nil
		case "refused":
			return 0, fmt.Errorf("tukang refused the job: %s", answer.Reason)
		case "unknown":
			reported = false
		default:
			if !told {
				_, _ = fmt.Fprintln(out, "Tukang: waiting for the gate to open…")
				told = true
			}
		}
	}
}

func (c *Client) post(ctx context.Context, path string, body any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.send(req, nil)
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
	if err != nil {
		return err
	}
	return c.send(req, out)
}

func (c *Client) send(req *http.Request, out any) error {
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tukang serve: %s", resp.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
