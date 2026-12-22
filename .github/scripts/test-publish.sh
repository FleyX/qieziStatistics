#!/usr/bin/env bash
# 用模拟的镜像仓库和运行检查验证发布顺序。
set -euo pipefail
script=$PWD/.github/scripts/publish.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
export PATH="$tmp:$PATH"
mkdir -p .github/scripts
jq -nc '{manifests: (["amd64","arm64"] | map({digest:("sha256:"+("a"*64)),platform:{os:"linux",architecture:.}}))}' > index
cat > skopeo <<'SH'
#!/usr/bin/env bash
set -eu
case $1 in
  inspect)
    cat index
    if [[ $MODE == drift && ${!#} == docker://*:latest ]]; then echo ' '; fi ;;
  copy)
    [[ $2 == --all && $3 == --preserve-digests && ${!#} == docker://ghcr.io/test/app:* ]]
    echo "${!#}" >> events ;;
  *) exit 1 ;;
esac
SH
cat > .github/scripts/smoke.sh <<'SH'
#!/usr/bin/env bash
set -eu
echo "$2" >> events
[[ $MODE != fail || $2 != arm64 ]]
SH
chmod +x skopeo .github/scripts/smoke.sh
for mode in ok fail drift; do
  : > events
  status=0
  MODE=$mode "$script" archive v1 ghcr.io/test/app > log 2>&1 || status=$?
  if [[ $mode == ok ]]; then [[ $status == 0 ]]; else [[ $status != 0 ]]; fi
  expected=$'docker://ghcr.io/test/app:v1\namd64\narm64'
  if [[ $mode != fail ]]; then expected+=$'\ndocker://ghcr.io/test/app:latest'; fi
  [[ $(cat events) == "$expected" ]]
done
