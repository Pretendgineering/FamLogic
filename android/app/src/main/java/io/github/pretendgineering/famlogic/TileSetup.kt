package io.github.pretendgineering.famlogic

import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.HourglassBottom
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.DatePicker
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberDatePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Locale
import java.util.TimeZone

/**
 * Tiles set up as they're placed, each copy on its own: a "Start a routine" button for one routine
 * (and the people it starts for), and a countdown to the person's own date and label. The settings
 * ride in the tile's id (so they're saved with the layout, on every device): "startroutine.<code>"
 * and "countdown.<code>", the code being "routine id|person,person" or "2027-01-31|Label" in URL-safe
 * base64. A plain "startroutine" or "countdown" (from before) still works as it did.
 */
object TileSetup {
    private const val MAX = 240 // what the server keeps

    private fun code(s: String) = java.util.Base64.getUrlEncoder().withoutPadding().encodeToString(s.toByteArray())
    private fun uncode(s: String) = runCatching { String(java.util.Base64.getUrlDecoder().decode(s)) }.getOrNull()

    /** The kind of tile an id is ("countdown.…" is a countdown). */
    fun kind(id: String) = when {
        id.startsWith("startroutine.") -> "startroutine"
        id.startsWith("countdown.") -> "countdown"
        id.startsWith("checklist.") -> "todos"
        id.startsWith("progress.") -> "progress"
        id.startsWith("board.") -> "note"
        else -> id
    }

    /** Tiles with settings to change (an Edit button while arranging). */
    fun configurable(id: String) = id.startsWith("convo.") && id != "convo.new" || kind(id) == "startroutine" || kind(id) == "countdown" || id.startsWith("checklist.") || id.startsWith("progress.") ||
        id == "note" || id.startsWith("board.")

    fun routineId(routine: String, who: List<String>): String {
        var people = who
        while (true) {
            val id = "startroutine." + code(routine + "|" + people.joinToString(","))
            if (id.length - "startroutine.".length <= MAX || people.size <= 1) return id
            people = people.dropLast(1)
        }
    }

    /** The routine and the people a configured "Start a routine" tile starts it for (null: plain or unreadable). */
    fun routine(id: String): Pair<String, List<String>>? {
        if (!id.startsWith("startroutine.")) return null
        val s = uncode(id.removePrefix("startroutine.")) ?: return null
        val r = s.substringBefore('|').takeIf { it.isNotEmpty() } ?: return null
        return r to s.substringAfter('|', "").split(',').filter { it.isNotEmpty() }
    }

    /** One checklist's own tile: "checklist.<list id>" (null when [id] isn't one). */
    fun checklistId(list: String) = "checklist." + code(list)
    fun checklist(id: String): String? = if (id.startsWith("checklist.")) uncode(id.removePrefix("checklist."))?.takeIf { it.isNotEmpty() } else null

    /** One group's Bulletin Board: "board.<group id>"; the plain "note" tile is the Everyone board. */
    fun boardId(group: String) = if (group.isEmpty() || group == "family") "note" else "board." + code(group)
    fun board(id: String): String = if (id.startsWith("board.")) uncode(id.removePrefix("board."))?.takeIf { it.isNotEmpty() } ?: "family" else "family"

    /** One Progress Tracker's own tile: "progress.<tracker id>". */
    fun trackerId(tracker: String) = "progress." + code(tracker)
    fun tracker(id: String): String? = if (id.startsWith("progress.")) uncode(id.removePrefix("progress."))?.takeIf { it.isNotEmpty() } else null

    fun countdownId(date: String, label: String): String {
        var l = label.trim().take(40)
        while (true) {
            val id = "countdown." + code("$date|$l")
            if (id.length - "countdown.".length <= MAX || l.isEmpty()) return id
            l = l.dropLast(1)
        }
    }

    /** A configured countdown's date ("2027-01-31") and label (null: plain or unreadable). */
    fun countdown(id: String): Pair<String, String>? {
        if (!id.startsWith("countdown.")) return null
        val s = uncode(id.removePrefix("countdown.")) ?: return null
        val date = s.substringBefore('|')
        if (!Regex("""\d{4}-\d{2}-\d{2}""").matches(date)) return null
        return date to s.substringAfter('|', "")
    }

    /** Whole days from today to [date] (yyyy-MM-dd) on this phone's calendar: negative once it's past. */
    fun daysUntil(date: String, now: Long = System.currentTimeMillis()): Int? {
        val p = date.split('-').mapNotNull { it.toIntOrNull() }
        if (p.size != 3) return null
        val day = Calendar.getInstance().apply { clear(); set(p[0], p[1] - 1, p[2]) }
        val today = Calendar.getInstance().apply { timeInMillis = now; set(Calendar.HOUR_OF_DAY, 0); set(Calendar.MINUTE, 0); set(Calendar.SECOND, 0); set(Calendar.MILLISECOND, 0) }
        // Rounded, so a day that's 23 or 25 hours long (the clocks changing) still counts as one.
        return Math.round((day.timeInMillis - today.timeInMillis) / 86_400_000.0).toInt()
    }

    fun howLong(days: Int) = when {
        days == 0 -> "Today"
        days == 1 -> "Tomorrow"
        days > 1 -> "$days days"
        days == -1 -> "Yesterday"
        else -> "${-days} days ago"
    }
}

/** Which routine a "Start a routine" tile starts, and for whom. Shown as it's placed, and from its Edit button. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun RoutineTileSetup(prefs: Prefs, people: List<Member>, current: String?, onSave: (String) -> Unit, onCancel: () -> Unit) {
    LaunchedEffect(Unit) { RoutinePlans.refresh(prefs) }
    val routines = RoutinePlans.data?.routines.orEmpty()
    val was = current?.let { TileSetup.routine(it) }
    var pick by remember(routines) { mutableStateOf(routines.find { it.list.id == was?.first } ?: routines.singleOrNull()) }
    var who by remember { mutableStateOf(was?.second?.toSet() ?: setOfNotNull(prefs.memberId.takeIf { it.isNotEmpty() })) }
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text("Which routine does this button start?") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (RoutinePlans.data == null) Text("Loading routines…")
                else if (routines.isEmpty()) Text("There are no routines you can start yet. Make one in Tasks → Routines.")
                else {
                    PickList(routines.map { it.list.id to it.list.title }, pick?.list?.id) { id -> pick = routines.find { it.list.id == id } }
                    PeoplePicker(people.filter { it.role != "dependent" && !it.display }, who, { who = it }, label = "Starts it for", none = "Pick someone")
                    Text("Tapping the button then starts it straight away.", style = MaterialTheme.typography.bodySmall)
                }
            }
        },
        confirmButton = {
            TextButton(enabled = pick != null && who.isNotEmpty(), onClick = { pick?.let { onSave(TileSetup.routineId(it.list.id, who.toList())) } }) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = onCancel) { Text("Cancel") } },
    )
}

/** Which checklist a Checklists tile shows. Cancel keeps it showing your first checklist. */
@Composable
fun ChecklistTileSetup(prefs: Prefs, current: String?, onSave: (String) -> Unit, onCancel: () -> Unit) {
    LaunchedEffect(Unit) { OddsEnds.refresh(prefs) }
    val lists = OddsEnds.data?.lists.orEmpty()
    val was = current?.let { TileSetup.checklist(it) }
    var pick by remember(lists) { mutableStateOf(lists.find { it.id == was } ?: lists.singleOrNull()) }
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text("Which checklist?") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (OddsEnds.data == null) Text("Loading checklists…")
                else if (lists.isEmpty()) Text("No checklists yet. Make one in Tasks → Checklists.")
                else PickList(lists.map { it.id to it.title }, pick?.id) { id -> pick = lists.find { it.id == id } }
            }
        },
        confirmButton = { TextButton(enabled = pick != null, onClick = { pick?.let { onSave(TileSetup.checklistId(it.id)) } }) { Text("Save") } },
        dismissButton = { TextButton(onClick = onCancel) { Text("Cancel") } },
    )
}

/** The trackers a Progress tile can show (the ones this person can see), loaded when one is on Home. */
object Trackers {
    var list by mutableStateOf<List<org.json.JSONObject>?>(null)
    suspend fun refresh(prefs: Prefs) {
        runCatching { Api(prefs.serverUrl, prefs.token).call("GET", "/api/progress") }.onSuccess { o ->
            val arr = o.optJSONArray("trackers") ?: org.json.JSONArray()
            list = (0 until arr.length()).map { arr.getJSONObject(it) }
        }
    }
}

/** Which group's board a Bulletin Board tile shows (and posts to). Cancel keeps it as it was. */
@Composable
fun BoardTileSetup(prefs: Prefs, current: String?, onSave: (String) -> Unit, onCancel: () -> Unit) {
    var groups by remember { mutableStateOf<List<Pair<String, String>>?>(null) }
    LaunchedEffect(Unit) { groups = runCatching { loadBoard(prefs, "family").boards }.getOrDefault(emptyList()) }
    var pick by remember { mutableStateOf<String?>(TileSetup.board(current ?: "note")) }
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text("Which board?") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Each group has its own board. This tile shows that group's posts, and posts from it go there.", style = MaterialTheme.typography.bodySmall)
                val g = groups
                if (g == null) Text("Loading groups…")
                else PickList(listOf("family" to "Everyone") + g, pick) { pick = it }
            }
        },
        confirmButton = { TextButton(enabled = pick != null, onClick = { pick?.let { onSave(TileSetup.boardId(it)) } }) { Text("Save") } },
        dismissButton = { TextButton(onClick = onCancel) { Text("Cancel") } },
    )
}

/** Which tracker a Progress tile shows. Cancel keeps it as the plain Progress Tracker button. */
@Composable
fun TrackerTileSetup(prefs: Prefs, current: String?, onSave: (String) -> Unit, onCancel: () -> Unit) {
    LaunchedEffect(Unit) { Trackers.refresh(prefs) }
    val list = Trackers.list.orEmpty()
    val was = current?.let { TileSetup.tracker(it) }
    var pick by remember(list) { mutableStateOf(list.find { it.optString("id") == was }?.optString("id") ?: list.singleOrNull()?.optString("id")) }
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text("Which tracker?") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (Trackers.list == null) Text("Loading trackers…")
                else if (list.isEmpty()) Text("No trackers yet. Make one in Tools → Progress Tracker.")
                else PickList(list.map { it.optString("id") to it.optString("title") }, pick) { pick = it }
            }
        },
        confirmButton = { TextButton(enabled = pick != null, onClick = { pick?.let { onSave(TileSetup.trackerId(it)) } }) { Text("Save") } },
        dismissButton = { TextButton(onClick = onCancel) { Text("Cancel") } },
    )
}

/** One tracker on Home: its name, where it's at (of its goal) and a bar when it has a goal. */
@Composable
fun TrackerTile(prefs: Prefs, trackerId: String, height: Dp, wide: Int, tall: Int, big: Boolean, onOpen: () -> Unit) {
    LaunchedEffect(trackerId) {
        while (true) { Trackers.refresh(prefs); kotlinx.coroutines.delay(120_000) }
    }
    val t = Trackers.list?.find { it.optString("id") == trackerId }
    val unit = t?.optString("unit").orEmpty()
    fun num(v: Double) = if (v == Math.floor(v) && kotlin.math.abs(v) < 1e12) "%,d".format(v.toLong()) else "%,.1f".format(v)
    fun withUnit(v: Double) = if (unit == "$") "$" + num(v) else (num(v) + if (unit.isNotEmpty()) " $unit" else "")
    Column(
        Modifier.fillMaxWidth().height(height).clickable(onClickLabel = "Open Progress Tracker", onClick = onOpen).padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
            androidx.compose.material3.Icon(tileIcon("progress"), contentDescription = null, modifier = Modifier.size(if (big) 28.dp else 22.dp), tint = MaterialTheme.colorScheme.primary)
            Text(t?.optString("title") ?: "Progress Tracker", Modifier.padding(start = 8.dp), style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        if (t == null) {
            Text(if (Trackers.list == null) "Loading…" else "This tracker is gone or isn't shared with you", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            return@Column
        }
        val goal = t.optDouble("goal", 0.0)
        androidx.compose.foundation.layout.Spacer(Modifier.weight(1f))
        Text(withUnit(t.optDouble("current", 0.0)), style = if (big || tall >= 2) MaterialTheme.typography.headlineSmall else MaterialTheme.typography.titleLarge, maxLines = 1)
        if (goal > 0) {
            if (wide >= 2 || tall >= 2) Text("of " + withUnit(goal), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
            androidx.compose.material3.LinearProgressIndicator(progress = { (t.optDouble("percent", 0.0) / 100).toFloat().coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth())
        }
    }
}

/** A short vertical list to choose one from: tap a row to pick it (the picked row is highlighted). */
@Composable
fun PickList(items: List<Pair<String, String>>, picked: String?, onPick: (String) -> Unit) {
    Column(Modifier.fillMaxWidth().heightIn(max = 320.dp).verticalScroll(rememberScrollState())) {
        items.forEach { (id, title) ->
            val on = id == picked
            Text(
                title,
                Modifier.fillMaxWidth().clip(RoundedCornerShape(10.dp))
                    .background(if (on) MaterialTheme.colorScheme.secondaryContainer else Color.Transparent)
                    .selectable(selected = on, role = Role.RadioButton) { onPick(id) }
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                color = if (on) MaterialTheme.colorScheme.onSecondaryContainer else MaterialTheme.colorScheme.onSurface,
                maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

/** A countdown's own date and name. Shown as it's placed, and from its Edit button. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CountdownTileSetup(current: String?, onSave: (String) -> Unit, onCancel: () -> Unit) {
    val was = current?.let { TileSetup.countdown(it) }
    val utc = remember { SimpleDateFormat("yyyy-MM-dd", Locale.US).apply { timeZone = TimeZone.getTimeZone("UTC") } }
    // The picker works in UTC midnights; the date itself has no time zone (it's a day, wherever you are).
    val start = was?.first?.let { runCatching { utc.parse(it)?.time }.getOrNull() }
        ?: Calendar.getInstance().let { c -> utc.parse(String.format(Locale.US, "%04d-%02d-%02d", c.get(Calendar.YEAR), c.get(Calendar.MONTH) + 1, c.get(Calendar.DAY_OF_MONTH)))?.time }
    val picker = rememberDatePickerState(initialSelectedDateMillis = start)
    var label by remember { mutableStateOf(was?.second.orEmpty()) }
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text("Count down to…") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(label, { label = it.take(40) }, label = { Text("What's happening (\"Beach trip\")") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                DatePicker(picker, title = null, headline = null, showModeToggle = true)
            }
        },
        confirmButton = {
            TextButton(enabled = picker.selectedDateMillis != null && label.isNotBlank(), onClick = {
                onSave(TileSetup.countdownId(utc.format(java.util.Date(picker.selectedDateMillis!!)), label))
            }) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = onCancel) { Text("Cancel") } },
    )
}

/** A countdown to the person's own date: days to go (or since, once it's past) and its name. */
@Composable
fun ChosenCountdownTile(date: String, label: String, height: Dp, wide: Int, tall: Int, big: Boolean, onOpen: () -> Unit) {
    var today by remember { androidx.compose.runtime.mutableIntStateOf(Calendar.getInstance().get(Calendar.DAY_OF_YEAR)) }
    // Ticks over at midnight.
    LaunchedEffect(Unit) { while (true) { kotlinx.coroutines.delay(60_000); today = Calendar.getInstance().get(Calendar.DAY_OF_YEAR) } }
    val days = remember(date, today) { TileSetup.daysUntil(date) }
    GlanceFrame(label.ifEmpty { "Countdown" }, Icons.Filled.HourglassBottom, height, wide, big, onOpen, tall = tall) {
        if (days == null) { Text("Tap Edit while arranging to choose a date.", style = MaterialTheme.typography.bodySmall); return@GlanceFrame }
        if (wide == 1 && tall == 1) {
            Column {
                BigFact(if (days == 0) "Today" else if (days > 0) "${days}d" else "${-days}d ago", Accent2, max = 24)
                Text(label, maxLines = 1, overflow = TextOverflow.Ellipsis, fontSize = 10.sp, lineHeight = 11.sp)
            }
            return@GlanceFrame
        }
        Column {
            BigFact(TileSetup.howLong(days), Accent2)
            Text(label, maxLines = 2, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
            val shown = runCatching { SimpleDateFormat("EEEE d MMMM yyyy", Locale.getDefault()).format(SimpleDateFormat("yyyy-MM-dd", Locale.US).parse(date)!!) }.getOrDefault(date)
            if (tall >= 2) Text(shown, style = MaterialTheme.typography.bodySmall, maxLines = 1)
        }
    }
}

/** Starts a "Start a routine" tile's routine for its people, saying how it went. */
@Composable
fun rememberRoutineStarter(prefs: Prefs): (String) -> Unit {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    return { id ->
        val (rid, who) = TileSetup.routine(id) ?: (null to emptyList())
        scope.launch {
            if (rid == null) { Toast.makeText(context, "This button isn't set up: arrange Home and tap Edit on it.", Toast.LENGTH_LONG).show(); return@launch }
            RoutinePlans.refresh(prefs)
            val r = RoutinePlans.data?.routines?.find { it.list.id == rid }
            if (r == null) { Toast.makeText(context, "That routine is gone, or you can't start it any more. Arrange Home and tap Edit on the button to choose another.", Toast.LENGTH_LONG).show(); return@launch }
            runCatching { Api(prefs.serverUrl, prefs.token).startRoutine(rid, who) }
                .onSuccess { Toast.makeText(context, "${r.list.title} started", Toast.LENGTH_SHORT).show(); RoutinePlans.refresh(prefs) }
                .onFailure { Toast.makeText(context, "Couldn't start ${r.list.title}: ${it.message}", Toast.LENGTH_LONG).show() }
        }
    }
}
