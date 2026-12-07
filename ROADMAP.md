# Roadmap

## Next
- A GitHub Action wrapper that runs testinprod on every `main` package for each GOOS and GOARCH a release builds, as in `.goreleaser.yaml`
- Read build tags, GOOS and GOARCH from `.goreleaser.yaml` and Dockerfiles
- Report the size each test package adds to a compiled binary, from symbol sizes
- More known test packages: `github.com/vektra/mockery` mocks by their generated header, `github.com/golang/mock` successors, `github.com/stretchr/testify/suite` users' own suites

## Later
- Compare two lists or two binaries, to report test code a pull request adds
- Read SBOMs (CycloneDX, SPDX) of images built from Go programs
- Flag non-test files named like test code (`*_mock.go`, `testutils.go`) even before they import a test package
