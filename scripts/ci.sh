#!/usr/bin/env bash
set -euo pipefail

npm run build
test -z "$(gofmt -l cmd src)"
go vet ./...
go test -race -coverprofile=coverage.out ./...
node --test "tests/node/*.test.ts"
npm run loc
npm run format:check

