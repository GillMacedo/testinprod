# 0003: Name rules apply only to the user's own code

**Decision:** packages are treated as test code by name (testutil, mocks, fakes, `xxxtest`) only in the main module, go.work modules and modules replaced by a local folder. In dependencies, only known test packages count. A last element ending in "test" counts only when a package named by the rest exists.

**Why:** on telegraf, name rules on dependencies flagged `k8s.io/client-go/testing`, which client-go's own non-test code imports, and Azure's `azcore/internal/pollers/fake`, both production code by design, plus `speedtest-go/speedtest`. Users can't change dependencies, so these warnings were noise. Known test packages that a dependency imports (TP201) stay, because they are real cost: telegraf's dependencies `gokit/assert` and `gofish/schemas` link `testing`.
