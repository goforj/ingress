#!/bin/sh
# Test only an isolated Docker network with throwaway keys and no published ports.
set -eu
image=${1:-forj-ingress:dev}
replacement=${2:-}
tmp=$(mktemp -d)
prefix=ingress-test-$$
proxy=$prefix-edge
net=$prefix-net
cleanup() {
 docker rm -f "$proxy" "$prefix-ca" >/dev/null 2>&1 || true
 docker network rm "$net" >/dev/null 2>&1 || true
 docker volume rm "$prefix-data" >/dev/null 2>&1 || true
 rm -rf "$tmp"
}
trap cleanup EXIT
docker network create "$net" >/dev/null
cat >"$tmp/Caddyfile" <<'CONFIG'
issuer.lab.test {
 tls internal
 acme_server
}
:3000 {
 respond "hello"
}
CONFIG
if [ "${TEST_RENEWAL:-0}" = 1 ]; then
 sed 's/^ acme_server$/ acme_server {\
  lifetime 5m\
 }/' "$tmp/Caddyfile" >"$tmp/short"
 mv "$tmp/short" "$tmp/Caddyfile"
fi
docker run -d --name "$prefix-ca" --network "$net" --network-alias issuer.lab.test -v "$tmp/Caddyfile:/etc/caddy/Caddyfile:ro" caddy@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0 >/dev/null
sleep 2
docker cp "$prefix-ca:/data/caddy/pki/authorities/local/root.crt" "$tmp/ca.pem"
start() {
 docker run -d --name "$proxy" --network "$net" --network-alias shop.lab.test --network-alias two.lab.test -v "$tmp/ca.pem:/etc/ingress/ca.pem:ro" -v "$prefix-data:/data" -e INGRESS_ACME_DIRECTORY=https://issuer.lab.test/acme/local/directory "$image" >/dev/null
 sleep 1
 docker logs "$proxy" 2>&1 | tail -4
 docker exec "$proxy" ingress health
}
manage() { docker exec "$proxy" ingress "$@"; }
check() {
 for i in $(seq 1 30); do
  if manage status --domain "$1" 2>/dev/null; then
   docker run --rm --network "$net" -v "$tmp/ca.pem:/ca.pem:ro" --entrypoint curl \
    "$(awk '/^FROM nginx:/{print $2}' Dockerfile)" -fsS --cacert /ca.pem "https://$1/" | grep hello
   return
  fi
  sleep 1
 done
 docker logs --tail 10 "$proxy"
 exit 1
}
start
manage register --project shop --domain shop.lab.test --upstream "$prefix-ca:3000"
check shop.lab.test
if manage register --project other --domain shop.lab.test --upstream "$prefix-ca:3000"; then exit 1; fi
if manage register --project shop --domain shop.lab.test --upstream "$prefix-ca:3999"; then exit 1; fi
manage register --project other --domain two.lab.test --upstream "$prefix-ca:3000"
check two.lab.test
if [ -n "$replacement" ]; then
 # A host cutover must preserve every route and leave the previous engine usable.
 routes=$(manage list)
 original=$image
 for image in "$replacement" "$original"; do
  docker stop -t 35 "$proxy" >/dev/null
  docker rm "$proxy" >/dev/null
  start
  test "$(manage list)" = "$routes"
  check shop.lab.test
  check two.lab.test
 done
fi
manage remove --project other --domain two.lab.test
if manage status --domain two.lab.test; then exit 1; fi
check shop.lab.test
docker rm -f "$proxy" >/dev/null
start
check shop.lab.test
if [ "${TEST_RENEWAL:-0}" = 1 ]; then
 before=$(manage status --domain shop.lab.test)
 for i in $(seq 1 140); do
  sleep 2
  after=$(manage status --domain shop.lab.test)
  if [ "$before" != "$after" ]; then break; fi
 done
 test "$before" != "$after"
 echo "Renewed $after"
 check shop.lab.test
fi
manage remove --project shop --domain shop.lab.test
test "$(manage list)" = '[]'
