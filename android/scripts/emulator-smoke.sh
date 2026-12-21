#!/usr/bin/env bash
# Runs inside a booted emulator: installs the debug app, opens it, types the address of the test server (the host
# machine is 10.0.2.2), and checks that the app reaches the server and shows first-run setup. No secrets, made-up data.
set -euo pipefail
out=smoke-out
mkdir -p "$out"
apk=android/app/build/outputs/apk/foss/debug/app-foss-debug.apk
pkg=org.famlogic.v1.app.foss.dev

adb install -r "$apk"
adb logcat -c
adb shell am start -n "$pkg/org.famlogic.app.MainActivity"

# Wait until the screen shows a given text (from the accessibility tree), or fail with a picture.
wait_for() {
  local text="$1"
  for _ in $(seq 1 100); do
    adb shell uiautomator dump /sdcard/ui.xml >/dev/null 2>&1 || true
    adb pull /sdcard/ui.xml "$out/ui.xml" >/dev/null 2>&1 || true
    if grep -q "$text" "$out/ui.xml" 2>/dev/null; then return 0; fi
    sleep 1
  done
  echo "Never saw: $text" >&2
  echo "On screen: $(grep -o '\(text\|content-desc\)="[^"]\+"' "$out/ui.xml" | tr '\n' ' ')" >&2
  adb logcat -d -t 60 -s AndroidRuntime:E System.err:W famlogic:V | tail -30 >&2 || true
  adb exec-out screencap -p > "$out/failed-waiting-for.png"
  adb logcat -d -t 200 > "$out/logcat.txt"
  return 1
}

# The centre of the first element whose text or description is exactly this.
centre() {
  python3 - "$out/ui.xml" "$1" <<'PY'
import re, sys, xml.etree.ElementTree as ET
root = ET.parse(sys.argv[1]).getroot()
# A text box is found by its description (a label above it has the same words as plain text).
for attr in ('content-desc', 'text'):
    for n in root.iter('node'):
        if sys.argv[2] == (n.get(attr) or ''):
            x1, y1, x2, y2 = map(int, re.findall(r'\d+', n.get('bounds')))
            print((x1 + x2) // 2, (y1 + y2) // 2)
            sys.exit(0)
sys.exit(1)
PY
}

wait_for "Connect to your server"
adb exec-out screencap -p > "$out/1-server.png"

read -r x y < <(centre "Server address")
adb shell input tap "$x" "$y"
adb shell input text "http://10.0.2.2:18090"
adb shell uiautomator dump /sdcard/ui.xml >/dev/null; adb pull /sdcard/ui.xml "$out/ui.xml" >/dev/null
read -r x y < <(centre "Connect")
adb shell input tap "$x" "$y"

wait_for "Set up this server"
adb exec-out screencap -p > "$out/2-setup.png"

if adb logcat -d | grep -q "FATAL EXCEPTION"; then
  adb logcat -d > "$out/logcat.txt"
  echo "The app crashed" >&2
  exit 1
fi
echo "The app launched, reached the server and showed first-run setup."
