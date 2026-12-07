#!/bin/sh
# Bring upstream rexpresence changes into this fork's auto-project branch,
# then test, build, install, and restart the login service.
#
#   scripts/update-fork.sh            # rebase, test, build, install, restart
#   scripts/update-fork.sh --no-install   # stop after the tests and build
#
# See FORK.md.
set -eu

repo=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo"

install=1
[ "${1:-}" = "--no-install" ] && install=0

if [ -n "$(git status --porcelain)" ]; then
	echo "The working tree has changes. Commit or stash them first." >&2
	exit 1
fi

branch=$(git rev-parse --abbrev-ref HEAD)
if [ "$branch" != "auto-project" ]; then
	echo "Switch to the auto-project branch first (on $branch)." >&2
	exit 1
fi

echo "==> Fetching upstream"
git fetch upstream --tags
before=$(git rev-parse HEAD)

echo "==> Rebasing auto-project onto upstream/main"
if ! git rebase upstream/main; then
	echo "The rebase stopped on a conflict. Resolve it, run 'git rebase --continue', then rerun this script." >&2
	exit 1
fi
if [ "$(git rev-parse HEAD)" = "$before" ]; then
	echo "Already up to date with upstream."
fi

echo "==> Testing"
# macOS limits Unix socket paths to about 104 bytes; the default TMPDIR is too long for the Discord tests.
tmp="$HOME/.cache/rxpt"
mkdir -p "$tmp"
trap 'rm -rf "$tmp"' EXIT
TMPDIR="$tmp" go test -count=1 ./internal/... ./tests

version=$(git describe --tags --abbrev=0 upstream/main 2>/dev/null || echo v0.0.0)
out="$tmp/rexpresence"
echo "==> Building $version-fork"
go build -trimpath \
	-ldflags "-s -w -X main.paletteExecutable=$HOME/.local/bin/rexpresence -X main.releaseVersion=$version" \
	-o "$out" ./cmd/rexpresence

if [ "$install" -eq 0 ]; then
	echo "Built and tested. Skipped installing (--no-install)."
	exit 0
fi

echo "==> Installing"
bin="$HOME/.local/bin/rexpresence"
if [ -f "$bin" ]; then
	cp "$bin" "$bin.previous"
fi
install -m 755 "$out" "$bin"

echo "==> Restarting the login service"
launchctl kickstart -k "gui/$(id -u)/com.rexpresence.agent"
sleep 5
"$bin" status

echo "==> Pushing auto-project to the fork"
git push --force-with-lease origin auto-project

echo "Done. The previous binary is at $bin.previous."
