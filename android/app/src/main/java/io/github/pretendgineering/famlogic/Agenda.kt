package io.github.pretendgineering.famlogic

import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ArrowDropDown
import android.app.DatePickerDialog
import android.app.TimePickerDialog
import android.widget.Toast
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.graphics.toArgb
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import java.text.DateFormat
import java.util.Calendar
import java.util.Date

/**
 * Calendar: the family calendar. Events are Markdown notes in the vault's Calendar/
 * folder, and phones can sync them both ways over CalDAV (DAVx5, iPhone Calendar).
 */
data class CalOccurrence(val id: String, val title: String, val start: Long, val end: Long, val allDay: Boolean, val who: List<String>, val where: String, val notes: String, val recurring: Boolean,
    /** An outside calendar's name (school, holidays...) and color; "" for the family's own events, which can be changed. */
    val calendar: String = "", val color: String = "",
    /** On its maker's own calendar: only they, the people tagged and (for admins' events) admins see it. */
    val personal: Boolean = false,
    /** Which calendar it's on: "family", "personal:<member>" or "feed:<outside calendar>". */
    val layer: String = "family")
data class CalData(val events: List<CalOccurrence>, val canEdit: Boolean)
data class CalEventFull(val id: String, val title: String, val start: String, val end: String, val allDay: Boolean, val who: List<String>, val where: String, val notes: String, val rrule: String,
    /** The person may delete it: who added it, or an admin. */
    val canDelete: Boolean = false,
    /** Personal, and who made it: only its maker moves it between their own calendar and the family's. */
    val personal: Boolean = false, val by: String = "")

private fun strings(a: JSONArray?) = (0 until (a?.length() ?: 0)).map { a!!.getString(it) }

/**
 * The calendars this person can tick on or off (Family, their own, outside calendars, Routines),
 * and the ones they've unticked: kept with their account, so the same on every device.
 */
object CalLayers {
    var all by mutableStateOf<List<Pair<String, String>>>(emptyList())
    var hidden by mutableStateOf<Set<String>>(emptySet())
    fun learn(o: JSONObject) {
        o.optJSONArray("hidden")?.let { h -> hidden = (0 until h.length()).map { h.getString(it) }.toSet() }
        o.optJSONArray("calendars")?.let { c ->
            val got = (0 until c.length()).map { c.getJSONObject(it).let { x -> x.optString("id") to x.optString("name") } }
            // Keep ones seen earlier: someone else's calendar shows up only when it has something on.
            all = (got + all.filter { old -> got.none { it.first == old.first } })
        }
    }
    suspend fun set(api: Api, id: String, shown: Boolean) {
        val before = hidden
        hidden = if (shown) hidden - id else hidden + id
        runCatching { learn(api.call("PUT", "/api/me/calendars", JSONObject().put("id", id).put("shown", shown))) }
            .onFailure { hidden = before; throw it }
    }
}

suspend fun Api.events(from: Long, to: Long): CalData {
    val o = call("GET", "/api/events?from=$from&to=$to")
    CalLayers.learn(o)
    val arr = o.optJSONArray("events") ?: JSONArray()
    return CalData((0 until arr.length()).map { i ->
        arr.getJSONObject(i).let {
            CalOccurrence(it.optString("id"), it.optString("title"), it.optLong("start"), it.optLong("end"), it.optBoolean("allDay"),
                strings(it.optJSONArray("who")), it.optString("where"), it.optString("notes"), it.optBoolean("recurring"),
                it.optString("calendar"), it.optString("color"), it.optBoolean("personal"), it.optString("layer").ifEmpty { "family" })
        }
    }.filter { it.layer !in CalLayers.hidden }, o.optBoolean("canEdit")).also { CalDays.setWeekStart(o.optString("weekStart")); Clock.style = o.optString("clock") }
}
suspend fun Api.event(id: String): CalEventFull = call("GET", "/api/events/$id").let {
    CalEventFull(it.optString("id"), it.optString("title"), it.optString("start"), it.optString("end"), it.optBoolean("allDay"),
        strings(it.optJSONArray("who")), it.optString("where"), it.optString("notes"), it.optString("rrule"), it.optBoolean("canDelete"),
        it.optBoolean("personal"), it.optString("by"))
}
/** A routine as the calendar shows it: when it comes round. */
data class RoutineSlot(val id: String, val title: String, val paused: Boolean, val starts: String, val ends: String, val allDay: Boolean, val days: List<String>)

suspend fun Api.routineSlots(): List<RoutineSlot> {
    val arr = call("GET", "/api/routines").optJSONArray("routines") ?: JSONArray()
    return (0 until arr.length()).map { i -> arr.getJSONObject(i).let { r ->
        RoutineSlot(r.optString("id"), r.optString("title"), r.optBoolean("paused"), r.optString("starts"), r.optString("ends"), r.optBoolean("allDay"), strings(r.optJSONArray("days")))
    } }
}

/** The routines on a day, as read-only entries on the calendar ("Routines" is their calendar):
 *  from their start to their end (an end before the start is after midnight), or all day. */
object CalRoutines {
    private val WEEKDAYS = listOf("sun", "mon", "tue", "wed", "thu", "fri", "sat")
    fun forDay(routines: List<RoutineSlot>, day: Long, color: String): List<CalOccurrence> {
        val c = Calendar.getInstance().apply { timeInMillis = day }
        val wd = WEEKDAYS[c.get(Calendar.DAY_OF_WEEK) - 1]
        fun at(hhmm: String): Long? {
            val p = hhmm.split(":").mapNotNull { it.toIntOrNull() }
            if (p.size != 2) return null
            return Calendar.getInstance().apply { timeInMillis = day; set(Calendar.HOUR_OF_DAY, p[0]); set(Calendar.MINUTE, p[1]); set(Calendar.SECOND, 0); set(Calendar.MILLISECOND, 0) }.timeInMillis
        }
        return routines.filter { !it.paused && (it.allDay || it.starts.isNotEmpty()) && (it.days.isEmpty() || wd in it.days) }.mapNotNull { r ->
            if (r.allDay) return@mapNotNull CalOccurrence("routine:" + r.id, "↻ " + r.title, day, CalDays.addDays(day, 1) - 1, true, emptyList(), "", "", true, "Routines", color)
            val start = at(r.starts) ?: return@mapNotNull null
            var end = at(r.ends) ?: (start + 30 * 60_000L)
            if (end <= start) end += 86_400_000L
            CalOccurrence("routine:" + r.id, "↻ " + r.title, start, end, false, emptyList(), "", "", true, "Routines", color)
        }
    }
}

suspend fun Api.saveEvent(id: String?, body: JSONObject) { call("POST", if (id == null) "/api/events" else "/api/events/$id", body) }
/** Deletes an event. For a repeat, scope "one", "after" or "before" takes out just the showing at [at], it and later ones, or the ones before it. */
suspend fun Api.deleteEvent(id: String, scope: String = "all", at: Long = 0) {
    call("POST", if (scope == "all") "/api/events/$id/delete" else "/api/events/$id/delete?scope=$scope&at=$at")
}

object Agenda {
    var data by mutableStateOf<CalData?>(null)
    fun midnight(daysFromToday: Int = 0): Long = Calendar.getInstance().apply {
        set(Calendar.HOUR_OF_DAY, 0); set(Calendar.MINUTE, 0); set(Calendar.SECOND, 0); set(Calendar.MILLISECOND, 0)
        add(Calendar.DAY_OF_YEAR, daysFromToday)
    }.timeInMillis
    suspend fun refresh(prefs: Prefs) {
        data = runCatching { Api(prefs.serverUrl, prefs.token).events(midnight(), midnight(45)) }.getOrDefault(data)
    }
    fun timeText(o: CalOccurrence): String = if (o.allDay) "All day" else Clock.time(o.start)
}

private val REPEAT_CHOICES = listOf("" to "Once", "day" to "Every day", "weekdays" to "Weekdays", "week" to "Every week", "2 weeks" to "Every 2 weeks", "month" to "Every month", "year" to "Every year")

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CalendarScreen(prefs: Prefs) {
    val scope = rememberCoroutineScope()
    var editing by remember { mutableStateOf<CalEventFull?>(null) }
    var editingAt by remember { mutableStateOf(0L) } // the showing tapped, for deleting one of a repeat
    var adding by remember { mutableStateOf(false) }
    // A tap on a time in the timeline: the new event's day, start and end.
    var preset by remember { mutableStateOf<Triple<String, String, String>?>(null) }
    var people by remember { mutableStateOf<List<Member>>(emptyList()) }
    LaunchedEffect(Unit) { runCatching { people = Api(prefs.serverUrl, prefs.token).members(Long.MAX_VALUE / 2).members } }
    LaunchedEffect(Unit) {
        while (true) {
            Agenda.refresh(prefs)
            delay(30_000)
        }
    }
    val data = Agenda.data
    // The view: the list (the next few weeks), or a calendar (3 days, work week, week, month).
    // Younger children: the 7 day view to begin with, and only the other views a parent switched on.
    val modes = if (Access.younger) listOfNotNull(CalMode.Day, CalMode.Week, CalMode.Three.takeIf { Access.can("cal_3day") }, CalMode.Month.takeIf { Access.can("cal_month") }) else CalMode.entries.toList()
    // Phones open on 3 days (a week scrolls sideways there anyway); tablets on the list.
    val phone = androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp < 600
    var mode by rememberSaveable { mutableStateOf(if (Access.younger) CalMode.Week else if (phone) CalMode.Three else CalMode.List) }
    var viewing by remember { mutableStateOf<CalOccurrence?>(null) }
    var anchor by rememberSaveable { mutableStateOf(Agenda.midnight()) }
    var picked by rememberSaveable { mutableStateOf(Agenda.midnight()) }
    var range by remember { mutableStateOf<List<CalOccurrence>>(emptyList()) }
    // The day on its own: the routines that come round that day, over the events (as on the web).
    val showRoutines = "routines" !in CalLayers.hidden
    val routineColor = "#%06X".format(0xFFFFFF and MaterialTheme.colorScheme.secondary.toArgb())
    LaunchedEffect(mode, anchor, data, showRoutines) {
        if (mode != CalMode.List) {
            val days = CalDays.days(mode, anchor)
            val api = Api(prefs.serverUrl, prefs.token)
            runCatching { api.events(days.first(), CalDays.addDays(days.last(), 1)) }.onSuccess { got ->
                val routines = if (mode == CalMode.Day && showRoutines) runCatching { CalRoutines.forDay(api.routineSlots(), days.first(), routineColor) }.getOrDefault(emptyList()) else emptyList()
                range = got.events + routines
            }
        }
    }
    Scaffold(
        topBar = {
            // The view is one compact menu in the bar (it was a row of chips that scrolled sideways).
            var viewMenu by remember { mutableStateOf(false) }
            TopAppBar(title = { Text(Access.name("calendar")) }, actions = {
                CalLayersButton(prefs)
                if (modes.size > 1) androidx.compose.foundation.layout.Box {
                    androidx.compose.material3.OutlinedButton(onClick = { viewMenu = true }, modifier = Modifier.padding(end = 8.dp)
                        .semantics { contentDescription = "View: ${mode.label}. Change the view" }) {
                        Text(mode.label)
                        Icon(Icons.Filled.ArrowDropDown, contentDescription = null)
                    }
                    androidx.compose.material3.DropdownMenu(viewMenu, { viewMenu = false }) {
                        modes.forEach { m ->
                            androidx.compose.material3.DropdownMenuItem(
                                text = { Text(m.label, fontWeight = if (m == mode) androidx.compose.ui.text.font.FontWeight.Bold else null) },
                                leadingIcon = { if (m == mode) Icon(Icons.Filled.Check, contentDescription = "Showing") },
                                onClick = { mode = m; viewMenu = false },
                            )
                        }
                    }
                }
            })
        },
        floatingActionButton = {
            if (data?.canEdit == true) ExtendedFloatingActionButton(onClick = {
                // On one day: the new event starts on that day.
                if (mode == CalMode.Day) preset = Triple(java.text.SimpleDateFormat("yyyy-MM-dd", java.util.Locale.US).format(Date(anchor)), "17:00", "18:00")
                adding = true
            }, icon = { Icon(Icons.Filled.Add, null) }, text = { Text("Add an event") }, modifier = Modifier.pageFab())
        },
    ) { padding ->
        if (data == null) {
            Box(Modifier.padding(padding).fillMaxSize(), contentAlignment = Alignment.Center) { Text("Loading…") }
            return@Scaffold
        }
        if (mode != CalMode.List) {
            val colors = CalColors(MaterialTheme.colorScheme.surfaceContainer, MaterialTheme.colorScheme.onSurface, MaterialTheme.colorScheme.onSurfaceVariant, MaterialTheme.colorScheme.primary, MaterialTheme.colorScheme.onPrimary)
            // A sideways swipe goes to the next or last day, few days, week or month (as the arrows do).
            // A week that scrolls sideways on a phone keeps the swipe for scrolling.
            val swipeTo = androidx.compose.ui.platform.LocalDensity.current.run { 72.dp.toPx() }
            val swipe = Modifier.pointerInput(mode) {
                var dx = 0f
                detectHorizontalDragGestures(
                    onDragStart = { dx = 0f },
                    onDragEnd = { if (kotlin.math.abs(dx) > swipeTo) { val way = if (dx < 0) 1 else -1; anchor = CalDays.step(mode, anchor, way); picked = anchor } },
                ) { change, amount -> dx += amount; change.consume() }
            }
            Column(Modifier.padding(padding).fillMaxSize().padding(horizontal = 12.dp).then(swipe)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    TextButton(onClick = { anchor = CalDays.step(mode, anchor, -1) }) { Text("‹", style = MaterialTheme.typography.titleLarge) }
                    Text(CalDays.title(mode, anchor), Modifier.weight(1f), style = MaterialTheme.typography.titleMedium, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
                    TextButton(onClick = { anchor = CalDays.step(mode, anchor, 1) }) { Text("›", style = MaterialTheme.typography.titleLarge) }
                    TextButton(onClick = { anchor = Agenda.midnight(); picked = anchor }) { Text("Today") }
                }
                // A tap picks a day; a double tap opens it on its own.
                val pick: @Composable (Long) -> Modifier = { d -> Modifier.pointerInput(d) { detectTapGestures(onTap = { picked = d }, onDoubleTap = { mode = CalMode.Day; anchor = d; picked = d }) } }
                // The new days slide in from the side they were swiped to.
                androidx.compose.animation.AnimatedContent(anchor, Modifier.weight(1f), label = "calendar", transitionSpec = {
                    val way = if (targetState > initialState) 1 else -1
                    (androidx.compose.animation.slideInHorizontally(androidx.compose.animation.core.tween(240)) { it * way / 3 } + androidx.compose.animation.fadeIn(androidx.compose.animation.core.tween(240)))
                        .togetherWith(androidx.compose.animation.slideOutHorizontally(androidx.compose.animation.core.tween(200)) { -it * way / 3 } + androidx.compose.animation.fadeOut(androidx.compose.animation.core.tween(200)))
                }) { shownAnchor ->
                Column(Modifier.fillMaxSize()) {
                if (mode == CalMode.Month) {
                    CalMonthGrid(shownAnchor, range, colors, picked, Modifier.weight(1f), dayModifier = pick)
                    CalDayList(picked, range, colors, Modifier.padding(vertical = 8.dp).heightIn(max = 220.dp).verticalScroll(rememberScrollState()))
                } else {
                    // The hours run all the way down (no empty band over the bottom bar); the last
                    // ones scroll up clear of the Add button.
                    CalTimeline(mode, shownAnchor, range, colors, Modifier.weight(1f), bottomSpace = 88.dp,
                        onSlot = if (data.canEdit) { d, mins ->
                            val f = { m: Int -> "%02d:%02d".format((m / 60).coerceAtMost(23), m % 60) }
                            preset = Triple(java.text.SimpleDateFormat("yyyy-MM-dd", java.util.Locale.US).format(Date(d)), f(mins), f(minOf(mins + 60, 23 * 60 + 59)))
                            adding = true
                        } else null,
                        onEvent = { o -> if (data.canEdit && o.calendar.isEmpty()) scope.launch { runCatching { Api(prefs.serverUrl, prefs.token).event(o.id) }.onSuccess { editingAt = o.start; editing = it } } else viewing = o },
                        // A week on a phone keeps each day as wide as in 3 days, and scrolls sideways.
                        dayWidth = if (phone && (mode == CalMode.Week || mode == CalMode.WorkWeek))
                            ((androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp.dp - 24.dp - 46.dp) / 3) else null,
                        // Tap a day's name to open that day on its own (add, view and change its events there).
                        onDay = if (mode != CalMode.Day) { d -> mode = CalMode.Day; anchor = d; picked = d } else null)
                }
                }
                }
            }
            return@Scaffold
        }
        val byDay = data.events.groupBy { o -> ((maxOf(o.start, Agenda.midnight()) - Agenda.midnight()) / 86_400_000L).toInt() }
        LazyColumn(Modifier.padding(padding).fillMaxSize(), contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 96.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if (data.events.isEmpty()) item { Text("No events in the next few weeks.", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            byDay.toSortedMap().forEach { (d, evs) ->
                item(key = "d$d") {
                    Text(
                        when (d) { 0 -> "Today"; 1 -> "Tomorrow"; else -> DateFormat.getDateInstance(DateFormat.FULL).format(Date(Agenda.midnight(d))) },
                        style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.primary, modifier = Modifier.padding(top = 10.dp),
                    )
                }
                items(evs, key = { "${it.id}-${it.start}-${it.title}" }) { o ->
                    ElevatedCard(
                        onClick = { if (data.canEdit && o.calendar.isEmpty()) scope.launch { runCatching { Api(prefs.serverUrl, prefs.token).event(o.id) }.onSuccess { editingAt = o.start; editing = it } } else viewing = o },
                        shape = RoundedCornerShape(18.dp), modifier = Modifier.fillMaxWidth(),
                    ) {
                        Row(Modifier.height(androidx.compose.foundation.layout.IntrinsicSize.Min), verticalAlignment = Alignment.CenterVertically) {
                            // An outside calendar's events: a stripe in its color (they're read-only).
                            if (o.calendar.isNotEmpty()) androidx.compose.foundation.layout.Box(Modifier.width(4.dp).fillMaxHeight()
                                .background(runCatching { androidx.compose.ui.graphics.Color(android.graphics.Color.parseColor(o.color)) }.getOrDefault(MaterialTheme.colorScheme.outline)))
                        Row(Modifier.padding(14.dp), verticalAlignment = Alignment.CenterVertically) {
                            Text(Agenda.timeText(o), Modifier.width(72.dp), style = MaterialTheme.typography.labelLarge, color = Accent2)
                            Column(Modifier.weight(1f)) {
                                Text(o.title, style = MaterialTheme.typography.titleMedium)
                                val sub = listOfNotNull(if (o.personal) "Personal" else null, o.calendar.ifEmpty { null }, o.where.ifEmpty { null }, o.who.mapNotNull { id -> people.find { it.id == id }?.name }.joinToString(", ").ifEmpty { null }).joinToString(" · ")
                                if (sub.isNotEmpty()) Text(sub, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                        }
                    }
                }
            }
        }
    }
    viewing?.let { o ->
        androidx.compose.material3.AlertDialog(
            onDismissRequest = { viewing = null },
            confirmButton = { TextButton(onClick = { viewing = null }) { Text("Close") } },
            title = { Text(o.title) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(DateFormat.getDateInstance(DateFormat.FULL).format(Date(o.start)) + " · " + Agenda.timeText(o))
                    if (o.where.isNotEmpty()) Text(o.where, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    val names = o.who.mapNotNull { id -> people.find { it.id == id }?.name }
                    if (names.isNotEmpty()) Text(names.joinToString(", "), color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (o.calendar.isNotEmpty()) Text("From ${o.calendar}. Change it there.", color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (o.personal) Text("Personal: only its maker and the people tagged see it.", color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            },
        )
    }
    if (adding || editing != null) EventDialog(prefs, people, editing, preset, editingAt) {
        adding = false; editing = null; preset = null
        scope.launch { Agenda.refresh(prefs) }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun EventDialog(prefs: Prefs, people: List<Member>, existing: CalEventFull?, preset: Triple<String, String, String>? = null, at: Long = 0, onDone: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val today = java.text.SimpleDateFormat("yyyy-MM-dd", java.util.Locale.US).format(Date())
    var title by remember { mutableStateOf(existing?.title ?: "") }
    var allDay by remember { mutableStateOf(existing?.allDay ?: false) }
    var day by remember { mutableStateOf(existing?.start?.take(10) ?: preset?.first ?: today) }
    var from by remember { mutableStateOf(existing?.start?.takeIf { it.length > 10 }?.substring(11, 16) ?: preset?.second ?: "17:00") }
    var until by remember { mutableStateOf(existing?.end?.takeIf { it.length > 10 }?.substring(11, 16) ?: preset?.third ?: "18:00") }
    var where by remember { mutableStateOf(existing?.where ?: "") }
    var notes by remember { mutableStateOf(existing?.notes ?: "") }
    var who by remember { mutableStateOf(existing?.who?.toSet() ?: emptySet()) }
    var every by remember { mutableStateOf(when (existing?.rrule) { null, "" -> ""; "FREQ=DAILY" -> "day"; "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR" -> "weekdays"; "FREQ=WEEKLY" -> "week"; "FREQ=WEEKLY;INTERVAL=2" -> "2 weeks"; "FREQ=MONTHLY" -> "month"; "FREQ=YEARLY" -> "year"; else -> "keep" }) }
    var askScope by remember { mutableStateOf(false) }
    // Personal (just mine): a new event by a person, or their own event; never on a display.
    val canPersonal = prefs.deviceMode != "display" && (existing == null || existing.by == prefs.memberId)
    var personal by remember { mutableStateOf(existing?.personal ?: false) }
    if (askScope && existing != null) {
        // A repeating event: which showings go.
        fun gone(which: String) {
            askScope = false
            scope.launch { runCatching { Api(prefs.serverUrl, prefs.token).deleteEvent(existing.id, which, at) }; onDone() }
        }
        AlertDialog(
            onDismissRequest = { askScope = false },
            title = { Text("Delete \"${existing.title}\"?") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("It repeats. Which ones go?")
                    OutlinedButton(onClick = { gone("one") }, modifier = Modifier.fillMaxWidth()) { Text("Only this one") }
                    OutlinedButton(onClick = { gone("after") }, modifier = Modifier.fillMaxWidth()) { Text("This and all after") }
                    OutlinedButton(onClick = { gone("before") }, modifier = Modifier.fillMaxWidth()) { Text("All before this one") }
                    OutlinedButton(onClick = { gone("all") }, modifier = Modifier.fillMaxWidth()) { Text("The whole series", color = MaterialTheme.colorScheme.error) }
                }
            },
            confirmButton = {},
            dismissButton = { TextButton(onClick = { askScope = false }) { Text("Cancel") } },
        )
    }
    fun pickTime(cur: String, set: (String) -> Unit) {
        val (h, m) = cur.split(":").map { it.toInt() }
        TimePickerDialog(context, { _, hh, mm -> set("%02d:%02d".format(hh, mm)) }, h, m, Clock.is24(context)).show()
    }
    AlertDialog(
        onDismissRequest = onDone,
        title = { Text(if (existing == null) "Add an event" else "Change event") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(title, { title = it.take(100) }, label = { Text("What") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                Row(verticalAlignment = Alignment.CenterVertically) {
                    TextButton(onClick = {
                        val p = day.split("-").map { it.toInt() }
                        DatePickerDialog(context, { _, y, m, d -> day = "%04d-%02d-%02d".format(y, m + 1, d) }, p[0], p[1] - 1, p[2]).show()
                    }) { Text(day) }
                    Spacer(Modifier.weight(1f))
                    Text("All day ")
                    Switch(allDay, { allDay = it }, colors = accentSwitch())
                }
                if (!allDay) Row(verticalAlignment = Alignment.CenterVertically) {
                    Text("From ")
                    TextButton(onClick = { pickTime(from) { from = it } }) { Text(from) }
                    Text(" to ")
                    TextButton(onClick = { pickTime(until) { until = it } }) { Text(until) }
                }
                OutlinedTextField(where, { where = it.take(100) }, label = { Text("Where (optional)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                Text("Repeats", style = MaterialTheme.typography.labelLarge)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    REPEAT_CHOICES.forEach { (id, label) -> FilterChip(selected = every == id, onClick = { every = id }, label = { Text(label) }) }
                    if (every == "keep") FilterChip(selected = true, onClick = {}, label = { Text("As set elsewhere") })
                }
                PeoplePicker(people, who, { who = it }, none = "The whole family (and the TV)")
                Text("Tag some people to keep it to them.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                OutlinedTextField(notes, { notes = it.take(2000) }, label = { Text("Notes (optional)") }, modifier = Modifier.fillMaxWidth())
                if (canPersonal) Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text("Just me (my own calendar)")
                        Text("Only you and the people you tag see it", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    Switch(personal, { personal = it }, colors = accentSwitch())
                }
                if (existing != null && existing.canDelete) TextButton(onClick = {
                    if (existing.rrule.isNotEmpty() && at > 0) askScope = true
                    else scope.launch { runCatching { Api(prefs.serverUrl, prefs.token).deleteEvent(existing.id) }; onDone() }
                }) { Text("Delete this event", color = MaterialTheme.colorScheme.error) }
            }
        },
        confirmButton = {
            TextButton(enabled = title.isNotBlank() && (allDay || until > from), onClick = {
                val body = JSONObject().put("title", title.trim()).put("where", where.trim()).put("notes", notes.trim()).put("who", JSONArray(who.toList()))
                    .put("start", if (allDay) day else "${day}T$from").put("end", if (allDay) "" else "${day}T$until")
                if (every != "keep") body.put("every", every)
                if (canPersonal && (existing != null || personal)) body.put("personal", personal)
                scope.launch {
                    runCatching { Api(prefs.serverUrl, prefs.token).saveEvent(existing?.id, body) }
                        .onSuccess { onDone() }.onFailure { Toast.makeText(context, "Couldn't save: ${it.message}", Toast.LENGTH_LONG).show() }
                }
            }) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = onDone) { Text("Cancel") } },
    )
}

/** The home tile: what's next (a short agenda when big enough). */
@Composable
fun CalendarTile(prefs: Prefs, height: Dp, wide: Int, tall: Int, big: Boolean, onOpen: () -> Unit) {
    LaunchedEffect(Unit) {
        while (true) {
            Agenda.refresh(prefs)
            delay(5 * 60_000)
        }
    }
    val now = System.currentTimeMillis()
    val next = Agenda.data?.events?.filter { it.end > now }.orEmpty()
    Column(Modifier.fillMaxWidth().height(height).clickable(onClickLabel = "Open ${Access.name("calendar")}", onClick = onOpen).padding(14.dp)) {
        TileHead(wide, big, Access.name("calendar"), icon = { ModuleIcon("calendar", if (big) 32.dp else 26.dp) })
        if (next.isEmpty()) {
            Spacer(Modifier.weight(1f)); Text("Nothing coming up", color = MaterialTheme.colorScheme.onSurfaceVariant); return@Column
        }
        if (wide >= 3 && tall >= 2) {
            // Three or more wide: a column a day (as many days as columns), each event in its color.
            Row(Modifier.fillMaxWidth().weight(1f).padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                for (d in 0 until wide) {
                    val from = Agenda.midnight(d); val to = Agenda.midnight(d + 1)
                    val today = next.filter { it.start < to && it.end > from }
                    Column(Modifier.weight(1f)) {
                        Text(when (d) { 0 -> "Today"; 1 -> "Tomorrow"; else -> java.text.SimpleDateFormat("EEE d", java.util.Locale.getDefault()).format(Date(from)) },
                            style = MaterialTheme.typography.labelLarge, color = if (d == 0) Accent2 else MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
                        androidx.compose.foundation.layout.BoxWithConstraints(Modifier.fillMaxWidth().weight(1f).padding(top = 4.dp)) {
                            val fit = (maxHeight / 44.dp).toInt().coerceAtLeast(1)
                            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                today.take(fit).forEach { o ->
                                    val tint = runCatching { androidx.compose.ui.graphics.Color(android.graphics.Color.parseColor(o.color)) }.getOrDefault(Accent2)
                                    Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(tint.copy(alpha = .16f)).padding(horizontal = 6.dp, vertical = 3.dp)) {
                                        Text(o.title, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.labelLarge)
                                        Text(Agenda.timeText(o), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
                                    }
                                }
                                if (today.size > fit) Text("+${today.size - fit}", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                    }
                }
            }
        } else if (tall >= 2 || wide >= 2) {
            androidx.compose.foundation.layout.BoxWithConstraints(Modifier.fillMaxWidth().weight(1f).padding(top = 6.dp)) {
                val fit = (maxHeight / 40.dp).toInt().coerceAtLeast(1)
                Column {
                    next.take(fit).forEach { o ->
                        Column(Modifier.height(40.dp)) {
                            val day = when (((maxOf(o.start, Agenda.midnight()) - Agenda.midnight()) / 86_400_000L).toInt()) {
                                0 -> "Today"; 1 -> "Tomorrow"; else -> DateFormat.getDateInstance(DateFormat.SHORT).format(Date(o.start))
                            }
                            Text(o.title, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
                            Text("$day · ${Agenda.timeText(o)}", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
        } else {
            Spacer(Modifier.weight(1f))
            Text(next.first().title, maxLines = 2, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.titleMedium)
            Text(Agenda.timeText(next.first()), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

/** "Calendars": a menu of the calendars with a tick for each shown one. */
@Composable
private fun CalLayersButton(prefs: Prefs) {
    if (CalLayers.all.isEmpty()) return
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    var open by remember { mutableStateOf(false) }
    val off = CalLayers.all.count { it.first in CalLayers.hidden }
    Box {
        TextButton(onClick = { open = true }, modifier = Modifier.semantics {
            contentDescription = "Calendars shown" + if (off > 0) ", $off hidden" else ""
        }) { Text(if (off > 0) "Calendars ($off off)" else "Calendars") }
        androidx.compose.material3.DropdownMenu(open, { open = false }) {
            CalLayers.all.forEach { (id, name) ->
                val shown = id !in CalLayers.hidden
                androidx.compose.material3.DropdownMenuItem(
                    text = { Text(name) },
                    leadingIcon = { androidx.compose.material3.Checkbox(checked = shown, onCheckedChange = null) },
                    modifier = Modifier.semantics { contentDescription = "$name, " + if (shown) "shown" else "hidden" },
                    onClick = {
                        scope.launch {
                            runCatching { CalLayers.set(Api(prefs.serverUrl, prefs.token), id, !shown); Agenda.refresh(prefs) }
                                .onFailure { android.widget.Toast.makeText(context, it.message, android.widget.Toast.LENGTH_LONG).show() }
                        }
                    },
                )
            }
        }
    }
}
