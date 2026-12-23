package org.famlogic.core.export

import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.ExportPreview
import org.famlogic.core.api.models.ExportPreviewIncludedInner
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private class Fake : ExportBackend {
    val asked = mutableListOf<String>()
    override suspend fun preview(groupId: String, modules: List<String>, from: String, to: String): ExportPreview {
        asked += "preview ${modules.joinToString(",")} $from $to"
        return ExportPreview(listOf(ExportPreviewIncludedInner("contacts", "Contacts", "vCard", 12, 3482L, "Shared ones only")), listOf("Other people's private records"))
    }
    override suspend fun make(groupId: String, modules: List<String>, from: String, to: String): MadeExport {
        asked += "make ${modules.joinToString(",")}"
        return MadeExport(File.createTempFile("export", ".zip"), 2)
    }
}

class ExportTest {
    @Test fun theWordsMatchTheWeb() {
        val l = ExportPreviewIncludedInner("contacts", "Contacts", "vCard", 12, 3482L, "Shared ones only")
        assertEquals("Contacts: 12, 3.4 KB. Shared ones only", ExportWords.line(l))
        assertEquals("Contacts: 0", ExportWords.line(l.copy(count = 0, bytes = null, note = null)))
    }

    @Test fun whatIsChosenDecidesWhatIsAskedAndAChangeMakesAnEarlierLookStale() {
        val b = Fake()
        val m = ExportModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1")
        m.toggle("albums"); m.toggle("meetings"); m.toggle("tasks")
        m.typeFrom("2026-01-01")
        m.look()
        assertEquals("preview calendars,contacts 2026-01-01 ", b.asked.last())
        assertEquals(1, m.state.value.preview!!.included.size)
        m.toggle("tasks")
        assertNull(m.state.value.preview)
        m.make()
        assertEquals("make tasks,calendars,contacts", b.asked.last())
        val file = m.state.value.ready!!
        assertTrue(file.exists())
        assertEquals(2, m.state.value.notIncluded)
        m.finished(true)
        assertTrue(m.state.value.saved)
        assertNull(m.state.value.ready)
        assertFalse(file.exists())
    }

    @Test fun theLeftOutCountUsesTheWebsWords() {
        assertEquals("1 file could not be put in the export, and everything else was. The README in the export lists what is missing.", ExportWords.leftOut(1))
        assertEquals("3 files could not be put in the export, and everything else was. The README in the export lists what is missing.", ExportWords.leftOut(3))
    }

    @Test fun nothingChosenAsksForNothing() {
        val b = Fake()
        val m = ExportModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1")
        for ((id, _, _) in ExportWords.choices) m.toggle(id)
        assertFalse(m.canAsk())
        m.look(); m.make()
        assertTrue(b.asked.isEmpty())
    }
}
