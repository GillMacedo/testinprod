# Architecture

testinprod is one Go `package main` in `plugin/scripts`, standard library only, so the skill can build it with `go build` from the plugin folder.

## Inputs

1. **Source (default).** `golist.go` runs `go list -e -export -deps -json=FIELDS PACKAGES` in `--dir`, with `GOOS`, `GOARCH` and `-tags` from the flags. `-export` makes go list compile every package, so syntax and type errors appear in the package's `Error` field, which plain `go list -e` misses. `-deps` lists every package each one imports, in dependency order. The roots are the packages with `DepOnly` false, and the programs are the roots named `main`.
2. **Saved list.** `--save FILE` writes the same output followed by an end marker, `{"TestinprodEnd": {"Packages": N, "GOOS", "GOARCH", "Tags"}}`. `--list FILE` reads it back. Plain go list output is accepted, but without the marker a file cut between two packages can't be detected, so it gets TP901, an error, and never passes `--fail-on warn` or `error`.
3. **Binaries.** `binary.go` reads the build information with `debug/buildinfo` and the function table (pclntab) with `debug/gosym`. The pclntab has its own section in ELF and Mach-O files and survives `-ldflags=-s`. In PE files, and ELF files without the section, it is found by its header magic in the read-only data. Each function's package is a package linked into the program.

## Refusing input

Every input is checked before any result is printed. Any failure is an `untrusted` error, which prints why and exits 3.

- go list: a non-zero exit, a `go:` message on stderr other than downloads, a pattern that matches nothing.
- Lists: empty, failed command output, not JSON objects, not ending in `}` and a newline, a decode error, a package without ImportPath or Name, duplicates, data after the end marker, a package count that doesn't match the marker, any `Error`, `DepsErrors` or `Incomplete`, a package without `Export` (not compiled), an import with no package in the list, no `main` package among the roots.
- Binaries: empty, text, not ELF, Mach-O or PE, a segment or section that ends past the end of the file, no build information, no or unreadable pclntab, no `main.main`.

## Classifying packages

`rules.go` decides whether a package is test code, in this order:

1. `--allow` patterns: never test code.
2. `--deny` patterns: always test code (TP103, TP303).
3. Known test packages, each with a one-line description (TP101, TP201, TP301).
4. Name rules, only for the user's own packages (main module, go.work modules, modules replaced by a local folder): a path element such as testutil, testhelpers, mocks, fakes, testing, test, e2e, a last element starting with mock or fake, or ending in test when a package named by the rest exists, as `storetest` next to `store` (TP102, TP104, TP302).

Dependencies aren't checked by name, because some name production packages `fake` or `testing` on purpose: client-go's typed clients import `k8s.io/client-go/testing`, and Azure's azcore imports a `pollers/fake` package.

## Findings

`check.go` does a breadth-first walk from each program and keeps the parent of each package, which gives a shortest chain. A finding is an import edge from a package that isn't test code (and isn't allowed) to one that is. Edges between test packages aren't reported, so a helper package that imports testify is one finding, with testify listed under "Also brings in". Allowed packages are skipped as importers, so `--allow` accepts what only they bring in.

The file and line come from parsing the importer's `GoFiles` and `CgoFiles` with `parser.ImportsOnly`. Files of dependencies are shown as `module@version/path`, files of the user's modules relative to the working folder.

Levels: imports in the user's code are errors, except TP104 (a package named like test code that links no known test package), which is a warning. Imports inside dependencies (TP201) are warnings, because the user can't change them there.

## Exit codes

0 no findings at the `--fail-on` level, 1 findings, 2 bad options, 3 untrusted input. Exit 3 ignores `--fail-on`.
