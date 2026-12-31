plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

android {
    namespace = "io.github.pretendgineering.famlogic"
    compileSdk = 35

    defaultConfig {
        applicationId = "io.github.pretendgineering.famlogic"
        minSdk = 26
        targetSdk = 35
        versionCode = 154
        versionName = "0.99.20"
    }

    // Release signing comes from environment variables so no secrets live in the repo
    // (see docs/RELEASING.md). Without them, release builds are signed with the local
    // debug key: fine for trying things out, but such APKs can't update a real install.
    val keystorePath = System.getenv("FAMLOGIC_KEYSTORE")
    signingConfigs {
        if (!keystorePath.isNullOrBlank()) {
            create("release") {
                val password = System.getenv("FAMLOGIC_KEYSTORE_PASSWORD")
                    ?: error("FAMLOGIC_KEYSTORE is set but FAMLOGIC_KEYSTORE_PASSWORD is not")
                storeFile = file(keystorePath)
                storePassword = password
                keyAlias = System.getenv("FAMLOGIC_KEY_ALIAS")?.ifBlank { null } ?: "famlogic"
                // PKCS12 keystores use the same password for the key; allow a separate one anyway.
                keyPassword = System.getenv("FAMLOGIC_KEY_PASSWORD")?.ifBlank { null } ?: password
            }
        }
    }

    // Four builds from two independent choices:
    //  - app: "phone" is FamLogic, a person's own app. "launcher" is FamLogic Launcher, the home
    //    screen of a kids' tablet, a family display or a TV. Its code is in src/launcher, which
    //    the FamLogic app never includes; both share src/main.
    //  - edition: "foss" is the standard edition, with no Google code (the default; for F-Droid
    //    and de-Googled devices). "google" adds Google Play services for better location and
    //    driving detection, and falls back to the standard behaviour without them.
    // An app's two editions share its application id and signing key, so one installs over the
    // other as an update. The two apps have different ids and can both be installed.
    flavorDimensions += listOf("app", "edition")
    productFlavors {
        create("phone") {
            dimension = "app"
            isDefault = true
        }
        create("launcher") {
            dimension = "app"
            // Keep ".tv": it's the id the Launcher has always had, so installed ones update in place.
            applicationIdSuffix = ".tv"
            versionNameSuffix = "-launcher"
        }
        create("foss") {
            dimension = "edition"
            isDefault = true
        }
        create("google") {
            dimension = "edition"
            versionNameSuffix = "-google"
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release") ?: signingConfigs.getByName("debug")
        }
    }

    testOptions {
        unitTests.isIncludeAndroidResources = true // Robolectric
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }
    buildFeatures {
        compose = true
        buildConfig = true
        aidl = true // the PebbleKit 2 interface (src/main/aidl)
    }
    dependenciesInfo {
        // Keeps the APK free of Google-encrypted blobs (needed for F-Droid).
        includeInApk = false
        includeInBundle = false
    }
}

dependencies {
    val composeBom = platform("androidx.compose:compose-bom:2025.05.01")
    implementation(composeBom)
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-core")
    implementation("androidx.glance:glance-appwidget:1.1.1") // home-screen widgets
    implementation("androidx.compose.material:material-icons-extended") // camera, kid-friendly big icons (unused ones are stripped from releases)
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-tooling-preview")
    debugImplementation("androidx.compose.ui:ui-tooling")
    testImplementation("junit:junit:4.13.2") // plain JVM tests of app logic (src/test)
    // Compose UI tests on the JVM (Robolectric), no device needed: src/test, test builds only.
    testImplementation(composeBom)
    testImplementation("androidx.compose.ui:ui-test-junit4")
    testImplementation("org.robolectric:robolectric:4.14.1") {
        exclude(group = "org.robolectric", module = "nativeruntime-dist-compat") // native SQLite/graphics: not used by these tests
    }
    debugImplementation("androidx.compose.ui:ui-test-manifest") // the empty activity those tests run in (debug only)

    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.exifinterface:exifinterface:1.3.7") // photo rotation in chat
    implementation("androidx.activity:activity-compose:1.9.3")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.8.7")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")

    // Google Edition of either app: Google's fused location and activity recognition.
    "googleImplementation"("com.google.android.gms:play-services-location:21.3.0")

    // OpenStreetMap map view (Apache 2.0).
    implementation("org.osmdroid:osmdroid-android:6.1.20")
}

// Robolectric's Android runtime for the JVM UI tests, fetched by Gradle (cached with the other
// dependencies, retried like them) instead of by Robolectric itself at test time, which fails
// when Maven Central rate-limits that one download. SDK 34 = the @Config in the tests; 35 = the
// compile SDK, which Robolectric uses for the app's resources. Both match Robolectric 4.14.1.
// One configuration each: in a single one Gradle would keep only the newer version.
val robolectricSdks = listOf("14-robolectric-10818077-i7", "15-robolectric-12650502-i7").map { v ->
    configurations.create("robolectricSdk${v.substringBefore('-')}") { isTransitive = false }.also {
        dependencies.add(it.name, "org.robolectric:android-all-instrumented:$v")
    }
}
val robolectricJars = tasks.register<Sync>("robolectricJars") {
    robolectricSdks.forEach { from(it) }
    into(layout.buildDirectory.dir("robolectric-jars"))
}
tasks.withType<Test>().configureEach {
    dependsOn(robolectricJars)
    val dir = robolectricJars.map { it.destinationDir.absolutePath }
    doFirst {
        systemProperty("robolectric.offline", "true")
        systemProperty("robolectric.dependency.dir", dir.get())
    }
}
