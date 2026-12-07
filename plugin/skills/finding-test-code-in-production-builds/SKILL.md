---
name: finding-test-code-in-production-builds
description: Finds test code linked into Go production programs, such as the testing package, net/http/httptest, testify, gomock, Testcontainers, fake data generators and test helper packages imported from non-test files, and prints the import chain and the file and line to change. Also reads compiled Go binaries. Use when a Go binary is bigger or starts slower than expected, when go list -deps or an SBOM shows testify, gomock or testcontainers in a production build, when a vulnerability scanner flags a test-only module in an image, when someone asks why testing flags or test helpers are in a binary, or to add a CI check that keeps test code out of shipped builds.
---

# Finding test code in production builds

Go links every package that a program's non-test files import, directly or through other packages, and runs each one's package initializers at startup. A helper such as `testutils.go` or `mock.go` that isn't named `_test.go` puts its imports into the production binary: `testing`, testify, gomock, Testcontainers with the Docker client, fixtures and whatever they import.

## Run the tool

It needs Go 1.22 or newer. It runs `go list -e -export -deps`, which compiles the packages as `go build` would, and never runs the code.

    sh "${CLAUDE_PLUGIN_ROOT}/scripts/run.sh" [--dir MODULE_DIR] [--goos OS --goarch ARCH] [--tags TAGS] [PACKAGES...]

- Without packages it checks every `main` package under `./...`. Pass `./cmd/server` to check one program.
- Use the build tags, GOOS and GOARCH of the production build. A file like `debug_linux.go` is only linked on Linux. Ask the user, or read the Dockerfile, Makefile, `.goreleaser.yaml` or CI workflow.
- For a compiled program, such as one copied out of a container image: `run.sh --binary FILE...`. A binary doesn't record imports, so run the source check afterwards to find the file to change.
- `--allow PATTERN` accepts a package that is production code by design. `--deny PATTERN` adds packages the team never wants in a build, such as `github.com/google/go-cmp/...`. Patterns are import paths, optionally ending in `/...`.
- `--format json` gives the findings in detail.

Exit codes: 0 means no test code, 1 means findings, 2 means bad options, and 3 means the input can't be trusted (a package that doesn't compile, a missing module, a damaged or cut-off file). With exit 3 there is no result, so never report the build as clean.

If `go list` needs to download modules and there is no network, say so and ask the user to run it where the module cache is filled.

## Read the result

- `TP101` (error): your code imports a known test package (testing, httptest, testify, gomock, Ginkgo, Testcontainers and others).
- `TP102` (error): your code imports a package of yours named like test code (testutil, mocks, fakes, xxxtest) that links known test packages.
- `TP103` (error): a package matches `--deny`.
- `TP104` (warn): your code imports a package named like test code, but it links no known test package. It may be production code with that name; ask before changing it.
- `TP201` (warn): a dependency imports a test package in a non-test file. The user can't edit it there.
- `TP301` to `TP303`: the same, found in a compiled binary.
- `TP901` (error): a `--list` file has no end marker, so it may be cut off. Run the tool on the source, or write the list with `--save`.

## Report

1. Group findings by the file to change. For each, give `file:line`, the test package, the programs that link it, and the chain from `main`.
2. Propose the smallest fix: rename a helper used only by its own package's tests to `_test.go`; move a helper shared by several packages' tests to a package that only `_test.go` files import (Go's convention is a name like `storetest`); generate mocks into `_test.go` files or a mocks package only tests import.
3. For `TP201`, name the module and version. Suggest checking for a newer version, reporting it upstream, or `--allow` if the team accepts it.
4. To keep it fixed, suggest a CI step: `go run github.com/GillMacedo/testinprod/plugin/scripts@v0.1.0 --fail-on error ./...` or `sh plugin/scripts/run.sh` from a checkout.
5. Say what wasn't checked: other GOOS, GOARCH or build tags, and packages the linker removes.

## Don't

Don't rename or move files unless the user asks. Don't call a build clean when the tool exited 3, or when it was run for a platform or tags other than the production build's.
