package org.famlogic.feature.calendar

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.calendar.ConnectModel
import org.famlogic.core.calendar.ConnectPage
import org.famlogic.core.calendar.SourceModel
import org.famlogic.core.tasks.TaskTime
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle
import org.famlogic.feature.people.rememberCopy

/** Connect other calendars: apps, private feeds, and outside calendars followed by link. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ConnectScreen(model: ConnectModel, onClose: () -> Unit) {
    val s by model.state.collectAsState()
    val may = org.famlogic.feature.shell.LocalMay.current
    val c = Fam.colors
    val copy = rememberCopy()
    FamCard(title = "Connect other calendars") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.done.isNotEmpty()) FamBanner(BannerKind.Success, s.done)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (p in ConnectPage.entries.filter { it != ConnectPage.Follow || may("calendar", "create_personal") }) FamButton(p.label, { model.page(p) }, kind = if (s.page == p) ButtonKind.Primary else ButtonKind.Secondary)
        }
        when (s.page) {
            ConnectPage.Apps -> {
                FamText("Connect a calendar app so it can read and change your calendars, with what you can see and do in FamLogic and nothing more. Each app gets its own app password, which opens calendars only. Stop one here at any time.", style = FamTextStyle.Hint, color = c.muted)
                s.freshApp?.let { f ->
                    FamBanner(BannerKind.Success, "${f.name}: put these in the app now. The password is not shown again.")
                    FamText("Server address", style = FamTextStyle.Hint, color = c.muted)
                    FamText(f.address)
                    FamText("Username", style = FamTextStyle.Hint, color = c.muted)
                    FamText(f.username)
                    FamText("App password", style = FamTextStyle.Hint, color = c.muted)
                    FamText(f.secret)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                        FamButton("Copy address", { copy(f.address) }, kind = ButtonKind.Secondary)
                        FamButton("Copy password", { copy(f.secret) }, kind = ButtonKind.Secondary)
                        FamButton("Done", model::dismissFresh, kind = ButtonKind.Secondary)
                    }
                }
                FamField("Name the app, for example Phone calendar", s.name, model::name)
                FamButton("Make an app password", model::makeApp, enabled = s.name.isNotBlank() && !s.busy)
                if (s.loading) FamSkeleton(lines = 2)
                for (a in s.apps) {
                    FamText(a.name, weight = FontWeight.SemiBold)
                    FamText(ConnectModel.when_(a.lastUsedAt), style = FamTextStyle.Hint, color = c.muted)
                    FamButton("Stop", { model.stopApp(a) }, kind = ButtonKind.Danger, modifier = Modifier.semantics { contentDescription = "Stop ${a.name}" })
                }
            }
            ConnectPage.Feeds -> {
                FamText("A feed is a private address another calendar app can subscribe to. It shows what you can see in FamLogic and changes nothing. Anyone with the address sees your events, so keep it private.", style = FamTextStyle.Hint, color = c.muted)
                s.freshFeed?.let { f ->
                    FamBanner(BannerKind.Success, "${f.name}: copy this address now. It is not shown again.")
                    FamText(f.url)
                    Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                        FamButton("Copy address", { copy(f.url) })
                        FamButton("Done", model::dismissFresh, kind = ButtonKind.Secondary)
                    }
                }
                FamField("Name it, for example the app it is for", s.name, model::name)
                FamText("What it shows")
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Everything I can see", { model.which("") }, kind = if (s.which.isEmpty()) ButtonKind.Primary else ButtonKind.Secondary)
                    for (cal in s.calendars) FamButton(cal.name, { model.which(cal.id) }, kind = if (s.which == cal.id) ButtonKind.Primary else ButtonKind.Secondary)
                }
                FamButton("Make a feed", model::makeFeed, enabled = s.name.isNotBlank() && !s.busy)
                for (f in s.feeds) {
                    FamText(f.name, weight = FontWeight.SemiBold)
                    FamText((s.calendars.firstOrNull { it.id == f.calendarId }?.name ?: if (f.calendarId.isEmpty()) "everything" else "a calendar") + if (f.lastUsedAt == null) " \u00B7 never used" else "", style = FamTextStyle.Hint, color = c.muted)
                    FamButton("Stop", { model.stopFeed(f) }, kind = ButtonKind.Danger, modifier = Modifier.semantics { contentDescription = "Stop ${f.name}" })
                }
            }
            ConnectPage.Follow -> {
                FamText("Paste the link to a calendar file (an https:// or webcal:// address). FamLogic checks it about every three hours and keeps the last good copy if it goes away. You can show it to other people under Sharing.", style = FamTextStyle.Hint, color = c.muted)
                FamField("Name", s.name, model::name)
                FamField("Link (https:// or webcal://)", s.url, model::url)
                FamField("Time zone, only if the file gives none (such as Europe/London)", s.zone, model::zone)
                FamButton("Follow calendar", model::follow, enabled = s.name.isNotBlank() && s.url.isNotBlank() && !s.busy)
            }
        }
        FamButton("Close", onClose, kind = ButtonKind.Secondary)
    }
}

/** How an outside calendar is doing, with a way to check now or stop following. */
@Composable
fun SourceScreen(model: SourceModel, onClose: () -> Unit) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    FamCard(title = s.calendar.name) {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        val i = s.info
        if (i == null && s.error.isEmpty()) FamSkeleton(lines = 3)
        if (i != null) {
            FamText("From", style = FamTextStyle.Hint, color = c.muted)
            FamText(i.host)
            i.url?.let { FamText("Link", style = FamTextStyle.Hint, color = c.muted); FamText(it) }
            FamText("Last checked", style = FamTextStyle.Hint, color = c.muted)
            FamText(i.lastCheckedAt?.let { TaskTime.show(it.toString()) } ?: "not yet")
            FamText("Last worked", style = FamTextStyle.Hint, color = c.muted)
            FamText(i.lastOkAt?.let { TaskTime.show(it.toString()) } ?: "not yet")
            FamText("Events", style = FamTextStyle.Hint, color = c.muted)
            FamText("${i.events}" + if (i.skipped > 0) ", and ${i.skipped} the file has that could not be carried over" else "")
            if (i.lastError.isNotEmpty()) FamBanner(BannerKind.Warn, i.lastError)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            if (model.canManage) FamButton("Check now", model::checkNow, enabled = !s.busy)
            if (model.canManage) FamButton("Stop following", { model.stop(onClose) }, kind = ButtonKind.Danger, enabled = !s.busy)
            FamButton("Close", onClose, kind = ButtonKind.Secondary)
        }
    }
}
