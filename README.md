# testinprod: find test code linked into Go production binaries

[![CI](https://github.com/GillMacedo/testinprod/actions/workflows/ci.yml/badge.svg)](https://github.com/GillMacedo/testinprod/actions/workflows/ci.yml) [![MIT license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

**A Claude Code skill and Go CLI that finds the `testing` package, `httptest`, testify, gomock, Testcontainers, mocks and test helpers linked into your Go programs, and prints the import chain and the file and line to change. For Go teams who want test code out of the binaries they ship, and a CI check that keeps it out.**

A file named `testutils.go` or `mock.go` is compiled into the program, because only `_test.go` files are left out. Whatever it imports comes along: `testing`, testify and its YAML and diff libraries, gomock, or Testcontainers with the Docker client. Go runs the package initializers of every linked package at each start. Nothing fails, so it goes unnoticed:

- In telegraf, a helper in `processors/filepath` linked Testcontainers into the shipped binary, and its `init()` cost up to two minutes of startup on machines with many processes ([telegraf#19373](https://github.com/influxdata/telegraf/issues/19373)). Their dependency check listed Testcontainers the whole time and still passed.
- In ssv, three `testutils.go` files linked test fixtures into the node. The pull request that moves them reports package init going from about 870 ms to 10 ms for `ssvnode --help` ([ssv#3216](https://github.com/ssvlabs/ssv/pull/3216)).
- In status-go, testify and gofakeit were linked into every mobile build ([status-app#22665](https://github.com/status-im/status-app/issues/22665)).

`testinprod` lists the packages linked into each `main` package with `go list`, finds the test packages among them, and reports each import where non-test code first reaches test code. It can also read a compiled binary, such as one copied out of a container image.

## What you can ask Claude

- "Why is testify in our production binary, and which file brings it in?"
- "Our scanner flags docker/docker in the api image, but we only use Testcontainers in tests. Is it linked?"
- "Check every program in this repo for test code, for linux/amd64 with our release build tags."
- "Add a CI step that fails when a mock or test helper gets linked into a service."

## Install

As a Claude Code plugin:

    claude plugin marketplace add GillMacedo/testinprod
    claude plugin install testinprod@testinprod-marketplace

The skill builds the tool from source with Go 1.22 or newer. It has no dependencies. To run it yourself, clone the repo and use `go run ./plugin/scripts`, or `sh plugin/scripts/run.sh` from any folder. In CI, `go run github.com/GillMacedo/testinprod/plugin/scripts@v0.1.0 --fail-on error ./...` runs it without a clone.

## Example

`examples/leaky` is a small shop with two programs. `internal/store/fixtures.go` has a `NewTestStore(t testing.TB)` helper that tests in several packages use, so it isn't a `_test.go` file. `internal/web/helpers.go` wraps `internal/testutil`, which uses `httptest`. Both programs link the store, and `api` links the web package:

    $ go run ./plugin/scripts --fail-on never --goos linux --goarch amd64 --dir examples/leaky
    testinprod: 2 programs (go list ./..., GOOS=linux GOARCH=amd64)
      example.com/shop/cmd/api
      example.com/shop/cmd/worker

    ERROR TP101 examples/leaky/internal/store/fixtures.go:3  example.com/shop/internal/store imports testing
      testing is Go's test framework.
      Linked into: example.com/shop/cmd/api, example.com/shop/cmd/worker
      Chain: example.com/shop/cmd/api -> example.com/shop/internal/store -> testing
      Fix: If only this package's tests use fixtures.go, rename it to fixtures_test.go. If tests in other packages use it, move it to a package that only _test.go files import, such as storetest.

    ERROR TP101 examples/leaky/internal/web/helpers.go:5  example.com/shop/internal/web imports testing
      testing is Go's test framework.
      Linked into: example.com/shop/cmd/api
      Chain: example.com/shop/cmd/api -> example.com/shop/internal/web -> testing
      Fix: If only this package's tests use helpers.go, rename it to helpers_test.go. If tests in other packages use it, move it to a package that only _test.go files import, such as webtest.

    ERROR TP102 examples/leaky/internal/web/helpers.go:7  example.com/shop/internal/web imports example.com/shop/internal/testutil
      example.com/shop/internal/testutil is named like test code (path element testutil).
      Linked into: example.com/shop/cmd/api
      Chain: example.com/shop/cmd/api -> example.com/shop/internal/web -> example.com/shop/internal/testutil
      Also brings in: net/http/httptest, testing
      Fix: If example.com/shop/internal/testutil is only for tests, import it from _test.go files only. If it is production code, pass --allow example.com/shop/internal/testutil.

    Result: 3 findings (3 errors, 0 warnings) where test code is linked into production programs.
    testinprod checked the packages linked for this platform and these build tags. Other GOOS, GOARCH or tags can link other packages.

`--fail-on never` is here only so the README's examples exit 0. Without it, findings exit 1. `--goos` and `--goarch` make the example print the same on every machine; without them, testinprod checks the platform `go env` reports.

`examples/healthy` is the same shop arranged the usual way: the fixtures are in `internal/store/storetest`, which only `_test.go` files import, and `helpers.go` is `helpers_test.go`. The tests still pass and nothing is reported:

    $ go run ./plugin/scripts --goos linux --goarch amd64 --dir examples/healthy
    testinprod: 2 programs (go list ./..., GOOS=linux GOARCH=amd64)
      example.com/shop/cmd/api
      example.com/shop/cmd/worker

    Result: no test code found in 2 programs.
    testinprod checked the packages linked for this platform and these build tags. Other GOOS, GOARCH or tags can link other packages.

### On real code

`tests/testdata/telegraf-before-fix.json` is the package list of telegraf's `cmd/telegraf` at commit dc58671c0, just before its fix, built for linux/amd64 with telegraf's `custom` build tag and four plugins, written by `testinprod --save`. Local paths were removed from the file (see `tests/testdata/NOTICE.md`), so the findings have no file and line here. On a checkout, they do, such as `plugins/common/psutil/mock_ps.go:10`:

    $ go run ./plugin/scripts --fail-on never --list tests/testdata/telegraf-before-fix.json
    testinprod: 1 program (tests/testdata/telegraf-before-fix.json, GOOS=linux GOARCH=amd64 -tags custom,inputs.conntrack,inputs.libvirt,outputs.cloud_pubsub,processors.filepath)
      github.com/influxdata/telegraf/cmd/telegraf

    ERROR TP101 github.com/influxdata/telegraf/plugins/common/psutil imports github.com/stretchr/testify/mock
      github.com/stretchr/testify/mock is testify, an assertion and mocking library for tests.
      Linked into: github.com/influxdata/telegraf/cmd/telegraf
      Chain: github.com/influxdata/telegraf/cmd/telegraf -> github.com/influxdata/telegraf/plugins/inputs/all -> github.com/influxdata/telegraf/plugins/inputs/conntrack -> github.com/influxdata/telegraf/plugins/common/psutil -> github.com/stretchr/testify/mock
      Also brings in: github.com/stretchr/testify/assert, github.com/stretchr/testify/assert/yaml, net/http/httptest, testing
      Fix: Move the code that imports github.com/stretchr/testify/mock into _test.go files, or into a package that only _test.go files import.

    ERROR TP101 github.com/influxdata/telegraf/plugins/inputs/libvirt imports github.com/stretchr/testify/mock
      github.com/stretchr/testify/mock is testify, an assertion and mocking library for tests.
      Linked into: github.com/influxdata/telegraf/cmd/telegraf
      Chain: github.com/influxdata/telegraf/cmd/telegraf -> github.com/influxdata/telegraf/plugins/inputs/all -> github.com/influxdata/telegraf/plugins/inputs/libvirt -> github.com/stretchr/testify/mock
      Also brings in: github.com/stretchr/testify/assert, github.com/stretchr/testify/assert/yaml, net/http/httptest, testing
      Fix: Move the code that imports github.com/stretchr/testify/mock into _test.go files, or into a package that only _test.go files import.

    ERROR TP101 github.com/influxdata/telegraf/plugins/outputs/cloud_pubsub imports github.com/stretchr/testify/require
      github.com/stretchr/testify/require is testify, an assertion and mocking library for tests.
      Linked into: github.com/influxdata/telegraf/cmd/telegraf
      Chain: github.com/influxdata/telegraf/cmd/telegraf -> github.com/influxdata/telegraf/plugins/outputs/all -> github.com/influxdata/telegraf/plugins/outputs/cloud_pubsub -> github.com/stretchr/testify/require
      Also brings in: github.com/stretchr/testify/assert, github.com/stretchr/testify/assert/yaml, net/http/httptest, testing
      Fix: Move the code that imports github.com/stretchr/testify/require into _test.go files, or into a package that only _test.go files import.

    ERROR TP101 github.com/influxdata/telegraf/plugins/outputs/cloud_pubsub imports testing
      testing is Go's test framework.
      Linked into: github.com/influxdata/telegraf/cmd/telegraf
      Chain: github.com/influxdata/telegraf/cmd/telegraf -> github.com/influxdata/telegraf/plugins/outputs/all -> github.com/influxdata/telegraf/plugins/outputs/cloud_pubsub -> testing
      Fix: Move the code that imports testing into _test.go files, or into a package that only _test.go files import.

    ERROR TP101 github.com/influxdata/telegraf/plugins/processors/filepath imports testing
      testing is Go's test framework.
      Linked into: github.com/influxdata/telegraf/cmd/telegraf
      Chain: github.com/influxdata/telegraf/cmd/telegraf -> github.com/influxdata/telegraf/plugins/processors/all -> github.com/influxdata/telegraf/plugins/processors/filepath -> testing
      Fix: Move the code that imports testing into _test.go files, or into a package that only _test.go files import.

    ERROR TP101 github.com/influxdata/telegraf/plugins/serializers imports testing
      testing is Go's test framework.
      Linked into: github.com/influxdata/telegraf/cmd/telegraf
      Chain: github.com/influxdata/telegraf/cmd/telegraf -> github.com/influxdata/telegraf/plugins/serializers -> testing
      Fix: Move the code that imports testing into _test.go files, or into a package that only _test.go files import.

    ERROR TP102 github.com/influxdata/telegraf/plugins/processors/filepath imports github.com/influxdata/telegraf/testutil
      github.com/influxdata/telegraf/testutil is named like test code (path element testutil).
      Linked into: github.com/influxdata/telegraf/cmd/telegraf
      Chain: github.com/influxdata/telegraf/cmd/telegraf -> github.com/influxdata/telegraf/plugins/processors/all -> github.com/influxdata/telegraf/plugins/processors/filepath -> github.com/influxdata/telegraf/testutil
      Also brings in: github.com/stretchr/testify/assert, github.com/stretchr/testify/assert/yaml, github.com/stretchr/testify/require, github.com/testcontainers/testcontainers-go, github.com/testcontainers/testcontainers-go/exec, github.com/testcontainers/testcontainers-go/internal and 7 more
      Fix: If github.com/influxdata/telegraf/testutil is only for tests, import it from _test.go files only. If it is production code, pass --allow github.com/influxdata/telegraf/testutil.

    Result: 7 findings (7 errors, 0 warnings) where test code is linked into production programs.
    testinprod checked the packages linked for this platform and these build tags. Other GOOS, GOARCH or tags can link other packages.

Each of the seven was later fixed by telegraf's maintainers, by moving the code into `_test.go` files or a test-only package: 02b24a331 (filepath), #19435 (the psutil mock), #19461 (cloud_pubsub), #19496 (libvirt) and a move of the serializers' benchmark data. The same build at commit f31182a3c on master is clean:

    $ go run ./plugin/scripts --list tests/testdata/telegraf-after-fix.json
    testinprod: 1 program (tests/testdata/telegraf-after-fix.json, GOOS=linux GOARCH=amd64 -tags custom,inputs.conntrack,inputs.libvirt,outputs.cloud_pubsub,processors.filepath)
      github.com/influxdata/telegraf/cmd/telegraf

    Result: no test code found in 1 program.
    testinprod checked the packages linked for this platform and these build tags. Other GOOS, GOARCH or tags can link other packages.

### Compiled programs

`--binary` reads ELF, Mach-O and PE files, also when stripped with `-ldflags=-s`. A binary doesn't record which import brought a package in, so it names the package and its module. Recorded with Go 1.27.4 on `examples/leaky`, built for linux/amd64 with `-ldflags=-s`:

    ./testinprod --binary api
    testinprod: 1 program (functions in the compiled programs, GOOS=linux GOARCH=amd64)
      api (example.com/shop/cmd/api)

    ERROR TP301 net/http/httptest is linked into api (1 function)
      net/http/httptest is the standard library's HTTP test server and recorder.
      Fix: A binary doesn't record which import brought net/http/httptest in. Run testinprod on the program's source to find the import and the file to change.

    ERROR TP301 testing is linked into api (1 function)
      testing is Go's test framework.
      Fix: A binary doesn't record which import brought testing in. Run testinprod on the program's source to find the import and the file to change.

    Result: 2 findings (2 errors, 0 warnings) where test code is linked into production programs.
    testinprod read the functions linked into these files. Code the linker removed, or inlined everywhere, isn't counted.

On telegraf's linux/amd64 build from before the fix, stripped, it reports testify/assert, testify/mock, Testcontainers, `httptest` and `testing`. The build from master is clean.

### Input it can't trust

When a package doesn't compile, a module is missing, or a file is empty, cut off or holds an error message, testinprod prints why and exits 3, whatever `--fail-on` says. Here `store.go` has a typo:

    ./testinprod --dir examples/leaky
    testinprod: can't trust this input, so there is no result.
    go list reported errors, so the build is broken and the package graph can't be trusted (go list in examples/leaky):
      example.com/shop/internal/store: # example.com/shop/internal/store internal/store/store.go:22:11: s.itemz undefined (type *Store has no field or method itemz)

## Usage

    testinprod [--dir DIR] [--goos OS] [--goarch ARCH] [--tags TAGS] [--save FILE] [PACKAGES...]
    testinprod --list FILE
    testinprod --binary FILE...

    common flags: [--allow PATTERN]... [--deny PATTERN]... [--format text|json] [--fail-on warn|error|never]

- `PACKAGES` are go list patterns, `./...` by default. Every `main` package among them is checked. Use the GOOS, GOARCH and build tags of the production build, because they decide which files are compiled.
- testinprod runs `go list -e -export -deps -json` in `--dir`. `-export` compiles each package as `go build` would, so a package with a syntax or type error is reported as broken; plain `go list -e` lists it as fine. The code is never run. go list may download modules, like `go build`.
- `--save FILE` also writes the list, with an end marker, and `--list FILE` checks it later or on another machine. A list written by plain `go list -json` works too, but without the marker testinprod can't tell a file cut between two packages from a complete one, so it adds TP901.
- `--binary FILE...` checks compiled programs.
- `--allow PATTERN` accepts a package and what only it brings in. `--deny PATTERN` reports more packages, such as `github.com/google/go-cmp/...`, whose docs say it is meant for tests. A pattern is an import path, or one ending in `/...` for everything below it. Both flags can repeat or take a comma-separated list.
- `--format json` prints the programs and findings for scripts and agents.

| Exit code | Meaning |
|---|---|
| 0 | No finding at the `--fail-on` level, or `--fail-on never` |
| 1 | Findings at the `--fail-on` level: `warn` by default |
| 2 | Bad options |
| 3 | The input can't be trusted. No result is printed, whatever `--fail-on` says |

In CI, `--fail-on error` fails on test code in your own modules and lets warnings about dependencies through.

## Findings

| Code | Level | Meaning |
|---|---|---|
| TP101 | error | Your code imports a known test package |
| TP102 | error | Your code imports a package of yours named like test code (testutil, mocks, fakes, `storetest`) that links known test packages |
| TP103 | error | A package matches `--deny` |
| TP104 | warn | Your code imports a package of yours named like test code that links no known test package. It may be production code with that name, like telegraf's `inputs/mock` plugin |
| TP201 | warn | A dependency imports a known test package from a non-test file |
| TP301 | error | A compiled program contains code from a known test package |
| TP302 | warn | A compiled program contains code from a package of its main module named like test code |
| TP303 | error | A compiled program contains code from a package that matches `--deny` |
| TP901 | error | A `--list` file has no end marker, so it may be cut off and programs may be missing |

"Your code" is the main module, go.work modules and modules replaced by a local folder. Each finding reports the first import where non-test code reaches test code. What that package imports in turn is listed under "Also brings in", so a helper that uses testify is one finding.

Known test packages: `testing` and `testing/...`, `net/http/httptest`, testify, gomock (`github.com/golang/mock` and `go.uber.org/mock`), Ginkgo, Gomega, Testcontainers, dockertest, go-sqlmock, pgxmock, miniredis, httpmock, gock, goleak, gotest.tools, quicktest, `matryer/is`, go-testdeep, GoConvey, Goblin, leaktest, goldie, go-snaps, cupaloy, testscript, gofakeit, two `faker` packages, zaptest, envtest, and the controller-runtime and client-go fake clients. The list, with a one-line description of each, is in `plugin/scripts/rules.go`.

Name rules apply to your code only: a path element `testutil(s)`, `testhelper(s)`, `testing`, `testdata`, `testenv`, `testfixtures`, `testsupport`, `testcommon`, `testkit`, `testserver`, `testlib`, `testtools`, `mock(s)`, `fake(s)`, `test(s)` or `e2e`, a last element starting with `mock` or `fake`, or one ending in `test` when a package named by the rest exists (`storetest` next to `store`, so `speedtest` alone doesn't match). Dependencies aren't checked by name, because some name production packages `fake` or `testing` on purpose; client-go's typed clients import `k8s.io/client-go/testing`.

## How it compares

- **`go list -deps ./cmd/app | grep testify`** is what telegraf's issue suggests, and it works for one package name. testinprod adds the list of test packages, the import that brings each in, its file and line, and the refusal of broken builds.
- **depguard** (a golangci-lint linter) can deny imports such as testify in non-test files. It checks each file's own imports against a list you configure, so it also flags a helper package that only tests import, which is fine, and it doesn't see what a program links through other packages or dependencies.
- **gomodguard** blocks modules listed in `go.mod` as direct dependencies. testify is usually there for tests, which is fine.
- **SBOM and license tools** list the modules a binary contains. telegraf's own check listed Testcontainers and passed, because it checked licenses.

GitHub and web searches on 2026-12-07 for test code in production binaries, testify linked into binaries, testcontainers in production builds and test dependency checks found the issues above and no tool that reports this.

## Limits

- **One platform and tag set per run.** Files for other GOOS, GOARCH or build tags aren't seen. Run once per target you ship.
- **Package level.** A package counts as linked when its imports reach it, as `go build` does. The linker may then drop unused functions, but package initializers still run. `--binary` shows what survived linking.
- **Known list and name rules.** A test library that isn't in the list and isn't named like test code isn't found. Add it with `--deny`, or open an issue.
- **Name rules guess.** A production package named `mock` or `fake` gets TP104, a warning. Use `--allow` for it.
- **A list cut between two packages.** A `--list` file without the end marker that `--save` writes can't be checked for this, so it gets TP901, an error, and is never reported clean.
- **Binaries.** Without an import graph, a binary finding names the package and module, not the file. A package whose functions were all inlined or removed isn't counted. Go 1.18 or newer is needed for the build information and function table.
- **go list needs the modules.** Without network access and an empty module cache, go list fails and testinprod exits 3.

## FAQ

**Why is testify in my Go binary?** A non-test file imports it, directly or through another package: usually a `mock.go`, `testutils.go` or fixtures file that isn't named `_test.go`, or a generated mock. `testinprod ./cmd/yourapp` prints the file and line and the chain from `main`.

**Are `_test.go` files compiled into the binary?** No. `go build` leaves them out. Only their imports are test-only. A helper in a file without the `_test.go` suffix is compiled into the package and linked into every program that imports the package.

**Does an unused import of `testing` cost anything?** The package is linked and its initializers run at startup, as for every imported package. How much that costs depends on the package: `testing` itself is small, while Testcontainers, test fixtures and fake data generators can be large, as the telegraf and ssv cases above show.

**How do I share test helpers between packages without linking them?** Put them in a separate package that only `_test.go` files import. The standard library does this with `net/http/httptest` and `testing/fstest`, and a common name is the package name plus `test`, such as `storetest`.

**How do I keep it from coming back?** Run `testinprod --fail-on error` in CI with the GOOS, GOARCH and tags of your release build.

**Does it run my code?** No. It runs `go list`, which compiles packages, and reads compiled files. It never runs a program or a test.

**Is it an MCP server?** No. It's a skill with a Go program and a script that builds it, so Go is all it needs.

## Tested on

- Unit tests for pattern matching, the name rules (including words such as `latest` and `speedtest`), classification, findings on a synthetic graph with allow and deny lists, local replace modules, and the list parser, which refuses a cut at every byte of a list with an end marker.
- Integration tests that build the command and run it on both examples, on both telegraf lists, on every 4999th byte and 30 package boundaries of the real telegraf list, and on modules with a type error, a syntax error, a missing import, a broken dependency, a bad or missing `go.mod`, no `main` package and a file cut off partway. Each broken case is checked with `--fail-on warn`, `error`, `never` and `--format json`, and must exit 3 without a result. `--binary` is tested on the examples built for linux/amd64, darwin/arm64, windows/amd64 and linux/386, stripped and not, and on empty, text, random, failed build and run output, files without build information, and cuts at 11 points and 1 to 4096 bytes short of the end. The targets are chosen by the tests, not the machine.
- Real code, on 2026-12-07, with Go 1.27.4 on linux/arm64 and the tool also built with Go 1.22.12:
  - telegraf before its fix, full `cmd/telegraf` for linux/arm64: the 7 errors above plus `plugins/inputs/intel_dlb/ras_reader_mock.go`, which #19462 later moved, so all 8 match later fixes. Warnings: the `inputs/mock` plugin (production code, TP104), and `apache/thrift` v0.24.0 and `likexian/gokit/assert`, dependencies that import `testing` from non-test files. That list was written by plain go list, so it also got TP901. telegraf master, run on the checkout: no errors, and 3 warnings: the `inputs/mock` plugin, `gokit/assert`, and `stmcginnis/gofish/schemas/testutil.go`.
  - ssv `cmd/ssvnode` at 304ef0a: 11 errors, including the `ibft/storage/testutils.go` and `ssvsigner/ekm/mock.go` imports that ssv#3216 moves, and seven gomock mocks in non-test files.
  - fzf: clean. node_exporter for linux: one warning, `hodgesds/perf-utils` imports `testing` in `utils.go`. node_exporter for darwin from Linux is refused with exit 3, because its darwin collectors need cgo and don't compile when cross-compiling.
  - Binaries of telegraf before and after the fix, linux/amd64, stripped and not.
- Not tested: Windows and macOS hosts (only cross-compiled binaries), go.work workspaces with several modules, GOPATH mode, gccgo binaries, and a fresh Claude session using the skill. `go run github.com/GillMacedo/testinprod/plugin/scripts@v0.1.0` can only work once the tag exists, so it wasn't run before release.

## Contributing

Contributions are welcome, from people and from people working with AI agents. See [CONTRIBUTING.md](CONTRIBUTING.md). Good first issues are [listed here](https://github.com/GillMacedo/testinprod/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22).

### How pull requests work

1. **Open a PR.** Fork the repo, work on a branch, and keep it to one change. Write a title that says what changes for users, because it becomes the changelog line: `feat:` goes under Added and `fix:` under Fixed.
2. **Automatic check.** Code changes need tests, and `make test` must pass. Changes over 30 lines need a linked open issue (`Closes #<number>`), and a PR can have at most 800 changed lines. If something is missing, a comment tells you what to fix.
3. **Review.** Claude reviews each PR automatically. Code PRs also get a security review and are tested in a sandbox. The review then merges the PR or asks for changes, and a small problem may become a follow-up issue instead. A PR with no new commit 14 days after a change request is closed, and you can reopen it. PRs that change CI, agent settings, npm or Python dependencies, vendored code or build files can't be merged this way, and a comment says so. The same goes for anything the security review doesn't clear.
4. **Release.** A merge that changes what users install becomes a new version within about two hours, with a GitHub Release and, if the project has one, its npm package. Docs and CI changes wait for the next release.

## AI disclosure

This project was largely generated with Claude Code and reviewed by its maintainer.

## About me

I'm Giulliano Macedo, and I build developer tools at GoTech Solutions. Follow along or get in touch:

- GitHub: [GillMacedo](https://github.com/GillMacedo)
- LinkedIn: [giulliano](https://www.linkedin.com/in/giulliano/)
- X: [@giumacedo](https://x.com/giumacedo)

If `testinprod` saved you some prompts, a star helps others find it.

---

Built by [Giulliano Macedo](https://github.com/GillMacedo), GoTech Solutions · [LinkedIn](https://www.linkedin.com/in/giulliano/) · [X](https://x.com/giumacedo)
