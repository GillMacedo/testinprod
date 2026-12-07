# Changelog

All notable changes are documented here, in [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) format. This project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-07

### Added
- Check every `main` package for test code linked from non-test files, using `go list -e -export -deps`, with `--goos`, `--goarch` and `--tags` for the production build.
- Known test packages: `testing`, `testing/...`, `net/http/httptest`, testify, gomock (both module paths), Ginkgo, Gomega, Testcontainers, dockertest, go-sqlmock, pgxmock, miniredis, httpmock, gock, goleak, gotest.tools, quicktest, is, go-testdeep, GoConvey, Goblin, leaktest, goldie, go-snaps, cupaloy, testscript, gofakeit, faker, zaptest, envtest and the controller-runtime and client-go fake clients.
- Name rules for the user's own packages (testutil, mocks, fakes, `xxxtest` next to `xxx`), applied only to the main module, go.work modules and modules replaced by a local folder.
- Findings TP101 to TP104 and TP201 with the import's file and line, the programs that link it, the chain from `main` and the test packages it brings in.
- `--binary` reads ELF, Mach-O and PE programs, stripped or not, and reports TP301 to TP303 from their function tables.
- `--save` and `--list` to check a package list later, with an end marker that detects cut-off files, and TP901 for lists without it.
- `--allow`, `--deny`, text and JSON output, and `--fail-on`.
- Exit code 3, with no result, for packages that don't compile, missing modules, and empty, garbage, cut-off or failed-command input.
- `finding-test-code-in-production-builds` skill and plugin manifest.
