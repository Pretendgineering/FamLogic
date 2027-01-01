package io.github.pretendgineering.famlogic

import android.content.Context
import android.content.pm.ActivityInfo
import androidx.test.core.app.ApplicationProvider
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import java.io.File

/** The Launcher's screen follows how a tablet or display is held, and stays wide on a TV. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w800dp-h1280dp")
class TvActivityTurnsTest {
    private val context = ApplicationProvider.getApplicationContext<Context>()
    @Before fun clean() = LauncherDevice.clearMode(context)

    private val follows = ActivityInfo.SCREEN_ORIENTATION_FULL_USER
    private val wide = ActivityInfo.SCREEN_ORIENTATION_LANDSCAPE
    private fun opened(mode: LauncherMode?): TvActivity {
        mode?.let { LauncherDevice.setMode(context, it) }
        return Robolectric.buildActivity(TvActivity::class.java).create().get()
    }

    @Test fun kidsTabletFollows() = assertEquals(follows, opened(LauncherMode.Kids).requestedOrientation)
    @Test fun familyDisplayFollows() = assertEquals(follows, opened(LauncherMode.Display).requestedOrientation)
    @Test fun tvStaysWide() = assertEquals(wide, opened(LauncherMode.Tv).requestedOrientation)
    @Test fun firstStartOnATabletFollows() = assertEquals(follows, opened(null).requestedOrientation)

    @Test fun aModeSetFromTheWebTakesEffectAtOnce() {
        val a = opened(LauncherMode.Tv)
        LauncherDevice.setMode(context, LauncherMode.Kids)
        assertEquals(follows, a.requestedOrientation)
        LauncherDevice.setMode(context, LauncherMode.Tv)
        assertEquals(wide, a.requestedOrientation)
    }

    /** Nothing in the manifest may lock the screen: which way up it is, is the mode's business. */
    @Test fun theManifestLocksNothing() {
        val info = context.packageManager.getActivityInfo(android.content.ComponentName(context, TvActivity::class.java), 0)
        assertEquals(ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED, info.screenOrientation)
    }

    /** Nor may any other part of the Launcher: one place decides, so the screen can't be pulled two ways. */
    @Test fun nothingElseTurnsTheScreen() {
        val turning = Regex("requestedOrientation|KeepPutOnGlass|SCREEN_ORIENTATION_|Surface\\.ROTATION_|screenOrientation=")
        val files = listOf("src/launcher", "src/launcherGoogle", "src/launcherFoss").map(::File).filter { it.exists() }
            .flatMap { d -> d.walkTopDown().filter { it.extension == "kt" || it.extension == "xml" } }
        assertTrue(files.size > 20)
        assertEquals(listOf("TvActivity.kt"), files.filter { turning.containsMatchIn(it.readText()) }.map { it.name })
    }
}
