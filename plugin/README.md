# testinprod plugin

This plugin adds the `finding-test-code-in-production-builds` skill. It checks which packages are linked into each Go program (`main` package) and reports test code among them: the `testing` package, `net/http/httptest`, testify, gomock, Testcontainers, fake data generators, and packages of your own named like test helpers. For each one it prints the import chain from `main` and the file and line that import it. It can also read compiled programs.

It needs Go 1.22 or newer: `scripts/run.sh` builds the tool from the bundled source each time it runs. See the repository README for usage, findings and limits.

Install it from this repository's marketplace:

    claude plugin marketplace add GillMacedo/testinprod
    claude plugin install testinprod@testinprod-marketplace
