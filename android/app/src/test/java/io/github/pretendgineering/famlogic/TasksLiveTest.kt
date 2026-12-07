package io.github.pretendgineering.famlogic

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Tasks fetches again after a change, a server restart, or coming back online; not otherwise. */
class TasksLiveTest {
    @Test fun firstAnswerJustLearnsTheVersion() = assertFalse(TasksLive.shouldRefresh(0, 500, wasOffline = false))
    @Test fun nothingChanged() = assertFalse(TasksLive.shouldRefresh(500, 500, wasOffline = false))
    @Test fun somethingChanged() = assertTrue(TasksLive.shouldRefresh(500, 501, wasOffline = false))
    @Test fun serverRestarted() = assertTrue(TasksLive.shouldRefresh(900, 120, wasOffline = false))
    @Test fun backOnlineWithNoChange() = assertTrue(TasksLive.shouldRefresh(500, 500, wasOffline = true))
    @Test fun openedOfflineThenOnline() = assertTrue(TasksLive.shouldRefresh(0, 500, wasOffline = true))
}
