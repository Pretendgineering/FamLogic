package org.famlogic.feature.export

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.ExportPreview
import org.famlogic.core.api.models.ExportPreviewIncludedInner
import org.famlogic.core.export.ExportBackend
import org.famlogic.core.export.MadeExport
import org.famlogic.core.export.ExportModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private class Fake : ExportBackend {
    val asked = mutableListOf<List<String>>()
    override suspend fun preview(groupId: String, modules: List<String>, from: String, to: String): ExportPreview {
        asked += modules
        return ExportPreview(listOf(ExportPreviewIncludedInner("contacts", "Contacts", "vCard", 12, 3482L, null)), listOf("Other people's private records"))
    }
    override suspend fun make(groupId: String, modules: List<String>, from: String, to: String) = MadeExport(File.createTempFile("export", ".zip"), 2)
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class ExportCardTest {
    @get:Rule val rule = createComposeRule()

    @Test fun aPersonChoosesWhatToIncludeAndSeesWhatItHolds() {
        val b = Fake()
        val m = ExportModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1")
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { ExportCard(m) } }
        rule.onNodeWithText("Photo albums", substring = true).performClick()
        rule.onNodeWithText("See what it holds").performClick()
        rule.waitForIdle()
        assertEquals(listOf("tasks", "calendars", "contacts", "meetings"), b.asked.single())
        rule.onNodeWithText("Contacts: 12, 3.4 KB").assertExists()
        rule.onNodeWithText("Other people's private records").assertExists()
    }
}
