package org.famlogic.core.alerts

import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AlertWordsTest {
    private fun alert(id: String = "ntf_1", priority: String = "normal", category: String? = null, ref: String? = null) =
        Alert(id, "grp_1", priority, "2026-12-24T10:00:00Z", category, ref)

    @Test fun aHiddenAlertSaysNothingAboutItsSubject() {
        val a = alert()
        assertEquals("You have a new alert.", AlertWords.body(a))
        assertEquals("FamLogic", AlertWords.title(a))
    }

    @Test fun aCategoryIsNamedOnlyWhenTheServerGaveIt() {
        assertEquals("You have a new message.", AlertWords.body(alert(category = "chat")))
        assertEquals("A safety alert needs you.", AlertWords.body(alert(category = "safety")))
        assertEquals("You have a new alert.", AlertWords.body(alert(category = "something-new")))
    }

    @Test fun everyLineIsASentence() {
        for (c in listOf(null, "safety", "chat", "calendar", "tasks", "chores", "routines", "meals", "maintenance", "health", "x")) {
            val t = AlertWords.body(alert(category = c))
            assertTrue(t, t.first().isUpperCase() && t.endsWith("."))
        }
        for (ch in AlertChannel.entries) assertTrue(ch.about, ch.about.first().isUpperCase() && ch.about.endsWith("."))
    }

    @Test fun urgentAlertsUseTheHighestChannelAndSayUrgent() {
        val u = alert(priority = "urgent")
        assertEquals(AlertChannel.Urgent, AlertChannel.of(u))
        assertEquals("Urgent", AlertWords.title(u))
        assertTrue(AlertChannel.Urgent.importance > AlertChannel.Normal.importance)
        assertEquals(AlertChannel.Important, AlertChannel.of(alert(priority = "important")))
        assertEquals(AlertChannel.Normal, AlertChannel.of(alert()))
    }

    @Test fun anAlertAlwaysGetsTheSameNotificationNumber() {
        assertEquals(AlertWords.notificationId(alert("ntf_a")), AlertWords.notificationId(alert("ntf_a")))
        assertNotEquals(AlertWords.notificationId(alert("ntf_a")), AlertWords.notificationId(alert("ntf_b")))
        assertTrue(AlertWords.notificationId(alert("ntf_a")) >= 0)
    }
}

class AlertPumpTest {
    private class Fake(var queue: MutableList<Alert>, val settles: Boolean = true) : AlertsBackend {
        val confirmed = mutableListOf<String>()
        var reads = 0
        override suspend fun waiting(limit: Int): List<Alert> { reads++; return queue.take(limit) }
        override suspend fun confirm(ids: List<String>): Int {
            if (!settles) return 0
            confirmed += ids
            queue.removeAll { it.id in ids }
            return ids.size
        }
    }

    private fun a(n: Int) = Alert("ntf_$n", "grp_1", "normal", "2026-12-24T10:00:00Z")

    @Test fun showsEachAlertThenConfirmsIt() = runTest {
        val fake = Fake(mutableListOf(a(1), a(2)))
        val shown = mutableListOf<String>()
        val n = AlertPump({ fake }, { shown += it.id }).drain()
        assertEquals(2, n)
        assertEquals(listOf("ntf_1", "ntf_2"), shown)
        assertEquals(listOf("ntf_1", "ntf_2"), fake.confirmed)
    }

    @Test fun takesMoreThanOnePage() = runTest {
        val fake = Fake((1..120).map(::a).toMutableList())
        val shown = mutableListOf<String>()
        assertEquals(120, AlertPump({ fake }, { shown += it.id }).drain())
        assertEquals(120, fake.confirmed.size)
        assertEquals(120, shown.toSet().size)
    }

    @Test fun anAlertTheServerWillNotSettleDoesNotLoopForEver() = runTest {
        val fake = Fake((1..60).map(::a).toMutableList(), settles = false)
        var shown = 0
        AlertPump({ fake }, { shown++ }).drain()
        assertEquals("one page, then stop", 1, fake.reads)
        assertEquals(50, shown)
    }

    @Test fun whenSignedOutNothingIsAskedOrShown() = runTest {
        var shown = 0
        assertEquals(0, AlertPump({ null }, { shown++ }).drain())
        assertFalse(shown > 0)
    }

    @Test fun aFailureToConfirmSurfacesSoTheNextPromptTriesAgain() = runTest {
        val broken = object : AlertsBackend {
            override suspend fun waiting(limit: Int) = listOf(a(1))
            override suspend fun confirm(ids: List<String>): Int = throw java.io.IOException("down")
        }
        var shown = 0
        try { AlertPump({ broken }, { shown++ }).drain(); throw AssertionError("expected a failure") } catch (_: java.io.IOException) {}
        assertEquals("shown before it was confirmed", 1, shown)
    }
}
