#!/usr/bin/env bash
set -euo pipefail
gate=$PWD/.github/scripts/release.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git init -q -b main "$tmp"
cd "$tmp"
commit() {
  git -c user.name=test -c user.email=test@example.org commit --no-gpg-sign -qm "$1" --allow-empty
}
check() {
  local result
  result=$(GITHUB_EVENT_NAME=$1 GITHUB_REF=$2 REF_DELETED=${4:-false} INPUT_VERSION=v1.2.3 "$gate" 2>"$tmp/error") || result=rejected
  if [[ $result != "$3" ]]; then
    cat "$tmp/error" >&2
    echo "$1 $2 expected '$3', got '$result'" >&2
    exit 1
  fi
}
commit base
commit main
git update-ref refs/remotes/origin/main HEAD
check pull_request refs/pull/1/merge ''
check push refs/heads/dev ''
check push refs/heads/main ''
check push refs/tags/archive/go-version ''
check workflow_dispatch refs/heads/dev rejected
check workflow_dispatch refs/heads/main version=v1.2.3
check push refs/tags/v1.2.3 version=v1.2.3
check push refs/tags/v1.2.3 '' true
check push refs/tags/v1/invalid rejected
git checkout -q --detach HEAD~
check push refs/tags/v1.2.2-rc version=v1.2.2-rc
git checkout -qb dev
commit dev
check push refs/tags/v1.2.3 rejected
