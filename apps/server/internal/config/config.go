// Package config reads Tukang's settings from the environment. Every setting
// has a default except the GitHub token and the repo list, so a minimal setup
// is two variables (README.md, "Configuration").
package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Repo is one GitHub repository Tukang takes jobs for.
type Repo struct {
	// FullName is owner/name, as GitHub writes it.
	FullName string
	// Short names the repo's container (tukang-job-<Short>) and appears in
	// runner names, so it only holds [a-z0-9-].
	Short string
}

// Config is everything `tukang serve` needs.
type Config struct {
	Token        string
	APIURL       string
	Repos        []Repo
	ReposFile    string
	Label        string
	Image        string
	Listen       string
	Password     string
	AdvertiseURL string
	DataDir      string
	DockerSocket string
	Network      string

	Poll        time.Duration
	SweepEvery  int
	IdleTimeout time.Duration
	Cooldown    time.Duration
	MaxJobs     int
	JobMemory   int64
	JobCPUs     float64
	ToolCache   string
	RunnerGroup int

	Gate     string
	GateWait time.Duration

	DiskPath   string
	MinFreeGiB float64
}

// Getenv matches os.Getenv, so tests can pass a map instead of the process
// environment.
type Getenv func(string) string

// Load reads the configuration. It fails closed: a value that doesn't parse
// is an error, never a silent default.
func Load(getenv Getenv) (Config, error) {
	c := Config{
		APIURL:       strings.TrimRight(or(getenv("TUKANG_GITHUB_API"), "https://api.github.com"), "/"),
		ReposFile:    getenv("TUKANG_REPOS_FILE"),
		Label:        or(getenv("TUKANG_LABEL"), "tukang"),
		Image:        getenv("TUKANG_IMAGE"),
		Listen:       or(getenv("TUKANG_LISTEN"), ":8080"),
		AdvertiseURL: strings.TrimRight(getenv("TUKANG_ADVERTISE_URL"), "/"),
		DataDir:      or(getenv("TUKANG_DATA"), "/data"),
		DockerSocket: or(getenv("TUKANG_DOCKER_SOCKET"), "/var/run/docker.sock"),
		Network:      getenv("TUKANG_NETWORK"),
		ToolCache:    or(getenv("TUKANG_TOOLCACHE_VOLUME"), "tukang_toolcache"),
		Gate:         getenv("TUKANG_GATE"),
		DiskPath:     or(getenv("TUKANG_DISK_PATH"), "/"),
	}

	var errs []error
	var err error
	if c.Token, err = secret(getenv, "TUKANG_GITHUB_TOKEN"); err != nil {
		errs = append(errs, err)
	}
	if c.Password, err = secret(getenv, "TUKANG_PASSWORD"); err != nil {
		errs = append(errs, err)
	}
	if c.Repos, err = ParseRepos(strings.NewReader(strings.ReplaceAll(getenv("TUKANG_REPOS"), ",", "\n"))); err != nil {
		errs = append(errs, fmt.Errorf("TUKANG_REPOS: %w", err))
	}
	if !labelPattern.MatchString(c.Label) {
		errs = append(errs, fmt.Errorf("TUKANG_LABEL %q: use letters, digits, '-', '_' or '.'", c.Label))
	}

	durations := []struct {
		key  string
		def  time.Duration
		dest *time.Duration
	}{
		{"TUKANG_POLL", 30 * time.Second, &c.Poll},
		{"TUKANG_IDLE_TIMEOUT", 10 * time.Minute, &c.IdleTimeout},
		{"TUKANG_COOLDOWN", 30 * time.Second, &c.Cooldown},
		{"TUKANG_GATE_WAIT", 50 * time.Minute, &c.GateWait},
	}
	for _, d := range durations {
		if *d.dest, err = duration(getenv, d.key, d.def); err != nil {
			errs = append(errs, err)
		}
	}
	if c.Poll < 5*time.Second {
		errs = append(errs, errors.New("TUKANG_POLL: at least 5s, or the GitHub API rate limit runs out"))
	}

	ints := []struct {
		key  string
		def  int
		dest *int
	}{
		{"TUKANG_SWEEP_EVERY", 10, &c.SweepEvery},
		{"TUKANG_MAX_JOBS", 2, &c.MaxJobs},
		{"TUKANG_RUNNER_GROUP", 1, &c.RunnerGroup},
	}
	for _, n := range ints {
		if *n.dest, err = positiveInt(getenv, n.key, n.def); err != nil {
			errs = append(errs, err)
		}
	}

	if c.JobMemory, err = bytesize(getenv("TUKANG_JOB_MEMORY")); err != nil {
		errs = append(errs, fmt.Errorf("TUKANG_JOB_MEMORY: %w", err))
	}
	if c.JobCPUs, err = nonNegativeFloat(getenv, "TUKANG_JOB_CPUS"); err != nil {
		errs = append(errs, err)
	}
	if c.MinFreeGiB, err = nonNegativeFloat(getenv, "TUKANG_MIN_FREE_GB"); err != nil {
		errs = append(errs, err)
	}

	return c, errors.Join(errs...)
}

// Validate checks what `serve` can't run without. It's separate from Load so
// `tukang check` can report every problem instead of stopping at the first.
func (c Config) Validate() error {
	var errs []error
	if c.Token == "" {
		errs = append(errs, errors.New("TUKANG_GITHUB_TOKEN (or TUKANG_GITHUB_TOKEN_FILE) is not set"))
	}
	if len(c.Repos) == 0 && c.ReposFile == "" {
		errs = append(errs, errors.New("set TUKANG_REPOS or TUKANG_REPOS_FILE"))
	}
	return errors.Join(errs...)
}

// AllRepos returns TUKANG_REPOS plus the repos file, read fresh, so adding a
// line to the file takes effect on the next poll without a restart. A repo
// listed twice keeps its first entry.
func (c Config) AllRepos() ([]Repo, error) {
	repos := append([]Repo(nil), c.Repos...)
	if c.ReposFile != "" {
		f, err := os.Open(c.ReposFile)
		if err != nil {
			return repos, err
		}
		defer func() { _ = f.Close() }()
		fromFile, err := ParseRepos(f)
		if err != nil {
			return repos, fmt.Errorf("%s: %w", c.ReposFile, err)
		}
		repos = append(repos, fromFile...)
	}
	seen := map[string]bool{}
	shorts := map[string]string{}
	out := repos[:0]
	for _, r := range repos {
		key := strings.ToLower(r.FullName)
		if seen[key] {
			continue
		}
		if other, ok := shorts[r.Short]; ok {
			return nil, fmt.Errorf("%s and %s both use the short name %q; give one its own", other, r.FullName, r.Short)
		}
		seen[key] = true
		shorts[r.Short] = r.FullName
		out = append(out, r)
	}
	return out, nil
}

var (
	repoPattern  = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)
	shortPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	labelPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	notShort     = regexp.MustCompile(`[^a-z0-9-]+`)
)

// ParseRepos reads one repo per line: `owner/name` and an optional short
// name. Blank lines and lines starting with # are skipped.
func ParseRepos(r io.Reader) ([]Repo, error) {
	var repos []Repo
	scanner := bufio.NewScanner(r)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if i := strings.Index(text, "#"); i >= 0 {
			text = strings.TrimSpace(text[:i])
		}
		if text == "" {
			continue
		}
		fields := strings.Fields(text)
		if len(fields) > 2 {
			return nil, fmt.Errorf("line %d: want `owner/name [short-name]`, got %q", line, text)
		}
		if !repoPattern.MatchString(fields[0]) {
			return nil, fmt.Errorf("line %d: %q is not owner/name", line, fields[0])
		}
		short := DefaultShort(fields[0])
		if len(fields) == 2 {
			short = fields[1]
		}
		if !shortPattern.MatchString(short) {
			return nil, fmt.Errorf("line %d: short name %q: use lowercase letters, digits and '-', at most 40", line, short)
		}
		repos = append(repos, Repo{FullName: fields[0], Short: short})
	}
	return repos, scanner.Err()
}

// DefaultShort turns owner/My.Repo into my-repo.
func DefaultShort(fullName string) string {
	name := fullName[strings.Index(fullName, "/")+1:]
	short := strings.Trim(notShort.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(short) > 40 {
		short = strings.TrimRight(short[:40], "-")
	}
	if short == "" {
		short = "repo"
	}
	return short
}

func or(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// secret reads KEY, or the file named by KEY_FILE (Docker secrets). Setting
// both is an error, because it's unclear which one wins.
func secret(getenv Getenv, key string) (string, error) {
	value, file := getenv(key), getenv(key+"_FILE")
	if value != "" && file != "" {
		return "", fmt.Errorf("set %s or %s_FILE, not both", key, key)
	}
	if file == "" {
		return value, nil
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("%s_FILE: %w", key, err)
	}
	return strings.TrimSpace(string(b)), nil
}

func duration(getenv Getenv, key string, def time.Duration) (time.Duration, error) {
	value := getenv(key)
	if value == "" {
		return def, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s %q: want a duration like 30s or 10m", key, value)
	}
	return d, nil
}

func positiveInt(getenv Getenv, key string, def int) (int, error) {
	value := getenv(key)
	if value == "" {
		return def, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s %q: want a whole number of 1 or more", key, value)
	}
	return n, nil
}

func nonNegativeFloat(getenv Getenv, key string) (float64, error) {
	value := getenv(key)
	if value == "" {
		return 0, nil
	}
	f, err := strconv.ParseFloat(value, 64)
	if err != nil || f < 0 {
		return 0, fmt.Errorf("%s %q: want a number of 0 or more", key, value)
	}
	return f, nil
}

// bytesize parses "6g", "4096m" or a plain byte count. Empty means no limit.
func bytesize(value string) (int64, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return 0, nil
	}
	multiplier := int64(1)
	switch {
	case strings.HasSuffix(value, "g"):
		multiplier, value = 1<<30, strings.TrimSuffix(value, "g")
	case strings.HasSuffix(value, "m"):
		multiplier, value = 1<<20, strings.TrimSuffix(value, "m")
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%q: want a size like 6g or 4096m", value)
	}
	return n * multiplier, nil
}
