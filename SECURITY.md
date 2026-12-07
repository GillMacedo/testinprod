# Security

Report vulnerabilities through [GitHub's private vulnerability reporting](https://github.com/GillMacedo/testinprod/security/advisories/new), not in a public issue.

A wrong or missed finding is a normal bug. `testinprod` is a diagnostic aid. It runs `go list`, which compiles the packages it checks the way `go build` does, and reads compiled programs. It never runs the code it checks and doesn't change anything.
