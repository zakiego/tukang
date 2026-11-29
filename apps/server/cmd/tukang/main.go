// Command tukang runs GitHub Actions jobs in throwaway containers on your own
// Docker host. One image holds every part:
//
//	tukang serve     poll GitHub, start a runner container per job, serve the dashboard
//	tukang check     check the token, the repos and the Docker socket, change nothing
//	tukang job       inside a runner container: take one job, then exit
//	tukang hook      the runner's job-started hook: wait until serve says go
//	tukang health    exit 0 when serve answers on TUKANG_LISTEN (for healthchecks)
//	tukang version   print the version
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zakiego/tukang/apps/server/internal/config"
	"github.com/zakiego/tukang/apps/server/internal/dashboard"
	"github.com/zakiego/tukang/apps/server/internal/docker"
	"github.com/zakiego/tukang/apps/server/internal/github"
	"github.com/zakiego/tukang/apps/server/internal/hook"
	"github.com/zakiego/tukang/apps/server/internal/supervisor"
)

// version is stamped at build time with -ldflags "-X main.version=...".
var version = "0.0.0-dev"

const usage = `usage: tukang <command>

  serve     poll GitHub, start a runner container per job, serve the dashboard
  check     check the token, the repos and the Docker socket, change nothing
  job       inside a runner container: take one job, then exit
  hook      the runner's job-started hook
  health    exit 0 when serve answers (for a container healthcheck)
  version   print the version

Settings come from TUKANG_* environment variables. See https://tukang.zakiego.com/docs/configuration
`

func main() {
	if len(os.Args) < 2 {
		_, _ = fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve()
	case "check":
		err = check(os.Stdout)
	case "job":
		err = hook.Exec()
	case "hook":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err = hook.Run(ctx, os.Stdout, 55*time.Minute)
	case "health":
		err = health()
	case "version", "--version", "-v":
		fmt.Println(version)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		_, _ = fmt.Fprintf(os.Stderr, "tukang: unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "tukang:", err)
		os.Exit(1)
	}
}

func serve() error {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cfg, err := config.Load(os.Getenv)
	if err == nil {
		err = cfg.Validate()
	}
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sup := supervisor.New(cfg, github.New(cfg.APIURL, cfg.Token), docker.New(cfg.DockerSocket), log)
	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           dashboard.Handler(sup, dashboard.Options{Version: version, Password: cfg.Password}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	serverErr := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Listen, "version", version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	runErr := make(chan error, 1)
	go func() { runErr <- sup.Run(ctx) }()

	select {
	case err = <-serverErr:
		stop()
		if runErr := <-runErr; runErr != nil {
			log.Error("supervisor stopped", "err", runErr)
		}
	case err = <-runErr:
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
	return err
}

// check reports every problem it finds instead of stopping at the first.
func check(out io.Writer) error {
	cfg, loadErr := config.Load(os.Getenv)
	failed := false
	report := func(ok bool, what, detail string) {
		mark := "ok  "
		if !ok {
			mark, failed = "FAIL", true
		}
		if detail != "" {
			what += ": " + detail
		}
		_, _ = fmt.Fprintf(out, "%s %s\n", mark, what)
	}
	if loadErr != nil {
		report(false, "settings", loadErr.Error())
	}
	if err := cfg.Validate(); err != nil {
		report(false, "settings", err.Error())
	} else if loadErr == nil {
		report(true, "settings", "")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dk := docker.New(cfg.DockerSocket)
	if err := dk.Ping(ctx); err != nil {
		report(false, "Docker socket "+cfg.DockerSocket, err.Error())
	} else {
		report(true, "Docker socket "+cfg.DockerSocket, "")
	}

	repos, err := cfg.AllRepos()
	if err != nil {
		report(false, "repo list", err.Error())
	}
	if cfg.Token != "" {
		gh := github.New(cfg.APIURL, cfg.Token)
		for _, repo := range repos {
			if err := gh.CheckRepo(ctx, repo.FullName); err != nil {
				report(false, repo.FullName, err.Error()+" (the token needs Actions read and Administration read and write)")
			} else {
				report(true, repo.FullName, "can manage runners")
			}
		}
	}
	if cfg.Gate != "" {
		report(true, "gate", "set, runs when a job is assigned")
	}
	if failed {
		return errors.New("check failed")
	}
	return nil
}

// health asks the local serve for /health, so a healthcheck needs no curl.
func health() error {
	listen := os.Getenv("TUKANG_LISTEN")
	if listen == "" {
		listen = ":8080"
	}
	_, port, err := net.SplitHostPort(listen)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort("127.0.0.1", port) + "/health")
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health: %s", resp.Status)
	}
	return nil
}
