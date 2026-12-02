# template-go

A Go repository generated from `tx0tx/template-go`. Use the Makefile; `make help` lists every target.

- `make ci` runs everything CI runs: tidy-check, generate-check, lint, cover, vuln, build.
- `make test PKG=./internal/slug/...` runs one package. `make fmt` formats.
- Tools (golangci-lint, govulncheck) are pinned in the Makefile and installed into `./bin`; never use ones from PATH.
- `.golangci.yaml` is strict on purpose. Fix findings; a `//nolint:<linter> // <reason>` needs both.
- Commits are conventional (`feat:`, `fix:`, `chore:` ...); release-please reads them. Open a PR; never push to `main`.
- CI is `tx0tx/github` reusable workflows at `@v2`; `ci-gate` is the only required check.
