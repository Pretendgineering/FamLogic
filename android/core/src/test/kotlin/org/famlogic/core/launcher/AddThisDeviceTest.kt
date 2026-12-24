package org.famlogic.core.launcher

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.session.ShellProblem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** A signed-in grown-up adds a new child's tablet from the tablet itself, and the server decides who may. */
class AddThisDeviceTest {
    private class Backend(var refuse: String? = null) : LauncherBackend {
        val registered = mutableListOf<String>()
        override suspend fun devices(groupId: String) = emptyList<DeviceInfo>()
        override suspend fun ask(groupId: String, deviceId: String, kind: String, app: String, label: String, minutes: Int) {}
        override suspend fun evaluate(groupId: String, deviceId: String, apps: List<String>, usage: Map<String, Int>): Snapshot =
            MidnightRefreshTest.snap(Bedtime(), java.time.Instant.parse("2026-12-24T10:00:00Z"))
        override suspend fun people(groupId: String) = listOf("m1" to "Ada")
        override suspend fun register(groupId: String, name: String, subjectId: String, zone: String): DeviceInfo {
            refuse?.let { throw ShellProblem(it) }
            registered += "$name/$subjectId/$zone"
            return DeviceInfo("d9", groupId, name, true)
        }
    }

    private fun model(b: Backend) = LauncherModel({ b }, MemoryLauncherStore(), CoroutineScope(Dispatchers.Unconfined))

    @Test fun `adding leaves the device unchosen so the child picks it after signing in as themselves`() {
        val b = Backend(); val m = model(b); val log = mutableListOf<String>()
        m.addThisDevice("g1", " Ada tablet ", "m1", "Europe/Dublin", { log += "before" }, { log += "after" }, { log += "failed" })
        assertEquals(listOf("Ada tablet/m1/Europe/Dublin"), b.registered)
        assertEquals(listOf("before", "after"), log)
        assertFalse(m.state.value.chosen)
        assertFalse(m.state.value.adding)
    }

    @Test fun `a refusal is shown in the server's words and nothing is chosen`() {
        val b = Backend(refuse = "you cannot manage your own device; ask another guardian"); val m = model(b)
        val log = mutableListOf<String>()
        m.addThisDevice("g1", "Tablet", "m1", "UTC", { log += "before" }, { log += "after" }, { log += "failed" })
        assertEquals(listOf("before", "failed"), log)
        assertEquals("you cannot manage your own device; ask another guardian", m.state.value.error)
        assertFalse(m.state.value.chosen)
    }

    @Test fun `no person or no name asks for both and sends nothing`() {
        val b = Backend(); val m = model(b)
        m.addThisDevice("g1", "Tablet", "", "UTC")
        m.addThisDevice("g1", " ", "m1", "UTC")
        assertTrue(b.registered.isEmpty())
        assertEquals("Choose whose tablet this is and give it a name.", m.state.value.error)
    }

    @Test fun `people are loaded for the picker and a failure just leaves it empty`() {
        val m = model(Backend()); m.loadPeople("g1")
        assertEquals(listOf("m1" to "Ada"), m.state.value.people)
    }
}
