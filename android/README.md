# android

The Gradle project for FamLogic (`app`) and FamLogic Launcher (`launcher`), each in the `foss` and `google` editions, plus `core` (the Kotlin API client, generated from `contracts/openapi.yaml` at build time, never committed) and `feature` (one module per area, added by the slices that own them). Layout follows [spec §12.2](../docs/FamLogic-Rebuild.md#repo-layout).

Application IDs end in `.dev` and there is no release signing, until the owner approves the v1.0 release. Needs JDK 17 or newer, the Android SDK (platform 35) and Gradle 8.14.

```sh
cd android
gradle testFossDebugUnitTest testGoogleDebugUnitTest :core:testDebugUnitTest :feature:testDebugUnitTest
```
