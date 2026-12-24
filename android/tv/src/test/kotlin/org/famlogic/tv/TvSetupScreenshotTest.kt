package org.famlogic.tv

import android.app.Activity
import android.view.View
import android.view.ViewGroup
import android.widget.TextView
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** The TV's first screen, drawn on the JVM at TV size, for people to look at. Nothing compares it with a stored picture. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-land-xhdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class TvSetupScreenshotTest {
    private fun texts(v: View): List<String> =
        if (v is TextView) listOf(v.text.toString()) else if (v is ViewGroup) (0 until v.childCount).flatMap { texts(v.getChildAt(it)) } else emptyList()

    @Test fun firstScreenShowsBothStepsAndTheRemoteHint() {
        val a = Robolectric.buildActivity(TvActivity::class.java).setup().get()
        val root = a.window.decorView
        val seen = texts(root)
        assertTrue(seen.toString(), TvSetup.TITLE in seen && TvSetup.STEP_ONE in seen && TvSetup.STEP_TWO in seen && TvSetup.REMOTE_HINT in seen)
        val dir = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").apply { mkdirs() }
        root.captureRoboImage(File(dir, "tv-setup.png").path)
        assertTrue(a is Activity)
    }
}
