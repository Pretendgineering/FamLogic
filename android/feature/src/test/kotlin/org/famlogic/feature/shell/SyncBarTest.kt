package org.famlogic.feature.shell

import androidx.compose.foundation.layout.Column
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import org.famlogic.core.sync.LiveState
import org.famlogic.core.sync.SyncState
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class SyncBarTest {
    @get:Rule val rule = createComposeRule()

    @Test fun offlineBannerCountsWaitingChangesAndOpensTheFiveNotes() {
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { Column { OfflineBanner(pending = 2) } } }
        rule.onNodeWithText("Offline").assertExists()
        rule.onNodeWithText("2 waiting to send").assertExists()
        rule.onAllNodesWithText("Emergency alerts cannot be confirmed as delivered while you are offline.").assertCountEquals(0)
        rule.onNodeWithText("Offline").performClick()
        for (n in OFFLINE_NOTES) rule.onNodeWithText(n).assertExists()
    }

    @Test fun offlineBannerSaysNothingWaitingWhenTheQueueIsEmpty() {
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { Column { OfflineBanner(pending = 0) } } }
        rule.onNodeWithText("nothing waiting").assertExists()
    }

    @Test fun liveLineNamesTheStateAndTheChangesSeen() {
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { Column { LiveLine(SyncState(live = LiveState.Live, changesSeen = 3)) } } }
        rule.onNodeWithText("Live updates: on \u00B7 3 changes seen").assertExists()
    }
}
