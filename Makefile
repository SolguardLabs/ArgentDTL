.PHONY: build test check format clean

build:
	go build -trimpath -o bin/argentdtl ./cmd/argentdtl

test:
	go test -race ./...
	node --test "tests/node/*.test.ts"

check:
	bash scripts/ci.sh

format:
	gofmt -w $$(find cmd src -name '*.go' -type f)
	npm run format

clean:
	go clean -testcache
	rm -rf bin coverage
