package org.famlogic.core.vaccines

import java.time.LocalDate
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.ProfileVaccine
import org.famlogic.core.api.models.TaskAudience
import org.junit.Assert.assertEquals
import org.junit.Test

private fun vaccine(id: String, name: String, given: String = "", due: String = "") =
    ProfileVaccine(id, "p1", 1, name, given, due, "", TaskAudience(TaskAudience.Kind.everyone), "m1")

private class Fake : VaccinesBackend {
    val log = mutableListOf<String>()
    var all = listOf(vaccine("v1", "Rabies", "2026-06-01", "2027-06-01"), vaccine("v2", "Booster", "", "2026-12-30"), vaccine("v3", "Flu", "2025-10-01", "2026-12-01"))
    override suspend fun list(groupId: String, profileId: String) = all
    override suspend fun add(groupId: String, profileId: String, form: VaccineForm) { log += "add ${form.name} ${form.givenOn} ${form.dueOn}"; all = all + vaccine("v9", form.name, form.givenOn, form.dueOn) }
    override suspend fun edit(groupId: String, existing: ProfileVaccine, form: VaccineForm) { log += "edit ${existing.id} rev=${existing.revision} ${form.name}" }
    override suspend fun remove(groupId: String, vaccineId: String) { log += "remove $vaccineId"; all = all.filter { it.id != vaccineId } }
}

class VaccinesTest {
    private val today = LocalDate.of(2026, 12, 22)

    @Test fun theWordsMatchTheWeb() {
        val f = Fake().all
        assertEquals("", VaccineWords.status(f[0], today))
        assertEquals("due soon", VaccineWords.status(f[1], today))
        assertEquals("overdue", VaccineWords.status(f[2], today))
        assertEquals("Rabies \u00B7 given 2026-06-01 \u00B7 next due 2027-06-01", VaccineWords.line(f[0], today))
        assertEquals("Booster \u00B7 next due 2026-12-30 \u00B7 due soon", VaccineWords.line(f[1], today))
        assertEquals("Flu \u00B7 given 2025-10-01 \u00B7 next due 2026-12-01 \u00B7 overdue", VaccineWords.line(f[2], today))
    }

    @Test fun oneIsAddedChangedAndRemoved() {
        val b = Fake()
        val m = VaccinesModel({ b }, CoroutineScope(Dispatchers.Unconfined)) { today }
        m.open("g1", "p1")
        assertEquals(3, m.state.value.list.size)
        m.startNew()
        m.edit(VaccineForm(name = "  "))
        m.save()
        assertEquals(emptyList<String>(), b.log)
        m.edit(VaccineForm("Distemper", "2026-12-01", "2027-12-01"))
        m.save()
        assertEquals("add Distemper 2026-12-01 2027-12-01", b.log.last())
        assertEquals(4, m.state.value.list.size)
        assertEquals(null, m.state.value.editing)
        m.change(b.all[0])
        m.edit(m.state.value.editing!!.form.copy(name = "Rabies booster"))
        m.save()
        assertEquals("edit v1 rev=1 Rabies booster", b.log.last())
        m.remove(b.all[1])
        assertEquals("remove v2", b.log.last())
        assertEquals(3, m.state.value.list.size)
    }
}
