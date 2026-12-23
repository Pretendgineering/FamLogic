package org.famlogic.feature.quickadd

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import java.time.ZoneId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.CreateCalendarEventRequest
import org.famlogic.core.api.models.CreateTaskRequest
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.QuickAddPreview
import org.famlogic.core.api.models.QuickAddQuestion
import org.famlogic.core.quickadd.QuickAddBackend
import org.famlogic.core.quickadd.QuickAddModel
import org.famlogic.core.quickadd.WritableCalendar
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private class Fake : QuickAddBackend {
    val log = mutableListOf<String>()
    override suspend fun preview(groupId: String, text: String, zone: String) = QuickAddPreview(
        QuickAddPreview.Destination.event, "Dentist", false, "2026-12-25", null, null, emptyList(),
        listOf(QuickAddQuestion(QuickAddQuestion.Field.time, "What time?", emptyList())),
    )
    override suspend fun members(groupId: String) = listOf(Member("m2", "Jonas", false, false, "teen", false))
    override suspend fun calendars(groupId: String) = listOf(WritableCalendar("c1", "Family"))
    override suspend fun createEvent(groupId: String, body: CreateCalendarEventRequest, people: List<String>) { log += "event ${body.title} ${body.start}" }
}

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w390dp-h3000dp-xxhdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class QuickAddCardTest {
    @get:Rule val rule = createComposeRule()

    @Test fun savingWaitsUntilEveryQuestionIsAnswered() {
        val b = Fake()
        val model = QuickAddModel({ b }, CoroutineScope(Dispatchers.Unconfined), { ZoneId.of("Europe/London") })
        model.open("g1")
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { QuickAddCard(model) {} } }
        rule.onNodeWithContentDescription("Say it in your own words").performTextInput("Dentist Friday")
        rule.onNodeWithText("Preview").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("What time?").assertExists()
        rule.onNodeWithText("Still needed: a time.").assertExists()
        rule.onNodeWithContentDescription("Time (hours and minutes)").performTextInput("15:00")
        rule.waitForIdle()
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("event Dentist 2026-12-25T15:00:00", b.log.last())
        rule.onNodeWithText("Added the event \"Dentist\".").assertExists()
        val dir = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").apply { mkdirs() }
        rule.onRoot().captureRoboImage(File(dir, "quickadd-phone.png").path)
    }
}
