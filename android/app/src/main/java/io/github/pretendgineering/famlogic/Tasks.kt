package io.github.pretendgineering.famlogic

import android.widget.Toast
import androidx.compose.foundation.horizontalScroll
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
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.FilterChip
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
    Column(Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.statusBars)) {
        if (parts.size > 1 || hasMine) {
            Row(
                Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 12.dp, vertical = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (hasMine) FilterChip(selected = mine, onClick = { TasksNav.mine = true }, label = { Text("Mine") })
                parts.forEach { t ->
                    FilterChip(
                        selected = !mine && t == part,
                        onClick = { TasksNav.part = t; TasksNav.mine = false },
                        label = { Text(taskPartName(t)) },
                        leadingIcon = { TabIcon(t, !mine && t == part, 18.dp) },
                    )
                }
            }
        }
        Box(Modifier.weight(1f)) {
            if (mine) MyTasks(prefs, parts)
            else when (part) {
                Tab.Lists -> ListsScreen(prefs)
                Tab.Chores -> ChoreBoardScreen(prefs)
                Tab.Routines -> RoutinesScreen(prefs)
                else -> {}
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
@Composable
private fun MyTasks(prefs: Prefs, parts: List<Tab>) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val me = prefs.memberId
    var filter by remember { mutableStateOf<Tab?>(null) }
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
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 96.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (parts.size > 1) item(key = "filter") {
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                FilterChip(selected = filter == null, onClick = { filter = null }, label = { Text("All") })
                parts.forEach { t -> FilterChip(selected = filter == t, onClick = { filter = t }, label = { Text(taskPartName(t)) }) }
            }
        }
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

/** Tasks' live updates (GET /api/tasks/changes). */
object TasksLive {
    /** Fetch again: something changed since [prev] (a server restart counts: its version is just
     *  different), or the last tries failed, so what's shown may be from before going offline. */
    fun shouldRefresh(prev: Long, now: Long, wasOffline: Boolean) = wasOffline || (prev != 0L && now != prev)
}
