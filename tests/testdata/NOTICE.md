# Test data

`telegraf-before-fix.json` and `telegraf-after-fix.json` are `go list` output for [influxdata/telegraf](https://github.com/influxdata/telegraf) (MIT), written by `testinprod --save` on 2026-12-07 with:

    testinprod --save FILE --goos linux --goarch amd64 \
      --tags custom,inputs.conntrack,inputs.libvirt,outputs.cloud_pubsub,processors.filepath ./cmd/telegraf

- `telegraf-before-fix.json`: commit dc58671c0, the parent of 02b24a331 ("fix(processors.filepath): Prevent test code from being included in the shipped binary").
- `telegraf-after-fix.json`: commit f31182a3c on master, after that fix and the later ones that moved mocks into `_test.go` files (#19435, #19461, #19462, #19496).

The `custom` tag with plugin tags is telegraf's own way to build a smaller binary. To keep the files small and free of local paths, `Dir`, `GoFiles`, `CgoFiles` and the module folders were removed and `Export` paths were replaced by `(build cache)`. Package paths, imports and modules are as go list printed them. The files hold no telegraf source code.
