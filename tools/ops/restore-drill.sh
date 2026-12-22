#!/usr/bin/env bash
# Restore drill: proves a backup plus the recovery kit bring a household back on
# a host with nothing on it. It runs the real server binary on two empty
# folders with made-up data (the Cedar group), never your real install.
#
#   tools/ops/restore-drill.sh [path-to-famlogic-binary]
#
# With no argument it builds the binary from ./server first. Needs curl and jq.
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(mktemp -d)"
bin="${1:-}"
pids=()
cleanup() { for p in "${pids[@]:-}"; do kill "$p" 2>/dev/null || true; done; rm -rf "$work"; }
trap cleanup EXIT
if [ -z "$bin" ]; then
  (cd "$root/server" && go build -o "$work/famlogic" ./cmd/famlogic)
  bin="$work/famlogic"
fi

port=18390
setup_pw="drill setup password"
kit_pw="drill kit passphrase"
host_env() { # host_env <name>
  export FAMLOGIC_DATA_DIR="$work/$1/data" FAMLOGIC_KEY_DIR="$work/$1/keys" FAMLOGIC_PORT="$port"
  export FAMLOGIC_SETUP_PASSWORD="$setup_pw" FAMLOGIC_KIT_PASSPHRASE="$kit_pw"
  mkdir -p "$FAMLOGIC_DATA_DIR" "$FAMLOGIC_KEY_DIR"
}
start() { "$bin" >"$work/$1.log" 2>&1 & pids+=($!); for _ in $(seq 50); do curl -fs "localhost:$port/readyz" >/dev/null && return; sleep 0.2; done; echo "server did not become ready"; cat "$work/$1.log"; exit 1; }
stop() { kill "${pids[-1]}"; wait "${pids[-1]}" 2>/dev/null || true; unset 'pids[-1]'; }
step() { printf '\n== %s\n' "$*"; }

step "old host: install, set up Cedar household"
host_env old
start old
token=$(curl -fs -X POST "localhost:$port/v1/setup" -H 'content-type: application/json' \
  -d "{\"username\":\"drill-admin\",\"password\":\"a long drill password\",\"setupPassword\":\"$setup_pw\",\"groupName\":\"Cedar household\",\"deviceName\":\"drill\",\"deviceKind\":\"web\"}" | jq -r .token)
curl -fs "localhost:$port/v1/groups" -H "authorization: Bearer $token" | grep -o 'Cedar household' | head -1

# An uploaded profile photo: sealed on disk, so it only comes back if the kit's keys and the files both do.
auth="authorization: Bearer $token"
gid=$(curl -fs "localhost:$port/v1/groups" -H "$auth" | jq -r '.groups[0].groupId')
echo iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg== | base64 -d >"$work/pixel.png"
prof=$(curl -fs -X POST "localhost:$port/v1/groups/$gid/profiles" -H "$auth" -H 'content-type: application/json' -d '{"name":"Drill Pet","changeId":"drill-1"}')
blob=$(curl -fs -X POST "localhost:$port/v1/groups/$gid/blobs?purpose=profile_photo&name=pixel.png" -H "$auth" -H 'content-type: application/octet-stream' --data-binary @"$work/pixel.png" | jq -r .id)
curl -fs -X PUT "localhost:$port/v1/groups/$gid/profiles/$(jq -r .id <<<"$prof")/photo" -H "$auth" -H 'content-type: application/json' \
  -d "{\"baseRevision\":$(jq -r .revision <<<"$prof"),\"blobId\":\"$blob\",\"changeId\":\"drill-2\"}" >/dev/null
curl -fs "localhost:$port/v1/groups/$gid/blobs/$blob" -H "$auth" >"$work/photo-before"
test -s "$work/photo-before"

# A shared task, which the server mirrors as a readable note in the vault folder (it does that every 20 seconds),
# and an album photo (a file sealed in the blob store, as every uploaded file is).
curl -fs -X POST "localhost:$port/v1/groups/$gid/tasks" -H "$auth" -H 'content-type: application/json' \
  -d '{"title":"Drill: buy a cedar plank","audience":{"kind":"everyone"},"changeId":"drill-3"}' >/dev/null
album=$(curl -fs -X POST "localhost:$port/v1/groups/$gid/albums" -H "$auth" -H 'content-type: application/json' -d '{"name":"Drill album","audience":{"kind":"everyone"},"changeId":"drill-4"}' | jq -r .id)
file=$(curl -fs -X POST "localhost:$port/v1/groups/$gid/blobs?purpose=album_photo&name=pixel.png" -H "$auth" -H 'content-type: application/octet-stream' --data-binary @"$work/pixel.png" | jq -r .id)
curl -fs -X POST "localhost:$port/v1/groups/$gid/albums/$album/photos" -H "$auth" -H 'content-type: application/json' -d "{\"fileId\":\"$file\",\"caption\":\"Drill\",\"changeId\":\"drill-5\"}" >/dev/null
curl -fs "localhost:$port/v1/groups/$gid/blobs/$file" -H "$auth" >"$work/album-before"
test -s "$work/album-before"
for _ in $(seq 80); do grep -rqs "cedar plank" "$FAMLOGIC_DATA_DIR/vault" && break; sleep 0.5; done
grep -rqs "cedar plank" "$FAMLOGIC_DATA_DIR/vault" || { echo "FAIL: the server did not write the task note into the vault"; exit 1; }
echo "made: a task note in the vault and an album photo"

mkdir -p "$FAMLOGIC_DATA_DIR/vault/Cedar household"
echo "- milk" >"$FAMLOGIC_DATA_DIR/vault/Cedar household/Groceries.md"

step "old host: backup and recovery kit"
"$bin" backup --stdout >"$work/household.flbk"
"$bin" kit export >"$work/kit.json"
ls -l "$work/household.flbk" "$work/kit.json" | awk '{print $5, $9}'
stop

step "new host: empty folders. Restore must refuse until the kit is imported"
host_env new
if "$bin" restore "$work/household.flbk" 2>"$work/err.txt"; then echo "FAIL: restore worked without the keys"; exit 1; fi
cat "$work/err.txt"

step "new host: import kit, restore, start"
"$bin" kit import <"$work/kit.json"
"$bin" restore - <"$work/household.flbk"
start new

step "new host: the same person signs in and finds the same group"
token=$(curl -fs -X POST "localhost:$port/v1/session" -H 'content-type: application/json' \
  -d '{"username":"drill-admin","password":"a long drill password","deviceName":"drill","deviceKind":"web"}' | jq -r .token)
groups=$(curl -fs "localhost:$port/v1/groups" -H "authorization: Bearer $token")
echo "$groups" | grep -q "Cedar household" || { echo "FAIL: group missing: $groups"; exit 1; }
echo "found: Cedar household"
grep -q milk "$work/new/data/vault/Cedar household/Groceries.md" || { echo "FAIL: the vault note did not come back"; exit 1; }
echo "found: the vault note"
curl -fs "localhost:$port/v1/groups/$gid/blobs/$blob" -H "authorization: Bearer $token" >"$work/photo-after" || { echo "FAIL: the uploaded photo could not be read after the restore"; exit 1; }
cmp "$work/photo-before" "$work/photo-after" || { echo "FAIL: the photo is not the same after the restore"; exit 1; }
echo "found: the uploaded photo, byte for byte"
grep -rqs "cedar plank" "$work/new/data/vault" || { echo "FAIL: the task note did not come back in the vault"; exit 1; }
echo "found: the task note the server wrote into the vault"
curl -fs "localhost:$port/v1/groups/$gid/blobs/$file" -H "authorization: Bearer $token" >"$work/album-after" || { echo "FAIL: the album photo could not be read after the restore"; exit 1; }
cmp "$work/album-before" "$work/album-after" || { echo "FAIL: the album photo is not the same after the restore"; exit 1; }
echo "found: the album photo, byte for byte"
printf '\nRESTORE DRILL PASSED\n'
