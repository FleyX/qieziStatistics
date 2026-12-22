#!/usr/bin/env bash
# Run from the repository root after both Docker logins.
set -euo pipefail
[[ $# == 4 && $2 =~ ^v[A-Za-z0-9_.-]{1,127}$ && $3 != "$4" ]] || exit 2
source_image="oci-archive:$1"
version=$2
repos=("$3" "$4")
tmp=$(mktemp -d)

record() {
  echo "- $*" | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
}
cleanup() {
  if (( $? != 0 )); then record "$version 发布验收失败，详见步骤日志"; fi
  rm -rf "$tmp"
}
trap cleanup EXIT

skopeo inspect --raw "$source_image" > "$tmp/index"
jq -e '
  all(.manifests[]; .digest | test("^sha256:[0-9a-f]{64}$")) and
  ([.manifests[].platform | .os + "/" + .architecture] | sort == ["linux/amd64","linux/arm64"])
' "$tmp/index" >/dev/null
record "构建索引 sha256:$(sha256sum "$tmp/index" | cut -d' ' -f1)"
jq -r '.manifests[] | "- \(.platform.os)/\(.platform.architecture) \(.digest)"' "$tmp/index" |
  tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"

publish() {
  local ref=$1
  if ! skopeo copy --all --preserve-digests "$source_image" "docker://$ref"; then
    record "推送失败，需回读确认 $ref"
    exit 1
  fi
  record "已推送 $ref"
}

verify() {
  local ref=$1 platforms
  skopeo inspect --raw "docker://$ref" > "$tmp/remote"
  platforms=$(jq -r '[.manifests[].platform | .os + "/" + .architecture] | join(", ")' "$tmp/remote")
  record "$ref sha256:$(sha256sum "$tmp/remote" | cut -d' ' -f1) $platforms"
  cmp "$tmp/index" "$tmp/remote" || { record "$ref 与构建索引不一致"; exit 1; }
}

for repo in "${repos[@]}"; do
  publish "$repo:$version"
  verify "$repo:$version"
  for arch in amd64 arm64; do
    digest=$(jq -er --arg arch "$arch" '.manifests[] | select(.platform.architecture == $arch).digest' "$tmp/index")
    record "开始验收 $repo:$version linux/$arch $digest"
    .github/scripts/smoke.sh "$repo@$digest" "$arch"
    record "$repo:$version linux/$arch 健康、网页、两份脚本和配置 API 通过"
  done
done

# Only advance latest after both version tags have passed all runtime checks.
for repo in "${repos[@]}"; do
  publish "$repo:latest"
done
for repo in "${repos[@]}"; do
  verify "$repo:$version"
  verify "$repo:latest"
done
record "两端版本 $version 与 latest 均通过验收"
