# template-go

[![ci](https://github.com/tx0tx/template-go/actions/workflows/ci.yml/badge.svg)](https://github.com/tx0tx/template-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/tx0tx/template-go.svg)](https://pkg.go.dev/github.com/tx0tx/template-go)
[![release](https://img.shields.io/github/v/release/tx0tx/template-go?filter=v*&sort=semver)](https://github.com/tx0tx/template-go/releases)
[![go](https://img.shields.io/github/go-mod/go-version/tx0tx/template-go)](go.mod)
[![license](https://img.shields.io/github/license/tx0tx/template-go)](LICENSE)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/tx0tx/template-go/badge)](https://scorecard.dev/viewer/?uri=github.com/tx0tx/template-go)

A Go command-line program that turns text into a URL-safe slug. Replace this line with what the project does.

```sh
go install github.com/tx0tx/template-go/cmd/template-go@latest
template-go "Hello, World"   # hello-world
```

## Configuration

Settings come from, highest priority first: command-line flags, environment variables
(`TEMPLATE_GO_` prefix, nested keys joined by `_`, e.g. `TEMPLATE_GO_SLUG_MAX_LENGTH`), an optional
`template-go.yaml` (in the working directory or `~/.config/template-go`, or the file named by
`--config`), then the defaults in `internal/config`. Commands receive a typed `config.Config`; add a
setting there with a `mapstructure` tag, a default and a check in `Validate`.

```sh
template-go --log-format json slug --max-length 12 "A long title here"
```

## Development

`make help` lists the targets. `make ci` runs everything CI runs: tidy-check, generate-check, lint,
race tests with a coverage gate, govulncheck and the build. Tools are pinned in the Makefile and
installed into `./bin`.

<!-- template-only:begin -->
## Using this template

1. On GitHub choose **Use this template**, then **Create a new repository** under `tx0tx`.
2. Clone it and run `make init NAME=<repo>`; add `FUZZ=1` for the nightly fuzz workflow (off by default; fuzz tests still run their seed corpus under `make test`). Pass `MODULE=github.com/<owner>/<repo>` when the module
   path is not `github.com/tx0tx/<repo>`. It renames the module, `cmd/` directory, badges, NOTICE and
   release workflow, drops the template-only parts of the CI workflows, then deletes itself.
3. Run `make ci`, edit the README hook line, and open a pull request.

GitHub does not copy repository settings. On each new repository, also:

- Create the `main` branch ruleset: pull request required, `ci-gate` as the only required check,
  no force pushes or deletion.
- Set the `APP_CLIENT_ID` variable and `APP_PRIVATE_KEY` secret for the release-please GitHub App
  (without them release PRs are opened with `GITHUB_TOKEN` and get no CI).
- Turn on private vulnerability reporting and Dependabot alerts.
- Install the Renovate app.
<!-- template-only:end -->
