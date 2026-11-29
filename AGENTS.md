# AGENTS.md

Tukang: run GitHub Actions jobs on your own Docker host, one throwaway container per job. `tukang serve` polls GitHub for jobs queued for its label, starts a just-in-time runner container for each from its own image, runs the optional gate, and serves a read-only dashboard. `README.md` and `apps/server/README.md` are the source of truth for scope and behavior. Read the section you're working on before writing code.

## Layout

```
apps/server   the Go binary (serve, check, job, hook). Standard library only
apps/site     the website and docs (Next.js, Fumadocs)
Dockerfile    the one image: GitHub's actions-runner plus the tukang binary
compose.yaml  how to run it
scripts/      the style check and the release script
docs/style/   the shared writing, code, ui and git rules
```

## Rules

- `apps/server` uses the Go standard library only. Don't add dependencies (`CONTRIBUTING.md`).
- One image. serve and the job containers run the same build; serve passes its own image id to the jobs (`apps/server/README.md`).
- The GitHub token never reaches a job container, and the hook token never reaches a job step (`SECURITY.md`).
- Tests fake GitHub and the Docker socket. They must run without Docker, a token or the network (`apps/server/README.md`).
- A change to a setting, the gate contract or the job lifecycle updates `apps/site/content/docs` and `apps/server/README.md` in the same PR (`CONTRIBUTING.md`).

## Commands

```bash
pnpm install                              # site dependencies
pnpm dev:site                             # site at http://localhost:4894
cd apps/server && gofmt -l .              # should print nothing
cd apps/server && go vet ./...
cd apps/server && go test -race ./...     # fakes GitHub and Docker, runs anywhere
docker build -t tukang .                  # the image
pnpm --filter @tukang/site typecheck
pnpm --filter @tukang/site test
pnpm --filter @tukang/site build
bash scripts/check-style.sh               # writing rules (pnpm check:style)
bash scripts/check-style.test.sh          # the style check's self-test
node scripts/release.ts check             # changelog and version agree
node scripts/release.ts suggest           # the next bump, read from Unreleased
```

CI (`.github/workflows/ci.yml`) runs the server, site and style checks on every push and PR.

In T3, `t3.json` declares Setup Worktree, Clean Worktree, Site dev, Test and Typecheck. Import the actions in Settings > Projects > Actions.

## Versions and changelog

- SemVer. The version lives only in the root `package.json` `"version"`. It is `0.0.0` until the first release, which is `0.1.0`.
- The changelog is `apps/site/content/docs/changelog.mdx` (https://tukang.zakiego.com/docs/changelog). Every user-visible PR adds one short line under `## Unreleased` in the same PR, ending with its PR link once the PR is open. `node scripts/release.ts check` fails when the changelog and the version disagree.
- A release is a PR from `release/vX.Y.Z`, opened with `node scripts/release.ts open <bump>`. Merging it is the maintainer's yes, and `node scripts/release.ts tag-merged` tags it after. Other PRs never bump the version. Never bump it by hand.
- `docs/style/git.md` has the full rules.

## Style

- `docs/style/writing.md`: every piece of text. `bash scripts/check-style.sh` checks it.
- `docs/style/code.md`: every code change.
- `docs/style/ui.md`: the public site's shared look.
- `docs/style/git.md`: branches, commits, pull requests, changelog entries and releases.
- `PRODUCT.md`, `DESIGN.md`, `docs/site-contract.md`: what is specific to this product.

In this repo:

- The server is Go standard library only, so it stays small and easy to audit.
- The site and the dashboard are dark only. There is no light theme to keep in sync.

## Skills

Repo workflows live in `.agents/skills/` (`.claude/skills` links there). Use them instead of improvising:

- `tukang-changelog`: add an Unreleased entry for a user-visible change.
- `tukang-release`: tag the merged release, open the next release PR.
- `tukang-pr`: checks and conventions before opening a PR against `main`.
