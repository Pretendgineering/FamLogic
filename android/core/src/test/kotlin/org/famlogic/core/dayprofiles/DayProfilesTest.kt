package org.famlogic.core.dayprofiles

import java.time.LocalDate
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.AddChoreAbsenceRequest
import org.famlogic.core.api.models.ChoreAbsence
import org.famlogic.core.api.models.SaveWakeScheduleRequest
import org.famlogic.core.api.models.Timeline
import org.famlogic.core.api.models.WakeDay
import org.famlogic.core.api.models.WakeSchedule
import org.famlogic.core.api.models.DayAssignments
import org.famlogic.core.api.models.DayOverrideRequest
import org.famlogic.core.api.models.DayPreview
import org.famlogic.core.api.models.DayPreviewChangesInner
import org.famlogic.core.api.models.DayPreviewRequest
import org.famlogic.core.api.models.DayProfile
import org.famlogic.core.api.models.DayProfileList
import org.famlogic.core.api.models.DayResolution
import org.famlogic.core.api.models.DayRule
import org.famlogic.core.api.models.DayRuleRequest
import org.famlogic.core.api.models.Member
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class FakeDays(var canAssign: Boolean = true) : DayProfilesBackend {
    val log = mutableListOf<String>()
    private fun res(date: String, kind: String?) = DayResolution(date, if (kind == null) DayResolution.Source.none else DayResolution.Source.rule, false, kind)
    override suspend fun kinds(groupId: String) = DayProfileList(listOf(DayProfile("k1", "School day", "#3366aa", ""), DayProfile("k2", "Sick day", "#aa3333", "")), "m1", true, canAssign, null)
    override suspend fun members(groupId: String) = listOf(Member("m1", "Mira", true, false, "adult", false), Member("m2", "Jonas", false, false, "teen", false))
    override suspend fun assignments(groupId: String, subject: String) = DayAssignments(listOf(DayRule("r1", "k1", listOf(0, 1, 2), subject, null, null)), emptyList())
    override suspend fun days(groupId: String, subject: String, from: String, days: Int) = listOf(res(from, "k1"), res("next", null))
    override suspend fun preview(groupId: String, request: DayPreviewRequest) = DayPreview(listOf(DayPreviewChangesInner("2026-12-24", res("2026-12-24", null), res("2026-12-24", "k2"))))
    override suspend fun addRule(groupId: String, request: DayRuleRequest) { log += "rule ${request.profileId} ${request.subject} group=${request.group} days=${request.weekdays}" }
    override suspend fun addOverride(groupId: String, request: DayOverrideRequest) { log += "override ${request.profileId} ${request.from}..${request.to} ${request.subject}" }
    var away = listOf(ChoreAbsence("a1", "m2", "2026-12-24", "2026-12-26", "Camp"), ChoreAbsence("a0", "m2", "2026-12-01", "2026-12-02"))
    override suspend fun absences(groupId: String) = away
    override suspend fun addAbsence(groupId: String, request: AddChoreAbsenceRequest) { log += "away ${request.memberId} ${request.from}..${request.until} ${request.reason}" }
    override suspend fun removeAbsence(groupId: String, id: String) { log += "unaway $id" }
    override suspend fun householdAway(groupId: String, from: String, until: String, reason: String?, except: List<String>) { log += "household $from..$until $reason except=$except" }
    override suspend fun importSchool(groupId: String, request: org.famlogic.core.api.models.SchoolImportRequest): org.famlogic.core.api.models.SchoolImportResult {
        log += "school ${request.subject} ${request.kindId} apply=${request.apply} ics=${request.ics.length}"
        return org.famlogic.core.api.models.SchoolImportResult(listOf(org.famlogic.core.api.models.SchoolSpan("2026-12-24", "2027-01-04")), 1, 0, request.apply == true)
    }
    var share = false
    override suspend fun shareAway(groupId: String) = share
    override suspend fun setShareAway(groupId: String, on: Boolean) { log += "share $on"; share = on }
    var routines = listOf(
        org.famlogic.core.api.models.Routine("ro1", "Evening meds", org.famlogic.core.api.models.Routine.Kind.routine, listOf("m2"), 30, true, false, true, false, emptyList(), start = "2026-12-23T19:00:00"),
        org.famlogic.core.api.models.Routine("ro2", "Tidy up", org.famlogic.core.api.models.Routine.Kind.routine, listOf("m1"), 30, true, false, true, false, emptyList(), start = "2026-12-23T18:00:00"),
        org.famlogic.core.api.models.Routine("ro3", "Feed the cat", org.famlogic.core.api.models.Routine.Kind.routine, listOf("m2"), 30, true, false, true, false, emptyList(), start = "2026-12-23T07:00:00", essential = true),
        org.famlogic.core.api.models.Routine("ro4", "Packing list", org.famlogic.core.api.models.Routine.Kind.reference, listOf("m2"), 0, true, false, true, false, emptyList()),
    )
    override suspend fun routines(groupId: String) = routines
    override suspend fun keepRunning(groupId: String, routine: org.famlogic.core.api.models.Routine) = routine.copy(essential = true).also { log += "keep ${it.id}" }
    override suspend fun returnAbsence(groupId: String, id: String) { log += "back $id"; away = away.filter { it.id != id } }
    var wake = WakeSchedule("w1", "m2", "Jonas", "sun", "#3366aa", "Europe/London", mapOf("0" to WakeDay(390, 420, 1200)), true)
    override suspend fun wakeSchedules(groupId: String) = listOf(wake)
    override suspend fun saveWake(groupId: String, scheduleId: String, request: SaveWakeScheduleRequest): WakeSchedule { log += "wake ${request.kindDays}"; wake = wake.copy(kindDays = request.kindDays); return wake }
    override suspend fun timelines(groupId: String) = emptyList<Timeline>()
    override suspend fun remove(groupId: String, assignmentId: String) { log += "remove $assignmentId" }
    override suspend fun makeKind(groupId: String, name: String, color: String, handover: Boolean) { log += "make $name $color" }
    override suspend fun retireKind(groupId: String, kindId: String) { log += "retire $kindId" }
}

class DayProfilesTest {
    private fun model(b: FakeDays) = DayProfilesModel({ b }, CoroutineScope(Dispatchers.Unconfined), { LocalDate.of(2026, 12, 23) })

    @Test fun aKindOfDayIsPreviewedThenSetAsAWeeklyRuleOrADateOverride() {
        val b = FakeDays()
        val m = model(b)
        m.open("g1")
        assertEquals("m1", m.state.value.who)
        assertEquals("k1", m.state.value.kindId)
        assertEquals("School day: Monday, Tuesday, Wednesday (You)", "${m.nameOf("k1")}: ${DayWords.when_(listOf(0, 1, 2), null, null)} (${m.personName("m1")})")
        assertEquals("Every day from 2026-12-01", DayWords.when_(emptyList(), "2026-12-01", null))
        m.chooseKind("k2"); m.toggleDay(0); m.toggleDay(4)
        m.look()
        assertEquals("Nothing set becomes Sick day".replace("Nothing set", "Nothing set"), m.label(m.state.value.preview!!.changes.first().before) + " becomes " + m.label(m.state.value.preview!!.changes.first().after))
        m.toggleDay(4)
        assertEquals(null, m.state.value.preview)
        m.save()
        assertEquals("rule k2 m1 group=null days=[0]", b.log.last())
        m.above(true)
        assertFalse(m.ready())
        m.from("2026-12-28")
        m.choosePerson("m2")
        m.save()
        assertEquals("override k2 2026-12-28..2026-12-28 m2", b.log.last())
        m.choosePerson(DayWords.GROUP)
        m.above(false)
        m.save()
        assertEquals("rule k2 null group=true days=[0]", b.log.last().replace("days=[0]", "days=[0]"))
    }

    @Test fun awayAndWhatAKindOfDayChangesAreSetAndKept() {
        val b = FakeDays()
        val m = model(b)
        m.open("g1")
        assertEquals(listOf("a1"), m.state.value.absences.map { it.id })
        m.awayWho("m2"); m.awayFrom("2026-12-28"); m.awayReason("Gran's")
        m.addAway()
        assertEquals("away m2 2026-12-28..2026-12-28 Gran's", b.log.last())
        m.removeAway("a1")
        assertEquals("unaway a1", b.log.last())
        val s = m.state.value.schedules.single()
        assertEquals(listOf("06:30", "07:00", "20:00"), m.shown(s, "k2"))
        m.editTimes(s, "k2", 1, "7:3")
        m.saveTimes(s, "k2")
        assertEquals("Enter the times as hours and minutes, such as 07:30.", m.state.value.error)
        m.editTimes(s, "k2", 1, "08:15")
        m.saveTimes(s, "k2")
        assertEquals("wake {k2=WakeDay(nearly=390, wake=495, bedtime=1200)}", b.log.last())
        assertEquals(listOf("06:30", "08:15", "20:00"), m.shown(m.state.value.schedules.single(), "k2"))
        m.clearTimes(m.state.value.schedules.single(), "k2")
        assertEquals("wake {}", b.log.last())
        assertEquals(390, DayWords.minutes("06:30")!! )
        assertEquals(null, DayWords.minutes("25:00"))
    }

    @Test fun comingBackEarlyEndsTimeAwayThatHasStarted() {
        val b = FakeDays()
        b.away = listOf(ChoreAbsence("a2", "m2", "2026-12-20", "2026-12-26", "Camp"))
        val m = model(b)
        m.open("g1")
        assertEquals("2026-12-23", m.todayText())
        m.backAway("a2")
        assertEquals("back a2", b.log.last())
        assertEquals(emptyList<String>(), m.state.value.absences.map { it.id })
    }

    @Test fun theWholeHouseholdCanBeAwayExceptSomeAndEssentialRoutinesKeepRunning() {
        val b = FakeDays()
        val m = model(b)
        m.open("g1")
        m.awayWho("m2")
        assertEquals(listOf("ro1"), m.pausing().map { it.id })
        m.awayHousehold(true)
        m.toggleLeftOut("m1")
        assertEquals(listOf("ro1"), m.pausing().map { it.id })
        m.toggleLeftOut("m1"); m.toggleLeftOut("m2")
        assertEquals(listOf("ro2"), m.pausing().map { it.id })
        m.toggleLeftOut("m2")
        m.keepRunning(m.state.value.routines.first { it.id == "ro1" })
        assertEquals("keep ro1", b.log.last())
        assertEquals(listOf("ro2"), m.pausing().map { it.id })
        m.toggleLeftOut("m1")
        m.awayFrom("2026-12-24"); m.awayUntil("2026-12-26"); m.awayReason("Trip")
        m.addAway()
        assertEquals("household 2026-12-24..2026-12-26 Trip except=[m1]", b.log.last())
        assertFalse(m.state.value.awayHousehold)
        m.toggleShare()
        assertEquals("share true", b.log.last())
        assertTrue(m.state.value.awayShare)
    }

    @Test fun aSchoolCalendarFileIsReadFirstAndOnlySavedWhenAsked() {
        val b = FakeDays()
        val m = model(b)
        m.open("g1")
        m.importSchool(false)
        assertTrue(b.log.none { it.startsWith("school") })
        m.schoolFile("term.ics", "BEGIN:VCALENDAR")
        m.schoolWho("m2")
        m.importSchool(false)
        assertEquals("school m2 k1 apply=false ics=15", b.log.last())
        assertFalse(m.state.value.schoolResult!!.saved)
        m.schoolKind("k2")
        assertEquals(null, m.state.value.schoolResult)
        m.importSchool(true)
        assertEquals("school m2 k2 apply=true ics=15", b.log.last())
        assertTrue(m.state.value.schoolResult!!.saved)
    }

    @Test fun peopleWhoCannotAssignOnlyEditTheirOwnDays() {
        val b = FakeDays(canAssign = false)
        val m = model(b)
        m.open("g1")
        assertFalse(m.canSetHere())
        m.addKind(); m.newName("Holiday"); m.addKind()
        assertEquals("make Holiday #3366aa", b.log.last())
        m.retire("k2")
        assertEquals("retire k2", b.log.last())
        assertTrue(m.state.value.error.isEmpty())
    }
}
