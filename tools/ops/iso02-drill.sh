#!/usr/bin/env bash
# ISO-02 against a RUNNING demo server (FAMLOGIC_DEMO=1; made-up Cedar family): a Group Admin turns a tool off
# while another client still has its editor open. Every call from that open editor must be refused,
# nothing may be written, and turning the tool back on must show the same data. The same steps are
# what a client run (web or Android) follows; this script is the wire-level half.
#   tools/ops/iso02-drill.sh [http://localhost:8095]
set -euo pipefail
base="${1:-http://localhost:8095}"
fail() { echo "FAILED: $*" >&2; exit 1; }
tok=$(curl -fs -X POST "$base/v1/session" -H 'content-type: application/json' -d '{"username":"Jules","password":"demo-password-cedar","deviceName":"iso02","deviceKind":"web"}' | jq -r .token)
auth="authorization: Bearer $tok"
g=$(curl -fs "$base/v1/groups" -H "$auth" | jq -r '.groups[0].groupId')
b="$base/v1/groups/$g"
code() { curl -s -o /dev/null -w '%{http_code}' "$@" -H "$auth"; }
json='content-type: application/json'
run="iso02-$(date +%s)"

curl -fs -X PUT "$b/tools/progress" -H "$auth" -H "$json" -d '{"enabled":true}' >/dev/null
t=$(curl -fs -X POST "$b/progress" -H "$auth" -H "$json" -d "{\"name\":\"Reading $run\",\"unit\":\"min\",\"kind\":\"count\",\"target\":100,\"changeId\":\"$run-1\"}")
id=$(jq -r .id <<<"$t")
echo "editor open on tracker $id; tool is on"

curl -fs -X PUT "$b/tools/progress" -H "$auth" -H "$json" -d '{"enabled":false}' >/dev/null
echo "tool switched off from another client"
for step in \
  "add an entry|POST|$b/progress/$id/entries|{\"day\":\"2026-12-19\",\"amount\":5,\"changeId\":\"$run-2\"}" \
  "rename|PUT|$b/progress/$id|{\"name\":\"Renamed $run\",\"unit\":\"min\",\"kind\":\"count\",\"target\":100,\"changeId\":\"$run-3\"}" \
  "make another|POST|$b/progress|{\"name\":\"Late\",\"unit\":\"min\",\"kind\":\"count\",\"target\":10,\"changeId\":\"$run-4\"}" \
  "list||$b/progress|"; do
  IFS='|' read -r what method url body <<<"$step"
  if [ -n "$method" ]; then c=$(code -X "$method" "$url" -H "$json" -d "$body"); else c=$(code "$url"); fi
  case "$c" in 403|404|409) echo "refused ($c): $what" ;; *) fail "$what from the stale editor got $c, not a refusal" ;; esac
done

curl -fs -X PUT "$b/tools/progress" -H "$auth" -H "$json" -d '{"enabled":true}' >/dev/null
echo "tool switched on again"
after=$(curl -fs "$b/progress" -H "$auth" | jq --arg id "$id" '.trackers[]|select(.id==$id)')
[ "$(jq -r .name <<<"$after")" = "Reading $run" ] || fail "the tracker changed while the tool was off: $(jq -r .name <<<"$after")"
[ "$(jq '.entries|length' <<<"$after")" = 0 ] || fail "an entry was written while the tool was off"
[ "$(curl -fs "$b/progress" -H "$auth" | jq '[.trackers[]?|select(.name=="Late")]|length')" = 0 ] || fail "a tracker was made while the tool was off"
echo "ISO-02 (wire level) PASSED"
