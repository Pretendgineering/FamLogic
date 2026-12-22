#!/usr/bin/env bash
# Runs the install guide's Docker steps (docs/Install.md) on a throwaway
# compose project with made-up data: start, set up, back up, make the kit,
# destroy the volumes (the lost computer), then bring everything back from the
# kit and the backup. Needs Docker, curl and jq. Used by CI; safe to run by hand.
set -euo pipefail
cd "$(dirname "$0")/../../deploy"
export FAMLOGIC_HOST_PORT=18092 FAMLOGIC_SETUP_PASSWORD="drill setup password" FAMLOGIC_KIT_PASSPHRASE="drill kit passphrase"
c() { docker compose -p famlogic-drill "$@"; }
work="$(mktemp -d)"
cleanup() { c logs --tail 30 server 2>/dev/null || true; c down -v 2>/dev/null || true; rm -rf "$work"; }
trap cleanup EXIT
ready() { for _ in $(seq 100); do curl -fs "localhost:$FAMLOGIC_HOST_PORT/readyz" >/dev/null && return; sleep 0.3; done; echo "not ready"; exit 1; }
step() { printf '\n== %s\n' "$*"; }
login() { curl -fs -X POST "localhost:$FAMLOGIC_HOST_PORT/v1/session" -H 'content-type: application/json' \
  -d '{"username":"drill-admin","password":"a long drill password","deviceName":"drill","deviceKind":"web"}' | jq -r .token; }

step "install and set up"
c up --build -d
ready
curl -fs -X POST "localhost:$FAMLOGIC_HOST_PORT/v1/setup" -H 'content-type: application/json' \
  -d "{\"username\":\"drill-admin\",\"password\":\"a long drill password\",\"setupPassword\":\"$FAMLOGIC_SETUP_PASSWORD\",\"groupName\":\"Cedar household\",\"deviceName\":\"drill\",\"deviceKind\":\"web\"}" >/dev/null

step "backup and kit, as in the guide"
c exec -T server /famlogic backup --stdout >"$work/household.flbk"
c exec -T -e FAMLOGIC_KIT_PASSPHRASE server /famlogic kit export >"$work/kit.json"
test -s "$work/household.flbk"; test -s "$work/kit.json"
c exec -T server /famlogic backup | grep -q "backup written"

step "lose the computer: remove containers and both volumes"
c down -v

step "restore from the kit and the backup"
c run --rm -T -e FAMLOGIC_KIT_PASSPHRASE server kit import <"$work/kit.json"
c run --rm -T server restore - <"$work/household.flbk"
c up -d
ready
login >/dev/null
curl -fs "localhost:$FAMLOGIC_HOST_PORT/v1/groups" -H "authorization: Bearer $(login)" | grep -q "Cedar household"
c exec -T server /famlogic release-outbound | grep -q released
printf '\nCOMPOSE DRILL PASSED\n'
