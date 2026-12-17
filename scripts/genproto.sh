#!/bin/sh
# Regenerates internal/flipperpb from proto/. Needs protoc; the Go plugin version is pinned in go.mod.
set -eu
cd "$(dirname "$0")/.."
plugin=$(go tool -n protoc-gen-go)
opts="--go_opt=module=flippermanager"
for f in proto/*.proto; do
	opts="$opts --go_opt=M$(basename "$f")=flippermanager/internal/flipperpb"
done
# shellcheck disable=SC2086
protoc --plugin=protoc-gen-go="$plugin" -I proto --go_out=. $opts proto/*.proto
