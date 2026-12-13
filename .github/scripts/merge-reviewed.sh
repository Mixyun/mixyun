#!/usr/bin/env bash
set -euo pipefail

number=${1:?provide a reviewed pull request number}
[[ $number =~ ^[0-9]+$ ]]
repo=$(gh repo view --json nameWithOwner --jq .nameWithOwner)
pr=$(gh pr view "$number" --repo "$repo" --json state,baseRefName,isDraft,isCrossRepository,headRefOid,reviewDecision,mergeStateStatus,changedFiles,statusCheckRollup)
jq -e '.state == "OPEN" and .baseRefName == "main" and (.isDraft or .isCrossRepository | not) and .reviewDecision == "APPROVED" and .mergeStateStatus == "CLEAN" and .changedFiles < 3000' <<<"$pr" >/dev/null
sha=$(jq -r .headRefOid <<<"$pr")
files=$(gh api --paginate "repos/$repo/pulls/$number/files" --jq '.[] | .filename, (.previous_filename // empty)')
[[ -n $files ]]
while IFS= read -r path; do
	case "$path" in
		docs/*.md | README*.md | locales/*.json | locales/catalog_gen.go | site/sass/*.scss) ;;
		*) echo "Manual review and merge required: $path" >&2; exit 1 ;;
	esac
done <<<"$files"
gh api "repos/$repo/branches/main" | jq -e '.protected == true' >/dev/null
jq -e '[.statusCheckRollup[] | select(.conclusion == "SUCCESS") | .name] | contains(["CI summary", "Go (ubuntu-latest)", "Go (windows-latest)", "Go (macos-latest)"])' <<<"$pr" >/dev/null
gh pr checks "$number" --repo "$repo"
gh pr merge "$number" --repo "$repo" --merge --match-head-commit "$sha"
gh pr view "$number" --repo "$repo" --json state | jq -e '.state == "MERGED"'
