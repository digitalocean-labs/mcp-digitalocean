#!/usr/bin/env bash
# Release helpers behind `make bump_version` and `make tag`.
#
#   scripts/release.sh bump   open a PR bumping the version on main
#   scripts/release.sh tag    tag main once that PR is merged, triggering release.yml
#
# BUMP=major|minor|patch (default patch). REMOTE is the upstream remote (default
# origin); PR_REMOTE is where the release branch is pushed (default REMOTE).
set -euo pipefail

BUMP="${BUMP:-patch}"
REMOTE="${REMOTE:-origin}"
PR_REMOTE="${PR_REMOTE:-$REMOTE}"
REPO="digitalocean-labs/mcp-digitalocean"
MAIN_GO="cmd/mcp-digitalocean/main.go"
PACKAGE_JSON="scripts/npm/package.json"

die() {
	echo "error: $*" >&2
	exit 1
}

semver_re='^[0-9]+\.[0-9]+\.[0-9]+$'

code_version() {
	sed -nE 's/^[[:space:]]*mcpVersion[[:space:]]*=[[:space:]]*"([^"]+)".*/\1/p' "$MAIN_GO"
}

npm_version() {
	sed -nE 's/^  "version": "([^"]+)".*/\1/p' "$PACKAGE_JSON" | sed -n 1p
}

# Highest vX.Y.Z tag on the remote. Local tags can be stale, so they are not used.
latest_tag() {
	git ls-remote --tags --refs "$REMOTE" 'v*' |
		sed 's#.*refs/tags/v##' |
		{ grep -E "$semver_re" || true; } |
		sort -t. -k1,1n -k2,2n -k3,3n |
		sed -n '$p'
}

next_version() {
	local major minor patch
	IFS=. read -r major minor patch <<<"$1"
	case "$BUMP" in
	major) echo "$((major + 1)).0.0" ;;
	minor) echo "${major}.$((minor + 1)).0" ;;
	patch) echo "${major}.${minor}.$((patch + 1))" ;;
	esac
}

# Rewrites a file in place without sed -i, whose syntax differs on macOS and Linux.
rewrite() {
	local file="$1" expr="$2" tmp
	tmp="$(mktemp)"
	sed -E "$expr" "$file" >"$tmp"
	cat "$tmp" >"$file"
	rm -f "$tmp"
}

# Leaves the checkout on main, identical to REMOTE/main, with versions in agreement.
sync_main() {
	[[ "$BUMP" =~ ^(major|minor|patch)$ ]] || die "BUMP must be major, minor or patch (got '$BUMP')"
	[[ -z "$(git status --porcelain --untracked-files=no)" ]] || die "working tree has uncommitted changes"
	[[ "$(git branch --show-current)" == main ]] || die "switch to main first"

	git pull --ff-only "$REMOTE" main

	[[ "$(git rev-parse HEAD)" == "$(git rev-parse "$REMOTE/main")" ]] ||
		die "local main has commits that are not on $REMOTE/main; push them through a PR or reset to $REMOTE/main"

	local code npm
	code="$(code_version)"
	npm="$(npm_version)"
	[[ "$code" =~ $semver_re ]] || die "could not read mcpVersion from $MAIN_GO"
	[[ "$code" == "$npm" ]] || die "$MAIN_GO has $code but $PACKAGE_JSON has $npm"
}

cmd_bump() {
	sync_main

	local current latest new branch owner
	current="$(code_version)"
	latest="$(latest_tag)"
	[[ -n "$latest" ]] || die "no vX.Y.Z tags found on $REMOTE"
	[[ "$current" == "$latest" ]] ||
		die "main is at $current but the latest tag is v$latest; tag or fix the pending release before bumping again"

	new="$(next_version "$current")"
	branch="release_$new"

	git rev-parse -q --verify "refs/heads/$branch" >/dev/null && die "branch $branch already exists locally"
	git switch -c "$branch"

	rewrite "$MAIN_GO" "s/^([[:space:]]*mcpVersion[[:space:]]*=[[:space:]]*\")[^\"]+(\")/\1$new\2/"
	rewrite "$PACKAGE_JSON" "s/^(  \"version\": \")[^\"]+(\")/\1$new\2/"
	[[ "$(code_version)" == "$new" && "$(npm_version)" == "$new" ]] || die "failed to update version strings to $new"

	git commit -am "release $new"
	git push -u "$PR_REMOTE" "$branch"

	owner="$(git remote get-url "$PR_REMOTE" | sed -nE 's#^.*github\.com[:/]([^/]+)/.*$#\1#p')"
	[[ -n "$owner" ]] || die "pushed $branch, but $PR_REMOTE is not a github.com remote; open the PR manually"
	if command -v gh >/dev/null &&
		gh pr create --repo "github.com/$REPO" --base main --head "$owner:$branch" \
			--title "release $new" --body "Bump version to $new. Run \`make tag\` on main after this merges."; then
		:
	else
		echo "Could not open the PR with gh; open it at:"
		echo "  https://github.com/$REPO/compare/main...$owner:$branch?expand=1"
	fi

	git switch main
}

cmd_tag() {
	sync_main

	local latest new head at_head reply
	latest="$(latest_tag)"
	[[ -n "$latest" ]] || die "no vX.Y.Z tags found on $REMOTE"
	new="$(next_version "$latest")"

	[[ "$(code_version)" == "$new" ]] ||
		die "BUMP=$BUMP after v$latest gives $new, but main is at $(code_version); run 'make bump_version' and merge its PR first, or pass the right BUMP"

	head="$(git rev-parse HEAD)"
	at_head="$(git ls-remote --tags "$REMOTE" | awk -v h="$head" '$1 == h { sub(/.*refs\/tags\//, "", $2); sub(/\^\{\}$/, "", $2); print $2 }')"
	[[ -z "$at_head" ]] || die "$REMOTE already has tag(s) on $(git rev-parse --short HEAD): $at_head"
	git rev-parse -q --verify "refs/tags/v$new" >/dev/null && die "tag v$new already exists locally; delete it with 'git tag -d v$new'"

	echo "Tagging v$new at $(git log -1 --format='%h %s')"
	if [[ -t 0 ]]; then
		read -r -p "Push v$new to $REMOTE and start the release? [y/N] " reply
		[[ "$reply" =~ ^[Yy]$ ]] || die "aborted"
	fi

	git tag -a "v$new" -m "Release v$new"
	git push "$REMOTE" "refs/tags/v$new"
}

case "${1:-}" in
bump) cmd_bump ;;
tag) cmd_tag ;;
*) die "usage: $0 {bump|tag}" ;;
esac
