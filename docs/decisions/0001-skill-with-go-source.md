# 0001: A skill with Go source, not an MCP server

**Decision:** ship a Claude Code skill whose script builds the Go program from bundled source with `go build`, and nothing else.

**Why:** everyone who needs this check has Go installed, since the check runs `go list` on their module. A skill with a script gives the agent the same command a CI job runs, with no server to install. An MCP server would add a process and a package for no new capability.
