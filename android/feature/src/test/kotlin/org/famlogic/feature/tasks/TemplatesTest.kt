package org.famlogic.feature.tasks

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.ChecklistTemplate
import org.famlogic.core.api.models.ChecklistTemplateLink
import org.famlogic.core.api.models.ChecklistTemplateRequest
import org.famlogic.core.api.models.Member
import org.famlogic.core.tasks.TemplateWords
import org.famlogic.core.tasks.TemplatesBackend
import org.famlogic.core.tasks.TemplatesModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private class FakeTemplates : TemplatesBackend {
    private val at = OffsetDateTime.parse("2026-12-20T08:00:00Z")
    var list = listOf(ChecklistTemplate("t1", "Swim kit", listOf("Towel", "Goggles"), listOf(ChecklistTemplateLink(ChecklistTemplateLink.Kind.event_category, "Swimming"), ChecklistTemplateLink(ChecklistTemplateLink.Kind.event_calendar, "cal-1")), "m-1", at, at))
    val log = mutableListOf<String>()
    override suspend fun list(groupId: String) = list
    override suspend fun save(groupId: String, id: String?, request: ChecklistTemplateRequest): ChecklistTemplate {
        log += "save $id ${request.name} ${request.items} ${request.links?.map { "${it.kind.value}:${it.value}" }}"
        return list.first()
    }
    override suspend fun retire(groupId: String, id: String) { log += "retire $id" }
    override suspend fun start(groupId: String, id: String, forWho: String?) { log += "start $id $forWho" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class TemplatesTest {
    @get:Rule val rule = createComposeRule()
    private val started = mutableListOf<String>()
    private val people = listOf(Member("m-1", "Maya", false, false), Member("m-2", "Jonas", false, false))

    private fun model(b: FakeTemplates) = TemplatesModel({ b }, CoroutineScope(Dispatchers.Unconfined), onStarted = { started += it }).also { it.open("g1") }
    private fun show(m: TemplatesModel) = rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { TemplatesPanel(m, people) } } }

    @Test fun `words match the web`() {
        assertEquals("1 item", TemplateWords.count(1))
        assertEquals("2 items", TemplateWords.count(2))
        assertEquals("It starts with 2 items, none ticked.", TemplateWords.starts(2))
    }

    @Test fun `a template is listed and a copy starts for someone`() {
        val b = FakeTemplates()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Swim kit").assertExists()
        rule.onNodeWithText("2 items").assertExists()
        rule.onNodeWithContentDescription("Start a copy of Swim kit").performClick()
        rule.onNodeWithText("Start Swim kit").assertExists()
        rule.onNodeWithText("It starts with 2 items, none ticked.").assertExists()
        rule.onNodeWithText("Jonas").performClick()
        rule.onNodeWithText("Start").performClick()
        rule.waitForIdle()
        assertEquals(listOf("start t1 m-2"), b.log)
        assertEquals(listOf("g1"), started)
        rule.onNodeWithText("Swim kit").assertExists()
    }

    @Test fun `changing a template keeps its other links and sets the categories`() {
        val b = FakeTemplates()
        val m = model(b)
        m.change(b.list.first())
        assertEquals("Swimming", m.state.value.editing!!.categories)
        m.categories("Swimming, Pool, Swimming, ")
        m.lines("Towel\n\n Goggles \nCap")
        m.save()
        assertEquals(listOf("save t1 Swim kit [Towel, Goggles, Cap] [event_calendar:cal-1, event_category:Swimming, event_category:Pool]"), b.log)
        assertEquals(null, m.state.value.editing)
    }

    @Test fun `a new template needs a name and items, and can be removed once saved`() {
        val b = FakeTemplates()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("New template").performClick()
        assertFalse(m.state.value.canSave)
        rule.onNodeWithContentDescription("Name").performTextInput("Beach bag")
        rule.onNodeWithContentDescription("Items, one per line").performTextInput("Sunscreen")
        assertTrue(m.state.value.canSave)
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("save null Beach bag [Sunscreen] []", b.log.single())
        rule.onNodeWithText("Change Swim kit").performClick()
        rule.onNodeWithText("Remove template").performClick()
        rule.waitForIdle()
        assertEquals("retire t1", b.log.last())
    }

    @Test fun `no templates shows what belongs here`() {
        val b = FakeTemplates().apply { list = emptyList() }
        show(model(b))
        rule.waitForIdle()
        rule.onNodeWithText(TemplateWords.EMPTY).assertExists()
    }
}
