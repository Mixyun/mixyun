#!/usr/bin/env bash
# Linux GTK builds only, until MyGo prepares the first general pipeline.
# Never modify the Go module cache, the checkout or another build's inputs.
set -euo pipefail
mod=github.com/egoist/mygo
version=$(go list -m -f '{{.Version}}' "$mod")
if [[ $version != v1.0.0-beta.16 || -n $(go list -m -f '{{if .Replace}}local{{end}}' "$mod") ]]; then
    echo 'Skipping beta.16 Vulkan patch; recheck GPU startup on this MyGo version.' >&2
    exec "$@"
fi
go mod download "$mod"
src=$(go list -m -f '{{.Dir}}' "$mod")
work=$(mktemp -d)
trap 'chmod -R u+w "$work"; rm -rf "$work"' EXIT
cp -R "$src" "$work/mygo"
chmod u+w "$work/mygo/internal/gpu/vulkan"{,/dmabuf.go}
patch --batch --fuzz=0 -d "$work/mygo" -p1 < .github/scripts/mygo-vulkan.patch
cp go.mod "$work/linux.mod"
cp go.sum "$work/linux.sum"
go mod edit -modfile="$work/linux.mod" -replace="$mod=$work/mygo"
GOFLAGS="${GOFLAGS:-} -modfile=$work/linux.mod" "$@"
