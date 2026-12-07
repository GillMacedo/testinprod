# 0002: Unknown is never clean

**Decision:** input that can't be trusted exits 3 with no result. This covers packages that don't compile, missing modules, and lists or binaries that are empty, garbage, cut off or the output of a failed command.

**Why:** the tool's value is the claim that no test code is linked. A wrong "clean" is worse than no answer, and earlier tools from this account reported failed builds as all clear. `go list -e` without `-export` reports a package with a syntax error in a later line as fine, so testinprod always compiles with `-export`. A list cut between two packages still parses, so `--save` adds an end marker with the package count, and a list without one gets TP901, an error, so it fails at every `--fail-on` level except never.
