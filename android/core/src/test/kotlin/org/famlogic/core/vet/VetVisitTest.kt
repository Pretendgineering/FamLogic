package org.famlogic.core.vet

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

private class Fake : VetVisitBackend {
    val log = mutableListOf<VetVisitForm>()
    override suspend fun contacts(groupId: String) = listOf(VetChoice("c1", "Cedar Vets"))
    override suspend fun calendars(groupId: String) = listOf(VetChoice("k1", "Family"), VetChoice("k2", "Pets"))
    override suspend fun record(groupId: String, profileId: String, form: VetVisitForm) { log += form }
}

class VetVisitTest {
    private val cals = listOf(VetChoice("k1", "Family"))

    @Test fun thePreviewSaysExactlyWhatWillBeMade() {
        assertEquals("Nothing is added to a calendar or a budget.", VetVisitWords.preview(VetVisitForm(), cals))
        val f = VetVisitForm(putOnCalendar = true, date = "2027-01-05", time = "14:30", calendar = "k1", remindMinutes = 1440)
        assertEquals("One entry will be added to Family on 2027-01-05 at 14:30, with a reminder. Nothing is added to a budget.", VetVisitWords.preview(f, cals))
        assertEquals("One entry will be added to Family on 2027-01-05. Nothing is added to a budget.", VetVisitWords.preview(f.copy(time = "", remindMinutes = 0), cals))
    }

    @Test fun aVisitNeedsADateOnlyWhenTheNextOneIsOnTheCalendar() {
        val b = Fake()
        val m = VetVisitModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.start("g1", "p1")
        assertEquals("k1", m.state.value.form.calendar)
        assertTrue(m.canSave())
        m.edit(m.state.value.form.copy(putOnCalendar = true))
        assertFalse(m.canSave())
        m.save()
        assertTrue(b.log.isEmpty())
        m.edit(m.state.value.form.copy(note = "Booster given", contact = "c1", date = "2027-01-05"))
        var recorded = false
        m.save { recorded = true }
        assertTrue(recorded)
        assertEquals("c1", b.log.single().contact)
        assertFalse(m.state.value.open)
    }
}
