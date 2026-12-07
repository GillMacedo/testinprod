.PHONY: test lint demo

# examples/leaky and examples/healthy are their own modules, so go vet and
# go test on the root module don't include them. They are checked here.
test:
	test -z "$$(gofmt -l plugin tests examples)"
	go vet ./...
	cd examples/leaky && go vet ./... && go test ./...
	cd examples/healthy && go vet ./... && go test ./...
	go test -race ./...

lint:
	claude plugin validate ./plugin --strict
	claude plugin validate . --strict

# The leaky example and the telegraf list from before its fix have findings
# on purpose, so exit 1 is expected. The healthy ones must exit 0. The binary
# is built first because go run turns every failing exit code into 1.
demo:
	go build -o testinprod ./plugin/scripts
	./testinprod --dir examples/leaky || test $$? -eq 1
	./testinprod --dir examples/healthy
	./testinprod --list tests/testdata/telegraf-before-fix.json || test $$? -eq 1
	./testinprod --list tests/testdata/telegraf-after-fix.json
