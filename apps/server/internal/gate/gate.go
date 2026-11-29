// Package gate runs the optional gate command that decides when a job may
// start. The contract (docs: "Gate"):
//
//   - Tukang starts the command with `sh -c` when a job has been assigned.
//   - The command prints a line `go` on stdout when the job may start, then
//     keeps running. The job holds whatever the command holds (a lock, a
//     slot) for as long as the command lives.
//   - Tukang closes the command's stdin when the job ends, then waits up to
//     10 seconds before it kills the command.
//   - A command that exits before printing `go` refuses the job. Its last
//     stderr line is the reason the job log shows.
package gate

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Refused is returned when the command exits or times out before `go`.
type Refused struct{ Reason string }

func (r *Refused) Error() string { return "gate refused the job: " + r.Reason }

// Held is an open gate. Release it when the job ends.
type Held struct {
	cmd   *exec.Cmd
	stdin io.Closer
	done  chan struct{}
	once  sync.Once
}

// Done is closed when the gate command exits, so a caller can notice a gate
// that dies in the middle of a job.
func (h *Held) Done() <-chan struct{} {
	if h == nil {
		return nil
	}
	return h.done
}

// Release closes stdin and waits for the command, killing it after 10 s.
func (h *Held) Release() {
	if h == nil {
		return
	}
	h.once.Do(func() {
		_ = h.stdin.Close()
		select {
		case <-h.done:
		case <-time.After(10 * time.Second):
			killGroup(h.cmd)
			<-h.done
		}
	})
}

// Open runs command and waits up to wait for it to print `go`. An empty
// command opens at once. env is added to the command's environment.
func Open(ctx context.Context, command string, wait time.Duration, env []string) (*Held, error) {
	if strings.TrimSpace(command) == "" {
		return nil, nil
	}
	cmd := exec.Command("sh", "-c", command)
	cmd.Env = append(os.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr := &tail{max: 4096}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("gate: start: %w", err)
	}

	held := &Held{cmd: cmd, stdin: stdin, done: make(chan struct{})}
	opened := make(chan struct{})
	go func() {
		scanner := bufio.NewScanner(stdout)
		signalled := false
		for scanner.Scan() {
			if !signalled && strings.TrimSpace(scanner.Text()) == "go" {
				signalled = true
				close(opened)
			}
		}
		_ = cmd.Wait()
		close(held.done)
	}()

	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-opened:
		return held, nil
	case <-held.done:
		reason := stderr.lastLine()
		if reason == "" {
			reason = fmt.Sprintf("the gate command exited (%s) without printing go", cmd.ProcessState)
		}
		return nil, &Refused{Reason: reason}
	case <-timer.C:
		killGroup(cmd)
		<-held.done
		return nil, &Refused{Reason: fmt.Sprintf("the gate didn't open within %s", wait)}
	case <-ctx.Done():
		killGroup(cmd)
		<-held.done
		return nil, ctx.Err()
	}
}

// IsRefused reports whether err is a refusal rather than a broken gate.
func IsRefused(err error) bool {
	var r *Refused
	return errors.As(err, &r)
}

// killGroup kills the command and anything it started (an ssh child, say).
func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// tail keeps the last max bytes written to it.
type tail struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = t.buf[len(t.buf)-t.max:]
	}
	return len(p), nil
}

func (t *tail) lastLine() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := bytes.Split(bytes.TrimSpace(t.buf), []byte("\n"))
	return strings.TrimSpace(string(lines[len(lines)-1]))
}
