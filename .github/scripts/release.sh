#!/usr/bin/env bash
# Only a release request may produce a version output.
set -euo pipefail
case "$GITHUB_EVENT_NAME:$GITHUB_REF" in
  push:refs/tags/v*)
    [[ $REF_DELETED == false ]] || exit 0
    if ! git merge-base --is-ancestor HEAD refs/remotes/origin/main; then
      echo "::error::版本标签提交必须在 main 历史中" >&2
      exit 1
    fi
    version=${GITHUB_REF#refs/tags/}
    ;;
  workflow_dispatch:refs/heads/main) version=$INPUT_VERSION ;;
  workflow_dispatch:*) echo "::error::手动发布请选择 main" >&2; exit 1 ;;
  *) exit 0 ;;
esac
[[ $version =~ ^v[A-Za-z0-9_.-]{1,127}$ ]] || { echo "::error::无效版本号" >&2; exit 1; }
echo "version=$version"
