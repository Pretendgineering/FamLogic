#!/usr/bin/env bash
# Runs the real installer, deploy/install.sh, the way a household runs it
# (`curl ... | sh` from the repository), on a throwaway folder and port with made-up
# data: install, set up, make data (a group and an uploaded photo), run it again as an update and check nothing was
# lost, then back up, lose the volumes and restore. It pulls the published image
# (ghcr.io/pretendgineering/famlogic-v1), so it also proves that image starts.
# Needs Docker with the Compose plugin, curl and jq. Used by CI; safe to run by hand.
#   FAMLOGIC_REPO_REF=<commit or branch> tools/ops/install-drill.sh
set -euo pipefail
ref="${FAMLOGIC_REPO_REF:-main}"
export FAMLOGIC_DIR="$(mktemp -d)/famlogic" FAMLOGIC_HOST_PORT=18093 FAMLOGIC_REPO_REF="$ref"
export FAMLOGIC_KIT_PASSPHRASE="drill kit passphrase"
port="$FAMLOGIC_HOST_PORT"
work="$(mktemp -d)"
installer="https://raw.githubusercontent.com/Pretendgineering/FamLogic/$ref/deploy/install.sh"
c() { (cd "$FAMLOGIC_DIR" && docker compose "$@"); }
cleanup() { c logs --tail 40 server 2>/dev/null || true; c down -v 2>/dev/null || true; rm -rf "$work" "$(dirname "$FAMLOGIC_DIR")"; }
trap cleanup EXIT
step() { printf '\n== %s\n' "$*"; }
fail() { echo "FAILED: $*" >&2; exit 1; }
ready() { for _ in $(seq 150); do curl -fs "localhost:$port/readyz" >/dev/null && return; sleep 0.5; done; fail "not ready"; }
login() { curl -fs -X POST "localhost:$port/v1/session" -H 'content-type: application/json' \
  -d '{"username":"drill-admin","password":"a long drill password","deviceName":"drill","deviceKind":"web"}' | jq -r .token; }
groups() { curl -fs "localhost:$port/v1/groups" -H "authorization: Bearer $(login)" | jq -r '.groups[].groupName' | sort | paste -sd, -; }

step "install: $installer"
curl -fsSL "$installer" | sh | tee "$work/first.txt"
grep -q "First-run setup password:" "$work/first.txt" || fail "a fresh install did not print the setup password"
[ "$(stat -c %a "$FAMLOGIC_DIR/.env")" = 600 ] || fail ".env is not readable only by its owner"
docker compose -f "$FAMLOGIC_DIR/docker-compose.yml" --project-directory "$FAMLOGIC_DIR" images 2>/dev/null | grep -q "famlogic-v1" || fail "the published famlogic-v1 image is not what is running"
pw="$(sed -n 's/^FAMLOGIC_SETUP_PASSWORD=//p' "$FAMLOGIC_DIR/.env")"
[ "${#pw}" -ge 12 ] || fail "setup password too short"
ready

step "first-time setup, then some data"
curl -fs -X POST "localhost:$port/v1/setup" -H 'content-type: application/json' \
  -d "{\"username\":\"drill-admin\",\"password\":\"a long drill password\",\"setupPassword\":\"$pw\",\"groupName\":\"Cedar household\",\"deviceName\":\"drill\",\"deviceKind\":\"web\"}" >/dev/null
curl -fs -X POST "localhost:$port/v1/groups" -H "authorization: Bearer $(login)" -H 'content-type: application/json' \
  -d '{"name":"Lake cousins","displayName":"Jules"}' >/dev/null
[ "$(groups)" = "Cedar household,Lake cousins" ] || fail "groups after setup: $(groups)"
# A profile photo: an uploaded file, sealed on disk with a key the recovery kit also carries. It has to come back byte for byte.
pic="$work/pixel.png"
echo iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg== | base64 -d >"$pic"
tok="$(login)"; auth="authorization: Bearer $tok"
gid="$(curl -fs "localhost:$port/v1/groups" -H "$auth" | jq -r '.groups[] | select(.groupName=="Cedar household") | .groupId')"
prof="$(curl -fs -X POST "localhost:$port/v1/groups/$gid/profiles" -H "$auth" -H 'content-type: application/json' -d '{"name":"Drill Pet","changeId":"drill-1"}')"
blob="$(curl -fs -X POST "localhost:$port/v1/groups/$gid/blobs?purpose=profile_photo&name=pixel.png" -H "$auth" -H 'content-type: application/octet-stream' --data-binary @"$pic" | jq -r .id)"
curl -fs -X PUT "localhost:$port/v1/groups/$gid/profiles/$(jq -r .id <<<"$prof")/photo" -H "$auth" -H 'content-type: application/json' \
  -d "{\"baseRevision\":$(jq -r .revision <<<"$prof"),\"blobId\":\"$blob\",\"changeId\":\"drill-2\"}" >/dev/null
photo() { curl -fs "localhost:$port/v1/groups/$gid/blobs/$blob" -H "authorization: Bearer $(login)" | cksum; }
photo_before="$(photo)"
[ -n "$photo_before" ] && [ "${photo_before%% *}" != 4294967295 ] || fail "the photo could not be read back before the backup"
before="$(cksum <"$FAMLOGIC_DIR/.env")"

step "update: run the installer again"
curl -fsSL "$installer" | sh | tee "$work/second.txt"
grep -q "Updated. Your data and keys were kept." "$work/second.txt" || fail "the second run did not say it updated"
grep -q "First-run setup password" "$work/second.txt" && fail "an update printed a new setup password"
[ "$(cksum <"$FAMLOGIC_DIR/.env")" = "$before" ] || fail "an update changed .env"
ready
[ "$(groups)" = "Cedar household,Lake cousins" ] || fail "data after the update: $(groups)"
[ "$(photo)" = "$photo_before" ] || fail "the photo changed in the update"

step "back up, lose the computer, restore"
c exec -T server /famlogic backup --stdout >"$work/household.flbk"
c exec -T -e FAMLOGIC_KIT_PASSPHRASE server /famlogic kit export >"$work/kit.json"
test -s "$work/household.flbk"; test -s "$work/kit.json"
c down -v
c run --rm -T -e FAMLOGIC_KIT_PASSPHRASE server kit import <"$work/kit.json"
c run --rm -T server restore - <"$work/household.flbk"
c up -d
ready
[ "$(groups)" = "Cedar household,Lake cousins" ] || fail "data after the restore: $(groups)"
[ "$(photo)" = "$photo_before" ] || fail "the uploaded photo did not come back byte for byte after the restore"
c exec -T server /famlogic release-outbound | grep -q released || fail "release-outbound"
printf '\nINSTALL DRILL PASSED\n'
