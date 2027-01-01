package io.github.pretendgineering.famlogic

import android.Manifest
import android.app.Application
import android.app.Notification
import android.app.NotificationManager
import androidx.test.core.app.ApplicationProvider
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/** The snooze buttons, on real notifications. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class SnoozeTest {
    private val app = ApplicationProvider.getApplicationContext<Application>()

    private fun event(id: Long, type: String, kind: String = "") =
        AppEvent(id, type, "m1", "Sam", battery = -1, level = 0, time = 0, note = "Made up", kind = kind, title = "Feed the fish")

    private fun shown(e: AppEvent): Notification {
        shadowOf(app).grantPermissions(Manifest.permission.POST_NOTIFICATIONS)
        val nm = app.getSystemService(NotificationManager::class.java)
        nm.cancelAll()
        Prefs(app).eventCursor = e.id - 1
        Alerts.handle(app, EventBatch(listOf(e), e.id, e.id - 1))
        return shadowOf(nm).allNotifications.single()
    }

    private fun buttons(n: Notification) = n.actions.orEmpty().map { it.title.toString() }

    @Test fun thingsToDoCanBePutOff() {
        for ((type, kind) in listOf("chore" to "new", "chore" to "due", "chore" to "barter", "reminder" to "arrive", "reward" to "asked",
            "ask_parent" to "", "place_prompt" to "fuel", "place_prompt" to "grocery", "board" to "p1")) {
            assertEquals("$type $kind", listOf("Snooze 1 hour", "Until tomorrow"), buttons(shown(event(7, type, kind))))
        }
    }

    @Test fun newsAndEmergenciesCannot() {
        for ((type, kind) in listOf("sos" to "", "chore" to "done", "reward" to "approved", "checkin_missed" to "", "request" to "pickup", "notice" to "")) {
            assertTrue("$type $kind", buttons(shown(event(8, type, kind))).none { it in Snooze.choices.map { c -> c.second } })
        }
    }

    @Test fun eachButtonSaysWhichAlertAndHowLong() {
        fun asks(n: Notification) = n.actions.map {
            val i = shadowOf(it.actionIntent).savedIntent
            i.getLongExtra(SnoozeReceiver.EXTRA_EVENT, 0) to i.getStringExtra(SnoozeReceiver.EXTRA_UNTIL)
        }
        val first = shown(event(21, "chore", "due"))
        val second = shown(event(22, "chore", "due"))
        assertEquals(listOf(21L to "hour", 21L to "tomorrow"), asks(first))
        assertEquals(listOf(22L to "hour", 22L to "tomorrow"), asks(second))
    }

    /** Taps "Snooze 1 hour" with a made-up server answering [code]; says what it was asked, and whether the alert is still there. */
    private fun tap(code: Int, answer: String): Pair<String, Boolean> {
        var asked = ""
        val server = java.net.ServerSocket(0, 1, java.net.InetAddress.getByName("127.0.0.1"))
        kotlin.concurrent.thread(isDaemon = true) {
            runCatching {
                server.accept().use { c ->
                    val r = c.getInputStream().bufferedReader()
                    val path = r.readLine().split(" ")[1]
                    var length = 0
                    while (true) {
                        val h = r.readLine()
                        if (h.isEmpty()) break
                        if (h.startsWith("Content-Length:", true)) length = h.substringAfter(":").trim().toInt()
                    }
                    asked = path + " " + String(CharArray(length).also { r.read(it) })
                    c.getOutputStream().write("HTTP/1.1 $code x\r\nContent-Length: ${answer.length}\r\nConnection: close\r\n\r\n$answer".toByteArray())
                }
            }
        }
        try {
            val n = shown(event(31, "chore", "due"))
            Prefs(app).serverUrl = "http://127.0.0.1:${server.localPort}"
            org.robolectric.shadows.ShadowToast.reset()
            n.actions[0].actionIntent.send() // as Android does when it's tapped
            val end = System.currentTimeMillis() + 10_000
            while (org.robolectric.shadows.ShadowToast.getLatestToast() == null && System.currentTimeMillis() < end) {
                Thread.sleep(20)
                shadowOf(android.os.Looper.getMainLooper()).idle()
            }
            return asked to shadowOf(app.getSystemService(NotificationManager::class.java)).allNotifications.isNotEmpty()
        } finally {
            server.close()
        }
    }

    @Test fun theAlertGoesOnceTheServerHasIt() {
        assertEquals("/api/alerts/31/snooze {\"until\":\"hour\"}" to false, tap(200, "{\"at\":1893456000000}"))
        assertTrue(org.robolectric.shadows.ShadowToast.getTextOfLatestToast().startsWith("Coming back at "))
    }

    @Test fun anAlertThatCouldNotBePutOffStays() {
        assertTrue(tap(404, "{\"error\":\"that alert has gone\"}").second)
        assertEquals("Couldn't snooze: that alert has gone", org.robolectric.shadows.ShadowToast.getTextOfLatestToast())
    }
}
