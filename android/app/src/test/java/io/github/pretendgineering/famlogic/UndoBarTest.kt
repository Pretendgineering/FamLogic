package io.github.pretendgineering.famlogic

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.test.core.app.ApplicationProvider
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The undo bar, against a made-up server. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], qualifiers = "w400dp-h800dp")
class UndoBarTest {
    @get:Rule val rule = createComposeRule()
    private val prefs = Prefs(ApplicationProvider.getApplicationContext())
    private val asked = java.util.Collections.synchronizedList(mutableListOf<String>())

    @Before fun clean() { resetShellState(); Undo.offer = null }

    /** Answers every request: a tick with something to undo, and the rest with nothing. */
    private fun server(): java.net.ServerSocket = java.net.ServerSocket(0, 5, java.net.InetAddress.getByName("127.0.0.1")).also { s ->
        prefs.serverUrl = "http://127.0.0.1:${s.localPort}"
        kotlin.concurrent.thread(isDaemon = true) {
            runCatching {
                while (true) s.accept().use { c ->
                    val r = c.getInputStream().bufferedReader()
                    val path = r.readLine().split(" ")[1]
                    while (r.readLine().isNotEmpty()) Unit
                    asked += path
                    val undo = if (path.endsWith("/done")) "X-Undo: abc\r\nX-Undo-Said: Ticked%20off%20%E2%80%9CFeed%20the%20fish%E2%80%9D%20%20%2B3%20%E2%98%85\r\n" else ""
                    val body = if (path.startsWith("/api/undo/")) "{\"module\":\"chores\"}" else "{}"
                    c.getOutputStream().write("HTTP/1.1 200 OK\r\n${undo}Content-Length: ${body.length}\r\nConnection: close\r\n\r\n$body".toByteArray())
                }
            }
        }
    }

    @Test fun aTickOffersUndoAndUndoTakesItBack() {
        server().use {
            rule.setContent { Box(Modifier.fillMaxSize()) { UndoBar(prefs) } }
            rule.onNodeWithText("Undo").assertDoesNotExist()
            runBlocking { Api(prefs.serverUrl, "t").call("POST", "/api/chores/c1/done") }
            rule.onNodeWithText("Ticked off “Feed the fish”  +3 ★").assertIsDisplayed()
            val before = Undo.undone
            rule.onNodeWithText("Undo").performClick()
            rule.waitUntil(10_000) { Undo.undone == before + 1 }
            assertEquals(listOf("/api/chores/c1/done", "/api/undo/abc", "/api/chores"), asked.toList()) // and shows the chores as they are
            rule.onNodeWithText("Undo").assertDoesNotExist()
        }
    }

    @Test fun itGoesByItself() {
        rule.mainClock.autoAdvance = false
        Undo.heard("abc", "Removed%20%E2%80%9CMilk%E2%80%9D")
        rule.setContent { Box(Modifier.fillMaxSize()) { UndoBar(prefs) } }
        rule.onNodeWithText("Removed “Milk”").assertIsDisplayed()
        rule.mainClock.advanceTimeBy(7_000)
        rule.onNodeWithText("Undo").assertIsDisplayed()
        rule.mainClock.advanceTimeBy(1_500)
        rule.onNodeWithText("Undo").assertDoesNotExist()
        assertNull(Undo.offer)
    }

    @Test fun anAnswerWithNothingToUndoLeavesTheLastOffer() {
        Undo.heard("abc", "Removed")
        Undo.heard(null, null)
        assertEquals("abc", Undo.offer?.token)
    }
}
