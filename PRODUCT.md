# Tukang

Run GitHub Actions jobs on your own Docker host, one throwaway container per job. Tukang polls GitHub for jobs queued for its label, starts a just-in-time runner container for each one, and removes it when the job ends, so nothing runs while CI is idle. An optional gate command decides when a job may start. A read-only dashboard shows what's running.

## Users

Engineers with a spare machine (a home server, a Mac mini with OrbStack, a VPS) who want their private repos' CI to run there: to save GitHub Actions minutes, or to use a bigger or always-warm box.

## Surfaces

- One Docker image. `tukang serve` runs from it with the Docker socket, and every job container runs from the same image with `tukang job`.
- Dashboard: `GET /` and its JSON at `GET /api/state`, optionally behind `TUKANG_PASSWORD` with a sign-in page at `/login` (a signed cookie, no session store). `GET /health` for healthchecks.
- CLI: `tukang check` verifies the token, the repos and the Docker socket without changing anything.
- The hook protocol: `POST /internal/started` and `GET /internal/go`, called only by job containers with their own token.
- Public site (`apps/site`): the landing page at `/` and the docs under `/docs`. See `docs/site-contract.md`.

## Product truth

- One container per job, and at most one per repo at a time. `TUKANG_MAX_JOBS` (default 2) caps the total.
- A runner is registered with GitHub's just-in-time API, takes one job and exits. A runner that gets no job within `TUKANG_IDLE_TIMEOUT` (default 10 minutes) is removed and unregistered.
- Polling: every 30 s by default, one call per repo, plus a jobs call per candidate run. Every 10th poll also scans in-progress and pending runs.
- The gate: a shell command that prints `go` when the job may start and holds whatever it holds until its stdin closes. Exiting first refuses the job, with its last stderr line as the reason.
- No database. History and in-flight state live in `state.json` in the data volume.
- Job containers have no Docker daemon, so Docker container actions and `services:` don't work in them.
- Measured on a Mac mini M4 with OrbStack, with Tukang's predecessor shell script: a job starts about 30 to 45 s later than on an always-on runner, and idle use went from 8 runner containers (about 1.2 GB of memory) to none.

## Visual authority

The dashboard is one embedded HTML file (`apps/server/internal/dashboard/index.html`), dark only, using the same neutrals as the site. The public site follows `docs/style/ui.md`.
