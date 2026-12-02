---
id: ADR-0001
title: Starting choices inherited from the org Go template
status: accepted
date: 2026-12-02
deciders: [jplimack]
---

## Context

A Go repository in the org starts from a template so that every one begins green and consistent. These are the
choices that come with it, recorded once so a repository can see what it inherited and change a choice on purpose.

## Decision

- **CLI:** cobra for commands and viper for configuration. Viper is never used directly by commands: the root
  command's `PersistentPreRunE` builds one typed `config.Config` (flags, then `<NAME>_` environment variables, then an
  optional config file, then defaults) from a fresh `viper.New()` and hands it to the subcommands.
- **Logging:** the standard library's `log/slog`, with the handler and level taken from the typed config. No
  third-party logger.
- **Layout:** `cmd/<name>` holds a thin `main`; code lives under `internal/`; libraries go in `pkg/`. The module
  root holds no Go package.
- **Shutdown:** `main` is `os.Exit(run())`; `run` owns a `signal.NotifyContext` and every goroutine has a
  context-based way out.
- **Tooling:** pinned tools installed into `./bin` by the Makefile; golangci-lint v2 with a strict config;
  `make ci` runs what CI runs, `make check` is the fast pre-push subset.
- **CI and release:** the shared reusable workflows in `tx0tx/github` at `@v2`, one required check (`ci-gate`),
  release-please for versions, go-release for attested binaries. CodeQL is not used.
- **Kinds:** a repository is a `cli`, a `service` or a `library`, chosen when it is generated; the rest of the
  choices here are shared.
- **Fuzzing:** native fuzz tests run their seed corpus under `make test`; the nightly fuzz workflow is opt-in.

## Alternatives considered

- Flag-only parsing with the standard library: simpler, but no environment or file configuration.
- Calling viper from commands: easy, but untyped and hard to test; a typed struct is validated once.
- A third-party logger: not needed once `log/slog` exists.

## Consequences

Two dependencies beyond the standard library (cobra, viper) and `golang.org/x/sync` for errgroup. Changing any
choice here should add an ADR that supersedes this one.
