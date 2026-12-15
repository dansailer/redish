# Contributing to redish

Thanks for helping! Issues and pull requests are welcome. For security
problems, follow [SECURITY.md](SECURITY.md) instead of opening an issue.

## Setup

All tools are pinned in [`mise.toml`](mise.toml) and [`mise.lock`](mise.lock);
Go comes from the `toolchain` line in [`go.mod`](go.mod) and `GOTOOLCHAIN=local`
stops Go from downloading another one.

```bash
# https://mise.jdx.dev/getting-started.html
mise trust && mise install
mise tasks          # list the tasks
```

## Running Redis for the tests

Unit tests need nothing. The integration tests use Redis at `$REDIS_URL`
(default `localhost:6379`, password from `REDIS_PASSWORD`) and are skipped when
it is unreachable, except in CI (`CI` set), where that is a failure.

```bash
docker run -d --rm --name redis -p 127.0.0.1:6379:6379 redis:8-alpine
# or: redis-server --daemonize yes
mise run test-redis   # Redis 7 and 8 in containers, tests and a smoke test
```

## Checks

`mise run check` runs everything CI runs:

| Task | What it does |
|------|--------------|
| `mise run deps-check` | `go mod verify` and `go mod tidy -diff` |
| `mise run lint` | gofmt, `go vet`, golangci-lint (gosec, revive, errorlint, sloglint, ...) |
| `mise run lint-actions` | [jactionlint](https://github.com/jdx/jactionlint): workflow and Dependabot lint, security audit, shellcheck |
| `mise run vulncheck` | govulncheck |
| `mise run goreleaser-check` | validates `.goreleaser.yaml` |
| `mise run build` | builds `./redish` |
| `mise run test` | `go test -race` |
| `mise run snapshot` | GoReleaser snapshot build into `dist/` |

## Code layout

One `main` package at the repository root, so `go install github.com/dansailer/redish@latest` works:

| File | Purpose |
|------|---------|
| `main.go` | signal handling and exit code only |
| `run.go` | `run()`: the whole program, testable with injected stdin, stdout, stderr and env |
| `config.go` | flags, precedence, `redis.Options`, TLS, logger |
| `parse.go` | splitting input into commands and arguments (quotes, escapes) |
| `format.go` | printing replies (RESP2 and RESP3 types) |
| `version.go` | version from ldflags or `debug.ReadBuildInfo` |

Prefer table-driven tests; test through `run()` for behaviour a user sees.

## Pull requests

- Branch from `main`; `main` is protected and only takes squash merges.
- Required checks: `lint`, `redis-connectivity-test (7-alpine)` and `redis-connectivity-test (8-alpine)`.
- Use [Conventional Commits](https://www.conventionalcommits.org/) in the PR title
  (`feat:`, `fix:`, `docs:`, `chore:`, ...); it becomes the squashed commit.
- Update README.md when you change flags, output or exit codes.
- Pin new GitHub Actions to a full commit SHA with a version comment, and give
  each job only the permissions it needs.
