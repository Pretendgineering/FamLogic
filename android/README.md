# android

The Gradle project for FamLogic (`app`), FamLogic Launcher (`launcher`) and FamLogic TV (`tv`, a full-screen shell around the shared screen page), each in the `foss` and `google` editions, plus `core` (the Kotlin API client, generated from `contracts/openapi.yaml` at build time, never committed) and `feature` (one module per area, added by the slices that own them). Layout follows [spec §12.2](../docs/FamLogic-Rebuild.md#repo-layout).

Application IDs end in `.dev` and there is no release signing, until the owner approves the v1.0 release. Needs JDK 17 or newer, the Android SDK (platform 35) and Gradle 8.14.

```sh
cd android
gradle testFossDebugUnitTest testGoogleDebugUnitTest :core:testDebugUnitTest :feature:testDebugUnitTest
```

Screens are Jetpack Compose. The design system is `core/…/ui` (built from the generated tokens in `core/…/design`, the same values the web uses), the screens are in `feature`, and the app (`app`) only holds the activity and the places a device keeps things. Screens are drawn on the JVM with Robolectric, so the tests and screenshots need no emulator: `gradle :feature:testDebugUnitTest` writes a picture of each screen to `feature/build/screenshots`. Needs `ANDROID_HOME` pointing at an SDK with platform 35.

`ServerRoundTripTest` runs the real client code against a real server when `FAMLOGIC_E2E_URL` and `FAMLOGIC_E2E_SETUP_PASSWORD` are set (CI starts one from the same commit: build `server/cmd/famlogic`, set `FAMLOGIC_DATA_DIR`, `FAMLOGIC_KEY_DIR`, `FAMLOGIC_PORT` and the setup password); otherwise it is skipped. `scripts/emulator-smoke.sh` is what the CI emulator job runs.
