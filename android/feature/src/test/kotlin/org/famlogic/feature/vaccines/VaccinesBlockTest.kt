package org.famlogic.feature.vaccines

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import java.time.LocalDate
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Profile
import org.famlogic.core.api.models.ProfileVaccine
import org.famlogic.core.api.models.TaskAudience
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.core.vaccines.VaccineForm
import org.famlogic.core.vaccines.VaccinesBackend
import org.famlogic.core.vaccines.VaccinesModel
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private class Fake : VaccinesBackend {
    val log = mutableListOf<String>()
    var all = listOf(ProfileVaccine("v1", "p1", 1, "Rabies", "2026-06-01", "2026-12-30", "Left leg", TaskAudience(TaskAudience.Kind.everyone), "m1"))
    override suspend fun list(groupId: String, profileId: String) = all
    override suspend fun add(groupId: String, profileId: String, form: VaccineForm) { log += "add ${form.name}" }
    override suspend fun edit(groupId: String, existing: ProfileVaccine, form: VaccineForm) { log += "edit ${existing.id}" }
    override suspend fun remove(groupId: String, vaccineId: String) { log += "remove $vaccineId"; all = emptyList() }
}

private val pet = Profile(id = "p1", revision = 1, name = "Biscuit", preferredName = "", pronouns = "", photo = "", photoRevision = 0, birthday = "", emoji = "", color = "", member = "", species = "Dog", memorial = false, mine = false, createdAt = java.time.OffsetDateTime.parse("2026-12-01T00:00:00Z"), updatedAt = java.time.OffsetDateTime.parse("2026-12-01T00:00:00Z"))

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class VaccinesBlockTest {
    @get:Rule val rule = createComposeRule()

    private fun show(b: Fake): VaccinesModel {
        val m = VaccinesModel({ b }, CoroutineScope(Dispatchers.Unconfined)) { LocalDate.of(2026, 12, 22) }
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { VaccinesBlock(m, "g1", pet) } } }
        rule.waitForIdle()
        return m
    }

    @Test fun aVaccinationShowsWhenItIsDueAndCanBeAddedAndRemoved() {
        val b = Fake()
        show(b)
        rule.onNodeWithText("Rabies \u00B7 given 2026-06-01 \u00B7 next due 2026-12-30 \u00B7 due soon").assertExists()
        rule.onNodeWithText("Left leg").assertExists()
        rule.onNodeWithText("Add a vaccination").performClick()
        rule.onNodeWithContentDescription("Vaccine").performTextInput("Booster")
        rule.onNodeWithText("Keep").performClick()
        rule.waitForIdle()
        assertEquals("add Booster", b.log.last())
        rule.onNodeWithContentDescription("Remove Rabies").performClick()
        rule.waitForIdle()
        assertEquals("remove v1", b.log.last())
        rule.onNodeWithText("Nothing recorded yet.").assertExists()
    }
}
