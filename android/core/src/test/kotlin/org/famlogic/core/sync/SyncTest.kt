package org.famlogic.core.sync

import java.io.File
import java.time.Instant
import javax.crypto.KeyGenerator
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

class SseParserTest {
    @Test fun splitsEventsIgnoresKeepAlivesAndJoinsPartialChunks() {
        val p = SseParser()
        assertEquals(emptyList<SseParser.Event>(), p.push(": keep-alive\n\n"))
        assertEquals(emptyList<SseParser.Event>(), p.push("event: hint\ndata: {\"group\":\"g1\","))
        val ev = p.push("\"seq\":7}\n\nevent: other\ndata: x\n\n")
        assertEquals(listOf(SseParser.Event("hint", "{\"group\":\"g1\",\"seq\":7}"), SseParser.Event("other", "x")), ev)
    }

    @Test fun readsHintsAndRefusesAnythingElse() {
        assertEquals(Hint("g1", 7), parseHint("{\"group\":\"g1\",\"seq\":7}"))
        assertNull(parseHint("{\"group\":\"g1\"}")); assertNull(parseHint("not json")); assertNull(parseHint("{\"seq\":3}"))
    }
}

@OptIn(ExperimentalCoroutinesApi::class)
class LiveStreamTest {
    private class Conn(override val status: Int, private val chunks: List<String> = emptyList(), private val fails: Boolean = false) : LiveConnection {
        var closed = false
        override suspend fun readChunks(onChunk: (String) -> Unit) { chunks.forEach(onChunk); if (fails) throw java.io.IOException("reset") }
        override fun close() { closed = true }
    }

    @Test fun reportsHintsAndReconnectsWithAGrowingWait() = runTest {
        val opens = mutableListOf<Conn>()
        val script = ArrayDeque(listOf(Conn(200, listOf("event: hint\ndata: {\"group\":\"g1\",\"seq\":1}\n\n"), fails = true), Conn(200, listOf("event: hint\ndata: {\"group\":\"g1\",\"seq\":2}\n\n"), fails = true), Conn(401)))
        val waits = mutableListOf<Long>()
        val hints = mutableListOf<Hint>()
        val states = mutableListOf<LiveState>()
        val s = LiveStream({ "tok" }, { _ -> script.removeFirst().also { opens += it } }, this, { hints += it }, { states += it }, { waits += it })
        s.start(); advanceUntilIdle()
        assertEquals(listOf(Hint("g1", 1), Hint("g1", 2)), hints)
        assertEquals("a connection that worked starts the wait over", listOf(1000L, 1000L), waits)
        assertEquals(LiveState.Offline, states.last())
        assertTrue("a refused sign-in is not asked again", script.isEmpty() && opens.last().closed)
        assertTrue(LiveState.Live in states)
    }

    @Test fun tellsHowManyAlertsAreWaitingFromNoticeEvents() = runTest {
        val notices = mutableListOf<Int>()
        val script = ArrayDeque(listOf(Conn(200, listOf("event: notice\ndata: {\"pending\":3}\n\nevent: notice\ndata: bad\n\nevent: notice\ndata: {\"pending\":0}\n\n")), Conn(401)))
        val s = LiveStream({ "tok" }, { _ -> script.removeFirst() }, this, {}, {}, {}, { notices += it })
        s.start(); advanceUntilIdle()
        assertEquals(listOf(3, 0), notices)
        assertEquals(3, parseNotice("{\"pending\":3}")); assertNull(parseNotice("{}")); assertNull(parseNotice("nope"))
    }

    @Test fun anUnreachableServerKeepsTryingAndNeverGivesUpUntilStopped() = runTest {
        var tries = 0
        val waits = mutableListOf<Long>()
        val s = LiveStream({ "tok" }, { _ -> tries++; if (tries > 8) throw kotlinx.coroutines.CancellationException("done") else throw java.io.IOException("down") }, this, {}, {}, { waits += it })
        s.start(); advanceUntilIdle()
        assertEquals(listOf(1000L, 2000L, 4000L, 8000L, 16000L, 30000L, 30000L, 30000L), waits)
    }

    @Test fun noSignInMeansNoConnection() = runTest {
        var opened = false
        val s = LiveStream({ null }, { _ -> opened = true; Conn(200) }, this, {}, {}, {})
        s.start(); advanceUntilIdle()
        assertFalse(opened)
    }
}

class ChangeFeedTest {
    @Test fun asksFromTheRememberedCursorAndKeepsGoingUntilAPageIsEmpty() = kotlinx.coroutines.test.runTest {
        val pages = mapOf(0L to ChangePage(listOf(FeedChange(1, "task", "t1", "x"), FeedChange(2, "task", "t2", "x")), 2), 2L to ChangePage(listOf(FeedChange(3, "event", "e1", "x")), 3), 3L to ChangePage(emptyList(), 3))
        val asked = mutableListOf<Long>()
        val seen = mutableListOf<Int>()
        val cursors = MemoryCursors()
        val f = ChangeFeed({ _, after -> asked += after; pages.getValue(after) }, cursors, { _, c -> seen += c.size })
        assertEquals(3, f.catchUp("g1"))
        assertEquals(listOf(0L, 2L, 3L), asked); assertEquals(listOf(2, 1), seen); assertEquals(3L, cursors.get("g1"))
        asked.clear()
        assertEquals(0, f.catchUp("g1"))
        assertEquals(listOf(3L), asked)
    }

    @Test fun eachGroupKeepsItsOwnCursor() = kotlinx.coroutines.test.runTest {
        val c = MemoryCursors(); c.set("a", 5); assertEquals(0L, c.get("b")); assertEquals(5L, c.get("a"))
    }
}

class OutboxTest {
    private fun outbox(store: OutboxStorage = MemoryOutboxStorage()): Outbox {
        var n = 0; var t = 0L
        return Outbox(store, { "req-${++n}" }, { Instant.ofEpochSecond(1_800_000_000 + t++) })
    }

    @Test fun thingsThatNeedAConnectionCannotBeQueued() {
        val o = outbox()
        assertTrue(deferrable("task.complete"))
        for (k in listOf("elevation.start", "grant.change", "preset.change", "sharing.change", "record.delete-others", "record.purge", "bulk.action", "money.transfer", "reward.spend", "account.change")) {
            assertFalse(k, deferrable(k))
            try { o.enqueue(k, "g1"); fail(k) } catch (e: NeedsConnection) { assertEquals(k, e.kind) }
        }
        assertEquals(0, o.pendingCount())
    }

    @Test fun sendsOldestFirstOnceAndKeepsTheSameRequestIdAcrossRetries() = kotlinx.coroutines.test.runTest {
        val o = outbox()
        o.enqueue("task.complete", "g1", mapOf("id" to "t1", "n" to 2, "ok" to true), recordId = "t1", expectedRevision = 3)
        o.enqueue("task.create", "g1", mapOf("title" to "Milk"))
        assertEquals(2, o.pendingCount())
        val seen = mutableListOf<String>()
        val first = o.flush { c -> seen += c.requestId; SendResult.Retry }
        assertEquals(FlushResult(0, 0, true), first); assertEquals(listOf("req-1"), seen)
        assertEquals(2, o.pendingCount()); assertEquals(1, o.list().first().command.attempts)
        seen.clear()
        val second = o.flush { c -> seen += c.requestId; SendResult.Ok }
        assertEquals(FlushResult(2, 0, false), second); assertEquals(listOf("req-1", "req-2"), seen)
        assertEquals(0, o.pendingCount())
    }

    @Test fun aRefusalIsKeptWithItsReasonAndAConnectionFailureStopsTheRun() = kotlinx.coroutines.test.runTest {
        val o = outbox()
        o.enqueue("a", "g1"); o.enqueue("b", "g1"); o.enqueue("c", "g1")
        val r = o.flush { c -> when (c.kind) { "a" -> SendResult.Refused("You may not do that."); "b" -> throw java.io.IOException("down"); else -> SendResult.Ok } }
        assertEquals(FlushResult(0, 1, true), r)
        val rows = o.list()
        assertEquals("rejected", rows[0].command.state); assertEquals("You may not do that.", rows[0].command.reason)
        assertEquals(listOf("pending", "pending"), rows.drop(1).map { it.command.state })
        assertEquals(2, o.pendingCount())
        o.dismiss(rows[0].key)
        assertEquals(2, o.list().size)
    }

    @Test fun payloadsComeBackAsTheyWentIn() {
        val o = outbox()
        o.enqueue("task.create", "g1", mapOf("title" to "Milk", "items" to listOf("a", "b"), "done" to false))
        val p = o.list().single().command.payload
        assertEquals("Milk", p["title"]); assertEquals(listOf("a", "b"), p["items"]); assertEquals(false, p["done"])
    }

    @Test fun pendingChangesAreUnreadableAtRestAndSurviveARestart() {
        val dir = createTempDir("outbox"); val raw = FileOutboxStorage(dir)
        val key = KeyGenerator.getInstance("AES").apply { init(256) }.generateKey()
        outbox(SealedOutboxStorage(raw, key)).enqueue("task.create", "g1", mapOf("title" to "Secret surprise party"))
        val onDisk = dir.listFiles()!!.joinToString { it.readText() }
        assertFalse(onDisk.contains("Secret surprise")); assertFalse(onDisk.contains("task.create"))
        assertEquals(1, outbox(SealedOutboxStorage(FileOutboxStorage(dir), key)).pendingCount())
        val other = KeyGenerator.getInstance("AES").apply { init(256) }.generateKey()
        assertEquals("a row that cannot be opened is dropped, not trusted", 0, outbox(SealedOutboxStorage(FileOutboxStorage(dir), other)).pendingCount())
        assertEquals(0, dir.listFiles()!!.size)
        dir.deleteRecursively()
    }
}

@OptIn(ExperimentalCoroutinesApi::class)
class SyncModelTest {
    private class Backend(val pages: MutableMap<Long, ChangePage>, val conns: ArrayDeque<LiveConnection>) : SyncBackend {
        val asked = mutableListOf<Pair<String, Long>>()
        override suspend fun changes(groupId: String, after: Long): ChangePage { asked += groupId to after; return pages.getValue(after) }
        override val transport = LiveTransport { _ -> conns.removeFirst() }
        override fun token() = "tok"
    }

    private class Conn(override val status: Int, val chunks: List<String>) : LiveConnection {
        override suspend fun readChunks(onChunk: (String) -> Unit) { chunks.forEach(onChunk); kotlinx.coroutines.awaitCancellation() }
        override fun close() {}
    }

    @Test fun aHintForTheOpenGroupCatchesItUpAndCountsTheChanges() = runTest {
        val hint = { g: String -> "event: hint\ndata: {\"group\":\"$g\",\"seq\":9}\n\n" }
        val b = Backend(mutableMapOf(0L to ChangePage(listOf(FeedChange(1, "task", "t1", "x"), FeedChange(2, "task", "t2", "x")), 2), 2L to ChangePage(emptyList(), 2)), ArrayDeque(listOf(Conn(200, listOf(hint("other"), hint("g1"))))))
        val m = SyncModel({ b }, Outbox(MemoryOutboxStorage()), MemoryCursors(), this)
        m.setActive("g1"); m.start(); advanceUntilIdle()
        assertEquals(LiveState.Live, m.state.value.live)
        assertEquals(2, m.state.value.changesSeen); assertEquals("2 changes seen", m.state.value.changesWords())
        assertEquals(listOf("g1" to 0L, "g1" to 2L), b.asked)
        assertEquals("on", m.state.value.liveWords); assertFalse(m.state.value.offline)
        m.stop()
    }

    @Test fun offlineMeansNoDeviceConnectionOrAnUnreachableStream() = runTest {
        val m = SyncModel({ NoSyncBackend }, Outbox(MemoryOutboxStorage()), MemoryCursors(), this)
        assertFalse(m.state.value.offline)
        m.setDeviceOnline(false); assertTrue(m.state.value.offline)
        m.setDeviceOnline(true); assertFalse(m.state.value.offline)
        assertEquals("", m.state.value.changesWords())
    }

    @Test fun queuedChangesAreSentWhenTheConnectionReturnsAndTheCountDrops() = runTest {
        val store = MemoryOutboxStorage(); val o = Outbox(store)
        o.enqueue("task.create", "g1", mapOf("title" to "Milk"))
        val b = Backend(mutableMapOf(), ArrayDeque(listOf(Conn(200, emptyList()))))
        val sent = mutableListOf<String>()
        val m = SyncModel({ b }, o, MemoryCursors(), this, sender = { c -> sent += c.requestId; SendResult.Ok })
        m.start(); m.refreshPending(); assertEquals(1, m.state.value.pending)
        advanceUntilIdle()
        assertEquals(1, sent.size); assertEquals(0, m.state.value.pending)
        m.stop()
    }
}
