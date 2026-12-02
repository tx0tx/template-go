# template-go

[![ci](https://github.com/tx0tx/template-go/actions/workflows/ci.yml/badge.svg)](https://github.com/tx0tx/template-go/actions/workflows/ci.yml)
<!-- public-only:begin -->
[![Go Reference](https://pkg.go.dev/badge/github.com/tx0tx/template-go.svg)](https://pkg.go.dev/github.com/tx0tx/template-go)
[![release](https://img.shields.io/github/v/release/tx0tx/template-go?filter=v*&sort=semver)](https://github.com/tx0tx/template-go/releases)
[![go](https://img.shields.io/github/go-mod/go-version/tx0tx/template-go)](go.mod)
[![license](https://img.shields.io/github/license/tx0tx/template-go)](LICENSE)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/tx0tx/template-go/badge)](https://scorecard.dev/viewer/?uri=github.com/tx0tx/template-go)
<!-- public-only:end -->

<!-- kinds:cli:begin -->
A Go command-line program that turns text into a URL-safe slug. Replace this line with what the project does.

```sh
go install github.com/tx0tx/template-go/cmd/template-go@latest
template-go "Hello, World"   # hello-world
```
<!-- kinds:cli:end -->
<!-- kinds:service:begin -->
A Go HTTP service. Replace this line with what the project does.

```sh
make build && bin/template-go serve        # listens on :8080; /healthz, /readyz
docker build -t template-go .
```
<!-- kinds:service:end -->
<!-- kinds:library:begin -->
A Go library. Replace this line with what the project does.

```sh
go get github.com/tx0tx/template-go/pkg/templatego
```
<!-- kinds:library:end -->

<!-- kinds:cli,service:begin -->
## Configuration

Settings come from, highest priority first: command-line flags, environment variables
(`TEMPLATE_GO_` prefix, nested keys joined by `_`, e.g. `TEMPLATE_GO_LOG_LEVEL`), an optional
`template-go.yaml` (in the working directory or `~/.config/template-go`, or the file named by
`--config`), then the defaults in `internal/config`. Commands receive a typed `config.Config`; add a
setting there with a `mapstructure` tag, a default and a check in `Validate`.
<!-- kinds:cli,service:end -->

## Development

`make help` lists the targets. `make ci` runs everything CI runs: tidy-check, generate-check, lint,
race tests with a coverage gate, govulncheck and the build. Tools are pinned in the Makefile and
installed into `./bin`.

<!-- template-only:begin -->
## Using this template

**Recommended: the generator.** It fetches this template's latest `main`, renames it, creates the
repository, pushes it and applies the org standard (settings, branch ruleset, security features, the
team grant that makes CODEOWNERS work):

```sh
go run github.com/tx0tx/template-go/cmd/newrepo@latest new my-repo --stack go --public   # or --private
go run github.com/tx0tx/template-go/cmd/newrepo@latest new my-repo --stack go --public --dry-run
```

`--dry-run` prints the file tree and every `gh`/`git` command and creates nothing. `new` refuses a
repository that already has commits. Kinds, with `--kind`:

| Kind | What you get |
|---|---|
| `cli` (default) | a cobra and viper program: `version`, an example command, typed config, testscript tests |
| `service` | an `http.Server` with every timeout set, `/healthz`, `/readyz`, pprof behind a config flag, OpenTelemetry tracing and metrics over OTLP (off unless configured), a distroless multi-arch Dockerfile, an `oci-publish` release job, a testcontainers integration test. `--connect` adds ConnectRPC with buf (lint, breaking checks, `make generate`) and a sample service with a server-streaming `List` |
| `library` | `pkg/<name>` with options, Example tests and a fuzz test, no `cmd/`, `apidiff` against the last tag, module provenance on release |

Flags: `--fuzz` adds the nightly fuzz workflow (off by default;
fuzz tests still run their seed corpus under `make test`), `--module`, `--org`, `--description`,
`--team`. Stacks: `go` now; `node` and `proto` are placeholders until their templates exist.

| | public | private |
|---|---|---|
| LICENSE, NOTICE, Scorecard workflow, README badges | yes | no |
| `main` ruleset copied from `tx0tx/retry` | yes | no: rulesets need GitHub Team, so `ci-gate` stays advisory |
| private vulnerability reporting, alerts | on | not set |

**By hand:** use **Use this template** on GitHub, clone, and run
`make init NAME=<repo> [MODULE=github.com/<owner>/<repo>] [VISIBILITY=private] [KIND=service] [CONNECT=1] [FUZZ=1]`. It runs the
same Go code as the generator (`internal/scaffold`), then deletes everything only the template needs.
GitHub does not copy repository settings, so also create the ruleset, turn on vulnerability reporting
and grant the team access yourself.

Either way, still needed by hand afterwards:

- Nothing for release-please: the workflows use the org-level `ORG_RELEASE_PLEASE_CLIENT_ID` variable and
  `ORG_RELEASE_PLEASE_PRIVATE_KEY` secret, which every repository can read. A repository outside the org needs
  its own App.
- The repository added to the Renovate app installation.
<!-- template-only:end -->
