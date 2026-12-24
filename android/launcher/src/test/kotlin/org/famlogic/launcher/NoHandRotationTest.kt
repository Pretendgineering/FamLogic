package org.famlogic.launcher

import java.io.File
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The prototype locked the screen and turned Home's contents by hand, which left it 90 degrees off on some devices.
 * Here Android turns the screen and nothing counter-rotates it, so none of these may appear in the apps.
 */
class NoHandRotationTest {
    private fun sources(): List<File> {
        var d: File? = File("").absoluteFile
        while (d != null && !File(d, "android/settings.gradle.kts").exists() && !File(d, "settings.gradle.kts").exists()) d = d.parentFile
        val root = if (d != null && File(d, "android").isDirectory) File(d, "android") else d!!
        return root.walkTopDown().filter { it.isFile && "/build/" !in it.path && (it.extension == "kt" || it.name == "AndroidManifest.xml") && it.name != "NoHandRotationTest.kt" }.toList()
    }

    @Test fun nothingLocksTheSensorOrTurnsContentByHand() {
        val banned = listOf("SCREEN_ORIENTATION_NOSENSOR", "SCREEN_ORIENTATION_LOCKED", "OrientationEventListener", "rotationZ", "requestedOrientation")
        val hits = sources().flatMap { f -> f.readLines().mapIndexedNotNull { i, l -> if (banned.any { it in l }) "${f.name}:${i + 1}" else null } }
        assertTrue("Hand rotation found: $hits", hits.isEmpty())
    }

    @Test fun onlyTheTvManifestMayPinAnOrientationAndItDoesNot() {
        val pinned = sources().filter { it.name == "AndroidManifest.xml" && "screenOrientation" in it.readText() }.map { it.path }
        assertTrue("Orientation pinned in: $pinned", pinned.isEmpty())
    }
}
