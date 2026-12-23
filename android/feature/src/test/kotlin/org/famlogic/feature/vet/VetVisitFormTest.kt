package org.famlogic.feature.vet

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.core.vet.VetChoice
import org.famlogic.core.vet.VetVisitBackend
import org.famlogic.core.vet.VetVisitForm as Form
import org.famlogic.core.vet.VetVisitModel
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private class Fake : VetVisitBackend {
    val log = mutableListOf<Form>()
    override suspend fun contacts(groupId: String) = listOf(VetChoice("c1", "Cedar Vets"))
    override suspend fun calendars(groupId: String) = listOf(VetChoice("k1", "Family"))
    override suspend fun record(groupId: String, profileId: String, form: Form) { log += form }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class VetVisitFormTest {
    @get:Rule val rule = createComposeRule()

    @Test fun aVisitIsRecordedWithTheNextAppointmentOnTheCalendar() {
        val b = Fake()
        val m = VetVisitModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.start("g1", "p1")
        var done = false
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { VetVisitForm(m) { done = true } } } }
        rule.waitForIdle()
        rule.onNodeWithText("Nothing is added to a calendar or a budget.").assertExists()
        rule.onNodeWithContentDescription("What happened").performTextInput("Booster given")
        rule.onNodeWithText("Cedar Vets").performClick()
        rule.onNodeWithText("Put the next appointment on the calendar").performClick()
        rule.onNodeWithContentDescription("Date").performTextInput("2027-01-05")
        rule.waitForIdle()
        rule.onNodeWithText("One entry will be added to Family on 2027-01-05, with a reminder. Nothing is added to a budget.").assertExists()
        rule.onNodeWithText("Record the visit").performClick()
        rule.waitForIdle()
        assertEquals("c1", b.log.single().contact)
        assertEquals("2027-01-05", b.log.single().date)
        assertEquals(true, done)
    }
}
