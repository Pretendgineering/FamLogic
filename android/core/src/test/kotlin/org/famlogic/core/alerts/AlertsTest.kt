package org.famlogic.core.alerts

import kotlinx.coroutines.test.runTest
import org.famlogic.core.api.models.Contact
import org.famlogic.core.api.models.ContactDetail
import org.famlogic.core.api.models.SafetyPosition
import org.famlogic.core.api.models.SafetySos
import org.famlogic.core.api.models.SafetySosRecipient
import org.famlogic.core.api.models.SafetySosRespondRequest
import org.famlogic.core.safety.SafetyBackend
import org.famlogic.core.session.ShellProblem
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

class ChatAlertWordsTest {
    private fun chat(id: String, conv: String?, count: Int?, group: String = "g1") = Alert(id, group, "normal", "t", "chat", conv, count)

    @Test fun oneNotificationPerConversationThatSaysHowManyAreUnread() {
        assertEquals(AlertWords.notificationId(chat("n1", "conv_1", 1)), AlertWords.notificationId(chat("n2", "conv_1", 4)))
        assertNotEquals(AlertWords.notificationId(chat("n1", "conv_1", 1)), AlertWords.notificationId(chat("n1", "conv_2", 1)))
        assertNotEquals(AlertWords.notificationId(chat("n1", "conv_1", 1)), AlertWords.notificationId(chat("n1", "conv_1", 1, group = "g2")))
        assertEquals("You have a new message.", AlertWords.body(chat("n1", "conv_1", 1)))
        assertEquals("You have a new message.", AlertWords.body(chat("n1", "conv_1", null)))
        assertEquals("You have 4 new messages.", AlertWords.body(chat("n2", "conv_1", 4)))
    }

    @Test fun otherAlertsKeepTheirOwnNotification() {
        val a = Alert("n1", "g1", "normal", "t", "tasks", "task_1")
        val b = Alert("n2", "g1", "normal", "t", "tasks", "task_1")
        assertNotEquals(AlertWords.notificationId(a), AlertWords.notificationId(b))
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

class SosPageTest {
    private fun sos(state: SafetySos.State = SafetySos.State.active, response: String = "", practice: Boolean = false, position: SafetyPosition? = null, subject: String = "Sam") =
        SafetySos(
            id = "sos_1", subject = subject, subjectId = "m_1", note = "At the bus stop.", practice = practice, state = state,
            at = "2026-12-24T10:00:00Z", lastSentAt = "2026-12-24T10:00:00Z", resolvedAt = "",
            recipients = listOf(SafetySosRecipient("m_2", "Robin", SafetySosRecipient.State.sent, "2026-12-24T10:00:00Z", response, if (response == "on_my_way") 10 else 0, "")),
            position = position,
        )

    private class Fake(var sos: List<SafetySos>) : SafetyBackend {
        val answers = mutableListOf<Pair<SafetySosRespondRequest.Response, Int>>()
        var fail: Exception? = null
        override suspend fun sos(groupId: String): List<SafetySos> { fail?.let { throw it }; return sos }
        override suspend fun respondSos(groupId: String, sosId: String, response: SafetySosRespondRequest.Response, etaMin: Int, shareDistance: Boolean): SafetySos {
            fail?.let { throw it }
            answers += response to etaMin
            sos = sos.map { it.copy(recipients = it.recipients.map { r -> r.copy(response = response.value, etaMin = etaMin) }) }
            return sos.first()
        }
    }

    @Test fun anActiveSosRingsUntilIAnswer() = runTest {
        val f = Fake(listOf(sos()))
        val page = SosPage({ f }, "grp_1", "sos_1")
        val v = page.load()
        assertTrue(v.ringing)
        assertEquals("Sam needs help.", v.headline)
        assertEquals("At the bus stop.", v.note)
        val after = page.seen()
        assertFalse(after.ringing)
        assertEquals("Robin: Sent, has seen it", after.answer)
        assertEquals(listOf(SafetySosRespondRequest.Response.seen to 0), f.answers)
    }

    @Test fun onMyWaySendsMyOwnEstimateWithinTheServersRange() = runTest {
        val f = Fake(listOf(sos()))
        val page = SosPage({ f }, "grp_1", "sos_1")
        page.load()
        val v = page.onMyWay(20)
        assertEquals("Robin: Sent, on the way, about 20 minutes", v.answer)
        page.onMyWay(500)
        assertEquals(120, f.answers.last().second)
        page.onMyWay(0)
        assertEquals(1, f.answers.last().second)
    }

    @Test fun anEndedOrPracticeSosNeverRings() = runTest {
        assertFalse(SosPage({ Fake(listOf(sos(state = SafetySos.State.resolved))) }, "g", "sos_1").load().ringing)
        assertTrue(SosPage({ Fake(listOf(sos(state = SafetySos.State.resolved))) }, "g", "sos_1").load().ended)
        assertFalse(SosPage({ Fake(listOf(sos(practice = true))) }, "g", "sos_1").load().ringing)
    }

    @Test fun anSosAnsweredOnAnotherDeviceStopsRinging() = runTest {
        assertFalse(SosPage({ Fake(listOf(sos(response = "seen"))) }, "g", "sos_1").load().ringing)
    }

    @Test fun anSosThatIsGoneSaysSoAndStops() = runTest {
        val v = SosPage({ Fake(emptyList()) }, "g", "sos_1").load()
        assertTrue(v.missing)
        assertFalse(v.ringing)
        assertEquals(SosWords.NOT_FOUND, v.message)
    }

    @Test fun directionsNeedAPositionAndAnActiveRealSos() = runTest {
        val p = SafetyPosition(51.5, -0.1, 20.0, "2026-12-24T10:00:00Z", true)
        assertTrue(SosPage({ Fake(listOf(sos(position = p))) }, "g", "sos_1").load().canDirections)
        assertFalse(SosPage({ Fake(listOf(sos())) }, "g", "sos_1").load().canDirections)
        assertFalse(SosPage({ Fake(listOf(sos(state = SafetySos.State.resolved, position = p))) }, "g", "sos_1").load().canDirections)
    }

    private fun card(name: String, member: String, vararg d: Pair<ContactDetail.Kind, String>) = Contact(
        id = "c_$name", revision = 1, name = name, nickname = "", organization = "", title = "", relationship = "", emergency = false,
        preferred = "", birthday = "", member = member, details = d.map { ContactDetail(it.first, it.second) }, links = emptyList(),
        shared = true, audience = org.famlogic.core.api.models.TaskAudience(org.famlogic.core.api.models.TaskAudience.Kind.everyone), owner = "", notes = "", hasNotes = false,
    )

    @Test fun callUsesAPhoneOnTheCardLinkedToThePersonAndNothingElse() {
        val cards = listOf(
            card("Pat", "m_9", ContactDetail.Kind.phone to "555 0100"),
            card("Sam", "m_1", ContactDetail.Kind.email to "sam@example.test", ContactDetail.Kind.phone to " 555 0123 "),
        )
        assertEquals("555 0123" to "Sam", callFor(cards, "m_1"))
        assertEquals(null, callFor(cards, "m_2"))
        assertEquals(null, callFor(listOf(card("Sam", "m_1", ContactDetail.Kind.email to "sam@example.test")), "m_1"))
    }

    @Test fun theCallButtonNeedsANumberAndALiveRealSos() {
        assertTrue(SosView(callNumber = "555 0123").canCall)
        assertFalse(SosView().canCall)
        assertFalse(SosView(callNumber = "555 0123", ended = true).canCall)
        assertFalse(SosView(callNumber = "555 0123", practice = true).canCall)
        assertEquals("Call Sam", SosWords.call("Sam"))
    }

    @Test fun aLostConnectionKeepsWhatWasShownAndSaysSo() = runTest {
        val f = Fake(listOf(sos()))
        val page = SosPage({ f }, "g", "sos_1")
        page.load()
        f.fail = ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
        val v = page.seen()
        assertTrue(v.ringing)
        assertTrue(v.failed)
        assertEquals("Cannot reach the server. Check the connection and try again.", v.message)
        assertFalse(SosPage({ f }, "g", "sos_1").load().ringing)
        assertTrue(SosPage({ f }, "g", "sos_1").load().failed)
    }

    @Test fun onlyAnUrgentSosAlertGetsTheSosChannelAndNeverNamesAPlace() {
        val a = Alert("n1", "g", "urgent", "t", "sos", "sos_1")
        assertTrue(a.isSos)
        assertEquals(AlertChannel.Sos, AlertChannel.of(a))
        assertEquals("SOS", AlertWords.title(a))
        assertEquals(SosWords.LOCK_SCREEN_BODY, AlertWords.body(a))
        assertFalse(Alert("n2", "g", "urgent", "t").isSos)
        assertEquals(AlertChannel.Urgent, AlertChannel.of(Alert("n2", "g", "urgent", "t")))
        assertFalse(Alert("n3", "g", "important", "t", "sos", "sos_1").isSos)
        for (t in listOf(SosWords.EMERGENCY, SosWords.ENDED, SosWords.NOT_FOUND, SosWords.PRACTICE, SosWords.LOCK_SCREEN_BODY, SosWords.UNKNOWN_HEADLINE))
            assertTrue(t, t.first().isUpperCase() && t.endsWith("."))
    }
}
