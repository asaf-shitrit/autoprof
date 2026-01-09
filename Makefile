.PHONY: build test run demo clean lint

BINARY_NAME=autoprof

build:
	go build -o $(BINARY_NAME) ./cmd/autoprof

test:
	go test -v ./pkg/autoprof/...

lint:
	golangci-lint run ./...

run:
	go run ./cmd/autoprof/main.go

demo:
	go run ./cmd/autoprof/main.go -pkg ./examples/basic -bench BenchmarkHeavyWork -bin demo-app

clean:
	rm -f $(BINARY_NAME)
	rm -f default.pgo
	rm -f autoprof_report.md
	rm -rf *.test
	rm -f examples/basic/demo-app-optimized
	rm -f examples/basic/default.pgo
