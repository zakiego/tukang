package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) Getenv {
	return func(k string) string { return m[k] }
}

func TestDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{"TUKANG_GITHUB_TOKEN": "t", "TUKANG_REPOS": "acme/web"}))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Label != "tukang" || c.Poll != 30*time.Second || c.MaxJobs != 2 || c.IdleTimeout != 10*time.Minute || c.Listen != ":8080" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if len(c.Repos) != 1 || c.Repos[0] != (Repo{FullName: "acme/web", Short: "web"}) {
		t.Fatalf("repos = %+v", c.Repos)
	}
}

func TestReposFromEnvAcceptCommasAndShortNames(t *testing.T) {
	c, err := Load(env(map[string]string{"TUKANG_REPOS": "acme/web, acme/Api.Server api"}))
	if err != nil {
		t.Fatal(err)
	}
	want := []Repo{{"acme/web", "web"}, {"acme/Api.Server", "api"}}
	if len(c.Repos) != 2 || c.Repos[0] != want[0] || c.Repos[1] != want[1] {
		t.Fatalf("repos = %+v", c.Repos)
	}
}

func TestBadValuesFailClosed(t *testing.T) {
	cases := map[string]map[string]string{
		"poll":         {"TUKANG_POLL": "soon"},
		"poll too low": {"TUKANG_POLL": "1s"},
		"max jobs":     {"TUKANG_MAX_JOBS": "0"},
		"memory":       {"TUKANG_JOB_MEMORY": "lots"},
		"label":        {"TUKANG_LABEL": "has space"},
		"repo":         {"TUKANG_REPOS": "not-a-repo"},
		"both secrets": {"TUKANG_GITHUB_TOKEN": "a", "TUKANG_GITHUB_TOKEN_FILE": "/x"},
	}
	for name, m := range cases {
		if _, err := Load(env(m)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestValidateNeedsTokenAndRepos(t *testing.T) {
	c, _ := Load(env(nil))
	err := c.Validate()
	if err == nil || !strings.Contains(err.Error(), "TUKANG_GITHUB_TOKEN") || !strings.Contains(err.Error(), "TUKANG_REPOS") {
		t.Fatalf("err = %v", err)
	}
}

func TestSecretFromFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("ghp_example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(env(map[string]string{"TUKANG_GITHUB_TOKEN_FILE": path}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Token != "ghp_example" {
		t.Fatalf("token = %q", c.Token)
	}
}

func TestJobMemory(t *testing.T) {
	for in, want := range map[string]int64{"6g": 6 << 30, "4096m": 4096 << 20, "1000": 1000, "": 0} {
		c, err := Load(env(map[string]string{"TUKANG_JOB_MEMORY": in}))
		if err != nil || c.JobMemory != want {
			t.Errorf("%q: got %d, %v; want %d", in, c.JobMemory, err, want)
		}
	}
}

func TestAllReposReadsTheFileEveryTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "repos.txt")
	c := Config{Repos: []Repo{{"acme/web", "web"}}, ReposFile: path}
	write := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("# comment\nacme/api   api   # inline comment\nacme/web\n")
	repos, err := c.AllRepos()
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 || repos[1].Short != "api" {
		t.Fatalf("repos = %+v (the duplicate acme/web should be dropped)", repos)
	}
	write("acme/api api\nacme/docs\n")
	repos, _ = c.AllRepos()
	if len(repos) != 3 {
		t.Fatalf("file change not picked up: %+v", repos)
	}
}

func TestAllReposRejectsAShortNameClash(t *testing.T) {
	c := Config{Repos: []Repo{{"acme/web", "web"}, {"other/web", "web"}}}
	if _, err := c.AllRepos(); err == nil {
		t.Fatal("want an error for two repos sharing a short name")
	}
}

func TestDefaultShort(t *testing.T) {
	for in, want := range map[string]string{
		"acme/web":                        "web",
		"acme/My.Repo_Name":               "my-repo-name",
		"acme/...":                        "repo",
		"acme/" + strings.Repeat("a", 60): strings.Repeat("a", 40),
	} {
		if got := DefaultShort(in); got != want {
			t.Errorf("DefaultShort(%q) = %q, want %q", in, got, want)
		}
	}
}
