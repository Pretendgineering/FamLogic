package org.famlogic.feature.calendar

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.semantics.role
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.ZoneId
import org.famlogic.core.api.models.CalendarInvitation
import org.famlogic.core.api.models.CalendarOccurrence
import org.famlogic.core.api.models.CalendarRsvpRequest
import org.famlogic.core.api.models.CreateCalendarRequest
import org.famlogic.core.calendar.CalDates
import org.famlogic.core.calendar.CalView
import org.famlogic.core.calendar.CalendarModel
import org.famlogic.core.calendar.BIRTHDAYS
import org.famlogic.core.calendar.CalendarState
import org.famlogic.core.calendar.EventTarget
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamTabs
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle
import org.famlogic.core.ui.NavItem

/** The four views, with the same plain icons idea as the web. */
val calendarViews = listOf(
    NavItem("month", "Month", listOf("M3 5h18v16H3zM3 10h18M8 3v4M16 3v4")),
    NavItem("week", "Week", listOf("M3 6h18M3 12h18M3 18h18")),
    NavItem("day", "Day", listOf("M6 3h12v18H6zM10 8h4")),
    NavItem("agenda", "Agenda", listOf("M4 6h16M4 12h16M4 18h10")),
)

private val palette = CreateCalendarRequest.Color.entries

/** The calendar: month, week, day and agenda views over the same occurrences, a switch for each calendar, and invitations. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun CalendarScreen(state: CalendarState, model: CalendarModel, groupName: String, today: () -> LocalDate = { LocalDate.now() }) {
    val may = org.famlogic.feature.shell.LocalMay.current
    state.sharing?.let { c ->
        val sm = model.sharingModel
        if (sm != null) { SharingScreen(sm, model::closeSharing); return }
    }
    state.source?.let { model.sourceModel?.let { sm -> SourceScreen(sm, model::closeSource); return } }
    if (state.connecting) model.connectModel?.let { cm -> ConnectScreen(cm, model::closeConnect); return }
    val target = state.editing
    if (target != null) {
        EventEditorScreen(model, target)
        return
    }
    val viewer = model.viewer
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        org.famlogic.core.ui.FamPageHead("Calendar", groupName)
        FamTabs(calendarViews, state.view.id, { id -> model.chooseView(CalView.of(id)) })
        // One compact row: back, the month's name, forward, Today and the calendars' settings. The month grid starts right below.
        var settings by rememberSaveable { mutableStateOf(false) }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(1)), itemVerticalAlignment = Alignment.CenterVertically) {
            RoundIcon("Previous", listOf("M15 5l-7 7 7 7")) { model.move(-1) }
            FamText(CalDates.title(state.view, state.anchor, model.firstDay), style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
            RoundIcon("Next", listOf("M9 5l7 7-7 7")) { model.move(1) }
            FamButton("Today", { model.goToday() }, kind = ButtonKind.Secondary)
            RoundIcon(if (settings) "Close calendar settings" else "Calendar settings", listOf("M5 12h.01M12 12h.01M19 12h.01")) { settings = !settings }
        }
        if (state.invitations.isNotEmpty()) Invitations(state.invitations, model, viewer)
        if (state.addable) {
            org.famlogic.core.ui.FamCornerAdd("Add event") {
                val day = if (state.view == CalView.Month || state.view == CalView.Agenda) today() else state.anchor
                model.edit(EventTarget(null, day))
            }
        }
        if (settings || state.addingCalendar) FamCard(title = "Calendars and settings") {
            if (state.calendars.isNotEmpty() || state.hasBirthdays) Layers(state, model)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                if (may("calendar", "create_personal")) FamButton(if (state.addingCalendar) "Cancel" else "New calendar", { model.showNewCalendar(!state.addingCalendar) }, kind = ButtonKind.Secondary)
                FamButton("Connect other calendars", model::openConnect, kind = ButtonKind.Secondary)
                if (state.view != CalView.Month) FamButton(if (state.showHints) "Hide heads-ups" else "Show heads-ups", model::toggleHints, kind = ButtonKind.Secondary)
                if (state.view == CalView.Day) FamButton(if (state.showRoutines) "Hide routines" else "Show routines", model::toggleRoutines, kind = ButtonKind.Secondary)
            }
        }
        if (state.addingCalendar) NewCalendar(state, model)
        if (state.error.isNotEmpty()) FamBanner(BannerKind.Error, state.error)
        when {
            state.loading -> FamSkeleton(lines = 4)
            state.calendars.isEmpty() -> FamText("No calendars yet. Make one first: events belong to a calendar, and its colour tells them apart.", color = Fam.colors.muted)
            state.view == CalView.Month -> MonthGrid(state, model, today())
            else -> DayList(state, model, today())
        }
    }
}

/** A small round button with an icon; its words are for screen readers. */
@Composable
private fun RoundIcon(label: String, icon: List<String>, onClick: () -> Unit) {
    val c = Fam.colors
    Box(
        Modifier.size(maxOf(Fam.sizes.controlMin, 48.dp))
            .background(c.accentSoft, CircleShape)
            .semantics { contentDescription = label; role = androidx.compose.ui.semantics.Role.Button }
            .clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { org.famlogic.core.ui.FamIcon(icon, size = 24.dp, color = c.secondary) }
}

@Composable
private fun Invitations(list: List<CalendarInvitation>, model: CalendarModel, viewer: ZoneId) {
    FamCard(title = "Invitations") {
        for (i in list) {
            Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamText(i.title, weight = FontWeight.Bold)
                FamText(
                    inviteWhen(i) + (if (i.required) " · needed" else ""),
                    style = FamTextStyle.Hint, color = Fam.colors.muted,
                )
                i.rsvpBy?.let { FamText(org.famlogic.core.calendar.answerByText(it), style = FamTextStyle.Hint, color = Fam.colors.muted) }
                @OptIn(ExperimentalLayoutApi::class)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Attending", { model.answer(i.eventId, CalendarRsvpRequest.Response.attending) })
                    FamButton("Maybe", { model.answer(i.eventId, CalendarRsvpRequest.Response.maybe) }, kind = ButtonKind.Secondary)
                    FamButton("Not attending", { model.answer(i.eventId, CalendarRsvpRequest.Response.not_attending) }, kind = ButtonKind.Secondary)
                }
            }
        }
    }
}

@Composable
private fun Layers(state: CalendarState, model: CalendarModel) {
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        FamText("Calendars", weight = FontWeight.SemiBold)
        for (c in state.calendars) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamCheckbox(c.id !in state.hidden, { model.toggleLayer(c.id) }, label = "Show ${c.name}")
                Dot(c.color.value, 14)
                FamText(c.name + if (c.`private`) " (only me)" else "", modifier = Modifier.weight(1f))
                if (c.source == "ics") FamButton("Details", { model.openSource(c) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Details for ${c.name}" })
                if (c.can.contains("change_sharing") && (!c.readOnly || c.source == "ics")) {
                    FamButton("Sharing", { model.openSharing(c) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Sharing for ${c.name}" })
                }
            }
        }
        if (state.hasBirthdays) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamCheckbox(BIRTHDAYS !in state.hidden, { model.toggleLayer(BIRTHDAYS) }, label = "Show Birthdays")
                Dot("pink", 14)
                FamText("Birthdays", modifier = Modifier.weight(1f))
            }
        }
    }
}

@Composable
internal fun Dot(color: String, size: Int) {
    Box(Modifier.size(size.dp).background(Fam.eventColor(color), CircleShape))
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun NewCalendar(state: CalendarState, model: CalendarModel) {
    var name by rememberSaveable { mutableStateOf("") }
    var color by rememberSaveable { mutableStateOf(CreateCalendarRequest.Color.blue.value) }
    var shared by rememberSaveable { mutableStateOf(false) }
    val may = org.famlogic.feature.shell.LocalMay.current
    val canShare = may("calendar", "create_shared")
    FamCard(title = "New calendar") {
        FamField("Calendar name", name, { name = it })
        FamText("Colour", weight = FontWeight.SemiBold)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (c in palette) Swatch(c.value, c.value == color) { color = c.value }
        }
        if (canShare) Row(verticalAlignment = Alignment.CenterVertically) {
            FamSwitch(shared, { shared = it }, label = "Share with everyone in the group")
            FamText("Share with everyone in the group", modifier = Modifier.weight(1f))
        }
        FamText(
            if (shared && canShare) "Everyone can see it and add events." else "Only you can see it. Share one event from it, or the whole calendar later.",
            style = FamTextStyle.Hint, color = Fam.colors.muted,
        )
        FamButton("Create calendar", { model.addCalendar(name, palette.first { it.value == color }, shared && canShare) }, enabled = name.isNotBlank(), busy = state.busy)
    }
}

@Composable
private fun Swatch(color: String, selected: Boolean, onClick: () -> Unit) {
    val c = Fam.colors
    Box(
        Modifier
            .defaultMinSize(Fam.sizes.controlMin, Fam.sizes.controlMin)
            .semantics { contentDescription = if (selected) "$color, chosen" else color }
            .clickable(role = Role.RadioButton, interactionSource = remember { MutableInteractionSource() }, indication = null, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            Modifier.size(32.dp).background(Fam.eventColor(color), CircleShape)
                .then(if (selected) Modifier.border(3.dp, c.text, CircleShape) else Modifier),
        )
    }
}

private fun when_(o: CalendarOccurrence, viewer: ZoneId) = if (o.allDay) "All day" else CalDates.time(o.start, viewer)

@Composable
private fun MonthGrid(state: CalendarState, model: CalendarModel, today: LocalDate) {
    val c = Fam.colors
    val days = CalDates.byDay(state.visible, model.viewer)
    val wide = LocalConfiguration.current.screenWidthDp >= 600
    val grid = CalDates.monthGrid(state.anchor, model.firstDay)
    Column(Modifier.fillMaxWidth().semantics { contentDescription = CalDates.title(CalView.Month, state.anchor, model.firstDay) }) {
        Row(Modifier.fillMaxWidth()) {
            for (d in CalDates.weekDays(state.anchor, model.firstDay)) {
                FamText(CalDates.shortDay(d), style = FamTextStyle.Hint, color = c.muted, textAlign = TextAlign.Center, modifier = Modifier.weight(1f))
            }
        }
        for (week in grid.chunked(7)) {
            Row(Modifier.fillMaxWidth()) {
                for (cell in week) {
                    val list = days[cell.day].orEmpty()
                    val isToday = cell.day == today
                    val shape = RoundedCornerShape(Fam.radius("badge"))
                    Column(
                        Modifier
                            .weight(1f)
                            .padding(1.dp)
                            .defaultMinSize(minHeight = if (wide) 84.dp else Fam.sizes.controlMin + 12.dp)
                            .then(if (isToday) Modifier.background(c.accentSoft, shape).border(2.dp, c.accent, shape) else Modifier.border(1.dp, c.line, shape))
                            .semantics {
                                contentDescription = CalDates.dayLabel(cell.day) + (if (isToday) ", today" else "") +
                                    (if (list.isEmpty()) "" else ", ${list.size} event${if (list.size == 1) "" else "s"}")
                            }
                            .clickable(role = Role.Button, interactionSource = remember { MutableInteractionSource() }, indication = null) { model.openDay(cell.day) }
                            .padding(Fam.space(1)),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(2.dp),
                    ) {
                        FamText(
                            cell.day.dayOfMonth.toString(),
                            color = if (cell.inMonth) c.text else c.muted,
                            weight = if (isToday) FontWeight.Bold else null,
                        )
                        if (wide) {
                            for (o in list.take(3)) {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(3.dp)) {
                                    Dot(state.colorOf[o.calendarId] ?: "gray", 8)
                                    FamText(o.title, style = FamTextStyle.Hint, maxLines = 1)
                                }
                            }
                            if (list.size > 3) FamText("+${list.size - 3} more", style = FamTextStyle.Hint, color = c.muted)
                        } else if (list.isNotEmpty()) {
                            Row(horizontalArrangement = Arrangement.spacedBy(2.dp), verticalAlignment = Alignment.CenterVertically) {
                                for (o in list.take(3)) Dot(state.colorOf[o.calendarId] ?: "gray", 7)
                            }
                        }
                    }
                }
            }
        }
        FamText("Tap a day to see what is on it.", style = FamTextStyle.Hint, color = c.muted, modifier = Modifier.padding(top = Fam.space(2)))
    }
}

@Composable
private fun DayList(state: CalendarState, model: CalendarModel, today: LocalDate) {
    val c = Fam.colors
    val days = CalDates.byDay(state.visible, model.viewer)
    val (first, after) = CalDates.range(state.view, state.anchor, model.firstDay)
    val shown = generateSequence(first) { it.plusDays(1) }.takeWhile { it.isBefore(after) }
        .filter { state.view != CalView.Agenda || days[it].orEmpty().isNotEmpty() }.toList()
    if (shown.isEmpty()) FamText("Nothing coming up in the next month.", color = c.muted)
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(4))) {
        for (d in shown) {
            Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamText(CalDates.dayLabel(d) + if (d == today) " · today" else "", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
                val list = days[d].orEmpty()
                if (list.isEmpty()) FamText("Nothing planned.", color = c.muted)
                for (o in list) EventRow(o, state, model) { model.edit(EventTarget(o, d)) }
                val advice = if (state.showHints) org.famlogic.core.calendar.CalendarHintWords.on(state.hints, d, model.viewer) else emptyList()
                if (advice.isNotEmpty()) {
                    FamText("Heads-up", style = FamTextStyle.Hint, color = c.muted, modifier = Modifier.semantics { heading() })
                    for (h in advice) FamText("! " + org.famlogic.core.calendar.CalendarHintWords.text(h, model::nameOf, model.mine))
                }
                if (state.view == CalView.Day && state.showRoutines) {
                    FamText("Routines", style = FamTextStyle.Hint, color = c.muted, modifier = Modifier.semantics { heading() })
                    if (state.routines.isEmpty()) FamText("No routines are due on this day.", color = c.muted)
                    for (r in state.routines) {
                        val who = r.members.joinToString(", ") { model.nameOf(it) }
                        FamText(CalDates.time(r.start, model.viewer) + "  " + (if (r.emoji.isNotEmpty()) r.emoji + " " else "") + r.title + if (who.isNotEmpty()) " ($who)" else "")
                    }
                }
            }
        }
    }
}

@Composable
private fun EventRow(o: CalendarOccurrence, state: CalendarState, model: CalendarModel, onClick: () -> Unit) {
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("card"))
    Row(
        Modifier
            .fillMaxWidth()
            .defaultMinSize(minHeight = Fam.sizes.controlMin)
            .background(c.surface, shape)
            .border(1.dp, c.line, shape)
            .semantics { contentDescription = "${o.title}, ${when_(o, model.viewer)}" + if (o.location.isNotEmpty()) ", ${o.location}" else "" }
            .clickable(enabled = o.derived != true, role = Role.Button, interactionSource = remember { MutableInteractionSource() }, indication = null, onClick = onClick)
            .padding(Fam.space(3)),
        horizontalArrangement = Arrangement.spacedBy(Fam.space(3)),
    ) {
        Box(Modifier.width(6.dp).height(40.dp).background(Fam.eventColor(state.colorOf[o.calendarId] ?: "gray"), RoundedCornerShape(3.dp)))
        FamText(when_(o, model.viewer), color = c.muted, modifier = Modifier.width(76.dp))
        Column(Modifier.weight(1f)) {
            FamText(o.title, weight = FontWeight.Bold)
            if (o.location.isNotEmpty()) FamText(o.location, style = FamTextStyle.Hint, color = c.muted)
            if (o.recurring) FamText("Repeats" + if (o.moved) " · this date changed" else "", style = FamTextStyle.Hint, color = c.muted)
        }
    }
}

/** "Wednesday 23 December, 9:00 AM": the invitation's own wall-clock time, as the organiser wrote it. */
private fun inviteWhen(i: CalendarInvitation): String {
    val day = runCatching { LocalDate.parse(i.start.take(10)) }.getOrNull() ?: return i.start
    if (i.allDay) return CalDates.dayLabel(day)
    val time = runCatching { java.time.LocalTime.parse(i.start.drop(11).take(5)) }.getOrNull() ?: return CalDates.dayLabel(day)
    return CalDates.dayLabel(day) + ", " + java.time.format.DateTimeFormatter.ofLocalizedTime(java.time.format.FormatStyle.SHORT).format(time)
}
