package org.famlogic.core.carmode

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class CarRulesTest {
    private val jules = Driver("m1", "Jules")
    private val ready = CarState().chooseDriver(jules)

    @Test fun startsAsDrivingWithOnlyNavigationCallsMediaAndSafetyOpen() {
        val s = ready
        assertEquals(DriveState.Driving, s.effective)
        for (f in listOf(CarFunction.Navigation, CarFunction.Calls, CarFunction.Media, CarFunction.Safety)) assertTrue("$f", s.gate(f).allowed)
        for (f in listOf(CarFunction.Maintenance, CarFunction.Fuel, CarFunction.DriverCard, CarFunction.Rides, CarFunction.Settings)) assertFalse("$f", s.gate(f).allowed)
    }

    @Test fun parkedNeedsADeliberateConfirmationAndOpensTheParkedScreens() {
        val s = ready.confirmParked(1_000)
        assertEquals(DriveState.Parked, s.effective)
        assertTrue(s.gate(CarFunction.Fuel).allowed)
        assertTrue(s.gate(CarFunction.DriverCard).allowed)
    }

    @Test fun anySignOfMovementEndsParkedAtOnce() {
        val parked = ready.sample(Sample(0, speedKmh = 0.0)).confirmParked(100)
        assertEquals(DriveState.Parked, parked.effective)
        assertEquals(DriveState.Driving, parked.sample(Sample(200, speedKmh = 3.0)).effective)
        assertEquals(DriveState.Driving, parked.sample(Sample(200, movingSignal = true)).effective)
        assertFalse(parked.sample(Sample(200, speedKmh = 3.0)).gate(CarFunction.Maintenance).allowed)
    }

    @Test fun parkedCannotBeConfirmedWhileTheSourceSaysMoving() {
        val s = ready.sample(Sample(0, speedKmh = 40.0)).confirmParked(10)
        assertEquals(DriveState.Driving, s.effective)
    }

    @Test fun aSourceThatWentQuietCannotVouchForParked() {
        val s = ready.sample(Sample(0, speedKmh = 0.0))
        assertEquals(DriveState.Driving, s.confirmParked(CarState.STALE_MS + 1).effective)
        val parked = s.confirmParked(1_000)
        assertEquals(DriveState.Parked, parked.tick(1_000 + 1).effective)
        assertEquals(DriveState.Driving, parked.tick(CarState.STALE_MS + 1).effective)
    }

    @Test fun withNoSourceAtAllTheConfirmationIsTheOnlyWayAndHolds() {
        val s = ready.confirmParked(5).tick(10 * CarState.STALE_MS)
        assertEquals(DriveState.Parked, s.effective)
    }

    @Test fun reconnectRestartAndModeChangeNeverLoosen() {
        val parked = ready.confirmParked(1)
        assertEquals(DriveState.Driving, parked.reset().effective)
        assertEquals(DriveState.Driving, parked.chooseDriver(jules).effective)
    }

    @Test fun noDriverMeansTheMostRestrictedViewEvenWhenParked() {
        val s = CarState().confirmParked(1)
        assertEquals(DriveState.Driving, s.effective)
        assertFalse(s.gate(CarFunction.Maintenance).allowed)
        assertEquals("Choose who is driving first.", s.gate(CarFunction.Settings).words)
        assertTrue(s.gate(CarFunction.Safety).allowed)
        assertTrue(s.gate(CarFunction.Calls).allowed)
    }

    @Test fun savedRestrictionsCannotOpenAParkedOnlyScreenWhileDrivingOrCloseSafety() {
        val loose = ready.withRestrictions(CarRestrictions(setOf(CarFunction.Fuel, CarFunction.Maintenance, CarFunction.Settings)))
        assertFalse(loose.gate(CarFunction.Fuel).allowed)
        assertFalse(loose.gate(CarFunction.Maintenance).allowed)
        assertTrue(loose.gate(CarFunction.Settings).allowed)
        assertTrue(loose.gate(CarFunction.Safety).allowed)
        assertTrue(loose.gate(CarFunction.Calls).allowed)
        assertFalse(loose.gate(CarFunction.Navigation).allowed)
    }

    @Test fun notificationsAreCountedNeverRead() {
        assertNull(ready.notificationLine())
        assertEquals("1 new notification. Open FamLogic on your phone when parked.", ready.notified(1).notificationLine())
        assertTrue(ready.notified(3).notificationLine()!!.startsWith("3 new notifications"))
        assertNull(ready.notified(-2).notificationLine())
    }
}
