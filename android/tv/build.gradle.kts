plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("io.github.takahirom.roborazzi")
}

android {
    namespace = "org.famlogic.tv"
    compileSdk = 35

    defaultConfig {
        minSdk = 26
        targetSdk = 35
        // A release build passes these (see .github/workflows/dev-release.yml); every update must raise versionCode.
        versionCode = (project.findProperty("famlogic.versionCode") as String?)?.toInt() ?: 1
        versionName = (project.findProperty("famlogic.versionName") as String?) ?: "1.0.0-alpha.0"
    }

    buildFeatures {
        buildConfig = true
    }

    // Two editions, like the other products. Every application ID ends in .dev until the
    // owner approves the v1.0 release (AGENTS.md); there is no release signing.
    flavorDimensions += "edition"
    productFlavors {
        create("foss") {
            dimension = "edition"
            applicationId = "org.famlogic.v1.tv.foss.dev"
            buildConfigField("String", "EDITION", "\"foss\"")
        }
        create("google") {
            dimension = "edition"
            applicationId = "org.famlogic.v1.tv.google.dev"
            buildConfigField("String", "EDITION", "\"google\"")
        }
    }

    // The design tokens are one generated file of plain Kotlin, shared with the other apps, so the TV's own
    // screens wear the same themes without pulling in the rest of the core library.
    sourceSets {
        getByName("main") { java.srcDir("../core/src/main/kotlin/org/famlogic/core/design") }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    testOptions {
        unitTests {
            // The TV's own screens are drawn on the JVM so pictures of them come out of CI without a TV.
            isIncludeAndroidResources = true
            all {
                it.systemProperty("robolectric.graphicsMode", "NATIVE")
                it.systemProperty("roborazzi.test.record", "true")
            }
        }
    }
}

dependencies {
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.robolectric:robolectric:4.18.1")
    testImplementation("io.github.takahirom.roborazzi:roborazzi:1.82.0")
}

kotlin {
    compilerOptions { jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17) }
}
