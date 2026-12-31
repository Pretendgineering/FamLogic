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

    private fun forget(mode: LauncherMode, access: String): List<String> {
        LauncherDevice.setMode(context, mode)
        Prefs(context).apply { serverUrl = "http://127.0.0.1:${server.localPort}"; token = "made-up"; memberId = "m1"; this.access = access }
        runBlocking { LauncherDevice.forgetEverything(context) }
        assertFalse(Prefs(context).joined)
        return asked.toList()
    }

    @Test fun aSharedDeviceLeaves() = assertEquals(listOf("DELETE /api/me"), forget(LauncherMode.Kids, "display"))
    @Test fun aChildSignedInOnAKidsTabletStaysInTheFamily() = assertEquals(emptyList<String>(), forget(LauncherMode.Kids, "younger_child"))
    @Test fun aPersonOnTheirTabletStaysInTheFamily() = assertEquals(emptyList<String>(), forget(LauncherMode.Tablet, "parent"))
    @Test fun aPersonOnTheirPhoneStaysInTheFamily() = assertEquals(emptyList<String>(), forget(LauncherMode.Phone, "parent"))
}
