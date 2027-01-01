package io.github.pretendgineering.famlogic

import androidx.compose.foundation.layout.Column
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.test.core.app.ApplicationProvider
import org.junit.Assert.*
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The morning summary's settings, against a made-up server. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w400dp-h800dp")
class MorningTest {
    @get:Rule val rule = createComposeRule()
    private val prefs = Prefs(ApplicationProvider.getApplicationContext())
    @Volatile private var time = ""

    @Before fun clean() { resetShellState(); Clock.style = "24" }

    private fun server(old: Boolean = false) = java.net.ServerSocket(0, 5, java.net.InetAddress.getByName("127.0.0.1")).also { s ->
        prefs.serverUrl = "http://127.0.0.1:${s.localPort}"
        kotlin.concurrent.thread(isDaemon = true) {
            runCatching {
                while (true) s.accept().use { c ->
                    val r = c.getInputStream().bufferedReader()
                    val put = r.readLine().startsWith("PUT")
                    var n = 0
                    while (true) { val h = r.readLine(); if (h.isEmpty()) break; if (h.startsWith("Content-Length:", true)) n = h.substringAfter(":").trim().toInt() }
                    val sent = CharArray(n).also { b -> var got = 0; while (got < n) got += r.read(b, got, n - got) }
                    if (put) time = org.json.JSONObject(String(sent)).getString("time")
                    val body = "{\"time\":\"$time\",\"today\":\"Chores: Feed the fish\"}"
                    c.getOutputStream().write("HTTP/1.1 ${if (old) "404 Not Found" else "200 OK"}\r\nContent-Length: ${body.length}\r\nConnection: close\r\n\r\n$body".toByteArray())
                }
            }
        }
    }

    @Test fun switchingItOnAndOff() {
        server().use {
            rule.setContent { Column { MorningCard(prefs) } }
            rule.waitUntil(10_000) { rule.onAllNodes(isToggleable()).fetchSemanticsNodes().isNotEmpty() }
            rule.onNode(isToggleable()).assertIsOff().performClick()
            rule.waitUntil(10_000) { rule.onAllNodesWithText("Comes at 07:30").fetchSemanticsNodes().isNotEmpty() }
            assertEquals("07:30", time)
            rule.onNodeWithText("Chores: Feed the fish").assertExists()
            rule.onNode(isToggleable()).assertIsOn().performClick()
            rule.waitUntil(10_000) { rule.onAllNodesWithText("Comes at 07:30").fetchSemanticsNodes().isEmpty() }
            assertEquals("", time)
        }
    }

    @Test fun anOlderServerHasNoCard() {
        server(old = true).use {
            rule.setContent { Column { MorningCard(prefs) } }
            Thread.sleep(500)
            rule.waitForIdle()
            rule.onNodeWithText("Morning Summary").assertDoesNotExist()
        }
    }
}
