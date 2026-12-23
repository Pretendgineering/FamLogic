package org.famlogic.feature.dayprofiles

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import java.time.LocalDate
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.DayAssignments
import org.famlogic.core.api.models.DayOverrideRequest
import org.famlogic.core.api.models.DayPreview
import org.famlogic.core.api.models.DayPreviewRequest
import org.famlogic.core.api.models.DayProfile
import org.famlogic.core.api.models.DayProfileList
import org.famlogic.core.api.models.DayResolution
import org.famlogic.core.api.models.DayRule
import org.famlogic.core.api.models.DayRuleRequest
import org.famlogic.core.api.models.Member
import org.famlogic.core.dayprofiles.DayProfilesBackend
import org.famlogic.core.dayprofiles.DayProfilesModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private class Fake : DayProfilesBackend {
    val log = mutableListOf<String>()
    var kindList = listOf(DayProfile("k1", "School day", "#3366aa", ""), DayProfile("k2", "Sick day", "#aa3333", ""))
    override suspend fun kinds(groupId: String) = DayProfileList(kindList, "m1", true, true, null)
    override suspend fun makeKind(groupId: String, name: String, color: String, handover: Boolean) { log += "make $name $handover" }
    override suspend fun saveKind(groupId: String, kind: DayProfile, handover: Boolean?, packing: String?) {
        log += "save ${kind.id} $handover $packing"
        kindList = kindList.map { if (it.id == kind.id) it.copy(handover = handover ?: it.handover, packing = packing ?: it.packing) else it }
    }
    override suspend fun members(groupId: String) = listOf(Member("m1", "Mira", true, false, "adult", false), Member("m2", "Jonas", false, false, "teen", false))
    override suspend fun assignments(groupId: String, subject: String) = DayAssignments(listOf(DayRule("r1", "k1", listOf(0, 1, 2, 3, 4), subject, null, null)), emptyList())
    override suspend fun days(groupId: String, subject: String, from: String, days: Int) = listOf(DayResolution(from, DayResolution.Source.rule, false, "k1"))
    override suspend fun preview(groupId: String, request: DayPreviewRequest) = DayPreview(emptyList())
    override suspend fun addRule(groupId: String, request: DayRuleRequest) { log += "rule ${request.profileId} ${request.subject}" }
    override suspend fun addOverride(groupId: String, request: DayOverrideRequest) {}
    override suspend fun remove(groupId: String, assignmentId: String) { log += "remove $assignmentId" }
}

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class DayProfilesCardTest {
    @get:Rule val rule = createComposeRule()

    @Test fun kindsAreListedAndADayRuleIsSetForAPerson() {
        val b = Fake()
        val model = DayProfilesModel({ b }, CoroutineScope(Dispatchers.Unconfined), { LocalDate.of(2026, 12, 23) })
        model.open("g1")
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { DayProfilesCard(model) } }
        rule.waitForIdle()
        rule.onNodeWithText("The next 14 days").assertExists()
        rule.onNodeWithText("Nobody is away now or coming up.").assertExists()
        rule.onNodeWithText("School day: Monday, Tuesday, Wednesday, Thursday, Friday (You)").assertExists()
        rule.onAllNodesWithText("Jonas").onFirst().performClick()
        rule.onAllNodesWithText("Sick day")[1].performClick()
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("rule k2 m2", b.log.last())
        val dir = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").apply { mkdirs() }
        rule.onRoot().captureRoboImage(File(dir, "dayprofiles-phone.png").path)
    }

    @Test fun aKindOfDayCanBeAChangeOfHomeWithAPackingNote() {
        val b = Fake()
        val model = DayProfilesModel({ b }, CoroutineScope(Dispatchers.Unconfined), { LocalDate.of(2026, 12, 23) })
        model.open("g1")
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { DayProfilesCard(model) } }
        rule.waitForIdle()
        rule.onNodeWithText("Make a change of home: Sick day").performClick()
        rule.waitForIdle()
        assertEquals("save k2 true null", b.log.last())
        rule.onNodeWithText("Change of home").assertExists()
        rule.onNodeWithContentDescription("Packing note for Sick day").performTextInput("Swim kit")
        rule.onNodeWithText("Save packing note for Sick day").performClick()
        rule.waitForIdle()
        assertEquals("save k2 null Swim kit", b.log.last())
        rule.onNodeWithContentDescription("A change into or out of it is a change of home").performClick()
        rule.onNodeWithContentDescription("New kind of day").performTextInput("Handover")
        rule.onNodeWithText("Add kind of day").performClick()
        rule.waitForIdle()
        assertEquals("make Handover true", b.log.last())
    }
}
