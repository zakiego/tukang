// Package supervisor is `tukang serve`: it polls GitHub for jobs queued for
// Tukang's label, starts one just-in-time runner container per job, holds
// the optional gate while the job runs, and keeps the state the dashboard
// shows.
//
// One job's life (README.md, "How it works"):
//
//	queued on GitHub -> starting (register a JIT runner, start the container)
//	  -> waiting-for-job (the runner is up, GitHub hasn't assigned it yet)
//	  -> waiting-for-gate (the hook reported the job; the gate command runs)
//	  -> running (the gate printed go)
//	  -> cooldown (container removed; the repo waits before its next poll,
//	     because the jobs API can still say "queued" for a job that just ended)
package supervisor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zakiego/tukang/apps/server/internal/config"
	"github.com/zakiego/tukang/apps/server/internal/docker"
	"github.com/zakiego/tukang/apps/server/internal/gate"
	"github.com/zakiego/tukang/apps/server/internal/github"
	"github.com/zakiego/tukang/apps/server/internal/hook"
)

// State is where a job is in its life. See the package comment.
type State string

const (
	StateStarting State = "starting"
	StateIdle     State = "waiting-for-job"
	StateGated    State = "waiting-for-gate"
	StateRunning  State = "running"
	StateCooldown State = "cooldown"
)

const (
	labelRole       = "tukang.role"
	labelRepo       = "tukang.repo"
	labelShort      = "tukang.short"
	labelRunnerID   = "tukang.runner_id"
	labelRunnerName = "tukang.runner_name"
	labelToken      = "tukang.token"
	labelCreated    = "tukang.created"

	historySize = 100
	eventsSize  = 300
	// errorPause keeps a repo busy after a failed start, so a broken token
	// or image doesn't turn into a request every poll.
	errorPause = time.Minute
)

// ErrUnknownJob is returned for a hook token no slot holds.
var ErrUnknownJob = errors.New("unknown job token")

// Slot is one repo's current runner. A repo has at most one.
type Slot struct {
	Repo        config.Repo
	ContainerID string
	RunnerID    int64
	RunnerName  string
	token       string

	State      State
	Since      time.Time
	Created    time.Time
	Assigned   time.Time
	Opened     time.Time
	Run        *hook.RunInfo
	Memory     uint64
	PeakMemory uint64

	assigned   chan struct{}
	assignOnce sync.Once
	decided    chan struct{}
	refusal    string
}

func newSlot(repo config.Repo) *Slot {
	now := time.Now()
	return &Slot{Repo: repo, State: StateStarting, Since: now, Created: now, assigned: make(chan struct{}), decided: make(chan struct{})}
}

// Record is one finished job, newest first in the history.
type Record struct {
	Repo       string    `json:"repo"`
	RunnerName string    `json:"runner_name"`
	RunID      string    `json:"run_id,omitempty"`
	Workflow   string    `json:"workflow,omitempty"`
	Job        string    `json:"job,omitempty"`
	Ref        string    `json:"ref,omitempty"`
	SHA        string    `json:"sha,omitempty"`
	JobURL     string    `json:"job_url,omitempty"`
	Conclusion string    `json:"conclusion,omitempty"`
	Outcome    string    `json:"outcome"`
	Reason     string    `json:"reason,omitempty"`
	ExitCode   int       `json:"exit_code"`
	OOMKilled  bool      `json:"oom_killed,omitempty"`
	PeakMemory uint64    `json:"peak_memory,omitempty"`
	Created    time.Time `json:"created"`
	Assigned   time.Time `json:"assigned,omitzero"`
	Opened     time.Time `json:"opened,omitzero"`
	Ended      time.Time `json:"ended"`
}

// Event is one line of the dashboard's activity log.
type Event struct {
	Time    time.Time `json:"time"`
	Repo    string    `json:"repo,omitempty"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

type repoStatus struct {
	LastPoll  time.Time
	LastError string
}

// Supervisor runs `tukang serve`.
type Supervisor struct {
	cfg config.Config
	gh  *github.Client
	dk  *docker.Client
	log *slog.Logger

	image     string
	network   string
	advertise string
	startedAt time.Time

	mu         sync.Mutex
	repos      []config.Repo
	slots      map[string]*Slot
	candidates map[string]map[int64]bool
	status     map[string]*repoStatus
	history    []Record
	events     []Event
	throttle   map[string]time.Time
	freeBytes  uint64
	wg         sync.WaitGroup
}

// New returns a supervisor. Run starts it.
func New(cfg config.Config, gh *github.Client, dk *docker.Client, log *slog.Logger) *Supervisor {
	return &Supervisor{
		cfg:        cfg,
		gh:         gh,
		dk:         dk,
		log:        log,
		startedAt:  time.Now(),
		slots:      map[string]*Slot{},
		candidates: map[string]map[int64]bool{},
		status:     map[string]*repoStatus{},
		throttle:   map[string]time.Time{},
	}
}

// Run polls until ctx is done. Job containers keep running after it
// returns; the next Run picks them up again.
func (s *Supervisor) Run(ctx context.Context) error {
	for {
		err := s.dk.Ping(ctx)
		if err == nil {
			break
		}
		s.event("", "warn", "waiting for the Docker daemon: "+err.Error())
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(10 * time.Second):
		}
	}
	if err := s.discover(ctx); err != nil {
		return err
	}
	if err := os.MkdirAll(s.cfg.DataDir, 0o755); err != nil {
		return err
	}
	s.load()
	s.recover(ctx)
	s.event("", "info", fmt.Sprintf("polling every %s for jobs labelled %q", s.cfg.Poll, s.cfg.Label))

	tick := 0
	for {
		s.pollAll(ctx, tick%s.cfg.SweepEvery == 0)
		s.sample(ctx)
		tick++
		select {
		case <-ctx.Done():
			s.wg.Wait()
			s.save()
			return nil
		case <-time.After(s.cfg.Poll):
		}
	}
}

// discover finds the image and network job containers use, and the URL
// their hook calls back on, from the container serve runs in.
func (s *Supervisor) discover(ctx context.Context) error {
	s.image, s.network, s.advertise = s.cfg.Image, s.cfg.Network, s.cfg.AdvertiseURL
	if s.image != "" && s.advertise != "" {
		return nil
	}
	hostname, _ := os.Hostname()
	self, err := s.dk.Inspect(ctx, hostname)
	if err != nil {
		return fmt.Errorf("not running in a container this Docker daemon knows (%w); set TUKANG_IMAGE and TUKANG_ADVERTISE_URL", err)
	}
	if s.image == "" {
		// The image id, not the tag: jobs run exactly the build serve runs,
		// even after the tag moves to a newer one.
		s.image = self.Image
	}
	var ip string
	for name, n := range self.NetworkSettings.Networks {
		if s.network == "" || s.network == name {
			s.network, ip = name, n.IPAddress
			break
		}
	}
	if s.advertise == "" {
		if ip == "" {
			return errors.New("serve's container has no IP address on a Docker network; set TUKANG_ADVERTISE_URL")
		}
		_, port, err := net.SplitHostPort(s.cfg.Listen)
		if err != nil {
			return fmt.Errorf("TUKANG_LISTEN %q: %w", s.cfg.Listen, err)
		}
		s.advertise = "http://" + net.JoinHostPort(ip, port)
	}
	return nil
}

func (s *Supervisor) pollAll(ctx context.Context, sweep bool) {
	repos, err := s.cfg.AllRepos()
	if err != nil {
		s.throttled("repos", "", "warn", "reading the repo list: "+err.Error())
		if repos == nil {
			return
		}
	}
	s.mu.Lock()
	s.repos = repos
	s.mu.Unlock()

	if s.cfg.MinFreeGiB > 0 {
		if free, err := freeBytes(s.cfg.DiskPath); err == nil {
			s.mu.Lock()
			s.freeBytes = free
			s.mu.Unlock()
		}
	}
	for _, repo := range repos {
		if ctx.Err() != nil {
			return
		}
		s.pollRepo(ctx, repo, sweep)
	}
}

// pollRepo looks for a job queued for the label in one repo. The candidate
// set holds run ids that may still get such a job: every run seen queued,
// plus, on a sweep, every run in progress or pending. A run leaves the set
// when it completes. Runs that move on to a later job (needs:) stay
// in_progress, which the queued filter alone would miss; the sweep catches
// runs whose first job went elsewhere before Tukang saw them queued, and
// runs that waited on a concurrency group (they keep the status pending).
// The sweep also reads the newest runs with no status filter: GitHub's
// status=queued filter can leave out a run whose own status is queued (seen
// on a rerun and on a run queued behind another), and such a run would
// otherwise wait forever.
func (s *Supervisor) pollRepo(ctx context.Context, repo config.Repo, sweep bool) {
	if s.busy(repo.Short) {
		return
	}
	statuses := []string{"queued"}
	if sweep {
		statuses = append(statuses, "in_progress", "pending", "")
	}
	found := map[int64]bool{}
	for i, status := range statuses {
		ids, err := s.gh.RunIDs(ctx, repo.FullName, status)
		if err != nil {
			if i == 0 {
				s.setPoll(repo, err)
				s.throttled("poll-"+repo.Short, repo.FullName, "warn", "listing runs failed: "+err.Error())
				return
			}
			continue
		}
		for _, id := range ids {
			found[id] = true
		}
	}
	s.setPoll(repo, nil)

	s.mu.Lock()
	cands := s.candidates[repo.Short]
	if cands == nil {
		cands = map[int64]bool{}
		s.candidates[repo.Short] = cands
	}
	for id := range found {
		cands[id] = true
	}
	ids := make([]int64, 0, len(cands))
	for id := range cands {
		ids = append(ids, id)
	}
	s.mu.Unlock()
	slices.Sort(ids)

	for _, run := range ids {
		jobs, err := s.gh.RunJobs(ctx, repo.FullName, run)
		if err != nil {
			continue
		}
		queued, open := github.CountJobs(jobs, s.cfg.Label)
		if open == 0 {
			// Jobs blocked on needs: don't exist yet, so ask the run itself.
			if status, err := s.gh.RunStatus(ctx, repo.FullName, run); err == nil && status == "completed" {
				s.mu.Lock()
				delete(cands, run)
				s.mu.Unlock()
				continue
			}
		}
		if queued > 0 && !s.busy(repo.Short) {
			if reason := s.cannotStart(); reason != "" {
				s.throttled("full-"+repo.Short, repo.FullName, "warn", "job queued but not taking it: "+reason)
				return
			}
			s.start(ctx, repo)
			return
		}
	}
}

// cannotStart says why no new runner may start now, or "".
func (s *Supervisor) cannotStart() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	active := 0
	for _, slot := range s.slots {
		if slot.State != StateCooldown {
			active++
		}
	}
	if active >= s.cfg.MaxJobs {
		return fmt.Sprintf("%d of %d jobs already running (TUKANG_MAX_JOBS)", active, s.cfg.MaxJobs)
	}
	if s.cfg.MinFreeGiB > 0 {
		free := float64(s.freeBytes) / (1 << 30)
		if free < s.cfg.MinFreeGiB {
			return fmt.Sprintf("only %.1f GB free on %s, TUKANG_MIN_FREE_GB is %g", free, s.cfg.DiskPath, s.cfg.MinFreeGiB)
		}
	}
	return ""
}

func (s *Supervisor) busy(short string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.slots[short]
	return ok
}

// start registers a JIT runner and starts its container, then follows the
// job in the background.
func (s *Supervisor) start(ctx context.Context, repo config.Repo) {
	slot := newSlot(repo)
	slot.token = randomToken()
	slot.RunnerName = fmt.Sprintf("tukang-%s-%d", repo.Short, time.Now().Unix())
	s.mu.Lock()
	s.slots[repo.Short] = slot
	s.mu.Unlock()

	s.wg.Go(func() {
		if err := s.launch(ctx, slot); err != nil {
			s.event(repo.FullName, "error", err.Error())
			if slot.RunnerID != 0 {
				_ = s.gh.DeleteRunner(context.Background(), repo.FullName, slot.RunnerID)
			}
			s.cooldown(ctx, slot, errorPause)
			return
		}
		s.event(repo.FullName, "info", fmt.Sprintf("job queued, runner %s started", slot.RunnerName))
		s.follow(ctx, slot)
	})
}

func (s *Supervisor) launch(ctx context.Context, slot *Slot) error {
	labels := []string{"self-hosted", "Linux", runnerArch(), s.cfg.Label}
	jit, err := s.gh.JITConfig(ctx, slot.Repo.FullName, slot.RunnerName, s.cfg.RunnerGroup, labels)
	if err != nil {
		return fmt.Errorf("registering a runner failed: %w", err)
	}
	s.mu.Lock()
	slot.RunnerID = jit.ID
	s.mu.Unlock()

	name := "tukang-job-" + slot.Repo.Short
	_ = s.dk.Remove(ctx, name)
	spec := docker.Spec{
		Name:  name,
		Image: s.image,
		User:  "runner",
		Cmd:   []string{"job"},
		Env: []string{
			"RUNNER_JITCONFIG=" + jit.Config,
			"TUKANG_URL=" + s.advertise,
			"TUKANG_JOB_TOKEN=" + slot.token,
		},
		Labels: map[string]string{
			labelRole:       "job",
			labelRepo:       slot.Repo.FullName,
			labelShort:      slot.Repo.Short,
			labelRunnerID:   strconv.FormatInt(jit.ID, 10),
			labelRunnerName: slot.RunnerName,
			labelToken:      slot.token,
			labelCreated:    strconv.FormatInt(slot.Created.Unix(), 10),
		},
		Memory:  s.cfg.JobMemory,
		CPUs:    s.cfg.JobCPUs,
		Binds:   []string{s.cfg.ToolCache + ":/opt/hostedtoolcache"},
		Network: s.network,
	}
	id, err := s.dk.Create(ctx, spec)
	if err != nil {
		return fmt.Errorf("creating the job container failed: %w", err)
	}
	s.mu.Lock()
	slot.ContainerID = id
	s.mu.Unlock()
	if err := s.dk.Start(ctx, id); err != nil {
		_ = s.dk.Remove(context.Background(), id)
		return fmt.Errorf("starting the job container failed: %w", err)
	}
	s.setState(slot, StateIdle)
	return nil
}

// follow takes a started slot to the end: wait for the job, open the gate,
// wait for the container to exit, clean up.
func (s *Supervisor) follow(ctx context.Context, slot *Slot) {
	exited := make(chan struct{})
	go func() {
		// Wait outlives ctx on purpose: a shutdown leaves the job running.
		_, _ = s.dk.Wait(context.Background(), slot.ContainerID)
		close(exited)
	}()

	if !slot.isAssigned() {
		idle := time.NewTimer(max(s.cfg.IdleTimeout-time.Since(slot.Created), time.Second))
		defer idle.Stop()
		select {
		case <-slot.assigned:
		case <-exited:
			s.finish(ctx, slot, "exited", "the runner exited before GitHub gave it a job")
			return
		case <-idle.C:
			// The job was cancelled, or another runner took it.
			_ = s.dk.Stop(context.Background(), slot.ContainerID, 20*time.Second)
			s.finish(ctx, slot, "idle", fmt.Sprintf("no job within %s", s.cfg.IdleTimeout))
			return
		case <-ctx.Done():
			return
		}
	}

	s.setState(slot, StateGated)
	gctx, cancel := context.WithCancel(ctx)
	go func() {
		select {
		case <-exited:
			cancel()
		case <-gctx.Done():
		}
	}()
	env := []string{"TUKANG_GATE_LABEL=CI " + slot.Repo.FullName, "TUKANG_REPO=" + slot.Repo.FullName}
	held, err := gate.Open(gctx, s.cfg.Gate, s.cfg.GateWait, env)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		reason := err.Error()
		var refused *gate.Refused
		if errors.As(err, &refused) {
			reason = refused.Reason
		}
		s.decide(slot, reason)
		s.event(slot.Repo.FullName, "warn", "gate refused the job: "+reason)
		select {
		case <-exited:
		case <-time.After(5 * time.Minute):
			_ = s.dk.Stop(context.Background(), slot.ContainerID, 20*time.Second)
		}
		s.finish(ctx, slot, "refused", reason)
		return
	}
	if s.cfg.Gate != "" {
		s.event(slot.Repo.FullName, "info", "gate open, job running")
	}
	s.decide(slot, "")
	s.setState(slot, StateRunning)

	select {
	case <-exited:
	case <-held.Done():
		s.event(slot.Repo.FullName, "warn", "the gate command exited while the job runs")
		select {
		case <-exited:
		case <-ctx.Done():
			return
		}
	case <-ctx.Done():
		held.Release()
		return
	}
	held.Release()
	s.finish(ctx, slot, "done", "")
}

// finish records the job, removes its container and holds the repo for the
// cooldown.
func (s *Supervisor) finish(ctx context.Context, slot *Slot, outcome, reason string) {
	bg := context.Background()
	info, inspectErr := s.dk.Inspect(bg, slot.ContainerID)
	rec := Record{
		Repo:       slot.Repo.FullName,
		RunnerName: slot.RunnerName,
		Outcome:    outcome,
		Reason:     reason,
		Created:    slot.Created,
		Assigned:   slot.Assigned,
		Opened:     slot.Opened,
		Ended:      time.Now(),
	}
	s.mu.Lock()
	rec.PeakMemory = slot.PeakMemory
	if slot.Run != nil {
		rec.RunID, rec.Workflow, rec.Job, rec.Ref, rec.SHA = slot.Run.RunID, slot.Run.Workflow, slot.Run.Job, slot.Run.Ref, slot.Run.SHA
	}
	s.mu.Unlock()
	if inspectErr == nil {
		rec.ExitCode, rec.OOMKilled = info.State.ExitCode, info.State.OOMKill
		if rec.ExitCode != 0 && outcome != "idle" {
			logs, _ := s.dk.Logs(bg, slot.ContainerID, 15)
			msg := fmt.Sprintf("runner exited %d", rec.ExitCode)
			if rec.OOMKilled {
				msg += " (out of memory, see TUKANG_JOB_MEMORY)"
			}
			s.event(slot.Repo.FullName, "warn", msg+"\n"+strings.TrimSpace(logs))
		}
	}
	_ = s.dk.Remove(bg, slot.ContainerID)
	if !slot.isAssigned() {
		_ = s.gh.DeleteRunner(bg, slot.Repo.FullName, slot.RunnerID)
	}
	if run, err := strconv.ParseInt(rec.RunID, 10, 64); err == nil {
		if jobs, err := s.gh.RunJobs(bg, slot.Repo.FullName, run); err == nil {
			for _, j := range jobs {
				if j.RunnerName == slot.RunnerName {
					rec.Conclusion, rec.JobURL, rec.Job = j.Conclusion, j.HTMLURL, j.Name
					break
				}
			}
		}
	}

	s.mu.Lock()
	s.history = append([]Record{rec}, s.history...)
	if len(s.history) > historySize {
		s.history = s.history[:historySize]
	}
	s.mu.Unlock()
	switch outcome {
	case "done":
		s.event(slot.Repo.FullName, "info", "job finished: "+or(rec.Conclusion, "unknown result"))
	case "idle", "exited":
		s.event(slot.Repo.FullName, "info", "runner removed: "+reason)
	}
	s.save()
	s.cooldown(ctx, slot, s.cfg.Cooldown)
}

func (s *Supervisor) cooldown(ctx context.Context, slot *Slot, d time.Duration) {
	s.setState(slot, StateCooldown)
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
	s.mu.Lock()
	if s.slots[slot.Repo.Short] == slot {
		delete(s.slots, slot.Repo.Short)
	}
	s.mu.Unlock()
}

// recover picks up job containers left from before a restart. A container
// whose job was already assigned takes the gate again, because the restart
// killed the old gate command and the job would otherwise run ungated.
func (s *Supervisor) recover(ctx context.Context) {
	list, err := s.dk.List(ctx, labelRole+"=job")
	if err != nil {
		s.event("", "warn", "listing job containers failed: "+err.Error())
		return
	}
	assigned := s.loadAssigned()
	for _, c := range list {
		repo := config.Repo{FullName: c.Labels[labelRepo], Short: c.Labels[labelShort]}
		if repo.FullName == "" || repo.Short == "" {
			continue
		}
		slot := newSlot(repo)
		slot.ContainerID = c.ID
		slot.RunnerName = c.Labels[labelRunnerName]
		slot.token = c.Labels[labelToken]
		slot.RunnerID, _ = strconv.ParseInt(c.Labels[labelRunnerID], 10, 64)
		if created, err := strconv.ParseInt(c.Labels[labelCreated], 10, 64); err == nil {
			slot.Created = time.Unix(created, 0)
		}
		slot.State = StateIdle
		if a, ok := assigned[slot.RunnerName]; ok {
			slot.Run = a.Run
			slot.Assigned = a.Assigned
			slot.assignOnce.Do(func() { close(slot.assigned) })
		}
		s.mu.Lock()
		s.slots[repo.Short] = slot
		s.mu.Unlock()
		if c.State != "running" {
			s.wg.Go(func() { s.finish(ctx, slot, "exited", "the runner stopped while tukang was down") })
			continue
		}
		s.event(repo.FullName, "info", "picked up runner "+slot.RunnerName+" from before a restart")
		s.wg.Go(func() { s.follow(ctx, slot) })
	}
}

// Started is the hook reporting that its runner got a job.
func (s *Supervisor) Started(token string, info hook.RunInfo) error {
	slot := s.byToken(token)
	if slot == nil {
		return ErrUnknownJob
	}
	first := false
	slot.assignOnce.Do(func() {
		s.mu.Lock()
		slot.Run = &info
		slot.Assigned = time.Now()
		s.mu.Unlock()
		close(slot.assigned)
		first = true
	})
	if first {
		s.event(slot.Repo.FullName, "info", fmt.Sprintf("job assigned: %s / %s", info.Workflow, info.Job))
		s.save()
	}
	return nil
}

// Decision is the hook asking whether its job may start. It waits up to
// wait for an answer.
func (s *Supervisor) Decision(ctx context.Context, token string, wait time.Duration) (hook.GoAnswer, error) {
	slot := s.byToken(token)
	if slot == nil {
		return hook.GoAnswer{}, ErrUnknownJob
	}
	if !slot.isAssigned() {
		return hook.GoAnswer{State: "unknown"}, nil
	}
	select {
	case <-slot.decided:
		s.mu.Lock()
		defer s.mu.Unlock()
		if slot.refusal != "" {
			return hook.GoAnswer{State: "refused", Reason: slot.refusal}, nil
		}
		return hook.GoAnswer{State: "go"}, nil
	case <-time.After(wait):
		return hook.GoAnswer{State: "wait"}, nil
	case <-ctx.Done():
		return hook.GoAnswer{State: "wait"}, nil
	}
}

func (s *Supervisor) byToken(token string) *Slot {
	if token == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, slot := range s.slots {
		if slot.token == token && slot.State != StateCooldown {
			return slot
		}
	}
	return nil
}

func (s *Supervisor) decide(slot *Slot, refusal string) {
	s.mu.Lock()
	slot.refusal = refusal
	if refusal == "" {
		slot.Opened = time.Now()
	}
	s.mu.Unlock()
	close(slot.decided)
}

func (slot *Slot) isAssigned() bool {
	select {
	case <-slot.assigned:
		return true
	default:
		return false
	}
}

func (s *Supervisor) setState(slot *Slot, state State) {
	s.mu.Lock()
	slot.State, slot.Since = state, time.Now()
	s.mu.Unlock()
}

func (s *Supervisor) setPoll(repo config.Repo, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status[repo.Short]
	if st == nil {
		st = &repoStatus{}
		s.status[repo.Short] = st
	}
	st.LastPoll = time.Now()
	st.LastError = ""
	if err != nil {
		st.LastError = err.Error()
	}
}

// sample reads the memory of every job container for the dashboard.
func (s *Supervisor) sample(ctx context.Context) {
	s.mu.Lock()
	var live []*Slot
	for _, slot := range s.slots {
		if slot.ContainerID != "" && slot.State != StateCooldown && slot.State != StateStarting {
			live = append(live, slot)
		}
	}
	s.mu.Unlock()
	for _, slot := range live {
		usage, err := s.dk.MemoryUsage(ctx, slot.ContainerID)
		if err != nil {
			continue
		}
		s.mu.Lock()
		slot.Memory = usage
		slot.PeakMemory = max(slot.PeakMemory, usage)
		s.mu.Unlock()
	}
}

func (s *Supervisor) event(repo, level, message string) {
	var attrs []any
	if repo != "" {
		attrs = append(attrs, "repo", repo)
	}
	switch level {
	case "error":
		s.log.Error(message, attrs...)
	case "warn":
		s.log.Warn(message, attrs...)
	default:
		s.log.Info(message, attrs...)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, Event{Time: time.Now(), Repo: repo, Level: level, Message: message})
	if len(s.events) > eventsSize {
		s.events = s.events[len(s.events)-eventsSize:]
	}
}

// throttled logs a repeating condition at most once every 10 minutes.
func (s *Supervisor) throttled(key, repo, level, message string) {
	s.mu.Lock()
	last := s.throttle[key]
	if time.Since(last) < 10*time.Minute {
		s.mu.Unlock()
		return
	}
	s.throttle[key] = time.Now()
	s.mu.Unlock()
	s.event(repo, level, message)
}

// persisted is state.json in the data directory: the history, and which
// runners had a job assigned, so a restart knows to take the gate again.
type persisted struct {
	History  []Record            `json:"history"`
	Assigned map[string]assigned `json:"assigned"`
}

type assigned struct {
	Run      *hook.RunInfo `json:"run"`
	Assigned time.Time     `json:"assigned"`
}

func (s *Supervisor) statePath() string { return filepath.Join(s.cfg.DataDir, "state.json") }

func (s *Supervisor) save() {
	s.mu.Lock()
	p := persisted{History: s.history, Assigned: map[string]assigned{}}
	for _, slot := range s.slots {
		if slot.isAssigned() && slot.State != StateCooldown {
			p.Assigned[slot.RunnerName] = assigned{Run: slot.Run, Assigned: slot.Assigned}
		}
	}
	data, err := json.MarshalIndent(p, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return
	}
	tmp := s.statePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err == nil {
		_ = os.Rename(tmp, s.statePath())
	}
}

func (s *Supervisor) readState() persisted {
	var p persisted
	data, err := os.ReadFile(s.statePath())
	if err == nil {
		_ = json.Unmarshal(data, &p)
	}
	return p
}

func (s *Supervisor) load() {
	p := s.readState()
	s.mu.Lock()
	s.history = p.History
	s.mu.Unlock()
}

func (s *Supervisor) loadAssigned() map[string]assigned {
	return s.readState().Assigned
}

func randomToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// runnerArch is the label GitHub's hosted runners use for this CPU.
func runnerArch() string {
	switch runtime.GOARCH {
	case "arm64":
		return "ARM64"
	case "arm":
		return "ARM"
	default:
		return "X64"
	}
}

func or(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
