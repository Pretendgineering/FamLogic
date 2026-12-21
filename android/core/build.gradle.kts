plugins {
    id("com.android.library")
    id("org.jetbrains.kotlin.android")
    id("org.openapi.generator")
    id("org.jetbrains.kotlin.plugin.compose")
}

android {
    namespace = "org.famlogic.core"
    compileSdk = 35
    defaultConfig { minSdk = 26 }
    buildFeatures { compose = true }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    sourceSets["main"].java.srcDir(layout.buildDirectory.dir("generated/openapi/src/main/kotlin"))
}


// The Kotlin client is generated from contracts/openapi.yaml into the build
// folder at build time, never committed and never edited by hand.
openApiGenerate {
    generatorName.set("kotlin")
    inputSpec.set(rootProject.file("../contracts/openapi.yaml").absolutePath)
    outputDir.set(layout.buildDirectory.dir("generated/openapi").get().asFile.absolutePath)
    packageName.set("org.famlogic.core.api")
    apiPackage.set("org.famlogic.core.api.apis")
    modelPackage.set("org.famlogic.core.api.models")
    configOptions.set(
        mapOf(
            "library" to "jvm-okhttp4",
            "serializationLibrary" to "moshi",
            "useCoroutines" to "false",
        ),
    )
    globalProperties.set(mapOf("apiTests" to "false", "modelTests" to "false", "apiDocs" to "false", "modelDocs" to "false"))
}

tasks.matching { it.name.startsWith("compile") && it.name.contains("Kotlin") }.configureEach {
    dependsOn("openApiGenerate")
}
tasks.matching { it.name.contains("generate", ignoreCase = true) && it.name.contains("Lint", ignoreCase = true) }.configureEach {
    dependsOn("openApiGenerate")
}

dependencies {
    api("com.squareup.okhttp3:okhttp:4.12.0")
    api("com.squareup.moshi:moshi-kotlin:1.15.2")
    api("com.squareup.moshi:moshi-adapters:1.15.2")
    api("org.jetbrains.kotlinx:kotlinx-coroutines-core:1.10.2")
    // The design system (core/ui) is Compose, so every screen on Android shares one look.
    api(platform("androidx.compose:compose-bom:2025.09.01"))
    api("androidx.compose.foundation:foundation")
    api("androidx.compose.ui:ui")
    testImplementation("junit:junit:4.13.2")
    testImplementation("com.squareup.okhttp3:mockwebserver:4.12.0")
    testImplementation("org.jetbrains.kotlinx:kotlinx-coroutines-test:1.10.2")
}

kotlin {
    compilerOptions { jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17) }
}
