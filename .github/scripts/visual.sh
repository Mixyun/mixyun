#!/usr/bin/env bash
set -euo pipefail

base=${1:?base checkout required}
root="$PWD/visual"
mkdir -p "$root"/{before,after,diff}
cp cmd/mixyun/ci_render_test.go "$base/cmd/mixyun/ci_render_test.go"
# Match the baseline module before the shared render test imports it.
base_module=$(cd "$base" && go list -m)
sed -i "s#\"github.com/mixyun/mixyun/#\"$base_module/#g" "$base/cmd/mixyun/ci_render_test.go"
render() {
	MIXYUN_RENDER="$root/$1" MIXMUSIC_RENDER="$root/$1" RECAP_OUT="$root/$1" go test ./cmd/mixyun -count=1 -run '^Test(CIViews|StatsOverview|RecapChineseCards|RecapCardMargins)$'
}
(cd "$base" && render before)
render after
go run .github/scripts/visual.go "$root" >>"$GITHUB_STEP_SUMMARY"
