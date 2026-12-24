#!/usr/bin/env bash
# Checks tools/release/apps-json.py on made-up files: a good folder, then each way it must refuse.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT
mk() { # name package product edition version code
  printf 'not a real apk %s' "$1" > "$t/$1"
  printf '{"package":"%s","product":"%s","edition":"%s","versionName":"%s","versionCode":"%s","signerSha256":"AA:BB:CC"}' "$2" "$3" "$4" "$5" "$6" > "$t/$1.json"
}
mk famlogic-app-foss-1.0.0-alpha.9.apk org.famlogic.v1.app.foss.dev app foss 1.0.0-alpha.9 9
mk famlogic-launcher-foss-1.0.0-alpha.9.apk org.famlogic.v1.launcher.foss.dev launcher foss 1.0.0-alpha.9 9
out="$("$here/apps-json.py" "$t" 1.0.0-alpha.9)"
echo "$out" | python3 -c '
import sys, json
d = json.load(sys.stdin)
assert d["release"] == "1.0.0-alpha.9" and len(d["apps"]) == 2, d
a = d["apps"][0]
assert a["signerSha256"] == "aabbcc" and a["versionCode"] == 9 and len(a["sha256"]) == 64 and a["size"] > 0, a
'
[ -z "$(ls "$t" | grep '\.json$')" ] || { echo "FAIL: sidecars were not removed"; exit 1; }

expect_refusal() { # what, then the folder prepared by the caller
  if "$here/apps-json.py" "$t" 1.0.0-alpha.9 >/dev/null 2>&1; then echo "FAIL: accepted $1"; exit 1; fi
}
mk famlogic-app-foss-1.0.0-alpha.9.apk org.famlogic.v1.app.foss.dev app foss 1.0.0-alpha.8 9; expect_refusal "a wrong version"
mk famlogic-app-foss-1.0.0-alpha.9.apk org.famlogic.v1.app.foss.dev app foss 1.0.0-alpha.9 8; mk famlogic-launcher-foss-1.0.0-alpha.9.apk org.famlogic.v1.launcher.foss.dev launcher foss 1.0.0-alpha.9 9; expect_refusal "two version codes"
mk famlogic-app-foss-1.0.0-alpha.9.apk org.famlogic.v1.app.foss.dev app foss 1.0.0-alpha.9 9; rm "$t/famlogic-launcher-foss-1.0.0-alpha.9.apk.json"; expect_refusal "an APK with no sidecar"
echo "apps-json: ok"
