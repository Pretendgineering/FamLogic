#!/usr/bin/env python3
"""Turns the per-app sidecar files of a release into the apps.json the server carries.

  tools/release/apps-json.py <folder> <release version>

The folder holds famlogic-<product>-<edition>-<version>.apk and a matching .apk.json written by
the release workflow right after it signed and checked the file. This prints apps.json to standard
output and removes the sidecars, so the folder holds only the APKs and apps.json afterwards.
It stops with an error if anything is missing or disagrees: every APK needs exactly one sidecar,
every sidecar must say the release version, each package id appears once, and the SHA-256 and size
are recomputed from the file itself, never trusted from the sidecar.
"""
import hashlib
import json
import os
import sys


def main(folder, version, out):
    apks = sorted(f for f in os.listdir(folder) if f.endswith(".apk"))
    sidecars = sorted(f for f in os.listdir(folder) if f.endswith(".apk.json"))
    if not apks:
        sys.exit("no APK files in " + folder)
    if sorted(a + ".json" for a in apks) != sidecars:
        sys.exit("every APK needs exactly one .apk.json next to it: %s vs %s" % (apks, sidecars))
    apps, seen = [], set()
    for apk in apks:
        with open(os.path.join(folder, apk + ".json")) as fh:
            meta = json.load(fh)
        for key in ("package", "product", "edition", "versionName", "versionCode", "signerSha256"):
            if not meta.get(key):
                sys.exit("%s.json has no %s" % (apk, key))
        if meta["versionName"] != version:
            sys.exit("%s says version %s, the release is %s" % (apk, meta["versionName"], version))
        if meta["package"] in seen:
            sys.exit("package %s appears twice" % meta["package"])
        seen.add(meta["package"])
        h = hashlib.sha256()
        with open(os.path.join(folder, apk), "rb") as fh:
            for chunk in iter(lambda: fh.read(1 << 20), b""):
                h.update(chunk)
        apps.append({
            "package": meta["package"],
            "product": meta["product"],
            "edition": meta["edition"],
            "versionName": meta["versionName"],
            "versionCode": int(meta["versionCode"]),
            "file": apk,
            "size": os.path.getsize(os.path.join(folder, apk)),
            "sha256": h.hexdigest(),
            "signerSha256": meta["signerSha256"].lower().replace(":", ""),
        })
    codes = {a["versionCode"] for a in apps}
    if len(codes) != 1:
        sys.exit("the apps of one release must share one versionCode: %s" % sorted(codes))
    doc = {"format": 1, "release": version, "apps": apps}
    notes = os.environ.get("RELEASE_NOTES_FILE")
    if notes and os.path.exists(notes):
        with open(notes) as fh:
            doc["notes"] = fh.read().strip()
    json.dump(doc, out, indent=2)
    out.write("\n")
    for sc in sidecars:
        os.remove(os.path.join(folder, sc))


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(sys.argv[1], sys.argv[2], sys.stdout)
