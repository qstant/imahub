#!/usr/bin/env bash
# imahub 双架构编译（分次编译，规避 OOM；绝不同时编两个架构）
set -uo pipefail
export CGO_ENABLED=0
export GOMAXPROCS="${GOMAXPROCS:-2}"
cd "$(dirname "$0")"
mkdir -p bin
echo "=== go version ==="; go version
echo "=== [1/2] amd64 ==="
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o bin/imahub-linux-amd64 ./cmd/imahub
echo "amd64 rc=$? size=$(stat -c%s bin/imahub-linux-amd64 2>/dev/null)"
echo "=== [2/2] arm64 ==="
GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o bin/imahub-linux-arm64 ./cmd/imahub
echo "arm64 rc=$? size=$(stat -c%s bin/imahub-linux-arm64 2>/dev/null)"
echo "=== DONE ==="
