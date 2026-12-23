package org.famlogic.feature.calendar

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.AppPassword
import org.famlogic.core.api.models.Calendar
import org.famlogic.core.api.models.CalendarFeed
import org.famlogic.core.api.models.CalendarSource
import org.famlogic.core.calendar.CalendarBackend
import org.famlogic.core.calendar.ConnectModel
import org.famlogic.core.calendar.NewAppPassword
import org.famlogic.core.calendar.NewFeed
import org.famlogic.core.calendar.SourceModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.FakeCalendar
import org.famlogic.feature.shell.cedarCalendars
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private val at = OffsetDateTime.parse("2026-12-22T07:00:00Z")

class ConnectFake : CalendarBackend by FakeCalendar() {
    val log = mutableListOf<String>()
    var apps = listOf(AppPassword("a1", "Phone calendar", at, null))
    var feedList = listOf(CalendarFeed("f1", "Kitchen display", "", at, null))
    override suspend fun appPasswords() = apps
    override suspend fun feeds(groupId: String) = feedList
    override suspend fun makeAppPassword(name: String): NewAppPassword { log += "app $name"; apps = apps + AppPassword("a2", name, at, null); return NewAppPassword(name, "http://home.test/dav/", "mira", "secret-123") }
    override suspend fun stopAppPassword(id: String) { log += "stopapp $id"; apps = apps.filter { it.id != id } }
    override suspend fun makeFeed(groupId: String, name: String, calendarId: String?): NewFeed { log += "feed $name $calendarId"; return NewFeed(name, "http://home.test/feeds/xyz.ics") }
    override suspend fun stopFeed(groupId: String, feedId: String) { log += "stopfeed $feedId"; feedList = feedList.filter { it.id != feedId } }
    override suspend fun follow(groupId: String, name: String, url: String, zone: String, changeId: String): Calendar { log += "follow $name $url [$zone]"; return cedarCalendars[0].copy(name = name) }
    override suspend fun source(groupId: String, calendarId: String) = CalendarSource(calendarId, "holidays.example", "", 12, 1, "https://holidays.example/uk.ics", at, at)
    override suspend fun refreshSource(groupId: String, calendarId: String): CalendarSource { log += "refresh $calendarId"; return source(groupId, calendarId) }
    override suspend fun stopFollowing(groupId: String, calendarId: String) { log += "unfollow $calendarId" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class ConnectTest {
    @get:Rule val rule = createComposeRule()

    private fun show(b: ConnectFake) {
        val m = ConnectModel({ b }, CoroutineScope(Dispatchers.Unconfined), "g1", cedarCalendars, {})
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ConnectScreen(m) {} } } }
    }

    @Test fun `an app password is shown once with what to put in the app, and an app can be stopped`() {
        val b = ConnectFake()
        show(b)
        rule.waitForIdle()
        rule.onNodeWithText("Phone calendar").assertExists()
        rule.onNodeWithContentDescription("Name the app, for example Phone calendar").performTextInput("Tablet")
        rule.onNodeWithText("Make an app password").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("secret-123").assertExists()
        rule.onNodeWithText("http://home.test/dav/").assertExists()
        rule.onNodeWithText("Done").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("secret-123").assertDoesNotExist()
        rule.onNodeWithContentDescription("Stop Phone calendar").performClick()
        rule.waitForIdle()
        assertEquals("stopapp a1", b.log.last())
    }

    @Test fun `a feed can show one calendar and is stopped from the list`() {
        val b = ConnectFake()
        show(b)
        rule.waitForIdle()
        rule.onNodeWithText("Feeds").performClick()
        rule.onNodeWithText("Kitchen display").assertExists()
        rule.onNodeWithContentDescription("Name it, for example the app it is for").performTextInput("Wall tablet")
        rule.onNodeWithText("Mira's own").performClick()
        rule.onNodeWithText("Make a feed").performClick()
        rule.waitForIdle()
        assertEquals("feed Wall tablet cal-2", b.log.last())
        rule.onNodeWithText("http://home.test/feeds/xyz.ics").assertExists()
        rule.onNodeWithContentDescription("Stop Kitchen display").performClick()
        rule.waitForIdle()
        assertEquals("stopfeed f1", b.log.last())
    }

    @Test fun `following an outside calendar is offered only when the Calendar rule allows creating one`() {
        val m = ConnectModel({ ConnectFake() }, CoroutineScope(Dispatchers.Unconfined), "g1", cedarCalendars, {})
        rule.setContent { androidx.compose.runtime.CompositionLocalProvider(org.famlogic.feature.shell.LocalMay provides { area, action -> !(area == "calendar" && action != "view") }) { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ConnectScreen(m) {} } } } }
        rule.waitForIdle()
        rule.onNodeWithText("Feeds").assertExists()
        rule.onAllNodesWithText("Follow a calendar").assertCountEquals(0)
    }

    @Test fun `following an outside calendar needs a name and a link`() {
        val b = ConnectFake()
        show(b)
        rule.waitForIdle()
        rule.onNodeWithText("Follow a calendar").performClick()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Name").performTextInput("School terms")
        rule.onNodeWithContentDescription("Link (https:// or webcal://)").performTextInput("webcal://school.example/terms.ics")
        rule.onNodeWithText("Follow calendar").performClick()
        rule.waitForIdle()
        assertEquals("follow School terms webcal://school.example/terms.ics []", b.log.last())
        rule.onNodeWithText("Now following School terms.").assertExists()
    }

    @Test fun `a followed calendar shows where it comes from and can be checked or stopped`() {
        val b = ConnectFake()
        val cal = cedarCalendars[0].copy(source = "ics", can = listOf("change_sharing"))
        var closed = 0
        val m = SourceModel({ b }, CoroutineScope(Dispatchers.Unconfined), "g1", cal, {})
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { SourceScreen(m) { closed++ } } } }
        rule.waitForIdle()
        rule.onNodeWithText("holidays.example").assertExists()
        rule.onNodeWithText("12, and 1 the file has that could not be carried over").assertExists()
        rule.onNodeWithText("Check now").performClick()
        rule.waitForIdle()
        assertEquals("refresh cal-1", b.log.last())
        rule.onNodeWithText("Stop following").performClick()
        rule.waitForIdle()
        assertEquals("unfollow cal-1", b.log.last())
        assertEquals(1, closed)
    }
}
