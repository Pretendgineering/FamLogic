package io.github.pretendgineering.famlogic

import androidx.compose.material.icons.Icons
import androidx.compose.material3.Icon
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.IconButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Badge
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.FilterList
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.runtime.CompositionLocalProvider
import android.widget.Toast
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.ImeAction
import kotlinx.coroutines.launch
import org.json.JSONObject
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay

/** Tasks' part names, as the family calls them. */
fun taskPartName(t: Tab): String = when (t) {
    Tab.Lists -> "To-dos & lists"
    Tab.Chores -> Access.name("chores")
    Tab.Routines -> Access.name("routines")
    else -> ""
}

/**
 * Tasks: everything to do in one place. Its parts (To-Do and lists, Chores, Routines) are tabs
 * along the top; each is the same screen it always was. The status bar's space is taken here, so
 * each part's own top bar sits right under the tabs.
 */
@Composable
fun TasksScreen(prefs: Prefs, parts: List<Tab>) {
    if (parts.isEmpty()) return
    // Mine is for someone with things of their own (not a family display).
    val hasMine = prefs.memberId.isNotEmpty() && !Access.isDisplay
    val mine = hasMine && TasksNav.mine
    val part = TasksNav.part?.takeIf { it in parts } ?: parts.first()
    // Live: the server answers as soon as a to-do, list, chore or routine changes anywhere, and
    // what's showing is fetched again (only what this person may see comes back).
    LaunchedEffect(Unit) {
        var v = 0L
        var wasOffline = false
        while (true) {
            val got = runCatching { Api(prefs.serverUrl, prefs.token).call("GET", "/api/tasks/changes?since=$v", timeoutMs = 40_000).optLong("v") }
            val now = got.getOrNull()
            if (now == null) { wasOffline = true; delay(15_000); continue }
            if (TasksLive.shouldRefresh(v, now, wasOffline)) {
                if (Tab.Lists in parts) OddsEnds.refresh(prefs)
                if (Tab.Chores in parts) ChoreBoard.refresh(prefs)
                if (Tab.Routines in parts) RoutinePlans.refresh(prefs)
            }
            v = now
            wasOffline = false
        }
    }
    // One header, like every other module's: each part's own bar, with the filter button at its top
    // right (Mine, To-Do, Chores, Routines, and what Mine shows) instead of rows of buttons.
    val filter: (@Composable () -> Unit)? = if (parts.size > 1 || hasMine) ({ TasksFilterButton(parts, hasMine, mine, part) }) else null
    CompositionLocalProvider(LocalTasksFilter provides filter) {
        if (mine) MyTasks(prefs, parts)
        else when (part) {
            Tab.Lists -> ListsScreen(prefs)
            Tab.Chores -> ChoreBoardScreen(prefs)
            Tab.Routines -> RoutinesScreen(prefs)
            else -> {}
        }
    }
}

/** Inside Tasks: the filter button for a part's header (null elsewhere, where a part stands alone). */
val LocalTasksFilter = staticCompositionLocalOf<(@Composable () -> Unit)?> { null }

/**
 * The filter button at the top right of Tasks: a menu of what to show (Mine, or one part), and on
 * Mine, which kinds. It's highlighted while Mine is narrowed to one kind, so a filter is never hidden.
 */
@Composable
private fun TasksFilterButton(parts: List<Tab>, hasMine: Boolean, mine: Boolean, part: Tab) {
    var open by remember { mutableStateOf(false) }
    val narrowed = mine && TasksNav.mineShows != null
    val showing = if (mine) "Mine" + (TasksNav.mineShows?.let { ", ${taskPartName(it)} only" } ?: "") else taskPartName(part)
    Box {
        IconButton(onClick = { open = true }, modifier = Modifier.semantics { contentDescription = "Filter: showing $showing" }) {
            BadgedBox(badge = { if (narrowed) Badge() }) {
                Icon(Icons.Filled.FilterList, null, tint = if (narrowed) MaterialTheme.colorScheme.primary else LocalContentColor.current)
            }
        }
        DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
            @Composable fun Choice(label: String, on: Boolean, icon: (@Composable () -> Unit)? = null, pick: () -> Unit) = DropdownMenuItem(
                text = { Text(label) }, leadingIcon = icon,
                trailingIcon = { if (on) Icon(Icons.Filled.Check, contentDescription = "Selected") },
                onClick = { pick(); open = false },
                modifier = Modifier.semantics { selected = on },
            )
            Text("Show", Modifier.padding(horizontal = 16.dp, vertical = 6.dp), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (hasMine) Choice("Mine", mine) { TasksNav.mine = true }
            parts.forEach { t -> Choice(taskPartName(t), !mine && t == part, { TabIcon(t, false, 18.dp) }) { TasksNav.part = t; TasksNav.mine = false } }
            if (mine && parts.size > 1) {
                HorizontalDivider()
                Text("In Mine", Modifier.padding(horizontal = 16.dp, vertical = 6.dp), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Choice("Everything", TasksNav.mineShows == null) { TasksNav.mineShows = null }
                parts.forEach { t -> Choice("${taskPartName(t)} only", TasksNav.mineShows == t) { TasksNav.mineShows = t } }
            }
        }
    }
}

/** One thing of mine to do, from any part: what it is, where it's from, and how to tick it. */
private class MyTask(val key: String, val sort: String, val title: String, val sub: String, val tick: suspend (Api) -> Unit)

/**
 * Mine: what's yours today, from every part of Tasks: your open to-dos (on your own list, given
 * to you, or on a list each of you does), your chores that are due, and the steps left of the
 * routines on for you now. Each is ticked right here; a to-do typed here goes on your own list.
 */
@OptIn(androidx.compose.material3.ExperimentalMaterial3Api::class)
@Composable
private fun MyTasks(prefs: Prefs, parts: List<Tab>) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val me = prefs.memberId
    val filter = TasksNav.mineShows?.takeIf { it in parts }
    var adding by remember { mutableStateOf("") }
    LaunchedEffect(Unit) {
        while (true) {
            if (Tab.Lists in parts) OddsEnds.refresh(prefs)
            if (Tab.Chores in parts) ChoreBoard.refresh(prefs)
            if (Tab.Routines in parts) RoutinePlans.refresh(prefs)
            delay(60_000)
        }
    }
    val lists = OddsEnds.data
    val chores = ChoreBoard.list
    val routines = RoutinePlans.data
    val own = lists?.lists?.find { it.personal && me in it.who }
    val rows = buildList {
        if (Tab.Lists in parts && (filter == null || filter == Tab.Lists)) lists?.lists?.forEach { l ->
            l.items.filter { !it.done && !it.notYet && (l == own || it.who == me || (l.each && it.who.isEmpty() && me in l.who)) }.forEach { it ->
                add(MyTask("l" + l.id + it.id, it.due.ifEmpty { "9999" }, it.text,
                    listOfNotNull(if (l == own) "My to-dos" else l.title, it.due.ifEmpty { null }?.let { d -> "due $d" }).joinToString(" · ")) { api -> api.tickListItem(l.id, it.id, true) })
            }
        }
        if (Tab.Chores in parts && (filter == null || filter == Tab.Chores) && chores != null) {
            chores.chores.filter { me in it.who && ChoreBoard.dueNow(it, chores.today) }.forEach { c ->
                add(MyTask("c" + c.id, c.due, c.title,
                    listOfNotNull("Chore", if (c.due.isNotEmpty() && c.due < chores.today) "overdue since ${c.due}" else "due today", if (c.stars > 0) "⭐ ${c.stars}" else null).joinToString(" · ")) { api -> api.choreDone(c.id) })
            }
        }
        if (Tab.Routines in parts && (filter == null || filter == Tab.Routines) && routines != null) {
            routines.activeFor(me).forEach { r ->
                r.list.items.filter { !it.done }.forEach { st ->
                    add(MyTask("r" + r.list.id + st.id, "0000", (if (st.emoji.isNotEmpty()) st.emoji + " " else "") + st.text,
                        "Routine · ${r.list.title}" + if (st.missed) " · ⚑ missed last time" else "") { api ->
                        api.call("POST", "/api/routines/${r.list.id}/items/${st.id}", JSONObject().put("done", true))
                    })
                }
            }
        }
    }.sortedBy { it.sort }
    val refresh: suspend () -> Unit = {
        if (Tab.Lists in parts) OddsEnds.refresh(prefs)
        if (Tab.Chores in parts) ChoreBoard.refresh(prefs)
        if (Tab.Routines in parts) RoutinePlans.refresh(prefs)
    }
    Column(Modifier.fillMaxSize()) {
        TopAppBar(title = { Text("My tasks") }, actions = { LocalTasksFilter.current?.invoke() })
        LazyColumn(Modifier.weight(1f).fillMaxWidth(), contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 96.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            // A to-do of my own, straight onto my own list.
            if (own != null && (lists.canAdd || lists.canEdit)) item(key = "add") {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    OutlinedTextField(adding, { adding = it.take(200) }, placeholder = { Text("A new to-do of mine") }, singleLine = true, modifier = Modifier.weight(1f),
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                        keyboardActions = KeyboardActions(onDone = {
                            val t = adding.trim()
                            if (t.isNotEmpty()) scope.launch {
                                runCatching { Api(prefs.serverUrl, prefs.token).addListItem(own.id, t) }
                                    .onSuccess { adding = ""; OddsEnds.replace(it) }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
                            }
                        }))
                }
            }
            if (lists == null && chores == null && routines == null) item(key = "loading") { Text("Loading…", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            else if (rows.isEmpty()) item(key = "none") { Text("Nothing to do right now.", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            items(rows, key = { it.key }) { t ->
                ElevatedCard(
                    onClick = {
                        scope.launch {
                            runCatching { t.tick(Api(prefs.serverUrl, prefs.token)) }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
                            refresh()
                        }
                    },
                    shape = RoundedCornerShape(16.dp), modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(Modifier.padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                        TickCircle(false, 26.dp)
                        Column(Modifier.padding(start = 12.dp)) {
                            Text(t.title, style = MaterialTheme.typography.bodyLarge)
                            Text(t.sub, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
        }
    }
}

/** Tasks' live updates (GET /api/tasks/changes). */
object TasksLive {
    /** Fetch again: something changed since [prev] (a server restart counts: its version is just
     *  different), or the last tries failed, so what's shown may be from before going offline. */
    fun shouldRefresh(prev: Long, now: Long, wasOffline: Boolean) = wasOffline || (prev != 0L && now != prev)
}
