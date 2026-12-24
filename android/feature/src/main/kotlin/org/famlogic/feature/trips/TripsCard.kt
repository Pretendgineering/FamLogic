package org.famlogic.feature.trips

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import org.famlogic.core.api.models.Trip
import org.famlogic.core.api.models.TripBooking
import org.famlogic.core.api.models.TripStop
import org.famlogic.core.api.models.TaskAudience
import org.famlogic.core.trips.BookingEditing
import org.famlogic.core.trips.BookingKind
import org.famlogic.core.trips.Itinerary
import org.famlogic.core.trips.StopEditing
import org.famlogic.core.trips.StopKind
import org.famlogic.core.trips.TripEditing
import org.famlogic.core.trips.TripWords
import org.famlogic.core.trips.TripsModel
import org.famlogic.core.trips.TripsState
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * Trips: plan a trip before it happens. The list shows the trips this person may see and a trip opens on its itinerary. A new trip is
 * visible only to its maker and the travelers picked; sharing it with the whole group is a separate, confirmed step. A stop moves by
 * pressing, holding and dragging it (a short hold first, so a swipe still scrolls) or with the accessibility actions.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TripsCard(model: TripsModel, polls: org.famlogic.core.polls.PollsModel? = null) {
    val s by model.state.collectAsState()
    FamCard(title = s.open?.name ?: "Trips") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        val open = s.open
        when {
            !s.loaded -> FamSkeleton(lines = 3)
            s.editing != null -> TripForm(model, s, s.editing!!)
            s.stopEditing != null -> StopForm(model, s, s.stopEditing!!)
            s.bookingEditing != null -> BookingForm(model, s, s.bookingEditing!!)
            s.confirmShare -> Confirm("Share with everyone", TripWords.SHARE_ABOUT, "Share with everyone", { model.share(true) }, model::cancelConfirm)
            s.confirmRemove -> Confirm("Remove this trip", TripWords.REMOVE_ABOUT, "Remove trip", model::removeTrip, model::cancelConfirm)
            open != null -> TripView(model, s, open, polls)
            else -> TripList(model, s)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TripList(model: TripsModel, s: TripsState) {
    val c = Fam.colors
    // Planning a trip needs the Trips rule's create_shared; the server refuses it otherwise.
    val canPlan = org.famlogic.feature.shell.LocalMay.current("trips", "create_shared")
    if (s.trips.isEmpty()) FamText(if (canPlan) TripWords.EMPTY else TripWords.EMPTY_PLAIN, color = c.muted)
    if (canPlan) FamButton("Plan a trip", { model.startTrip(null) }, busy = s.busy, enabled = !s.busy)
    for (t in s.trips) {
        Column(Modifier.fillMaxWidth().border(BorderStroke(1.dp, c.line), RoundedCornerShape(Fam.radius("tile"))).clickable(role = Role.Button, onClickLabel = "Open ${t.name}") { model.show(t) }.padding(Fam.space(3))) {
            FamText(t.name, weight = FontWeight.SemiBold)
            FamText((if (t.destination.isNotEmpty()) "${t.destination}. " else "") + TripWords.span(t), style = FamTextStyle.Hint, color = c.muted)
            FamText(if (t.audience.kind == TaskAudience.Kind.everyone) "Whole group" else "Only the people on it", style = FamTextStyle.Hint, color = c.muted)
        }
    }
}

@Composable
private fun Confirm(title: String, about: String, yes: String, onYes: () -> Unit, onCancel: () -> Unit) {
    FamText(title, weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText(about)
    FlowRowOf { FamButton(yes, onYes); FamButton("Cancel", onCancel, kind = ButtonKind.Secondary) }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun FlowRowOf(content: @Composable () -> Unit) =
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) { content() }

@Composable
private fun TripForm(model: TripsModel, s: TripsState, e: TripEditing) {
    val f = e.form
    val c = Fam.colors
    FamText(if (e.existing == null) "Plan a trip" else "Trip details", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamField("Name", f.name, { model.editTrip(f.copy(name = it.take(120))) })
    FamField("Where to", f.destination, { model.editTrip(f.copy(destination = it.take(120))) })
    FamDateTimeField("First day", f.start, { model.editTrip(f.copy(start = it)) }, dateOnly = true)
    FamDateTimeField("Last day", f.end, { model.editTrip(f.copy(end = it)) }, dateOnly = true)
    FamField("Notes", f.notes, { model.editTrip(f.copy(notes = it.take(4000))) }, singleLine = false)
    FamText("Who is going from this group", weight = FontWeight.SemiBold)
    for (m in s.members.filter { !it.suspended }) {
        org.famlogic.core.ui.FamCheckLine(m.membershipId in f.travelers, { model.toggleTraveler(m.membershipId, it) }, "Going: ${m.displayName}", text = m.displayName)
    }
    FamText(TripWords.TRAVELERS_ABOUT, style = FamTextStyle.Hint, color = c.muted)
    FamField("Others going (names, separated by commas)", f.guests, { model.editTrip(f.copy(guests = it)) })
    FlowRowOf {
        FamButton("Save", model::saveTrip, enabled = model.canSaveTrip(f))
        FamButton("Cancel", model::cancelTrip, kind = ButtonKind.Secondary)
    }
}

@Composable
private fun StopForm(model: TripsModel, s: TripsState, e: StopEditing) {
    val f = e.form
    val open = s.open
    FamText(if (e.existing == null) "Add a stop" else "Change this stop", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText("What kind", weight = FontWeight.SemiBold)
    for (k in StopKind.values()) FamChoice(k.label, f.kind == k, { model.editStop(f.copy(kind = k)) })
    FamField("Title", f.title, { model.editStop(f.copy(title = it.take(120))) })
    FamText("Day", weight = FontWeight.SemiBold)
    FamChoice(TripWords.NO_DAY, f.day.isEmpty(), { model.editStop(f.copy(day = "")) })
    val days = Itinerary.tripDays(open?.start.orEmpty(), open?.end.orEmpty()).let { if (f.day.isNotEmpty() && f.day !in it) it + f.day else it }
    for (d in days) FamChoice(TripWords.day(d), f.day == d, { model.editStop(f.copy(day = d)) })
    if (f.day.isNotEmpty()) {
        FamField("From (24-hour, like 09:30)", f.start, { model.editStop(f.copy(start = it.take(5))) })
        FamField("Until (24-hour, like 11:00)", f.end, { model.editStop(f.copy(end = it.take(5))) })
    }
    FamField("Place", f.place, { model.editStop(f.copy(place = it.take(120))) })
    FamField("Notes", f.notes, { model.editStop(f.copy(notes = it.take(2000))) }, singleLine = false)
    FlowRowOf {
        FamButton("Save", model::saveStop, enabled = model.canSaveStop(f))
        e.existing?.let { x -> FamButton("Remove", { model.removeStop(x) }, kind = ButtonKind.Secondary) }
        FamButton("Cancel", model::cancelStop, kind = ButtonKind.Secondary)
    }
}

@Composable
private fun BookingForm(model: TripsModel, s: TripsState, e: BookingEditing) {
    val f = e.form
    FamText(if (e.existing == null) "Add a booking" else "Change this booking", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText("What kind", weight = FontWeight.SemiBold)
    for (k in BookingKind.values()) FamChoice(k.label, f.kind == k, { model.editBooking(f.copy(kind = k)) })
    FamField("Title", f.title, { model.editBooking(f.copy(title = it.take(120))) })
    FamField("Company", f.provider, { model.editBooking(f.copy(provider = it.take(120))) })
    FamField("Confirmation number", f.reference, { model.editBooking(f.copy(reference = it.take(120))) })
    FamText("Goes with this stop", weight = FontWeight.SemiBold)
    FamChoice("None", f.stop.isEmpty(), { model.editBooking(f.copy(stop = "")) })
    for (st in s.stops) FamChoice(st.title, f.stop == st.id, { model.editBooking(f.copy(stop = st.id)) })
    FamField("Notes", f.notes, { model.editBooking(f.copy(notes = it.take(2000))) }, singleLine = false)
    FlowRowOf {
        FamButton("Save", model::saveBooking, enabled = model.canSaveBooking(f))
        e.existing?.let { x -> FamButton("Remove", { model.removeBooking(x) }, kind = ButtonKind.Secondary) }
        FamButton("Cancel", model::cancelBooking, kind = ButtonKind.Secondary)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TripView(model: TripsModel, s: TripsState, t: Trip, polls: org.famlogic.core.polls.PollsModel?) {
    val c = Fam.colors
    val mine = model.mine(t)
    FamText((if (t.destination.isNotEmpty()) "${t.destination}. " else "") + TripWords.span(t), style = FamTextStyle.Hint, color = c.muted)
    FamText(model.who(t), style = FamTextStyle.Hint, color = c.muted)
    if (t.notes.isNotEmpty()) FamText(t.notes)
    FlowRowOf {
        FamButton("All trips", model::back, kind = ButtonKind.Secondary)
        FamButton("Add a stop", { model.startStop(null) })
        FamButton("Change trip details", { model.startTrip(t) }, kind = ButtonKind.Secondary)
        if (t.audience.kind == TaskAudience.Kind.everyone) FamButton("Limit to the travelers", { model.share(false) }, kind = ButtonKind.Secondary)
        else FamButton("Share with everyone", model::askShare, kind = ButtonKind.Secondary)
        FamButton("Remove trip", model::askRemove, kind = ButtonKind.Secondary)
    }

    FamText("Packing lists", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    if (s.packing.isEmpty()) FamText(TripWords.NO_PACKING, style = FamTextStyle.Hint, color = c.muted)
    for (p in s.packing) FamText("${p.title}. Find it under Tasks, then Checklists.", style = FamTextStyle.Hint, color = c.muted)
    if (s.templates.isEmpty()) FamText(TripWords.NO_TEMPLATES, style = FamTextStyle.Hint, color = c.muted)
    else {
        FamText("Start from a template", weight = FontWeight.SemiBold)
        for (x in s.templates) FamChoice(x.name, s.packTemplate == x.id, { model.pickTemplate(x.id) })
        FamText("Who is it for (none means just you)", weight = FontWeight.SemiBold)
        for (id in model.people(t)) {
            org.famlogic.core.ui.FamCheckLine(id in s.packFor, { model.togglePackFor(id, it) }, "Packing for: ${model.named(id)}", text = model.named(id))
        }
        FamButton("Make the list", model::startPacking, enabled = s.packTemplate.isNotEmpty() && !s.busy)
    }

    FamText("Calendar", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    if (t.calendar != null) {
        FamText(TripWords.CALENDAR_ON, style = FamTextStyle.Hint, color = c.muted)
        FamButton("Take off the calendar", model::takeOffCalendar, kind = ButtonKind.Secondary, enabled = !s.busy)
    } else if (t.start.isEmpty()) {
        FamText("Give the trip its dates to put it on the calendar.", style = FamTextStyle.Hint, color = c.muted)
    } else {
        for (cal in s.calendars) FamChoice(cal.name, s.calChoice == cal.id, { model.pickCalendar(cal.id) })
        FamText(TripWords.CALENDAR_ABOUT, style = FamTextStyle.Hint, color = c.muted)
        FamButton("Put on the calendar", model::putOnCalendar, enabled = s.calChoice.isNotEmpty() && !s.busy)
    }

    if (polls != null) {
        FamText("Votes", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        FamText("Ask the ${if (t.audience.kind == TaskAudience.Kind.everyone) "group" else "travelers"} to choose, for example where to go. Only the people who can see the trip can see or answer a vote.", style = FamTextStyle.Hint, color = c.muted)
        LaunchedEffect(t.id) { polls.open(model.groupId.orEmpty(), t.id) }
        org.famlogic.feature.polls.PollsBlock(polls, s.members.associate { it.membershipId to it.displayName })
    }

    FamText("Bookings", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText(TripWords.bookingBlurb(mine, model.named(t.owner)), style = FamTextStyle.Hint, color = c.muted)
    if (s.bookings.isEmpty()) FamText("No bookings you can see.", style = FamTextStyle.Hint, color = c.muted)
    for (b in s.bookings) BookingRow(model, b)
    FamButton("Add a booking", { model.startBooking(null) }, kind = ButtonKind.Secondary)
    if (mine) {
        FamText("Who else can read the bookings", weight = FontWeight.SemiBold)
        val travelers = t.travelers.filter { it != t.owner }
        if (travelers.isEmpty()) FamText("Add travelers to the trip to choose readers.", style = FamTextStyle.Hint, color = c.muted)
        for (id in travelers) {
            org.famlogic.core.ui.FamCheckLine(id in t.bookingReaders.orEmpty(), { model.toggleReader(id) }, "May read bookings: ${model.named(id)}", text = model.named(id))
        }
    }

    Days(model, s, t)
}

@Composable
private fun BookingRow(model: TripsModel, b: TripBooking) {
    val c = Fam.colors
    Column(Modifier.fillMaxWidth().border(BorderStroke(1.dp, c.line), RoundedCornerShape(Fam.radius("field"))).clickable(role = Role.Button, onClickLabel = "Change ${b.title}") { model.startBooking(b) }.padding(Fam.space(3))) {
        FamText(BookingKind.valueOf(b.kind.name).label, style = FamTextStyle.Hint, color = c.muted)
        FamText(b.title, weight = FontWeight.SemiBold)
        if (b.provider.isNotEmpty()) FamText(b.provider, style = FamTextStyle.Hint, color = c.muted)
        if (b.reference.isNotEmpty()) FamText("Reference ${b.reference}", style = FamTextStyle.Hint, color = c.muted)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Days(model: TripsModel, s: TripsState, t: Trip) {
    val c = Fam.colors
    val bounds = remember { mutableStateMapOf<String, Rect>() }
    var dragging by remember { mutableStateOf("") }
    var over by remember { mutableStateOf("") }
    for (g in Itinerary.shown(s.stops, t.start, t.end)) {
        val key = "day|${g.day}"
        Column(
            Modifier
                .fillMaxWidth()
                .onGloballyPositioned { bounds[key] = it.boundsInRoot() }
                .border(BorderStroke(if (over == key) 3.dp else 1.dp, if (over == key) c.text else c.line), RoundedCornerShape(Fam.radius("tile")))
                .padding(Fam.space(2)),
            verticalArrangement = Arrangement.spacedBy(Fam.space(2)),
        ) {
            FamText(TripWords.day(g.day), weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            if (g.stops.isEmpty()) FamText("Nothing planned.", style = FamTextStyle.Hint, color = c.muted)
            for (st in g.stops) StopChip(model, st, dragging == st.id, over == "stop|${st.id}", bounds,
                onStart = { dragging = st.id }, onOver = { over = it }, onEnd = { target ->
                    dragging = ""; over = ""
                    if (target != null) {
                        val v = target.substringAfter('|')
                        if (target.startsWith("stop|")) s.stops.firstOrNull { it.id == v }?.takeIf { it.id != st.id }?.let { model.moveTo(st.id, it.day, it.id) }
                        else model.moveTo(st.id, v)
                    }
                })
            FamButton("Add a stop" + if (g.day.isNotEmpty()) " on this day" else "", { model.startStop(null, g.day) }, kind = ButtonKind.Secondary)
        }
    }
}

@Composable
private fun StopChip(
    model: TripsModel,
    st: TripStop,
    lifted: Boolean,
    hot: Boolean,
    bounds: MutableMap<String, Rect>,
    onStart: () -> Unit,
    onOver: (String) -> Unit,
    onEnd: (String?) -> Unit,
) {
    val c = Fam.colors
    var origin by remember { mutableStateOf(Offset.Zero) }
    var pos by remember { mutableStateOf(Offset.Zero) }
    var target by remember { mutableStateOf<String?>(null) }
    val line = TripWords.stopLine(st)
    Column(
        Modifier
            .fillMaxWidth()
            .onGloballyPositioned { origin = it.positionInRoot(); bounds["stop|${st.id}"] = it.boundsInRoot() }
            .border(BorderStroke(if (hot) 3.dp else 2.dp, c.text), RoundedCornerShape(Fam.radius("field")))
            .clickable(role = Role.Button, onClickLabel = "Change ${st.title}") { model.startStop(st) }
            .pointerInput(st.id, st.day, st.position) {
                detectDragGesturesAfterLongPress(
                    onDragStart = { off -> pos = origin + off; target = null; onStart() },
                    onDrag = { change, delta ->
                        change.consume()
                        pos += delta
                        // A stop under the finger wins over the day it sits in.
                        val hit = { k: String -> bounds[k]?.let { r -> pos.x in r.left..r.right && pos.y in r.top..r.bottom } == true }
                        target = bounds.keys.firstOrNull { it.startsWith("stop|") && hit(it) } ?: bounds.keys.firstOrNull { it.startsWith("day|") && hit(it) }
                        onOver(target.orEmpty())
                    },
                    onDragEnd = { onEnd(target) },
                    onDragCancel = { onEnd(null) },
                )
            }
            .semantics {
                contentDescription = line
                customActions = listOf(
                    CustomAccessibilityAction("Move ${st.title} earlier") { model.nudge(st.id, true); true },
                    CustomAccessibilityAction("Move ${st.title} later") { model.nudge(st.id, false); true },
                )
            }
            .padding(horizontal = Fam.space(3), vertical = Fam.space(2)),
    ) {
        FamText(line, color = if (lifted) c.muted else c.text)
    }
}
