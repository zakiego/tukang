# Security policy

Tukang holds a GitHub token that can register runners and it talks to the Docker socket, so anything that leaks the token or lets a job reach the host matters a lot. Thanks for looking.

## Reporting a vulnerability

Please don't open a public issue. Report it privately through GitHub: go to the [Security tab](https://github.com/zakiego/tukang/security/advisories/new) and choose "Report a vulnerability". Only the maintainer sees the report.

Include what you found, how to reproduce it, and what an attacker could do with it. A proof of concept helps but isn't required. Add the Tukang version (`tukang version` prints it, and the dashboard footer shows it).

Test against your own instance, not one someone else runs.

You'll get a reply within 7 days. Once a fix ships, the advisory is published with credit to you, unless you'd rather stay anonymous.

## Supported versions

Only the latest release gets security fixes. Until the first release is tagged, that's the latest commit on `main`.

## Scope

In scope:

- Reading the GitHub token, the dashboard password or another job's hook token from a job, the dashboard or the logs
- A job reaching the Docker socket, `tukang serve`'s container or another job's container
- Getting a job past the gate without the gate command printing `go`
- Reading the dashboard or `/api/state` without the password when `TUKANG_PASSWORD` is set

Out of scope:

- What a job does inside its own container. A workflow you run on Tukang is code you trust, the same as on any self-hosted runner. GitHub's own advice is to keep self-hosted runners away from pull requests from forks, and the docs show how.
- Anything that needs access to the Docker host or the socket already. The socket is root on the host.
- Bugs in the GitHub Actions runner itself. Report those to [actions/runner](https://github.com/actions/runner/security).
- The marketing site and docs, unless they expose something sensitive.

## How Tukang protects data

- The GitHub token is read from `TUKANG_GITHUB_TOKEN` or a file (`TUKANG_GITHUB_TOKEN_FILE`, for Docker secrets) and only ever sent to the GitHub API. It never reaches a job container.
- Each job container gets a just-in-time runner config that works for one job, plus a random hook token for that job only. `tukang job` moves the hook token out of the environment into a file only the runner user can read, and the hook deletes the file before the job's first step.
- The dashboard is read-only. It shows repo names, workflow and job names, refs and Tukang's own log lines, never a token.
