package org.famlogic.feature.map

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.LocationHistoryPoint
import org.famlogic.core.api.models.LocationSettings
import org.famlogic.core.map.HistoryModel
import org.famlogic.core.map.HistoryWords
import org.famlogic.core.map.MapBackend
import org.famlogic.core.map.NoMapBackend
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

internal const val LAT = 51.0 + 0.123456
internal const val LNG = 0.0 - 0.654321
private fun f(v: Double, places: Int) = "%.${places}f".format(java.util.Locale.ROOT, v)

internal class FakeHistory : MapBackend by NoMapBackend {
    val log = mutableListOf<String>()
    var set = LocationSettings(true, LocationSettings.Audience.selected, emptyList(), LocationSettings.Precision.approximate, LocationSettings.Mode.indefinite, "", true, "", true, historyDays = 30)
    var shared = true
    override suspend fun settings(groupId: String) = set
    override suspend fun saveSettings(groupId: String, settings: LocationSettings): LocationSettings { log += "keep ${settings.historyDays}"; set = settings; return set }
    override suspend fun history(groupId: String, person: String, day: String): List<LocationHistoryPoint> {
        log += "history $person $day"
        if (!shared) throw ShellProblem("Not found.", notFound = true)
        return listOf(
            LocationHistoryPoint("2026-12-23T08:05:00Z", LAT, LNG, 5.0, LocationHistoryPoint.Precision.approximate),
            LocationHistoryPoint("2026-12-23T09:30:00Z", LAT, LNG, 5.0, LocationHistoryPoint.Precision.city),
        )
    }
    override suspend fun deleteHistory(groupId: String, from: String) { log += "delete '$from'" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class HistoryCardTest {
    @get:Rule val rule = createComposeRule()
    private val names = mapOf("m1" to "Mira", "m2" to "Jonas")

    private fun show(b: FakeHistory): HistoryModel {
        val m = HistoryModel({ b }, CoroutineScope(Dispatchers.Unconfined), today = { java.time.LocalDate.of(2026, 12, 23) })
        m.open("g1", "m1")
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp).verticalScroll(rememberScrollState())) { HistoryCard(m, "m1", names) } } }
        rule.waitForIdle()
        return m
    }

    @Test fun `a replayed point is shown at the precision it was shared at`() {
        val p = { prec: LocationHistoryPoint.Precision -> LocationHistoryPoint("2026-12-23T08:05:00Z", LAT, LNG, 5.0, prec) }
        assertEquals("08:05 UTC, ${f(LAT, 5)}, ${f(LNG, 5)} (exact)", HistoryWords.line(p(LocationHistoryPoint.Precision.exact)))
        assertEquals("08:05 UTC, ${f(LAT, 3)}, ${f(LNG, 3)} (approximate)", HistoryWords.line(p(LocationHistoryPoint.Precision.approximate)))
        assertEquals("08:05 UTC, ${f(LAT, 1)}, ${f(LNG, 1)} (town only)", HistoryWords.line(p(LocationHistoryPoint.Precision.city)))
    }

    @Test fun `how long to keep it is saved, a day is replayed and history is deleted`() {
        val b = FakeHistory()
        val m = show(b)
        rule.onNodeWithText("90 days").performClick()
        rule.onNodeWithText("Save how long to keep it").performClick()
        rule.waitForIdle()
        assertEquals("keep 90", b.log.last())
        rule.onNodeWithText("Saved. Older points are removed each night.").assertExists()
        rule.onNodeWithText("Show that day").performClick()
        rule.waitForIdle()
        assertEquals("history m1 2026-12-23", b.log.last())
        rule.onNodeWithText("08:05 UTC, ${f(LAT, 3)}, ${f(LNG, 3)} (approximate)").assertExists()
        rule.onNodeWithText("Delete my history").performClick()
        rule.waitForIdle()
        assertEquals("delete ''", b.log.last())
        rule.onNodeWithText("All of my history is deleted.").assertExists()
        m.clear()
    }

    @Test fun `someone else's day that is not shared says so plainly`() {
        val b = FakeHistory().also { it.shared = false }
        show(b)
        rule.onNodeWithText("Jonas").performClick()
        rule.onNodeWithText("Show that day").performClick()
        rule.waitForIdle()
        rule.onNodeWithText(HistoryWords.NOT_SHARED).assertExists()
    }
}
