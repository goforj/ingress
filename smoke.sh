#!/bin/sh
# Test only an isolated Docker network with throwaway keys and no published ports.
set -eu
image=${1:-forj-ingress:dev}
replacement=${2:-}
tmp=$(mktemp -d /tmp/ingress-smoke.XXXXXX)
prefix=ingress-test-$$
proxy=$prefix-edge
net=$prefix-net
client=$(python3 -B -c 'import sys; sys.path.insert(0, "bench"); from proxies import NGINX; print(NGINX)')
test_tls=0
cleanup() {
 docker rm -f "$proxy" "$prefix-ca" >/dev/null 2>&1 || true
 docker network rm "$net" >/dev/null 2>&1 || true
 docker volume rm "$prefix-data" >/dev/null 2>&1 || true
 rm -rf "$tmp"
}
trap cleanup EXIT
if [ -z "$replacement" ] && [ "$(docker image inspect -f '{{index .Config.Labels "dev.goforj.ingress"}}' "$image")" = go-v1 ]; then
 test_tls=1
fi
mkdir "$tmp/host"
docker network create --internal "$net" >/dev/null
cat >"$tmp/Caddyfile" <<'CONFIG'
issuer.lab.test {
 tls internal
 acme_server
}
:3000 {
 respond "hello"
}
:3001 {
 respond "second"
}
CONFIG
if [ "${TEST_RENEWAL:-0}" = 1 ]; then
 sed 's/^ acme_server$/ acme_server {\
  lifetime 5m\
 }/' "$tmp/Caddyfile" >"$tmp/short"
 mv "$tmp/short" "$tmp/Caddyfile"
fi
docker run -d --name "$prefix-ca" --network "$net" --network-alias issuer.lab.test --network-alias "$prefix-second" -v "$tmp/Caddyfile:/etc/caddy/Caddyfile:ro" caddy@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0 >/dev/null
sleep 2
docker cp "$prefix-ca:/data/caddy/pki/authorities/local/root.crt" "$tmp/ca.pem"
if [ "$test_tls" = 1 ]; then
 # Trust both throwaway PEM generations before mounting the trust bundle.
 for generation in first next; do
  openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=two.lab.test \
   -addext subjectAltName=DNS:two.lab.test \
   -keyout "$tmp/$generation.key" -out "$tmp/$generation.pem" >/dev/null 2>&1
  cat "$tmp/$generation.pem" >>"$tmp/ca.pem"
 done
 first_pin=sha256//$(openssl x509 -in "$tmp/first.pem" -pubkey -noout | openssl pkey -pubin -outform DER | openssl dgst -sha256 -binary | openssl base64 -A)
 next_pin=sha256//$(openssl x509 -in "$tmp/next.pem" -pubkey -noout | openssl pkey -pubin -outform DER | openssl dgst -sha256 -binary | openssl base64 -A)
fi
start() {
 docker run -d --name "$proxy" --network "$net" --network-alias shop.lab.test --network-alias two.lab.test --network-alias alpn.lab.test -v "$tmp/ca.pem:/etc/ingress/ca.pem:ro" -v "$tmp/host:/etc/forj:ro" -v "$prefix-data:/data" -e INGRESS_ACME_DIRECTORY=https://issuer.lab.test/acme/local/directory "$image" >/dev/null
 sleep 1
 docker logs "$proxy" 2>&1 | tail -4
 docker exec "$proxy" ingress health
}
manage() { docker exec "$proxy" ingress "$@"; }
request() {
 request_domain=$1
 shift
 docker run --rm --network "$net" -v "$tmp/ca.pem:/ca.pem:ro" --entrypoint curl \
  "$client" -fsS --connect-timeout 3 --max-time 10 --cacert /ca.pem "$@" "https://$request_domain/"
}
check() {
 for i in $(seq 1 30); do
  if manage status --domain "$1" 2>/dev/null && \
   response=$(request "$1" ${3:+--pinnedpubkey} ${3:+"$3"} 2>/dev/null) && \
   [ "$response" = "${2:-hello}" ]; then
   echo "$response"
   return
  fi
  sleep 1
 done
 docker logs --tail 10 "$proxy"
 exit 1
}
# Wait for the new policy before registering a name or inspecting a rejected rotation.
reload_tls() {
 message="TLS configuration ${1:-reloaded}"
 before_count=$(docker logs "$proxy" 2>&1 | grep -c "$message" || true)
 docker kill --signal HUP "$proxy" >/dev/null
 for i in $(seq 1 30); do
  after_count=$(docker logs "$proxy" 2>&1 | grep -c "$message" || true)
  if [ "$after_count" -gt "$before_count" ]; then return; fi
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
second_upstream=$prefix-ca:3000
second_body=hello
if [ "$test_tls" = 1 ]; then
 second_upstream=$prefix-second:3001
 second_body=second
 cat >"$tmp/host/ingress.yml" <<'CONFIG'
tls:
  zones:
    two.lab.test: {challenge: http-01}
    alpn.lab.test: {challenge: tls-alpn-01}
CONFIG
 reload_tls
 manage register --project alpn --domain alpn.lab.test --upstream "$prefix-ca:3000"
 check alpn.lab.test
 manage remove --project alpn --domain alpn.lab.test
fi
manage register --project other --domain two.lab.test --upstream "$second_upstream"
check two.lab.test "$second_body"
if [ "$test_tls" = 1 ]; then
 # Switch just the second app from managed HTTPS to a supplied certificate.
 cp "$tmp/first.pem" "$tmp/host/two.pem"
 cp "$tmp/first.key" "$tmp/host/two.key"
 cat >"$tmp/host/ingress.yml" <<'CONFIG'
tls:
  zones:
    two.lab.test:
      certificate: /etc/forj/two.pem
      key: /etc/forj/two.key
CONFIG
 reload_tls
 check two.lab.test second "$first_pin"
 check shop.lab.test

 # A mismatched replacement must be rejected before the old PEM is checked.
 cp "$tmp/next.key" "$tmp/host/two.key"
 reload_tls rejected
 check two.lab.test second "$first_pin"
 check shop.lab.test

 cp "$tmp/next.pem" "$tmp/host/two.pem"
 reload_tls
 check two.lab.test second "$next_pin"
 check shop.lab.test
fi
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
if [ "$test_tls" = 1 ]; then
 # Retaining a PEM policy must not keep a removed hostname available over TLS.
 rejected=0
 request two.lab.test >/dev/null 2>&1 || rejected=$?
 test "$rejected" -eq 35
fi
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
