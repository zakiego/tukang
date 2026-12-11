// Package github is the small slice of the GitHub REST API Tukang uses:
// listing workflow runs and their jobs, creating just-in-time runners and
// deleting runner registrations.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Client calls the GitHub API with one token.
type Client struct {
	base  string
	token string
	http  *http.Client

	mu   sync.Mutex
	rate RateLimit
}

// RateLimit is what the last response said about the token's hourly budget.
type RateLimit struct {
	Limit     int       `json:"limit"`
	Remaining int       `json:"remaining"`
	Reset     time.Time `json:"reset"`
}

// Job is one job of a workflow run.
type Job struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Status     string   `json:"status"`
	Conclusion string   `json:"conclusion"`
	Labels     []string `json:"labels"`
	RunnerName string   `json:"runner_name"`
	HTMLURL    string   `json:"html_url"`
}

// StatusError is a non-2xx answer from GitHub.
type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("github: %d %s", e.Code, e.Message)
}

// IsNotFound reports whether err is a 404 from GitHub.
func IsNotFound(err error) bool {
	var s *StatusError
	return errors.As(err, &s) && s.Code == http.StatusNotFound
}

// New returns a client for base (https://api.github.com, or a GitHub
// Enterprise Server's /api/v3 URL).
func New(base, token string) *Client {
	return &Client{base: base, token: token, http: &http.Client{Timeout: 30 * time.Second}}
}

// Rate returns the rate limit from the latest response.
func (c *Client) Rate() RateLimit {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rate
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "tukang")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	c.recordRate(resp.Header)

	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var msg struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &msg)
		if msg.Message == "" {
			msg.Message = http.StatusText(resp.StatusCode)
		}
		return &StatusError{Code: resp.StatusCode, Message: msg.Message}
	}
	if out == nil || len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

func (c *Client) recordRate(h http.Header) {
	limit, err1 := strconv.Atoi(h.Get("X-RateLimit-Limit"))
	remaining, err2 := strconv.Atoi(h.Get("X-RateLimit-Remaining"))
	reset, err3 := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return
	}
	c.mu.Lock()
	c.rate = RateLimit{Limit: limit, Remaining: remaining, Reset: time.Unix(reset, 0).UTC()}
	c.mu.Unlock()
}

// RunIDs lists the ids of the newest runs in a status: queued, in_progress
// or pending. An empty status lists the newest runs whatever their status
// and keeps the ones that haven't completed.
func (c *Client) RunIDs(ctx context.Context, repo, status string) ([]int64, error) {
	var out struct {
		Runs []struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		} `json:"workflow_runs"`
	}
	q := url.Values{"per_page": {"20"}, "exclude_pull_requests": {"true"}}
	if status != "" {
		q.Set("status", status)
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo+"/actions/runs?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(out.Runs))
	for _, r := range out.Runs {
		if status == "" && r.Status == "completed" {
			continue
		}
		ids = append(ids, r.ID)
	}
	return ids, nil
}

// RunJobs lists the latest attempt's jobs of a run.
func (c *Client) RunJobs(ctx context.Context, repo string, runID int64) ([]Job, error) {
	var out struct {
		Jobs []Job `json:"jobs"`
	}
	path := fmt.Sprintf("/repos/%s/actions/runs/%d/jobs?filter=latest&per_page=100", repo, runID)
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Jobs, nil
}

// RunStatus returns a run's status (queued, in_progress, completed, ...).
func (c *Client) RunStatus(ctx context.Context, repo string, runID int64) (string, error) {
	var out struct {
		Status string `json:"status"`
	}
	err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/actions/runs/%d", repo, runID), nil, &out)
	return out.Status, err
}

// JITRunner is a registered runner that takes one job.
type JITRunner struct {
	ID     int64
	Config string
}

// JITConfig registers a just-in-time runner. GitHub deletes it after its one
// job, so only a runner that never got a job needs DeleteRunner.
func (c *Client) JITConfig(ctx context.Context, repo, name string, group int, labels []string) (JITRunner, error) {
	var out struct {
		Runner struct {
			ID int64 `json:"id"`
		} `json:"runner"`
		Config string `json:"encoded_jit_config"`
	}
	body := map[string]any{"name": name, "runner_group_id": group, "labels": labels, "work_folder": "_work"}
	if err := c.do(ctx, http.MethodPost, "/repos/"+repo+"/actions/runners/generate-jitconfig", body, &out); err != nil {
		return JITRunner{}, err
	}
	if out.Runner.ID == 0 || out.Config == "" {
		return JITRunner{}, errors.New("github: generate-jitconfig returned no runner")
	}
	return JITRunner{ID: out.Runner.ID, Config: out.Config}, nil
}

// DeleteRunner removes a runner registration. A runner that's already gone
// is not an error.
func (c *Client) DeleteRunner(ctx context.Context, repo string, id int64) error {
	if id == 0 {
		return nil
	}
	err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/repos/%s/actions/runners/%d", repo, id), nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// CheckRepo confirms the token can read the repo and manage its runners,
// which is what generate-jitconfig needs.
func (c *Client) CheckRepo(ctx context.Context, repo string) error {
	var info struct {
		Private bool `json:"private"`
	}
	if err := c.do(ctx, http.MethodGet, "/repos/"+repo, nil, &info); err != nil {
		return err
	}
	return c.do(ctx, http.MethodGet, "/repos/"+repo+"/actions/runners?per_page=1", nil, nil)
}

// CountJobs splits a run's jobs into the ones queued for label and the ones
// not completed yet.
func CountJobs(jobs []Job, label string) (queued, open int) {
	for _, j := range jobs {
		if j.Status != "completed" {
			open++
		}
		if j.Status != "queued" {
			continue
		}
		for _, l := range j.Labels {
			if l == label {
				queued++
				break
			}
		}
	}
	return queued, open
}
