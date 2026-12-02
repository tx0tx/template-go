# template-go

A Go repository generated from `tx0tx/template-go`. Use the Makefile; `make help` lists every target.

- `make check` is the fast pre-push subset (tidy, lint, tests); `make hooks` runs it on every push.
- `make ci` runs everything CI runs: tidy-check, generate-check, lint, cover, vuln, build.
- `tasks/todo.md` starts with a dated "Where we are" section: update it when a step finishes. `tasks/lessons.md` records
  rules learned from corrections. Decisions go in `docs/adrs/`.
- `make test PKG=./internal/slug/...` runs one package. `make fmt` formats. `make test-integration` runs the `integration`-tagged tests.
- `make bench` runs the benchmarks; `make bench-compare` compares them with `main` using benchstat.
- Tests: external `_test` packages, table-driven, `t.Parallel()`, `t.Context()`, no `time.Sleep`. CLI behavior is tested
  end to end with testscript (`cmd/*/testdata/script/*.txtar`); golden files use `internal/golden` (`go test -update`).
- Tools (golangci-lint, govulncheck) are pinned in the Makefile and installed into `./bin`; never use ones from PATH.
- `.golangci.yaml` is strict on purpose. Fix findings; a `//nolint:<linter> // <reason>` needs both.
- Commits are conventional (`feat:`, `fix:`, `chore:` ...); release-please reads them. Open a PR; never push to `main`.
- CI is `tx0tx/github` reusable workflows at `@v2`; `ci-gate` is the only required check.

## Layout

The repository follows [golang-standards/project-layout](https://github.com/golang-standards/project-layout).
Create a directory only when something goes in it.

| Directory | Holds |
|---|---|
| `cmd/<name>/` | User-facing binaries. `main.go` is thin: flags, wiring, exit codes |
| `pkg/<name>/` | Library packages other modules import. The module root holds no Go packages |
| `internal/<name>/` | Code private to the module |
| `api/` | Specifications: OpenAPI, JSON Schema, protobuf, pinned upstream specs with a `SOURCES.md` |
| `tools/<name>/` | Maintenance programs run by `make` or `go generate` (generators, extractors); never shipped |
| `scripts/`, `configs/`, `deployments/`, `docs/`, `examples/`, `test/` | Only as needed |
| `testdata/` | Fixtures, next to the tests that read them |

- A `main` package lives only in `cmd/` or `tools/`, never inside `internal/` or `pkg/`. One program per job.
- Directory and package names never collide or differ by a letter (no `spec/` next to `specs/`).
- `//go:generate` goes in the package that owns the output; generated files are `*_gen.go`, marked
  `linguist-generated=true` in `.gitattributes`.
- No `src/`, `util/`, `common/` or `helpers/` packages.
- Moving a package into or out of `pkg/` changes its import path: before v1 use a `refactor!:` commit;
  after v1 it needs a new major version.
