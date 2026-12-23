pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}

dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        google()
        mavenCentral()
    }
}

rootProject.name = "famlogic-android"

// FamLogic, FamLogic Launcher and FamLogic TV, each in the foss and google editions.
include(":app", ":launcher", ":tv")
// Shared libraries: core holds the generated API client; feature holds one module per area later.
include(":core", ":feature")
