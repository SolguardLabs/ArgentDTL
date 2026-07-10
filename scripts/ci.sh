#!/usr/bin/env bash
set -euo pipefail

npm run build
go test ./...
node --test "tests/node/*.test.ts"
npm run loc

