package supervisor

import (
	"sort"
	"time"

	"github.com/zakiego/tukang/apps/server/internal/github"
	"github.com/zakiego/tukang/apps/server/internal/hook"
)

// Snapshot is what the dashboard shows, read in one lock.
type Snapshot struct {
	Version   string           `json:"version"`
	StartedAt time.Time        `json:"started_at"`
	Now       time.Time        `json:"now"`
	Label     string           `json:"label"`
	Poll      string           `json:"poll"`
	MaxJobs   int              `json:"max_jobs"`
	Gate      bool             `json:"gate"`
	Disk      *DiskSnapshot    `json:"disk,omitempty"`
	Rate      github.RateLimit `json:"rate_limit"`
	Repos     []RepoSnapshot   `json:"repos"`
	History   []Record         `json:"history"`
	Events    []Event          `json:"events"`
}

// DiskSnapshot is the free-space guard, present when TUKANG_MIN_FREE_GB is set.
type DiskSnapshot struct {
	Path       string  `json:"path"`
	FreeGiB    float64 `json:"free_gib"`
	MinFreeGiB float64 `json:"min_free_gib"`
}

// RepoSnapshot is one repo and its runner, if it has one.
type RepoSnapshot struct {
	Name      string        `json:"name"`
	Short     string        `json:"short"`
	LastPoll  time.Time     `json:"last_poll,omitzero"`
	LastError string        `json:"last_error,omitempty"`
	Slot      *SlotSnapshot `json:"slot,omitempty"`
}

// SlotSnapshot is a runner in flight.
type SlotSnapshot struct {
	State      State         `json:"state"`
	Since      time.Time     `json:"since"`
	Created    time.Time     `json:"created"`
	RunnerName string        `json:"runner_name"`
	Run        *hook.RunInfo `json:"run,omitempty"`
	Memory     uint64        `json:"memory"`
	PeakMemory uint64        `json:"peak_memory"`
}

// Snapshot returns the current state.
func (s *Supervisor) Snapshot(version string) Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := Snapshot{
		Version:   version,
		StartedAt: s.startedAt,
		Now:       time.Now(),
		Label:     s.cfg.Label,
		Poll:      s.cfg.Poll.String(),
		MaxJobs:   s.cfg.MaxJobs,
		Gate:      s.cfg.Gate != "",
		Rate:      s.gh.Rate(),
		History:   append([]Record{}, s.history...),
	}
	if s.cfg.MinFreeGiB > 0 {
		snap.Disk = &DiskSnapshot{Path: s.cfg.DiskPath, FreeGiB: float64(s.freeBytes) / (1 << 30), MinFreeGiB: s.cfg.MinFreeGiB}
	}
	for i := len(s.events) - 1; i >= 0 && len(snap.Events) < 100; i-- {
		snap.Events = append(snap.Events, s.events[i])
	}
	if snap.Events == nil {
		snap.Events = []Event{}
	}

	seen := map[string]bool{}
	add := func(name, short string) {
		if seen[short] {
			return
		}
		seen[short] = true
		r := RepoSnapshot{Name: name, Short: short}
		if st := s.status[short]; st != nil {
			r.LastPoll, r.LastError = st.LastPoll, st.LastError
		}
		if slot := s.slots[short]; slot != nil {
			var run *hook.RunInfo
			if slot.Run != nil {
				copied := *slot.Run
				run = &copied
			}
			r.Slot = &SlotSnapshot{
				State: slot.State, Since: slot.Since, Created: slot.Created, RunnerName: slot.RunnerName,
				Run: run, Memory: slot.Memory, PeakMemory: slot.PeakMemory,
			}
		}
		snap.Repos = append(snap.Repos, r)
	}
	for _, repo := range s.repos {
		add(repo.FullName, repo.Short)
	}
	// A runner whose repo left the list still shows until it's done.
	var extra []string
	for short := range s.slots {
		if !seen[short] {
			extra = append(extra, short)
		}
	}
	sort.Strings(extra)
	for _, short := range extra {
		add(s.slots[short].Repo.FullName, short)
	}
	if snap.Repos == nil {
		snap.Repos = []RepoSnapshot{}
	}
	return snap
}
