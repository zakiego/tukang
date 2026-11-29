# Contributing

Thanks for looking. Tukang is a personal project with one maintainer, so small, focused pull requests get reviewed fastest. For anything bigger than a bug fix, open an issue first so we can agree on the approach.

## Setup

- `apps/server`: the Go binary (`tukang serve`, `job`, `hook`, `check`). Standard library only, so please don't add dependencies.
- `Dockerfile` and `compose.yaml`: the one image and how to run it.
- `apps/site`: the website and docs (Next.js, Fumadocs).

You need Go (the version in `apps/server/go.mod`), Node 24 and pnpm (the version in `package.json`).

## Before you open a PR

```bash
# the server
cd apps/server
gofmt -l .        # should print nothing
go vet ./...
go test -race ./...
cd ../..

# the image
docker build -t tukang .

# the site
pnpm install
pnpm --filter @tukang/site typecheck
pnpm --filter @tukang/site test
pnpm --filter @tukang/site build
```

CI runs the same checks.

## Conventions

- Commits, branches, pull requests and changelog entries follow [docs/style/git.md](docs/style/git.md). In short: [Conventional Commits](https://www.conventionalcommits.org), one logical change per commit, and a change someone running Tukang would notice adds one line under `## Unreleased` in `apps/site/content/docs/changelog.mdx`.
- Text follows [docs/style/writing.md](docs/style/writing.md), code follows [docs/style/code.md](docs/style/code.md), and anything visible follows [docs/style/ui.md](docs/style/ui.md). `bash scripts/check-style.sh` checks the writing rules.
- Add or update tests for behavior changes.
- If a change touches a setting, the gate contract or the job lifecycle, update the docs in `apps/site/content/docs` and the server README in the same PR.
- Don't put real names, phone numbers, emails or tokens in tests, fixtures or docs. Use placeholders that are plainly made up.

`AGENTS.md` has the full set of conventions.

## Security

Found a vulnerability? Don't open an issue or a pull request. Follow [SECURITY.md](SECURITY.md).

## Code of conduct

Taking part means following the [code of conduct](CODE_OF_CONDUCT.md).

## License

By contributing, you agree your work is released under the [MIT License](LICENSE).
