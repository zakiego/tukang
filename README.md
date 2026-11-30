# Tukang

Run GitHub Actions jobs on your own Docker host, one throwaway container per job.

[Website](https://tukang.zakiego.com) · [Docs](https://tukang.zakiego.com/docs) · [Changelog](https://tukang.zakiego.com/docs/changelog)

> [!NOTE]
> Tukang is experimental and still early. Things may change between releases, so try it first on repos without secrets you care about.

![Tukang: run GitHub Actions jobs on your own Docker host](https://tukang.zakiego.com/opengraph-image)

Tukang watches your repos for jobs queued for its label. For each one it registers a just-in-time runner with GitHub, starts it in a fresh container, and removes the container when the job ends. Nothing runs while CI is idle, and every job starts from a clean workspace.

Everything ships as one Docker image: the poller, the dashboard and the runner itself. `tukang serve` runs from it with the Docker socket mounted, and starts each job's container from the very same image.

## Features

- One container per job, at most one per repo at a time, and `TUKANG_MAX_JOBS` (default 2) in total. Memory and CPU limits per job.
- Just-in-time runners: each one is registered for one job and deletes itself after. A runner whose job was cancelled is removed and unregistered after `TUKANG_IDLE_TIMEOUT` (10 minutes).
- A gate: an optional shell command that decides when an assigned job may start, and holds whatever it holds (a lock, a memory budget, a slot on another machine) until the job ends.
- A read-only dashboard with what's running, how long it has waited, memory per job, the last 100 jobs and their results, and Tukang's own log. Optional password with a sign-in page.
- `tukang check` verifies the token, every repo and the Docker socket without changing anything.
- No database. The history lives in one JSON file in the data volume, and a restart picks up job containers that are still running.
- The runner image is GitHub's own `actions-runner`, plus build tools, Node and an ssh client.

## How it works

```
push to a repo ─▶ GitHub queues a job for runs-on: [self-hosted, tukang]
                         │
tukang serve ──polls─────┘  every 30 s, per repo
     │  registers a JIT runner, starts container tukang-job-<repo>
     ▼
job container (same image, `tukang job`)
     │  GitHub assigns the job; the job-started hook calls serve
     ▼
tukang serve runs the gate (if set) ──"go"──▶ the job runs
     │
     ▼  container exits, serve removes it and records the result
```

## Quick start

You need a Docker host and a GitHub token that can manage the repo's runners: a fine-grained token with Actions (read) and Administration (read and write) on the repo, or a classic token with the `repo` scope.

```bash
git clone https://github.com/zakiego/tukang && cd tukang
printf '%s' "<your token>" > github-token && chmod 600 github-token
TUKANG_REPOS=you/your-repo docker compose up -d --build
docker compose exec tukang tukang check
```

Then point a workflow at it:

```yaml
jobs:
  test:
    runs-on: [self-hosted, tukang]
```

Push, and open http://127.0.0.1:8080 to watch the job.

## Configuration

Every setting is an environment variable. The ones you'll likely touch:

| Variable | Default | What it does |
| --- | --- | --- |
| `TUKANG_GITHUB_TOKEN` or `TUKANG_GITHUB_TOKEN_FILE` | none | The GitHub token. Required |
| `TUKANG_REPOS` | none | Repos to take jobs for, `owner/name`, comma or newline separated. An optional short name follows a space |
| `TUKANG_REPOS_FILE` | none | A file with one repo per line, read again on every poll |
| `TUKANG_LABEL` | `tukang` | The label your workflows ask for |
| `TUKANG_MAX_JOBS` | `2` | Jobs at once across all repos |
| `TUKANG_JOB_MEMORY` | no limit | Memory per job container, like `4g` |
| `TUKANG_JOB_CPUS` | no limit | CPUs per job container, like `2` |
| `TUKANG_GATE` | none | The gate command, run with `sh -c` |
| `TUKANG_PASSWORD` or `TUKANG_PASSWORD_FILE` | none | Password for the dashboard |
| `TUKANG_MIN_FREE_GB` | off | Don't start a job when `TUKANG_DISK_PATH` has less free space |

The [configuration docs](https://tukang.zakiego.com/docs/configuration) list all of them.

## Deployment

`compose.yaml` is the whole deployment: one service, the Docker socket, a volume for `/data` and the token as a Docker secret. The dashboard listens on 127.0.0.1:8080. To reach it from elsewhere, put it behind your own proxy or tunnel and set `TUKANG_PASSWORD`.

Mounting the Docker socket gives Tukang root on the host, and every job runs code from your repos. Run it on a machine you'd trust a self-hosted runner on, and keep pull requests from forks on GitHub-hosted runners. The [workflow docs](https://tukang.zakiego.com/docs/workflows) show the `runs-on` line that does that.

## Development

```bash
cd apps/server
gofmt -l .
go vet ./...
go test -race ./...
cd ../.. && docker build -t tukang .
```

The tests fake the GitHub API and the Docker socket, so they run anywhere without Docker. See `apps/server/README.md` for the layout.

## Contributing

Bug reports and small fixes are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) has the setup and the conventions, and the [code of conduct](CODE_OF_CONDUCT.md) applies. Report a vulnerability privately, the way [SECURITY.md](SECURITY.md) describes.

## License

[MIT](LICENSE)
