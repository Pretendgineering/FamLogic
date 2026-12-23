package org.famlogic.core.carmode

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.TestScope
import org.junit.Test
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class CarHomeModelTest {
    private val robin = Driver("m1", "Robin")
    private val profile = CarProfile("", listOf(robin, Driver("m2", "Jules")), CarRestrictions.DEFAULT_OPEN)
    private var lookup: CarLookup = CarLookup.Car(profile)
    private var now = 1_000L

    private fun model(): CarHomeModel {
        val scope = TestScope(UnconfinedTestDispatcher())
        return CarHomeModel({ object : CarBackend { override suspend fun profile(groupId: String, deviceId: String) = lookup } }, scope, { now })
    }

    @Test fun `a car screen starts as the most restricted view`() {
        val m = model(); m.load("g", "d")
        val c = m.state.value.car
        assertTrue(m.state.value.active)
        assertFalse(c.gate(CarFunction.Maintenance).allowed)
        assertEquals("Choose who is driving first.", c.gate(CarFunction.Rides).words)
        assertTrue(c.gate(CarFunction.Navigation).allowed)
    }

    @Test fun `parked needs a driver and a confirmation, and movement ends it`() {
        val m = model(); m.load("g", "d")
        m.confirmParked()
        assertFalse(m.state.value.car.gate(CarFunction.Fuel).allowed)
        m.chooseDriver("m1"); m.confirmParked()
        assertTrue(m.state.value.car.gate(CarFunction.Fuel).allowed)
        m.sample(Sample(now, speedKmh = 20.0))
        assertFalse(m.state.value.car.gate(CarFunction.Fuel).allowed)
    }

    @Test fun `a driver who left the group is dropped when the profile reloads`() {
        val m = model(); m.load("g", "d"); m.chooseDriver("m1"); m.confirmParked()
        lookup = CarLookup.Car(CarProfile("", listOf(Driver("m2", "Jules")), CarRestrictions.DEFAULT_OPEN))
        m.load("g", "d")
        org.junit.Assert.assertNull(m.state.value.car.driver)
        assertFalse(m.state.value.car.gate(CarFunction.Fuel).allowed)
    }

    @Test fun `unreachable keeps the last profile and not a car clears it`() {
        val m = model(); m.load("g", "d")
        lookup = CarLookup.Unreachable; m.load("g", "d")
        assertTrue(m.state.value.active)
        lookup = CarLookup.NotCar; m.load("g", "d")
        assertFalse(m.state.value.active)
    }

    @Test fun `a reconnect starts again as driving and notifications show only a count`() {
        val m = model(); m.load("g", "d"); m.chooseDriver("m1"); m.confirmParked(); m.notified(2)
        m.reconnected()
        assertFalse(m.state.value.car.gate(CarFunction.Fuel).allowed)
        assertEquals("2 new notifications. Open FamLogic on your phone when parked.", m.state.value.car.notificationLine())
    }
}
