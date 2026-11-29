// Package docker talks to the Docker Engine API over its Unix socket. It
// covers only what Tukang needs: create, start, wait for, stop and remove
// job containers, read their logs and memory, and find the container Tukang
// itself runs in.
package docker

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client is a Docker Engine API client bound to one socket.
type Client struct {
	http *http.Client
}

// New returns a client for the socket at path.
func New(path string) *Client {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", path)
		},
	}
	return &Client{http: &http.Client{Transport: transport}}
}

// StatusError is a non-2xx answer from the Docker daemon.
type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string { return fmt.Sprintf("docker: %d %s", e.Code, e.Message) }

// IsNotFound reports whether err is a 404 from the daemon.
func IsNotFound(err error) bool {
	var s *StatusError
	return errors.As(err, &s) && s.Code == http.StatusNotFound
}

func (c *Client) request(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	// The host part is ignored: the transport always dials the socket.
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusNotModified {
		defer func() { _ = resp.Body.Close() }()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		var msg struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &msg)
		if msg.Message == "" {
			msg.Message = strings.TrimSpace(string(data))
		}
		return nil, &StatusError{Code: resp.StatusCode, Message: msg.Message}
	}
	return resp, nil
}

func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	resp, err := c.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// Ping checks that the daemon answers.
func (c *Client) Ping(ctx context.Context) error {
	return c.call(ctx, http.MethodGet, "/_ping", nil, nil)
}

// Spec is what Create needs to start a job container.
type Spec struct {
	Name    string
	Image   string
	User    string
	Cmd     []string
	Env     []string
	Labels  map[string]string
	Memory  int64
	CPUs    float64
	Binds   []string
	Network string
}

// Create creates a container and returns its id. It doesn't start it.
func (c *Client) Create(ctx context.Context, s Spec) (string, error) {
	host := map[string]any{
		"Binds": s.Binds,
		"LogConfig": map[string]any{
			"Type":   "json-file",
			"Config": map[string]string{"max-size": "10m", "max-file": "2"},
		},
	}
	if s.Memory > 0 {
		host["Memory"] = s.Memory
		host["MemorySwap"] = s.Memory
	}
	if s.CPUs > 0 {
		host["NanoCpus"] = int64(s.CPUs * 1e9)
	}
	if s.Network != "" {
		host["NetworkMode"] = s.Network
	}
	body := map[string]any{
		"Image":      s.Image,
		"User":       s.User,
		"Cmd":        s.Cmd,
		"Env":        s.Env,
		"Labels":     s.Labels,
		"HostConfig": host,
	}
	var out struct {
		ID string `json:"Id"`
	}
	err := c.call(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(s.Name), body, &out)
	return out.ID, err
}

// Start starts a created container.
func (c *Client) Start(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodPost, "/containers/"+id+"/start", nil, nil)
}

// Container is the part of `docker inspect` Tukang reads.
type Container struct {
	ID     string `json:"Id"`
	Name   string `json:"Name"`
	Image  string `json:"Image"`
	Config struct {
		Image  string            `json:"Image"`
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
	State struct {
		Running  bool   `json:"Running"`
		ExitCode int    `json:"ExitCode"`
		OOMKill  bool   `json:"OOMKilled"`
		Started  string `json:"StartedAt"`
		Status   string `json:"Status"`
		Finished string `json:"FinishedAt"`
	} `json:"State"`
	NetworkSettings struct {
		Networks map[string]struct {
			IPAddress string `json:"IPAddress"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
}

// Inspect returns a container's details.
func (c *Client) Inspect(ctx context.Context, id string) (Container, error) {
	var out Container
	err := c.call(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &out)
	return out, err
}

// Wait blocks until the container stops and returns its exit code.
func (c *Client) Wait(ctx context.Context, id string) (int, error) {
	var out struct {
		StatusCode int `json:"StatusCode"`
	}
	err := c.call(ctx, http.MethodPost, "/containers/"+id+"/wait", nil, &out)
	return out.StatusCode, err
}

// Stop asks the container to stop and kills it after grace.
func (c *Client) Stop(ctx context.Context, id string, grace time.Duration) error {
	err := c.call(ctx, http.MethodPost, fmt.Sprintf("/containers/%s/stop?t=%d", id, int(grace.Seconds())), nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// Remove force-removes a container. A container that's already gone is not
// an error.
func (c *Client) Remove(ctx context.Context, id string) error {
	err := c.call(ctx, http.MethodDelete, "/containers/"+id+"?force=true", nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// Summary is one row of `docker ps -a`.
type Summary struct {
	ID     string            `json:"Id"`
	Names  []string          `json:"Names"`
	State  string            `json:"State"`
	Labels map[string]string `json:"Labels"`
}

// List returns every container, running or not, that has the label.
func (c *Client) List(ctx context.Context, label string) ([]Summary, error) {
	filters, _ := json.Marshal(map[string][]string{"label": {label}})
	var out []Summary
	err := c.call(ctx, http.MethodGet, "/containers/json?all=1&filters="+url.QueryEscape(string(filters)), nil, &out)
	return out, err
}

// MemoryUsage returns the container's memory use in bytes, counted the way
// `docker stats` counts it (usage minus the inactive file cache).
func (c *Client) MemoryUsage(ctx context.Context, id string) (uint64, error) {
	var out struct {
		Memory struct {
			Usage uint64            `json:"usage"`
			Stats map[string]uint64 `json:"stats"`
		} `json:"memory_stats"`
	}
	if err := c.call(ctx, http.MethodGet, "/containers/"+id+"/stats?stream=false&one-shot=true", nil, &out); err != nil {
		return 0, err
	}
	usage := out.Memory.Usage
	cache := out.Memory.Stats["inactive_file"]
	if cache == 0 {
		cache = out.Memory.Stats["total_inactive_file"]
	}
	if cache < usage {
		usage -= cache
	}
	return usage, nil
}

// Logs returns the last lines of a container's stdout and stderr.
func (c *Client) Logs(ctx context.Context, id string, lines int) (string, error) {
	resp, err := c.request(ctx, http.MethodGet, fmt.Sprintf("/containers/%s/logs?stdout=1&stderr=1&tail=%d", id, lines), nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	return Demux(data), nil
}

// Demux strips the 8-byte frame headers Docker puts in front of each chunk of
// a non-TTY container's log stream. Input that isn't framed comes back as is.
func Demux(data []byte) string {
	var out strings.Builder
	for len(data) > 0 {
		if len(data) < 8 || data[0] > 2 || data[1] != 0 || data[2] != 0 || data[3] != 0 {
			out.Write(data)
			break
		}
		size := int(binary.BigEndian.Uint32(data[4:8]))
		data = data[8:]
		if size > len(data) {
			size = len(data)
		}
		out.Write(data[:size])
		data = data[size:]
	}
	return out.String()
}
