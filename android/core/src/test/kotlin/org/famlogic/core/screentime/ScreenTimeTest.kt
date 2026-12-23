package org.famlogic.core.screentime

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.LauncherAppRule
import org.famlogic.core.api.models.LauncherBedtime
import org.famlogic.core.api.models.LauncherCondition
import org.famlogic.core.api.models.LauncherConditions
import org.famlogic.core.api.models.LauncherDevice
import org.famlogic.core.api.models.LauncherPolicy
import org.famlogic.core.api.models.LauncherPolicyView
import org.famlogic.core.api.models.LauncherRequest
import org.famlogic.core.api.models.LauncherSchool
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private val device = LauncherDevice("d1", "Mia's phone", "standard", true, "UTC", "launch", true, "m2")

private val policy = LauncherPolicy(
    default = "allowed",
    apps = listOf(
        LauncherAppRule("video", "approval", label = "Videos", dailyMinutes = 30),
        LauncherAppRule("games", "allowed", conditions = LauncherConditions("all", listOf(LauncherCondition("responsibility", respKind = "routine")))),
    ),
    bedtime = LauncherBedtime(true, 21 * 60, 7 * 60, 30),
    school = LauncherSchool(true, listOf(0, 1, 2, 3, 4), 8 * 60 + 30, 15 * 60, listOf("phone")),
    essentials = listOf("maps"), dailyMinutes = 120,
)

private class FakeScreenTime : ScreenTimeBackend by NoScreenTimeBackend {
    val log = mutableListOf<String>()
    var requests = listOf(LauncherRequest("r1", "d1", "m2", "app", "2026-12-22T10:00:00Z", app = "video", label = "Videos", note = "Please"))
    override suspend fun devices(groupId: String) = listOf(device)
    override suspend fun requests(groupId: String) = requests
    override suspend fun members(groupId: String) = mapOf("m1" to "Mira Cedar", "m2" to "Mia Cedar")
    override suspend fun policy(groupId: String, deviceId: String) = LauncherPolicyView(deviceId, 7, policy)
    override suspend fun savePolicy(groupId: String, deviceId: String, version: Long, policy: LauncherPolicy) { log += "policy v$version ${policy.apps.map { it.app + ":" + it.access + ":" + it.dailyMinutes }} ${policy.bedtime.start}" }
    override suspend fun answer(groupId: String, requestId: String, approve: Boolean) { log += "answer $requestId $approve"; requests = emptyList() }
    override suspend fun grant(groupId: String, deviceId: String, g: GrantDraft) { log += "grant ${g.kind} ${g.app} ${g.minutes} ${g.forMinutes}" }
}

class ScreenTimeTest {
    @Test fun `times parse as 21 00 and nothing else`() {
        assertEquals(21 * 60, ScreenTimeWords.minutes("21:00"))
        assertEquals(7 * 60 + 5, ScreenTimeWords.minutes(" 7:05 "))
        assertEquals(-1, ScreenTimeWords.minutes("25:00"))
        assertEquals(-1, ScreenTimeWords.minutes("9pm"))
        assertEquals("07:05", ScreenTimeWords.hhmm(7 * 60 + 5))
    }

    @Test fun `a rule keeps the conditions it was given when the draft is saved again`() {
        val draft = ScreenTimeWords.draftOf("Mia's phone", LauncherPolicyView("d1", 7, policy))
        val (saved, err) = ScreenTimeWords.policyOf(draft)
        assertEquals("", err)
        assertEquals(policy, saved)
        assertEquals("Opens when every routine due today is done", ScreenTimeWords.conditionWords(policy.apps[1]))
        assertEquals("Needs a guardian to approve, 30 minutes a day", ScreenTimeWords.ruleWords(policy.apps[0]))
    }

    @Test fun `conditions are added, changed by kind, switched to any, and removed`() {
        var draft = ScreenTimeWords.draftOf("Mia's phone", LauncherPolicyView("d1", 7, policy))
        val games = draft.apps.indexOfFirst { it.app == "games" }
        val video = draft.apps.indexOfFirst { it.app == "video" }
        // A new condition starts as "jobs are done" for routines; changing its kind keeps only what that kind uses.
        draft = draft.copy(apps = draft.apps.toMutableList().also { it[video] = it[video].copy(conditions = listOf(ScreenTimeWords.conditionOf("responsibility"))) })
        draft = draft.copy(apps = draft.apps.toMutableList().also { it[games] = it[games].copy(mode = "any", conditions = it[games].conditions + ScreenTimeWords.conditionOf("wake")) })
        val (saved, err) = ScreenTimeWords.policyOf(draft)
        assertEquals("", err)
        val v = saved!!.apps.single { it.app == "video" }
        assertEquals("all", v.conditions!!.mode)
        assertEquals(LauncherCondition("responsibility", respKind = "routine"), v.conditions!!.items.single())
        val g = saved.apps.single { it.app == "games" }
        assertEquals("any", g.conditions!!.mode)
        assertEquals(listOf("responsibility", "wake"), g.conditions!!.items.map { it.kind })
        assertEquals("up", g.conditions!!.items[1].state)
        assertEquals("Opens when every routine due today is done, or when the Wake Up Clock says time to get up", ScreenTimeWords.conditionWords(g))
        // Removing the last condition leaves a rule with none at all.
        val none = ScreenTimeWords.policyOf(draft.copy(apps = draft.apps.toMutableList().also { it[games] = it[games].copy(conditions = emptyList()) })).first!!
        assertNull(none.apps.single { it.app == "games" }.conditions)
        assertEquals(ScreenTimeWords.conditionOf("timeline_block"), LauncherCondition("timeline_block", label = ""))
    }

    @Test fun `blank apps and zero limits are dropped and a bad time is refused`() {
        val draft = ScreenTimeWords.draftOf("Mia's phone", LauncherPolicyView("d1", 7, policy))
        val edited = draft.copy(apps = draft.apps + AppDraft(), dailyMinutes = "0", bedStart = "9pm")
        assertNull(ScreenTimeWords.policyOf(edited).first)
        assertEquals("Enter times like 21:00.", ScreenTimeWords.policyOf(edited).second)
        val ok = ScreenTimeWords.policyOf(edited.copy(bedStart = "22:00")).first!!
        assertEquals(2, ok.apps.size)
        assertEquals(0, ok.dailyMinutes)
        assertEquals(22 * 60, ok.bedtime.start)
    }

    @Test fun `requests read in plain words`() {
        assertEquals("to open Videos", ScreenTimeWords.requestWords(LauncherRequest("r", "d", "m", "app", "t", app = "video", label = "Videos")))
        assertEquals("more time: 15 minutes", ScreenTimeWords.requestWords(LauncherRequest("r", "d", "m", "time", "t", minutes = 15)))
    }

    @Test fun `a request is answered and leaves the list, and rules save against the version they were read at`() {
        val fake = FakeScreenTime()
        val model = ScreenTimeModel({ fake }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1") }
        assertEquals("Mia Cedar", model.state.value.who("m2"))
        assertEquals(1, model.state.value.requests.size)
        model.answer(model.state.value.requests.single(), true)
        assertEquals("answer r1 true", fake.log.last())
        assertTrue(model.state.value.requests.isEmpty())
        model.openRules(model.state.value.devices.single())
        model.editRules(model.state.value.rules!!.copy(bedStart = "22:30"))
        model.saveRules()
        assertEquals("policy v7 [video:approval:30, games:allowed:null] ${22 * 60 + 30}", fake.log.last())
        assertNull(model.state.value.rules)
    }

    @Test fun `a time that is not a time stops the save with a plain line`() {
        val fake = FakeScreenTime()
        val model = ScreenTimeModel({ fake }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1") }
        model.openRules(model.state.value.devices.single())
        model.editRules(model.state.value.rules!!.copy(schoolEnd = "late"))
        model.saveRules()
        assertEquals("Enter times like 21:00.", model.state.value.rules!!.error)
        assertTrue(fake.log.none { it.startsWith("policy") })
    }

    @Test fun `extra access needs an app unless it is extra minutes`() {
        val fake = FakeScreenTime()
        val model = ScreenTimeModel({ fake }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1") }
        model.startGrant(device)
        model.giveAccess()
        assertNotNull(model.state.value.granting)
        assertTrue(fake.log.isEmpty())
        model.editGrant(model.state.value.granting!!.second.copy(kind = "extra_time", minutes = 20))
        model.giveAccess()
        assertEquals("grant extra_time  20 60", fake.log.last())
        assertNull(model.state.value.granting)
    }
}
