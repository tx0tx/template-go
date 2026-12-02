# Changelog

## 1.0.0 (2026-12-02)


### Features

* cobra and viper CLI with typed config, slog and signal-aware main ([d619cd4](https://github.com/tx0tx/template-go/commit/d619cd4e649b1d65be1a143ca25d5641a82e9c2f))
* newrepo generator, one Go implementation of make init ([5c06901](https://github.com/tx0tx/template-go/commit/5c06901db28d76866ff5e9c9d866fdd79bc584e4))
* service and library kinds, optional ConnectRPC with buf ([05902a6](https://github.com/tx0tx/template-go/commit/05902a66e10328eff3bf8fba4fe846e6751a0e52))
* workflow files, make check and a pre-push hook ([3c759a8](https://github.com/tx0tx/template-go/commit/3c759a8b46fd6b6a95aeaffbca931ae6c761f0c4))


### Bug Fixes

* dry run commits nothing, real runs need a git identity, tests ignore CI leftovers ([2948e3f](https://github.com/tx0tx/template-go/commit/2948e3fb8c2a1ae91071c950274047bfc805969e))
* generated repositories keep internal/golden and lint against their own module ([ce71f0f](https://github.com/tx0tx/template-go/commit/ce71f0ff652d32e6deefae27919eb9583a8df931))
