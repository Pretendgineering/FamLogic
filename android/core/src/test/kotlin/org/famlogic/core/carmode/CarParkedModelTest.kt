package org.famlogic.core.carmode

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import org.famlogic.core.api.models.FillUp
import org.famlogic.core.api.models.FuelLog
import org.famlogic.core.api.models.MaintenanceDueItem
import org.famlogic.core.api.models.VehicleCard
import org.famlogic.core.api.models.VehicleCardField
import org.famlogic.core.maintenance.MaintenanceBackend
import org.famlogic.core.maintenance.NoMaintenanceBackend
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class CarParkedModelTest {
    private val due = listOf(
        MaintenanceDueItem("car1", "Cedar car", "r1", "Oil change", "km", overdue = false, soon = true, dueOn = "2027-01-08"),
        MaintenanceDueItem("car1", "Cedar car", "r2", "Tyres", "km", overdue = true, soon = false),
        MaintenanceDueItem("boat", "Lake boat", "r3", "Engine", "h", overdue = true, soon = false),
    )
    private fun field(label: String, value: String, onCard: Boolean = true, sensitive: Boolean = false) = VehicleCardField("f$label", label, value, sensitive, onCard, false)
    private var card: VehicleCard? = VehicleCard(1, "car1", listOf(field("Make and model", "Cedar test car"), field("VIN", "TESTVIN", sensitive = true), field("Notes", "private note", onCard = false)))
    private var fuel: FuelLog? = FuelLog(
        listOf(FillUp("a", 1, "car1", "2026-12-01", "km", 100.0, 30.0, FillUp.Unit.l, 0, "USD", true, ""), FillUp("b", 1, "car1", "2026-12-10", "km", 600.0, 40.0, FillUp.Unit.l, 0, "USD", true, "")),
        emptyList(), "",
    )
    private val backend = object : MaintenanceBackend by NoMaintenanceBackend {
        override suspend fun due(groupId: String) = due
        override suspend fun fuel(groupId: String, assetId: String) = fuel
        override suspend fun card(groupId: String, assetId: String) = card
    }
    private fun scope() = TestScope(UnconfinedTestDispatcher())

    @Test fun onlyThisVehicleAndOnlyTheLinesTickedForTheCard() {
        val m = CarParkedModel({ backend }, scope()); m.load("g", "car1")
        val s = m.state.value
        assertEquals(listOf("Oil change" to "Due soon, 2027-01-08", "Tyres" to "Overdue"), s.maintenance!!.map { it.label to it.value })
        assertEquals("2026-12-10, 40 litres", s.fuel!!.single().value)
        assertEquals(listOf("Make and model"), s.card!!.map { it.label })
    }

    @Test fun aSectionThisSignInMayNotSeeIsNullWithNoHint() {
        card = null; fuel = null
        val m = CarParkedModel({ backend }, scope()); m.load("g", "car1")
        assertNull(m.state.value.card); assertNull(m.state.value.fuel); assertNotNull(m.state.value.maintenance)
    }

    @Test fun noVehicleChosenLoadsNothing() {
        val m = CarParkedModel({ backend }, scope()); m.load("g", "")
        assertTrue(m.state.value.empty)
    }

    @Test fun parkedLoadsAndEveryWayOfDrivingAgainClearsIt() {
        val s = scope()
        val profile = CarProfile("car1", listOf(Driver("m1", "Robin")), CarRestrictions.DEFAULT_OPEN)
        val home = CarHomeModel({ object : CarBackend { override suspend fun profile(groupId: String, deviceId: String) = CarLookup.Car(profile) } }, s, { 1_000L }, { backend })
        home.load("g", "d")
        assertTrue(home.parked.state.value.empty)
        home.chooseDriver("m1"); home.confirmParked()
        assertFalse(home.parked.state.value.empty)
        home.sample(Sample(1_000L, speedKmh = 30.0))
        assertTrue("movement clears it", home.parked.state.value.empty)
        home.sample(Sample(1_000L, speedKmh = 0.0))
        home.confirmParked()
        assertFalse(home.parked.state.value.empty)
        home.reconnected()
        assertTrue("a reconnect clears it", home.parked.state.value.empty)
        home.confirmParked()
        assertFalse(home.parked.state.value.empty)
        home.chooseDriver(null)
        assertTrue("dropping the driver clears it", home.parked.state.value.empty)
    }
}
