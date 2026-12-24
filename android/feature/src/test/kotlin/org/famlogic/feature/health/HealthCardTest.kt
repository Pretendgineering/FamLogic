package org.famlogic.feature.health

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import java.time.Instant
import java.time.ZoneOffset
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.HealthEntry
import org.famlogic.core.health.EntryForm
import org.famlogic.core.health.HealthBackend
import org.famlogic.core.health.HealthModel
import org.famlogic.core.health.HealthWords
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

internal fun entry(id: String, kind: HealthEntry.Kind, value: String = "", unit: String = "", metric: String? = null, at: String = "2026-12-24T08:30:00Z", startedAt: String? = null, quality: Int? = null, nap: Boolean? = null, note: String? = null, source: HealthEntry.Source = HealthEntry.Source.manual) =
    HealthEntry(id = id, revision = 1, kind = kind, `value` = value, unit = unit, at = at, source = source, metric = metric, startedAt = startedAt, quality = quality, nap = nap, note = note)

internal class FakeHealth : HealthBackend {
    val log = mutableListOf<String>()
    var entries = listOf(
        entry("e1", HealthEntry.Kind.measure, "72.5", "kg", "weight", note = "After a run"),
        entry("e2", HealthEntry.Kind.measure, "120/80", "mmHg", "blood_pressure", source = HealthEntry.Source.estimated),
        entry("e3", HealthEntry.Kind.sleep, at = "2026-12-24T06:30:00Z", startedAt = "2026-12-23T22:00:00Z", quality = 4, nap = false),
    )
    override suspend fun entries(groupId: String) = entries
    override suspend fun addEntry(groupId: String, f: EntryForm) { log += "add ${f.kind} ${f.metric} [${f.value}] [${f.unit}] ${f.at} ${f.began} ${f.quality} ${f.nap} ${f.estimated}" }
    override suspend fun editEntry(groupId: String, e: HealthEntry, f: EntryForm) { log += "edit ${e.id} [${f.value}] [${f.unit}]" }
    override suspend fun deleteEntry(groupId: String, entryId: String) { log += "delete $entryId" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h4200dp-xxhdpi")
class HealthCardTest {
    @get:Rule val rule = createComposeRule()

    private fun show(b: FakeHealth): HealthModel {
        val m = HealthModel({ b }, CoroutineScope(Dispatchers.Unconfined), clock = { Instant.parse("2026-12-24T09:00:00Z") }, zone = ZoneOffset.UTC)
        m.open("g1")
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { HealthCard(m) } } }
        rule.waitForIdle()
        return m
    }

    @Test fun entriesAreShownExactlyAsTypedAndSaidToBePrivate() {
        show(FakeHealth())
        rule.onNodeWithText(HealthWords.PRIVATE).assertExists()
        rule.onNodeWithText("Weight: 72.5 kg").assertExists()
        rule.onNodeWithText("Blood pressure: 120/80 mmHg").assertExists()
        rule.onNodeWithText("Sleep, 8 hours 30 min", substring = false).assertDoesNotExist()
        rule.onNodeWithText("Sleep, 8 h 30 min, quality 4 of 5").assertExists()
        rule.onNodeWithText("Estimated").assertExists()
        rule.onNodeWithText("After a run").assertExists()
    }

    @Test fun aMeasurementIsAddedKeepingTheFigureAsTyped() {
        val b = FakeHealth()
        show(b)
        rule.onNodeWithText("Add an entry").performClick(); rule.waitForIdle()
        rule.onNodeWithContentDescription("Reading").performTextInput("81.20")
        rule.onNodeWithText("Save").performClick(); rule.waitForIdle()
        assertEquals("add measure weight [81.20] [kg] 2026-12-24 09:00  null false false", b.log.single())
    }

    @Test fun sleepNeedsWhenItBeganAndKeepsQualityAndNap() {
        val b = FakeHealth()
        val m = show(b)
        rule.onNodeWithText("Add an entry").performClick(); rule.waitForIdle()
        rule.onAllNodesWithText("Sleep")[1].performClick(); rule.waitForIdle()
        m.edit(m.state.value.form!!.copy(began = "2026-12-23 22:00", quality = 3, nap = true))
        rule.waitForIdle()
        rule.onNodeWithText("Save").performClick(); rule.waitForIdle()
        assertEquals("add sleep weight [] [] 2026-12-24 09:00 2026-12-23 22:00 3 true false", b.log.single())
    }

    @Test fun anEntryCanBeChangedOrDeleted() {
        val b = FakeHealth()
        show(b)
        rule.onNodeWithContentDescription("Change Weight").performClick(); rule.waitForIdle()
        rule.onNodeWithText("Change this entry").assertExists()
        rule.onNodeWithText("Save").performClick(); rule.waitForIdle()
        assertTrue(b.log.single().startsWith("edit e1 [72.5] [kg]"))
        rule.onNodeWithContentDescription("Delete Blood pressure").performClick(); rule.waitForIdle()
        assertEquals("delete e2", b.log.last())
    }

    @Test fun theFilterShowsOneKindOnly() {
        show(FakeHealth())
        rule.onNodeWithText("Sleep").performClick(); rule.waitForIdle()
        rule.onNodeWithText("Weight: 72.5 kg").assertDoesNotExist()
        rule.onNodeWithText("Sleep, 8 h 30 min, quality 4 of 5").assertExists()
    }
}
