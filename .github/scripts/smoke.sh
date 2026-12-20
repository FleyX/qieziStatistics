#!/usr/bin/env bash
set -euo pipefail
image=$1
platform=linux/$2
tmp=$(mktemp -d)
app='' db='' net=''
cleanup() {
  if [[ -n $app ]]; then
    docker logs "$app"
    docker rm -f "$app" >/dev/null
  fi
  if [[ -n $db ]]; then docker rm -fv "$db" >/dev/null; fi
  if [[ -n $net ]]; then docker network rm "$net" >/dev/null; fi
  rm -rf "$tmp"
}
trap cleanup EXIT

docker pull --platform "$platform" "$image"
[[ $(docker image inspect --format '{{.Os}}/{{.Architecture}}' "$image") == "$platform" ]]

net=$(docker network create "qiezi-${tmp##*/}")
db=$(docker run -d --network "$net" --network-alias db \
  -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=qiezi_test postgres:18)
for _ in {1..60}; do
  if docker exec "$db" pg_isready -h 127.0.0.1 -U postgres -d qiezi_test >/dev/null; then break; fi
  sleep 1
done
docker exec "$db" psql -U postgres -d qiezi_test -c 'CREATE SCHEMA smoke'
app=$(docker run -d --platform "$platform" --network "$net" -p 127.0.0.1::8080 \
  -e 'DATABASE_URL=postgres://postgres:postgres@db:5432/qiezi_test?sslmode=disable&search_path=smoke' \
  -e SITE_KEY=smoke "$image")
base="http://$(docker port "$app" 8080/tcp)"
get() {
  curl --fail --silent --show-error --max-time 5 "$base$1"
}
for _ in {1..60}; do
  if [[ $(get /health 2>/dev/null) == ready ]]; then break; fi
  sleep 1
done
get /health | grep -x ready
get / > "$tmp/index"
grep -Fq '<title>茄子统计</title>' "$tmp/index"
get /manage/ | cmp "$tmp/index" -
asset=$(grep -oE 'src="/assets/[^"]+\.js"' "$tmp/index" | cut -d'"' -f2)
get "$asset" > "$tmp/bundle"
[[ -s $tmp/bundle ]] && ! cmp -s "$tmp/index" "$tmp/bundle" || exit 1
for script in qiezi_statistic.js qiezi_statistic.min.js; do
  get "/qiezijs/1.0/$script" | cmp "internal/sdk/qiezijs/1.0/$script" -
done
get /qiezi/api/config | jq -e '.registrationEnabled == true and .siteKey == "smoke" and .publicUrl == ""'
