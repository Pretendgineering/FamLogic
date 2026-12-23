package org.famlogic.feature.search

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.SavedSearch
import org.famlogic.core.api.models.SearchFilters
import org.famlogic.core.api.models.SearchHit
import org.famlogic.core.api.models.SearchResult
import org.famlogic.core.search.SearchBackend
import org.famlogic.core.search.SearchModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private class Fake : SearchBackend {
    override suspend fun search(text: String, filters: SearchFilters) = SearchResult(
        listOf(SearchHit("tasks", "single", "t1", "Pay Toyota insurance", "#/tasks", "g1", "Cedar family", "Pay the Toyota insurance by Friday", null)), mapOf("tasks" to 1), false,
    )
    override suspend fun recent() = listOf(SavedSearch("s1", "toyota", SearchFilters()))
}

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class SearchCardTest {
    @get:Rule val rule = createComposeRule()

    @Test fun resultsAreGroupedAndOpenTheHit() {
        val model = SearchModel({ Fake() }, CoroutineScope(Dispatchers.Unconfined))
        model.open()
        var opened: SearchHit? = null
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { SearchCard(model, emptyList(), {}, { opened = it }) } }
        rule.onNodeWithText("Recent").assertExists()
        rule.onNodeWithContentDescription("Look for").performTextInput("toyota")
        rule.onAllNodesWithText("Search")[1].performClick()
        rule.waitForIdle()
        rule.onNodeWithText("tasks (1)").assertExists()
        rule.onNodeWithText("Task").assertExists()
        rule.onNodeWithText("Pay Toyota insurance").performClick()
        assertEquals("t1", opened?.id)
        val dir = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").apply { mkdirs() }
        rule.onRoot().captureRoboImage(File(dir, "search-phone.png").path)
    }
}
