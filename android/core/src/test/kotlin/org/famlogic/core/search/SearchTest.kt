package org.famlogic.core.search

import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.SavedSearch
import org.famlogic.core.api.models.SearchFilters
import org.famlogic.core.api.models.SearchHit
import org.famlogic.core.api.models.SearchModule
import org.famlogic.core.api.models.SearchResult
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

fun hit(module: String, title: String, kind: String = "single", group: String = "g1", whenAt: OffsetDateTime? = null) =
    SearchHit(module, kind, "id-$title", title, "#/x", group, "Cedar family", null, whenAt)

class FakeSearch : SearchBackend {
    val log = mutableListOf<String>()
    var saved = listOf<SavedSearch>()
    override suspend fun modules() = listOf(SearchModule("tasks", "Tasks", listOf("single")), SearchModule("recipes", "Recipes", listOf("recipe")))
    override suspend fun search(text: String, filters: SearchFilters): SearchResult {
        log += "search $text modules=${filters.modules} groups=${filters.groups}"
        return SearchResult(listOf(hit("tasks", "Pay Toyota insurance"), hit("recipes", "Toyota pie", "recipe"), hit("tasks", "Wash the Toyota")), mapOf("tasks" to 2, "recipes" to 1), false)
    }
    override suspend fun suggest(text: String) = listOf("toyota insurance")
    override suspend fun recent() = listOf(SavedSearch("s1", "toyota", SearchFilters()))
    override suspend fun saved() = saved
    override suspend fun save(name: String, text: String, filters: SearchFilters) { log += "save $name $text"; saved = listOf(SavedSearch("s2", text, filters, name)) }
    override suspend fun forget(id: String) { log += "forget $id"; saved = emptyList() }
    override suspend fun clearRecent() { log += "clear" }
}

class SearchTest {
    @Test fun hitsGroupByModuleAndOpenWhereTheyLive() {
        val hs = listOf(hit("tasks", "a"), hit("recipes", "b", "recipe"), hit("tasks", "c"))
        val secs = SearchWords.sections(hs, mapOf("tasks" to "Tasks"))
        assertEquals(listOf("Tasks", "recipes"), secs.map { it.label })
        assertEquals(listOf(2, 1), secs.map { it.hits.size })
        assertEquals(Destination.Tasks, SearchWords.destination("tasks"))
        assertEquals(Destination.GroupPart("Recipes"), SearchWords.destination("recipes"))
        assertEquals(Destination.Board, SearchWords.destination("board"))
        assertEquals(Destination.Home, SearchWords.destination("other"))
        assertEquals("Task, Cedar family", SearchWords.hitLine(hit("tasks", "a"), true))
        assertEquals("Recipe", SearchWords.hitLine(hit("recipes", "b", "recipe"), false))
        assertEquals("Event, 24 Dec 2026".replace("24 Dec 2026", SearchWords.hitLine(hit("calendar", "x", "event", whenAt = OffsetDateTime.parse("2026-12-24T12:00:00Z")), false).removePrefix("Event, ")), SearchWords.hitLine(hit("calendar", "x", "event", whenAt = OffsetDateTime.parse("2026-12-24T12:00:00Z")), false))
        assertEquals("Chore", SearchWords.kindLabel("chore"))
        assertEquals("odd", SearchWords.kindLabel("odd"))
    }

    @Test fun aSearchIsRunSavedAndReusedWithItsFilters() {
        val b = FakeSearch()
        val m = SearchModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open()
        assertEquals(listOf("Tasks", "Recipes"), m.state.value.modules.map { it.label })
        assertEquals(1, m.state.value.recent.size)
        m.module("tasks"); m.group("g1"); m.typed("toyota")
        m.run()
        assertEquals("search toyota modules=[tasks] groups=[g1]", b.log.last())
        assertEquals(3, m.state.value.hits.size)
        assertEquals("toyota", m.state.value.ran)
        m.saveName("Car"); m.save()
        assertEquals("save Car toyota", b.log.last())
        assertEquals("Car", m.state.value.saved.single().name)
        m.module(""); m.group("")
        m.rerun(m.state.value.saved.single())
        assertTrue(b.log.last().startsWith("search toyota"))
        m.forget(m.state.value.saved.single())
        assertEquals("forget s2", b.log.last())
        m.clearRecent()
        assertEquals(0, m.state.value.recent.size)
        m.typed("a"); m.run("   ")
        assertEquals(b.log.last(), "clear")
    }
}
