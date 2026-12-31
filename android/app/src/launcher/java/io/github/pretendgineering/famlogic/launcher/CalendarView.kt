package io.github.pretendgineering.famlogic.launcher

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.itemsIndexed
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.layout
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import java.text.DateFormat
import java.util.Calendar
import java.util.Date
import kotlinx.coroutines.delay

/** Calendar on the TV: the list, or the calendar (3 days, work week, week, month). */
@Composable
internal fun CalendarView(api: Api, look: Look, names: Map<String, String>, onBack: () -> Unit) {
    var mode by remember { mutableStateOf(CalMode.Week) }
    var anchor by remember { mutableLongStateOf(CalDays.day(System.currentTimeMillis())) }
    var picked by remember { mutableLongStateOf(anchor) }
    var events by remember { mutableStateOf(emptyList<CalOccurrence>()) }
    var openDay by remember { mutableStateOf<Long?>(null) }
    // Kept up to date while it's open, so new, moved and deleted events show within half a minute.
    LaunchedEffect(mode, anchor) {
        val days = CalDays.days(mode, anchor)
        var firstLoad = true
        while (true) {
            runCatching { api.events(days.first(), CalDays.addDays(days.last(), 1)).events }
                .onSuccess { events = it }.onFailure { if (firstLoad) events = emptyList() }
            firstLoad = false
            delay(30_000)
        }
    }
    val colors = CalColors(look.card, look.ink, look.soft, look.accent, look.onAccent)
    val first = remember { FocusRequester() }
    ViewFrame(Access.name("calendar"), look, onBack, start = first) {
        Column(Modifier.fillMaxSize()) {
            // The views, then the date and its arrows and Today, kept together: on a narrow
            // screen they move to a second line rather than squeezing Today to nothing.
            @OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
            androidx.compose.foundation.layout.FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                CalMode.entries.forEachIndexed { i, m ->
                    TvButton(m.label, look, if (m == mode) Modifier.focusRequester(first) else Modifier, selected = m == mode) { mode = m; anchor = CalDays.day(System.currentTimeMillis()); picked = anchor }
                }
                Spacer(Modifier.weight(1f))
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    TvButton("‹", look) { anchor = CalDays.step(mode, anchor, -1) }
                    Text(CalDays.title(mode, anchor), color = look.ink, fontSize = 17.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, softWrap = false)
                    TvButton("›", look) { anchor = CalDays.step(mode, anchor, 1) }
                    TvButton("Today", look) { anchor = CalDays.day(System.currentTimeMillis()); picked = anchor }
                }
            }
            Spacer(Modifier.height(12.dp))
            // Each day can be selected; OK opens it.
            val day: @Composable (Long) -> Modifier = { d ->
                Modifier.onFocusChanged { if (it.isFocused) picked = d }.tvFocus(look, Color.Transparent, 14.dp, grow = 1.02f).clickable(onClickLabel = "Open the day") { openDay = d }
            }
            when (mode) {
                CalMode.List -> {
                    val days = CalDays.days(CalMode.List, anchor).filter { CalDays.on(events, it).isNotEmpty() }
                    LazyColumn(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(10.dp), contentPadding = PaddingValues(6.dp)) {
                        if (days.isEmpty()) item { Empty("No events in the next month.", look) }
                        items(days) { d -> CalDayList(d, events, colors, Modifier.fillMaxWidth().then(day(d)).clip(RoundedCornerShape(14.dp)).background(look.card).padding(14.dp)) }
                    }
                }
                CalMode.Month -> if (LocalUpright.current) Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(14.dp)) {
                    CalMonthGrid(anchor, events, colors, picked, Modifier.weight(2.2f), dayModifier = day)
                    CalDayList(picked, events, colors, Modifier.weight(1f).fillMaxWidth().clip(RoundedCornerShape(18.dp)).background(look.card).padding(14.dp))
                } else Row(Modifier.fillMaxSize(), horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                    CalMonthGrid(anchor, events, colors, picked, Modifier.weight(2.2f), dayModifier = day)
                    CalDayList(picked, events, colors, Modifier.weight(1f).fillMaxHeight().clip(RoundedCornerShape(18.dp)).background(look.card).padding(14.dp))
                }
                // Day, 3 days, work week, week: a timeline, the waking hours fitted to the screen.
                else -> CalTimeline(mode, anchor, events, colors, fit = true, dayModifier = day)
            }
        }
    }
    openDay?.let { d -> CalDayTv(d, events, names, look) { openDay = null } }
}

/** One day's events, each one opening its details. */
@Composable
@OptIn(ExperimentalFoundationApi::class)
private fun CalDayTv(day: Long, events: List<CalOccurrence>, names: Map<String, String>, look: Look, onBack: () -> Unit) {
    val list = CalDays.on(events, day)
    var open by remember { mutableStateOf<CalOccurrence?>(null) }
    val first = remember { FocusRequester() }
    ViewFrame(DateFormat.getDateInstance(DateFormat.FULL).format(Date(day)), look, onBack, start = if (list.isNotEmpty()) first else null, bleed = true) {
        if (list.isEmpty()) { Empty("No events this day.", look); return@ViewFrame }
        CompositionLocalProvider(LocalBringIntoViewSpec provides CalmScroll) {
            LazyColumn(Modifier.widthIn(max = 900.dp).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(8.dp), contentPadding = PaddingValues(start = 6.dp, end = 6.dp, top = 6.dp, bottom = 28.dp)) {
                itemsIndexed(list) { i, o ->
                    var focused by remember { mutableStateOf(false) }
                    val c = calColor(o, look.accent)
                    Row(
                        (if (i == 0) Modifier.focusRequester(first) else Modifier).fillMaxWidth().tvFocus(look, look.card, 18.dp, grow = 1.015f, fill = true) { focused = it }
                            .clickable { open = o }.height(IntrinsicSize.Min),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Box(Modifier.width(8.dp).fillMaxHeight().background(c))
                        Column(Modifier.padding(horizontal = 18.dp, vertical = 12.dp).weight(1f)) {
                            Text(eventWhen(o), color = if (focused) look.onAccent.copy(alpha = .85f) else look.soft, fontSize = 14.sp)
                            Text(o.title, color = if (focused) look.onAccent else look.ink, fontSize = 20.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            val more = listOf(o.where, whoText(o.who, names), o.calendar).filter { it.isNotEmpty() }.joinToString(" · ")
                            if (more.isNotEmpty()) Text(more, color = if (focused) look.onAccent.copy(alpha = .85f) else look.soft, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                        Text("›", Modifier.padding(end = 18.dp), color = if (focused) look.onAccent else look.ink, fontSize = 26.sp)
                    }
                }
            }
        }
    }
    open?.let { o -> EventTv(o, names, look) { open = null } }
}

private fun eventWhen(o: CalOccurrence): String = when {
    o.allDay -> "All day"
    o.end > o.start -> Clock.time(o.start) + " – " + Clock.time(o.end)
    else -> Clock.time(o.start)
}

/** An event in full: when, where, who and its notes. */
@Composable
private fun EventTv(o: CalOccurrence, names: Map<String, String>, look: Look, onBack: () -> Unit) {
    TvSheet(o.title, look, onBack) { first ->
        item {
            Column(Modifier.focusRequester(first).focusable().fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                val c = calColor(o, look.accent)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(Modifier.size(14.dp).clip(CircleShape).background(c))
                    Text(DateFormat.getDateInstance(DateFormat.FULL).format(Date(o.start)) + " · " + eventWhen(o), Modifier.padding(start = 10.dp), color = look.ink, fontSize = 19.sp)
                }
                if (o.where.isNotEmpty()) SheetFact("Where", o.where, look)
                if (o.who.isNotEmpty()) SheetFact("Who", whoText(o.who, names).ifEmpty { "—" }, look)
                if (o.calendar.isNotEmpty()) SheetFact("Calendar", o.calendar, look)
                if (o.recurring) SheetFact("Repeats", "Yes", look)
                if (o.notes.isNotEmpty()) SheetFact("Notes", o.notes, look)
            }
        }
    }
}

@Composable
private fun SheetFact(label: String, text: String, look: Look) {
    Column {
        Text(label, color = look.accent, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
        Text(text, color = look.ink, fontSize = 18.sp, lineHeight = 24.sp)
    }
}
