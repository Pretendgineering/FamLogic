package org.famlogic.core.launcher

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DeviceSetupTest {
    @Test fun aFreshDeviceIsAskedWhatItIsFirst() {
        assertEquals(SetupStep.Kind, DeviceSetup.next(null, false, false, false))
    }

    @Test fun aPersonalDeviceIsAskedOnceAboutHomeThenLeftAlone() {
        assertEquals(SetupStep.HomeApp, DeviceSetup.next(DeviceKind.Personal, false, false, false))
        assertEquals(SetupStep.Done, DeviceSetup.next(DeviceKind.Personal, false, true, false))
        assertEquals(SetupStep.Done, DeviceSetup.next(DeviceKind.Easy, false, false, true))
    }

    @Test fun aChildsTabletPicksItsDeviceBeforeAnythingElse() {
        assertEquals(SetupStep.ChooseChildDevice, DeviceSetup.next(DeviceKind.Kids, false, false, false))
        assertEquals(SetupStep.HomeApp, DeviceSetup.next(DeviceKind.Kids, true, false, false))
    }

    @Test fun aDeviceChosenInAnEarlierVersionIsNotAskedAgain() {
        assertEquals(SetupStep.Done, DeviceSetup.next(null, true, true, false))
        assertEquals(SetupStep.HomeApp, DeviceSetup.next(null, true, false, false))
    }

    @Test fun aSharedScreenShowsTheScreenAndNeverAsksAboutHome() {
        assertEquals(SetupStep.SharedScreen, DeviceSetup.next(DeviceKind.Display, false, false, false))
        assertEquals(SetupStep.SharedScreen, DeviceSetup.next(DeviceKind.Display, false, true, true))
    }

    @Test fun onlyEasyStartsInTheEasyLayoutAndTheStoreRemembersTheChoice() {
        assertTrue(DeviceSetup.easy(DeviceKind.Easy))
        assertFalse(DeviceSetup.easy(DeviceKind.Personal))
        val s = MemoryDeviceKindStore()
        s.setKind(DeviceKind.Kids)
        s.setHomeAsked()
        assertEquals(DeviceKind.Kids, s.kind())
        assertTrue(s.homeAsked())
        s.clear()
        assertEquals(null, s.kind())
        assertEquals(DeviceKind.Easy, DeviceKind.from("easy"))
        assertEquals(null, DeviceKind.from("nonsense"))
    }

    @Test fun aHandOverFoundHalfDoneAtStartIsFinishedNotForgotten() {
        assertEquals(HandOver.SignOut, DeviceSetup.signOutPhase(HandOver.Adding))
        assertEquals(HandOver.SignOut, DeviceSetup.signOutPhase(HandOver.SignOut))
        assertEquals(HandOver.None, DeviceSetup.signOutPhase(HandOver.None))
        val s = MemoryDeviceKindStore()
        s.setHandOver(HandOver.Adding)
        assertEquals(HandOver.Adding, s.handOver())
        s.clear()
        assertEquals(HandOver.None, s.handOver())
    }
}
