# redish

Quick, simple and small Redis command line client written in Go, inspired by
[Redli](https://github.com/IBM-Cloud/redli). One static binary for Linux,
macOS and Windows, with TLS and Redis 6+ ACL users.

## Installation

### Release binaries

Download the archive for your platform from the
[releases page](https://github.com/dansailer/redish/releases), check it
(see [Verifying a release](#verifying-a-release)) and put `redish` on your `PATH`.

```bash
VERSION=v1.0.0   # pick the latest release
curl -fsSLO "https://github.com/dansailer/redish/releases/download/${VERSION}/redish_Linux_x86_64.tar.gz"
tar -xzf redish_Linux_x86_64.tar.gz redish
```

### With Go

```bash
go install github.com/dansailer/redish@latest
```

`redish -version` then shows the module version and commit.

## Usage

```text
redish [flags]                     interactive, or read commands from stdin
redish [flags] -commands "C1;C2"   run commands separated by ';'
redish [flags] COMMAND [ARG...]    run one command
```

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-uri` | `localhost:6379` | Server as `host:port`, or a `redis://`, `rediss://` or `unix://` URL, e.g. `rediss://user@redis.example.com:6380/2` |
| `-user` | | Username (Redis 6+ ACL). Overrides the user of a URL |
| `-password` | | Password. Visible in the process list and shell history, prefer `REDIS_PASSWORD` |
| `-db` | `0` | Database number. Overrides the database of a URL |
| `-tls` | `false` | Use TLS (implied by `rediss://` and `-cacert`) |
| `-cacert` | | PEM file with the CA certificates to trust instead of the system roots |
| `-insecure` | `false` | Skip TLS certificate verification. Unsafe, for testing only |
| `-timeout` | `0` | Maximum wait for each reply, a Go duration such as `5s` or `2m`. `0` means no limit. Also applies to blocking commands, so keep it above their own timeout |
| `-dialTimeout` | `5s` | Maximum time to establish the connection, including the TLS handshake |
| `-commands` | | Commands to run, separated by `;` |
| `-logLevel` | `warn` | `debug`, `info`, `warn` or `error` (logs go to stderr) |
| `-version` | | Print the version and exit |
| `-h`, `-help` | | Print the help and exit |

Precedence: explicit flags, then the `-uri` URL, then the environment.

### Environment variables

| Variable | Description |
|----------|-------------|
| `REDIS_PASSWORD` | Password, used when neither `-password` nor the `-uri` URL sets one |

### Examples

```bash
# Interactive session with a local Redis (exit with "exit", "quit", Ctrl-D or Ctrl-C)
redish

# Remote server with an ACL user; the password comes from the environment
export REDIS_PASSWORD='s3cret'
redish -uri redis.example.com:6379 -user app

# TLS, verified against the system roots or your own CA
redish -uri rediss://redis.example.com:6380
redish -uri redis.example.com:6380 -tls -cacert ca.pem

# One command, or several
redish GET mykey
redish -commands 'SET greeting "hello world";GET greeting;DEL greeting'

# A script from a file or a pipe, one or more commands per line
redish < commands.txt
```

### Quoting

Arguments are separated by whitespace and commands by `;`, also in
interactive mode and on stdin. Use quotes for values with spaces or `;`:
`"..."` supports the escapes `\"`, `\\`, `\n`, `\r`, `\t` and `\xHH`; `'...'` is
literal (only `\'` is an escape). Arguments given on the command line
(`redish SET k "a b"`) are passed as they are, after your shell's quoting.

### Output and exit codes

Replies go to stdout, one value per line: nested arrays are indented by two
spaces per level, maps (for example `HGETALL`) are printed as key and value
lines sorted by key, and a missing value prints `nil`. Errors go to stderr as
`(error) ...`.

| Code | Meaning |
|------|---------|
| 0 | Success |
| 1 | Connection failed, or a command returned an error (with `-commands`, arguments or stdin; all commands still run) |
| 2 | Invalid flags or configuration |
| 130 | Interrupted by Ctrl-C or SIGTERM |

redish uses a single connection, so `SELECT`, `MULTI`/`EXEC` and `WATCH` work
across commands. It never resends a command after a network error. By default it
has no read timeout, so blocking commands such as `BLPOP key 0` wait like in
redis-cli and Ctrl-C aborts them; `-timeout 10s` limits the wait for every reply.

## Verifying a release

Each release has `checksums.txt`, a keyless cosign signature of it
(`checksums.txt.sigstore.json`), an SPDX SBOM per archive, and GitHub build
provenance attestations.

```bash
# Provenance of an archive (GitHub CLI)
gh attestation verify redish_Linux_x86_64.tar.gz --repo dansailer/redish

# Signature of checksums.txt, then the archive against it
cosign verify-blob --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/dansailer/redish/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
sha256sum --check --ignore-missing checksums.txt
```

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md). In short: install [mise](https://mise.jdx.dev/),
run `mise install`, start Redis, and run `mise run check`.

## Releasing

Releases are built by [.github/workflows/release.yml](.github/workflows/release.yml)
when a `v*` tag is pushed (release tags are protected):

1. The tests run against Redis 7 and 8.
2. GoReleaser builds reproducible archives, SBOMs and `checksums.txt` without publishing.
3. A separate job signs `checksums.txt` with cosign (GitHub OIDC), attests build
   provenance and creates the GitHub release with generated notes.

```bash
git tag -s v1.2.3 -m "v1.2.3"   # or -a for an annotated tag
git push origin v1.2.3
```

`mise run snapshot` builds the same artifacts locally without publishing or signing.
Do not publish from your machine; releases come only from CI.

## Security

Report vulnerabilities privately, see [SECURITY.md](SECURITY.md).

## License

MIT, see [LICENSE](LICENSE).
