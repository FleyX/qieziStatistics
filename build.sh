#!/bin/sh
set -eu
cd "$(dirname "$0")"
(
  cd qiezi_front
  npm ci --no-audit --no-fund
  npm run build
)
CGO_ENABLED=0 go build -trimpath -tags frontend -o bin/qiezi ./cmd/qiezi
