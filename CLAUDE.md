# testinprod

Claude Code skill and Go CLI that finds test code linked into Go production programs: the `testing` package, `net/http/httptest`, testify, gomock, Testcontainers and other test libraries, and test helper packages of the user's own, imported from non-test files. It prints the import chain from `main` and the file and line to change. It reads the package graph from `go list -e -export -deps -json`, a saved list, or the function table of compiled programs.

## Architecture
All code is in `plugin/scripts`, one `package main` with no dependencies, so `go run` and `run.sh` need no setup. `golist.go` runs and parses `go list` and refuses broken input, `rules.go` says which packages are test code, `check.go` walks the package graph and builds findings, `binary.go` reads ELF, Mach-O and PE programs, and `main.go` has the flags and the text output. See `docs/architecture.md`.

`examples/leaky` and `examples/healthy` are separate modules. `tests/` has integration tests that build the command and run it on them, on real telegraf lists in `tests/testdata`, on cross-compiled programs and on broken input.

## Commands
- `make test`: gofmt, vet, the examples' own tests, unit tests and integration tests, with `-race`
- `make lint`: plugin and marketplace validation
- `make demo`: run the examples and the telegraf lists

## Conventions
- Standard library only. Never run the code being checked. Compiling it through `go list -export` is the most the tool does.
- Input that can't be trusted (a package that doesn't compile, a missing module, an empty, garbage or cut-off file, failed command output) exits 3 with no result. Never print a clean result when anything was unreadable.
- A package is test code only by a rule in `rules.go`: a known test package whose own docs say it is for tests, a `--deny` pattern, or a name rule. Name rules apply only to the user's own modules.
- Each finding has a stable `TPnnn` code. Don't reuse codes.
- Tests must not assume the machine they run on: pass `--goos` and `--goarch`, and pick cross-compile targets in the test.

## Do and don't
- Do add a test for what a change reports and for what it must not report, and keep `examples/healthy` and `tests/testdata/telegraf-after-fix.json` quiet.
- Don't add a package to the known list on a guess. Link its README or package doc in the pull request.

## Definition of done
`make test`, `make lint` and `make demo` pass, and `README.md`, `ROADMAP.md` and `CHANGELOG.md` are updated when relevant.
