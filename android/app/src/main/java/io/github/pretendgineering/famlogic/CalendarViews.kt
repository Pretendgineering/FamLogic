package io.github.pretendgineering.famlogic

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.text.DateFormat
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale

/**
 * Calendar views shared by the phone app and the TV: 3 days, the work week, the
 * week (days side by side, each day's events as colored chips) and the month (a
 * grid with a colored mark per event). Each event's color is its outside
 * calendar's, or its person's; otherwise the accent.
 */
enum class CalMode(val label: String) { List("List"), Day("Day"), Three("3 days"), WorkWeek("Work week"), Week("Week"), Month("Month") }

/** The colors a calendar view draws with (each app passes its own). */
data class CalColors(val card: Color, val ink: Color, val soft: Color, val accent: Color, val onAccent: Color = Color.White)

object CalDays {
    private fun cal(t: Long) = Calendar.getInstance().apply { timeInMillis = t; set(Calendar.HOUR_OF_DAY, 0); set(Calendar.MINUTE, 0); set(Calendar.SECOND, 0); set(Calendar.MILLISECOND, 0) }
    fun day(t: Long): Long = cal(t).timeInMillis
    fun addDays(t: Long, n: Int): Long = cal(t).apply { add(Calendar.DAY_OF_YEAR, n) }.timeInMillis
    fun addMonths(t: Long, n: Int): Long = cal(t).apply { set(Calendar.DAY_OF_MONTH, 1); add(Calendar.MONTH, n) }.timeInMillis
    /** The family's choice of the day a week starts on (Calendar.MONDAY or SUNDAY), or 0 for this phone's own habit. */
    private var firstDay = 0
    fun setWeekStart(v: String) { firstDay = when (v) { "mon" -> Calendar.MONDAY; "sun" -> Calendar.SUNDAY; else -> 0 } }
    private fun weekStart(t: Long): Long {
        val c = cal(t)
        val first = if (firstDay != 0) firstDay else c.firstDayOfWeek
        while (c.get(Calendar.DAY_OF_WEEK) != first) c.add(Calendar.DAY_OF_YEAR, -1)
        return c.timeInMillis
    }
    private fun monday(t: Long): Long {
        val c = cal(t)
        while (c.get(Calendar.DAY_OF_WEEK) != Calendar.MONDAY) c.add(Calendar.DAY_OF_YEAR, -1)
        return c.timeInMillis
    }

    /** The days a view shows, from [anchor] (any time in the period). */
    fun days(mode: CalMode, anchor: Long): List<Long> = when (mode) {
        CalMode.Day -> listOf(day(anchor))
        CalMode.Three -> (0 until 3).map { addDays(day(anchor), it) }
        CalMode.WorkWeek -> (0 until 5).map { addDays(monday(anchor), it) }
        CalMode.Week -> (0 until 7).map { addDays(weekStart(anchor), it) }
        CalMode.Month -> {
            val first = cal(anchor).apply { set(Calendar.DAY_OF_MONTH, 1) }.timeInMillis
            (0 until 42).map { addDays(weekStart(first), it) }
        }
        CalMode.List -> (0 until 31).map { addDays(day(anchor), it) }
    }

    /** Moves the period on (+1) or back (-1). */
    fun step(mode: CalMode, anchor: Long, by: Int): Long = when (mode) {
        CalMode.Day -> addDays(anchor, by)
        CalMode.Three -> addDays(anchor, 3 * by)
        CalMode.WorkWeek, CalMode.Week -> addDays(anchor, 7 * by)
        CalMode.Month -> addMonths(anchor, by)
        CalMode.List -> addDays(anchor, 31 * by)
    }

    /** "November 2026", "30 Nov – 6 Dec". */
    fun title(mode: CalMode, anchor: Long): String {
        if (mode == CalMode.Month) return SimpleDateFormat("LLLL yyyy", Locale.getDefault()).format(Date(anchor))
        if (mode == CalMode.Day) return SimpleDateFormat("EEEE d MMMM", Locale.getDefault()).format(Date(anchor))
        val d = days(mode, anchor)
        val f = SimpleDateFormat("d MMM", Locale.getDefault())
        return "${f.format(Date(d.first()))} – ${f.format(Date(d.last()))}"
    }

    /** The events on a day (an event across several days is on each). */
    fun on(events: List<CalOccurrence>, day: Long): List<CalOccurrence> {
        val end = addDays(day, 1)
        return events.filter { o -> o.start < end && maxOf(o.end, o.start + 1) > day }
    }

    fun isToday(day: Long) = day == day(System.currentTimeMillis())
}

fun calColor(o: CalOccurrence, fallback: Color): Color =
    runCatching { Color(android.graphics.Color.parseColor(o.color)) }.getOrDefault(fallback)

private fun timeOf(o: CalOccurrence) = if (o.allDay) "All day" else Clock.time(o.start)

/**
 * Days side by side (3 days, work week, week). [dayModifier] lets each app make a day
 * selectable its own way (a tap on the phone, the remote's focus on the TV).
 */
@Composable
fun CalDayColumns(
    mode: CalMode, anchor: Long, events: List<CalOccurrence>, colors: CalColors, modifier: Modifier = Modifier,
    dayModifier: @Composable (day: Long) -> Modifier = { Modifier },
) {
    val days = CalDays.days(mode, anchor)
    Row(modifier.fillMaxSize(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        days.forEach { d ->
            Column(Modifier.weight(1f).fillMaxHeight().then(dayModifier(d)).clip(RoundedCornerShape(16.dp)).background(colors.card).padding(8.dp)) {
                DayHeading(d, colors)
                Spacer(Modifier.height(6.dp))
                val list = CalDays.on(events, d)
                if (list.isEmpty()) Text("—", color = colors.soft, fontSize = 13.sp)
                list.forEach { o -> EventChip(o, colors) }
            }
        }
    }
}

@Composable
private fun DayHeading(d: Long, colors: CalColors) {
    val today = CalDays.isToday(d)
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(SimpleDateFormat("EEE", Locale.getDefault()).format(Date(d)), color = colors.soft, fontSize = 13.sp)
        Spacer(Modifier.width(6.dp))
        Box(Modifier.size(26.dp).clip(CircleShape).background(if (today) colors.accent else Color.Transparent), contentAlignment = Alignment.Center) {
            Text(SimpleDateFormat("d", Locale.getDefault()).format(Date(d)), color = if (today) colors.onAccent else colors.ink, fontSize = 14.sp, fontWeight = FontWeight.Bold)
        }
    }
}

/** An event as a small chip: a stripe in its color, its time and title. */
@Composable
fun EventChip(o: CalOccurrence, colors: CalColors, modifier: Modifier = Modifier) {
    val c = calColor(o, colors.accent)
    Row(modifier.fillMaxWidth().padding(vertical = 2.dp).clip(RoundedCornerShape(8.dp)).background(c.copy(alpha = .16f)), verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.width(4.dp).height(36.dp).background(c))
        Column(Modifier.padding(horizontal = 6.dp, vertical = 3.dp)) {
            Text(timeOf(o), color = colors.soft, fontSize = 11.sp, maxLines = 1)
            Text(o.title, color = colors.ink, fontSize = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

/**
 * The month: weeks in rows, each day with a colored mark per event (with titles
 * when the cells are big enough). [selected] is the chosen day, highlighted.
 */
@Composable
fun CalMonthGrid(
    anchor: Long, events: List<CalOccurrence>, colors: CalColors, selected: Long?, modifier: Modifier = Modifier,
    dayModifier: @Composable (day: Long) -> Modifier = { Modifier },
) {
    val days = CalDays.days(CalMode.Month, anchor)
    val month = Calendar.getInstance().apply { timeInMillis = anchor }.get(Calendar.MONTH)
    Column(modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth()) {
            days.take(7).forEach { d ->
                Text(SimpleDateFormat("EEE", Locale.getDefault()).format(Date(d)), Modifier.weight(1f).padding(bottom = 4.dp), color = colors.soft, fontSize = 12.sp)
            }
        }
        days.chunked(7).forEach { week ->
            Row(Modifier.fillMaxWidth().weight(1f), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                week.forEach { d ->
                    val inMonth = Calendar.getInstance().apply { timeInMillis = d }.get(Calendar.MONTH) == month
                    val list = CalDays.on(events, d)
                    BoxWithConstraints(
                        Modifier.weight(1f).fillMaxHeight().padding(vertical = 2.dp).then(dayModifier(d)).clip(RoundedCornerShape(10.dp))
                            .background(if (d == selected) colors.accent.copy(alpha = .22f) else colors.card.copy(alpha = if (inMonth) 1f else .45f))
                            .padding(5.dp),
                    ) {
                        val cellHeight = maxHeight
                        val roomy = cellHeight >= 58.dp
                        Column {
                            val today = CalDays.isToday(d)
                            Box(Modifier.size(22.dp).clip(CircleShape).background(if (today) colors.accent else Color.Transparent), contentAlignment = Alignment.Center) {
                                Text(SimpleDateFormat("d", Locale.getDefault()).format(Date(d)), fontSize = 12.sp, fontWeight = FontWeight.Bold,
                                    color = when { today -> colors.onAccent; inMonth -> colors.ink; else -> colors.soft })
                            }
                            if (roomy) {
                                // Big cells: a bar per event with its title (as many as fit, then "+2").
                                val fit = ((cellHeight - 26.dp) / 15.dp).toInt().coerceAtLeast(1)
                                val shown = if (list.size > fit) list.take(fit - 1) else list
                                shown.forEach { o ->
                                    val c = calColor(o, colors.accent)
                                    Row(Modifier.padding(top = 2.dp).clip(RoundedCornerShape(3.dp)).background(c.copy(alpha = .2f)).fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                                        Box(Modifier.width(3.dp).height(13.dp).background(c))
                                        Text(o.title, Modifier.padding(start = 3.dp), color = colors.ink, fontSize = 10.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                    }
                                }
                                if (list.size > shown.size) Text("+${list.size - shown.size}", color = colors.soft, fontSize = 10.sp)
                            } else if (list.isNotEmpty()) {
                                // Small cells: a dot per event, in its color.
                                Row(Modifier.padding(top = 3.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                                    list.take(4).forEach { o -> Box(Modifier.size(6.dp).clip(CircleShape).background(calColor(o, colors.accent))) }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

/** A day's events, as a simple list (under the month, or the TV's list view). */
@Composable
fun CalDayList(day: Long, events: List<CalOccurrence>, colors: CalColors, modifier: Modifier = Modifier) {
    Column(modifier) {
        Text(DateFormat.getDateInstance(DateFormat.FULL).format(Date(day)), color = colors.accent, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
        val list = CalDays.on(events, day)
        if (list.isEmpty()) Text("No events.", color = colors.soft, fontSize = 14.sp)
        list.forEach { o -> EventChip(o, colors) }
    }
}

/**
 * Days as a timeline (day, 3 days, work week, week): hours down the side, each day a tall
 * column with its events where they fall (side by side when they overlap) and the all-day
 * ones in a strip on top. [onSlot] gets a tap on an empty time (the day, minutes after
 * midnight, on the half hour); [onEvent] a tap on an event. [fit] squeezes the waking
 * hours into the height (the TV) instead of scrolling through the whole day (phones).
 */
@Composable
fun CalTimeline(
    mode: CalMode, anchor: Long, events: List<CalOccurrence>, colors: CalColors, modifier: Modifier = Modifier,
    fit: Boolean = false,
    dayModifier: @Composable (day: Long) -> Modifier = { Modifier },
    onSlot: ((day: Long, minutes: Int) -> Unit)? = null,
    onEvent: ((CalOccurrence) -> Unit)? = null,
    dayWidth: androidx.compose.ui.unit.Dp? = null,
    onDay: ((Long) -> Unit)? = null,
    /** Room after the last hour, so it scrolls clear of a button over the bottom. */
    bottomSpace: androidx.compose.ui.unit.Dp = 0.dp,
) {
    val days = CalDays.days(mode, anchor)
    val long = { o: CalOccurrence -> o.allDay || o.end - o.start >= 86_400_000L }
    val gutter = 46.dp
    // [dayWidth]: each day keeps that width and the days scroll sideways together (a week on a phone,
    // looking like 3 days). Opens at the anchor day (today), not the start of the week.
    val side = rememberScrollState()
    val density0 = LocalDensity.current
    if (dayWidth != null) LaunchedEffect(mode, anchor) {
        val i = days.indexOf(CalDays.day(anchor)).coerceAtLeast(0)
        side.scrollTo(with(density0) { (dayWidth * i).roundToPx() })
    }
    val strip = if (dayWidth != null) Modifier.horizontalScroll(side) else Modifier
    val each: RowScope.() -> Modifier = { if (dayWidth != null) Modifier.width(dayWidth) else Modifier.weight(1f) }
    val hourOf = { t: Long -> Calendar.getInstance().apply { timeInMillis = t }.get(Calendar.HOUR_OF_DAY) }
    val timed = days.associateWith { d -> CalDays.on(events, d).filter { !long(it) } }
    Column(modifier.fillMaxSize()) {
        Row(Modifier.fillMaxWidth()) {
            Spacer(Modifier.width(gutter))
            Row(Modifier.weight(1f).then(strip)) {
            days.forEach { d ->
                Box(
                    each().padding(bottom = 4.dp).clip(RoundedCornerShape(10.dp))
                        .then(if (onDay != null) Modifier.clickable(onClickLabel = "Open this day") { onDay(d) } else Modifier).padding(vertical = 2.dp),
                    contentAlignment = Alignment.Center,
                ) { DayHeading(d, colors) }
            }
            }
        }
        if (days.any { d -> CalDays.on(events, d).any(long) }) Row(Modifier.fillMaxWidth().padding(bottom = 4.dp)) {
            Text("All day", Modifier.width(gutter).padding(top = 2.dp), color = colors.soft, fontSize = 10.sp)
            Row(Modifier.weight(1f).then(strip)) {
            days.forEach { d ->
                Column(each().padding(horizontal = 2.dp)) {
                    CalDays.on(events, d).filter(long).forEach { o ->
                        val c = calColor(o, colors.accent)
                        Text(o.title, Modifier.fillMaxWidth().padding(bottom = 2.dp).clip(RoundedCornerShape(4.dp)).background(c.copy(alpha = .22f))
                            .then(if (onEvent != null) Modifier.clickable { onEvent(o) } else Modifier).padding(horizontal = 4.dp, vertical = 1.dp),
                            color = colors.ink, fontSize = 11.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                }
            }
            }
        }
        BoxWithConstraints(Modifier.fillMaxWidth().weight(1f)) {
            val firstEv = timed.flatMap { (d, l) -> l.map { hourOf(maxOf(it.start, d)) } }.minOrNull()
            val lastEv = timed.flatMap { (d, l) -> l.map { o -> hourOf(minOf(maxOf(o.end, o.start + 1_800_000L), CalDays.addDays(d, 1) - 1)) + 1 } }.maxOrNull()
            val from = if (fit) minOf(7, firstEv ?: 7) else 0
            val to = if (fit) maxOf(22, lastEv ?: 22).coerceAtMost(24) else 24
            val hourH = if (fit) maxHeight / (to - from) else 52.dp
            val scroll = rememberScrollState()
            val density = LocalDensity.current
            // Opens at the morning (or the day's first event), not at midnight.
            LaunchedEffect(mode, anchor) { if (!fit) scroll.scrollTo(with(density) { (hourH * maxOf(0, minOf(firstEv ?: 7, 7) - 1)).roundToPx() }) }
            val line = colors.soft.copy(alpha = .22f)
            Row(Modifier.fillMaxSize().then(if (fit) Modifier else Modifier.verticalScroll(scroll).padding(bottom = bottomSpace))) {
                Column(Modifier.width(gutter)) {
                    for (h in from until to) Box(Modifier.height(hourH).fillMaxWidth()) {
                        if (h > from) Text(Clock.time(CalDays.day(anchor) + h * 3_600_000L), Modifier.offset(y = (-7).dp).padding(end = 4.dp).align(Alignment.TopEnd),
                            color = colors.soft, fontSize = 10.sp, maxLines = 1)
                    }
                }
                Row(Modifier.weight(1f).then(strip)) {
                days.forEach { d ->
                    val today = CalDays.isToday(d)
                    BoxWithConstraints(
                        each().height(hourH * (to - from)).padding(horizontal = 2.dp).then(dayModifier(d)).clip(RoundedCornerShape(10.dp))
                            .background(if (today) colors.accent.copy(alpha = .10f) else colors.card)
                            .drawBehind { for (h in 1 until (to - from)) { val y = hourH.toPx() * h; drawLine(line, Offset(0f, y), Offset(size.width, y), 1f) } }
                            .then(if (onSlot != null) Modifier.pointerInput(d, from, hourH) {
                                detectTapGestures { off -> onSlot(d, ((off.y / hourH.toPx() * 60).toInt() / 30 * 30 + from * 60).coerceIn(0, 23 * 60 + 30)) }
                            } else Modifier),
                    ) {
                        val colW = maxWidth
                        // Lanes: overlapping events share the width; a run of overlaps is one group.
                        class P(val o: CalOccurrence, val s: Long, val e: Long, val lane: Int) { var lanes = 1 }
                        val placed = mutableListOf<P>()
                        var group = mutableListOf<P>()
                        var groupEnd = 0L
                        fun flush() { val n = (group.maxOfOrNull { it.lane } ?: 0) + 1; group.forEach { it.lanes = n }; group = mutableListOf() }
                        timed[d].orEmpty().sortedWith(compareBy<CalOccurrence> { it.start }.thenByDescending { it.end }).forEach { o ->
                            val s = maxOf(o.start, d + from * 3_600_000L)
                            val e = minOf(maxOf(o.end, o.start + 1_800_000L), d + to * 3_600_000L)
                            if (e <= s) return@forEach
                            if (group.isNotEmpty() && s >= groupEnd) flush()
                            val used = group.filter { it.e > s }.map { it.lane }.toSet()
                            var lane = 0
                            while (lane in used) lane++
                            val p = P(o, s, e, lane)
                            group += p; placed += p
                            groupEnd = maxOf(groupEnd, e)
                        }
                        flush()
                        placed.forEach { p ->
                            val c = calColor(p.o, colors.accent)
                            val top = hourH * ((p.s - d - from * 3_600_000L) / 3_600_000f)
                            val h = maxOf(20.dp, hourH * ((p.e - p.s) / 3_600_000f) - 2.dp)
                            Row(
                                Modifier.offset(x = colW * p.lane / p.lanes, y = top).width(colW / p.lanes - 2.dp).height(h).clip(RoundedCornerShape(6.dp))
                                    .background(c.copy(alpha = .24f)).then(if (onEvent != null) Modifier.clickable { onEvent(p.o) } else Modifier),
                            ) {
                                Box(Modifier.width(3.dp).fillMaxHeight().background(c))
                                Column(Modifier.padding(horizontal = 4.dp, vertical = 2.dp)) {
                                    Text(p.o.title, color = colors.ink, fontSize = 11.sp, fontWeight = FontWeight.SemiBold, maxLines = if (h > 36.dp) 2 else 1, overflow = TextOverflow.Ellipsis, lineHeight = 13.sp)
                                    if (h > 34.dp) Text(Clock.time(p.o.start), color = colors.soft, fontSize = 10.sp, maxLines = 1)
                                }
                            }
                        }
                        if (today) {
                            val now = System.currentTimeMillis()
                            if (now >= d + from * 3_600_000L && now < d + to * 3_600_000L)
                                Box(Modifier.offset(y = hourH * ((now - d - from * 3_600_000L) / 3_600_000f)).fillMaxWidth().height(2.dp).background(Color(0xFFD03B4B)))
                        }
                    }
                }
                }
            }
        }
    }
}
