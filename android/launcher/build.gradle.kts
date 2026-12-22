plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

android {
    namespace = "org.famlogic.launcher"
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
        compose = true
    }

    // Two editions of each product. Every application ID ends in .dev until the
    // owner approves the v1.0 release (AGENTS.md); there is no release signing.
    flavorDimensions += "edition"
    productFlavors {
        create("foss") {
            dimension = "edition"
            applicationId = "org.famlogic.v1.launcher.foss.dev"
            buildConfigField("String", "EDITION", "\"foss\"")
        }
        create("google") {
            dimension = "edition"
            applicationId = "org.famlogic.v1.launcher.google.dev"
            buildConfigField("String", "EDITION", "\"google\"")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}


dependencies {
    implementation(project(":core"))
    implementation(project(":feature"))
    implementation("androidx.activity:activity-compose:1.10.1")
    testImplementation("junit:junit:4.13.2")
}

kotlin {
    compilerOptions { jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17) }
}
