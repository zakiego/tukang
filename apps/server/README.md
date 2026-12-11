# Tukang server

The Go binary behind every part of Tukang. Standard library only.

```
cmd/tukang            the CLI: serve, check, job, hook, health, version
internal/config       TUKANG_* settings and the repo list
internal/github       the GitHub REST calls: runs, jobs, JIT runners
internal/docker       the Docker Engine API over the Unix socket
internal/supervisor   serve's loop: poll, start, follow, gate, recover, state.json
internal/gate         runs the gate command and holds it for the job
internal/hook         the job container's side: `tukang job` and `tukang hook`
internal/dashboard    the HTTP handlers, the sign-in page and its signed-cookie sessions, the embedded dashboard
```

## One job, end to end

1. `supervisor.pollRepo` lists queued runs (plus in-progress, pending and the newest unfiltered runs that haven't completed on every `TUKANG_SWEEP_EVERY`th poll) and counts jobs queued for `TUKANG_LABEL`.
2. `supervisor.start` registers a just-in-time runner (`POST .../actions/runners/generate-jitconfig`) and creates `tukang-job-<short>` from serve's own image id, with the JIT config, serve's URL and a random hook token in its environment.
3. In the container, `tukang job` moves serve's URL and the token into `/home/runner/.tukang-hook`, drops them from the environment and execs the runner.
4. GitHub assigns the job. The runner runs its job-started hook, `tukang hook`, which posts the `GITHUB_*` run details to `POST /internal/started` and long-polls `GET /internal/go`.
5. serve runs the gate. When it prints `go`, `/internal/go` answers `go`, the hook deletes the credentials file and the job's steps start.
6. The container exits. serve closes the gate's stdin, removes the container, asks GitHub for the job's conclusion and adds a record to `state.json`. The repo then waits `TUKANG_COOLDOWN` before its next poll, because the jobs API can still say "queued" for a job that just ended.

If serve restarts, it lists containers labelled `tukang.role=job`, rebuilds their state from the labels and `state.json`, and takes the gate again for jobs that were already assigned.

## Tests

```bash
go test -race ./...
go test -race -short ./...   # skips the one gate test that waits out the 10 s kill grace
```

`internal/supervisor` runs whole jobs against a fake GitHub API (`httptest`) and a fake Docker daemon on a Unix socket, so nothing needs Docker or a token.
