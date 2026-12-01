#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "$0")"
# Linux x86-64. Requires Go 1.23+ and a glibc C compiler at build time only.
# The distributed binary was linked against glibc symbols <= 2.34.
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -trimpath -tags 'netgo osusergo' -ldflags '-s -w -buildid=' -o f4pool-wnx-miner .
echo 'Build complete: f4pool-wnx-miner'
