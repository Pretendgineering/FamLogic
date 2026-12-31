package io.github.pretendgineering.famlogic

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import java.net.ServerSocket
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.concurrent.thread
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** Changing what a device is for removes a shared device from the family, but never a person. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class ForgetEverythingTest {
    private val context = ApplicationProvider.getApplicationContext<Context>()
    private val asked = CopyOnWriteArrayList<String>()
    private val server = ServerSocket(0).also { s ->
        thread(isDaemon = true) {
            while (true) {
                val c = runCatching { s.accept() }.getOrNull() ?: break
                c.use {
                    val r = it.getInputStream().bufferedReader()
                    asked += r.readLine().orEmpty().substringBeforeLast(' ')
                    while (!r.readLine().isNullOrEmpty()) Unit
                    it.getOutputStream().write("HTTP/1.1 204 No Content\r\nConnection: close\r\n\r\n".toByteArray())
                }
            }
        }
    }
    @After fun stop() = server.close()

    private fun joined(mode: String, access: String = "display") {
        LauncherDevice.settings(context).edit().putString("mode", mode).commit()
        Prefs(context).apply { serverUrl = "http://127.0.0.1:${server.localPort}"; token = "made-up"; memberId = "m1"; this.access = access }
    }

    @Test fun aSharedDeviceLeaves() {
        joined("kids")
        runBlocking { LauncherDevice.forgetEverything(context) }
        assertFalse(Prefs(context).joined)
        assertEquals(listOf("DELETE /api/me"), asked.toList())
    }

    @Test fun aPersonsOwnTabletOrPhoneStartsSetupAgainAndTheyStayInTheFamily() {
        for (mode in listOf("tablet", "phone")) {
            joined(mode)
            LauncherDevice.start(context)
            assertFalse(mode, Prefs(context).joined)
            assertNull(mode, LauncherDevice.mode(context)) // asks what the device is for: never a TV by default
        }
        assertEquals(emptyList<String>(), asked.toList())
    }

    @Test fun aChildSignedInOnAKidsTabletStaysInTheFamily() {
        joined("kids", access = "younger_child")
        runBlocking { LauncherDevice.forgetEverything(context) }
        assertFalse(Prefs(context).joined)
        assertEquals(emptyList<String>(), asked.toList())
    }

    @Test fun aSharedDeviceStartsAsItWas() {
        joined("display")
        LauncherDevice.start(context)
        assertTrue(Prefs(context).joined)
        assertEquals(LauncherMode.Display, LauncherDevice.mode(context))
    }

    /** Set up before the Launcher had modes: a TV. */
    @Test fun anOldTvIsStillATv() {
        joined("tv")
        LauncherDevice.clearMode(context)
        LauncherDevice.start(context)
        assertEquals(LauncherMode.Tv, LauncherDevice.mode(context))
    }
}
