#!/usr/bin/env bash
set -euo pipefail
src=$(cd "$(dirname "$0")" && pwd)
repo=${1:?Usage: bash run.sh /path/to/ezbookkeeping [count]}
count=${2:-1}
[[ "$count" =~ ^[1-9][0-9]*$ ]] || exit 2
ref=a0dab1e3c02698824e47548e1ec57d6c2e82ef67
git -C "$repo" cat-file -e "$ref^{commit}"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
git -C "$repo" archive "$ref" | tar -x -C "$work"
cp "$src/s04_fixture.go" "$work/pkg/datastore/"
cp "$src/s04_test.go" "$work/pkg/services/"
unset S04_PROBE_CHILD
cd "$work"
export CGO_ENABLED=1
go version
go test -mod=readonly -tags s04probe -count="$count" -run '^TestS04' -timeout 180s ./pkg/services
if [[ ${S04_RACE:-0} == 1 ]]; then
 go test -mod=readonly -race -tags s04probe -count=1 -run '^TestS04' -timeout 180s ./pkg/services
fi
