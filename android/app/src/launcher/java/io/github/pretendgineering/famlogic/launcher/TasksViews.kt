package io.github.pretendgineering.famlogic.launcher

import android.widget.Toast
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.itemsIndexed
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import java.text.SimpleDateFormat
import java.util.Locale
import kotlinx.coroutines.launch
import org.json.JSONObject

/** A row with a round tick: ticked (in the accent) or not. */
@Composable
private fun TickRow(text: String, sub: String, done: Boolean, look: Look, modifier: Modifier = Modifier, pic: String = "", onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    val ink = if (focused) look.onAccent else look.ink
    Row(
        modifier.fillMaxWidth().tvFocus(look, look.card, 18.dp, grow = 1.015f, fill = true) { focused = it }.clickable(onClick = onClick).padding(horizontal = 18.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.size(30.dp).clip(CircleShape).background(if (done) (if (focused) look.onAccent else look.accent) else Color.Transparent)
                .border(2.dp, if (focused) look.onAccent else if (done) look.accent else look.soft, CircleShape),
            contentAlignment = Alignment.Center,
        ) { if (done) Icon(Icons.Filled.Check, null, tint = if (focused) look.accent else look.onAccent, modifier = Modifier.size(20.dp)) }
        if (pic.isNotEmpty()) Text(pic, Modifier.padding(start = 12.dp), fontSize = 22.sp)
        Column(Modifier.padding(start = 14.dp).weight(1f)) {
            Text(text, color = if (done && !focused) look.soft else ink, fontSize = 19.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (sub.isNotEmpty()) Text(sub, color = if (focused) look.onAccent.copy(alpha = .8f) else look.soft, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

/** Runs a change on the server, then refreshes the board; a short message if it didn't work. */
@Composable
private fun rememberAct(api: Api, reload: () -> Unit): (suspend Api.() -> Unit) -> Unit {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    return { f ->
        scope.launch {
            runCatching { api.f() }.onSuccess { reload() }
                .onFailure { Toast.makeText(context, it.message ?: "Couldn't save that", Toast.LENGTH_LONG).show() }
        }
    }
}

/**
 * Whether a grown-up made this part View only for this display (Settings → Family display):
 * the TV then shows it and says so when ticked, instead of trying and failing.
 */
@Composable
private fun rememberViewOnly(board: JSONObject?, part: String): () -> Boolean {
    val context = LocalContext.current
    val viewOnly = board?.optJSONObject("access")?.optString(part) == "view"
    return {
        if (viewOnly) Toast.makeText(context, "This display can show ${Access.name(part)}, not change it", Toast.LENGTH_LONG).show()
        viewOnly
    }
}

@Composable
@OptIn(ExperimentalFoundationApi::class)
/** [kids]: a kids' tablet's children (empty elsewhere); "who did it?" offers only them. */
internal fun ChoresTv(api: Api, board: JSONObject?, look: Look, kids: List<String>, reload: () -> Unit, onBack: () -> Unit) {
    val names = boardNames(board)
    val c = board?.optJSONObject("chores")
    val today = c?.optString("today").orEmpty().ifEmpty { todayIso() }
    val all = objs(c?.optJSONArray("chores"))
    fun doneToday(ch: JSONObject) = objs(ch.optJSONArray("done")).firstOrNull()?.optString("date") == today
    val due = all.filter { !it.optBoolean("finished") && !it.optBoolean("notYet") && !doneToday(it) && (it.optString("due").isEmpty() || it.optString("due") <= today) }.sortedBy { it.optString("due") }
    val done = all.filter { doneToday(it) }
    // Ticked here straight away; the board catches up a moment later.
    var ticked by remember { mutableStateOf(setOf<String>()) }
    var unticked by remember { mutableStateOf(setOf<String>()) }
    var askWho by remember { mutableStateOf<JSONObject?>(null) }
    val act = rememberAct(api, reload)
    val viewOnly = rememberViewOnly(board, "chores")
    fun tick(ch: JSONObject, by: String) {
        if (viewOnly()) return
        val id = ch.optString("id")
        ticked = ticked + id; unticked = unticked - id
        act { call("POST", "/api/chores/$id/done", JSONObject().put("by", by)) }
    }
    val first = remember { FocusRequester() }
    ViewFrame(Access.name("chores"), look, onBack, start = if (due.isNotEmpty() || done.isNotEmpty()) first else null, bleed = true) {
        if (due.isEmpty() && done.isEmpty()) { Empty("All done for today.", look); return@ViewFrame }
        CompositionLocalProvider(LocalBringIntoViewSpec provides CalmScroll) {
            LazyColumn(Modifier.widthIn(max = 900.dp).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(start = 6.dp, end = 6.dp, top = 6.dp, bottom = 28.dp)) {
                if (due.isNotEmpty()) item { Heading("To do", look) }
                itemsIndexed(due, key = { _, ch -> "d" + ch.optString("id") }) { i, ch ->
                    val id = ch.optString("id")
                    val who = strs(ch.optJSONArray("who"))
                    val late = ch.optString("due").let { it.isNotEmpty() && it < today }
                    val sub = listOfNotNull(whoText(who, names).ifEmpty { "Anyone" }, if (late) "overdue" else null, ch.optInt("stars").takeIf { it > 0 }?.let { "★ $it" }).joinToString(" · ")
                    TickRow(ch.optString("title"), sub, id in ticked, look, if (i == 0) Modifier.focusRequester(first) else Modifier) {
                        if (id in ticked) return@TickRow
                        // One person's chore is theirs; a shared one (or anyone's) asks who did it.
                        val can = if (kids.isEmpty()) who else who.filter { it in kids }.ifEmpty { kids }
                        if (can.size == 1) tick(ch, can[0]) else askWho = ch
                    }
                }
                if (done.isNotEmpty()) item { Heading("Done today", look) }
                itemsIndexed(done, key = { _, ch -> "t" + ch.optString("id") }) { i, ch ->
                    val id = ch.optString("id")
                    val by = objs(ch.optJSONArray("done")).firstOrNull()?.optString("by").orEmpty()
                    TickRow(ch.optString("title"), names[by]?.let { "Done by $it" } ?: "Done", id !in unticked, look,
                        if (i == 0 && due.isEmpty()) Modifier.focusRequester(first) else Modifier) {
                        if (id in unticked || viewOnly()) return@TickRow
                        unticked = unticked + id
                        act { call("POST", "/api/chores/$id/undo", JSONObject().put("date", today)) }
                    }
                }
            }
        }
    }
    askWho?.let { ch ->
        val tagged = strs(ch.optJSONArray("who")).filter { it in names }
        val who = if (kids.isEmpty()) tagged.ifEmpty { names.keys.toList() } else tagged.filter { it in kids }.ifEmpty { kids.filter { it in names } }
        TvMenu("Who did ${ch.optString("title")}?", who.map { id -> (names[id] ?: id) to { tick(ch, id) } }, look) { askWho = null }
    }
}

@Composable
@OptIn(ExperimentalFoundationApi::class)
internal fun RoutinesTv(api: Api, board: JSONObject?, look: Look, reload: () -> Unit, onBack: () -> Unit) {
    val names = boardNames(board)
    val r = board?.optJSONObject("routines")
    val now = r?.optJSONObject("now") ?: JSONObject()
    val onNow = now.keys().asSequence().groupBy({ now.optString(it) }, { it })
    // The ones on right now first, then every other routine (open one to tick its steps).
    val routines = objs(r?.optJSONArray("routines")).sortedBy { if (it.optString("id") in onNow) 0 else 1 }
    var open by remember { mutableStateOf(setOf<String>()) }
    var flipped by remember { mutableStateOf(mapOf<String, Boolean>()) } // "routine/item" -> done, until the board catches up
    LaunchedEffect(board) { flipped = emptyMap() }
    val act = rememberAct(api, reload)
    val viewOnly = rememberViewOnly(board, "routines")
    val first = remember { FocusRequester() }
    ViewFrame(Access.name("routines"), look, onBack, start = if (routines.isNotEmpty()) first else null, bleed = true) {
        if (routines.isEmpty()) { Empty("No routines yet. Make them in the app or the console.", look); return@ViewFrame }
        CompositionLocalProvider(LocalBringIntoViewSpec provides CalmScroll) {
            LazyColumn(Modifier.widthIn(max = 900.dp).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(start = 6.dp, end = 6.dp, top = 6.dp, bottom = 28.dp)) {
                routines.forEachIndexed { i, rt ->
                    val id = rt.optString("id")
                    val who = onNow[id].orEmpty()
                    val expanded = id in onNow || id in open
                    item(key = "r$id") {
                        val sub = when {
                            who.isNotEmpty() -> "On now · " + if (who.size >= names.size) "Everyone" else whoText(who, names)
                            expanded -> "Press OK to fold away"
                            else -> "Press OK to open"
                        }
                        OpenRow(rt.optString("title"), sub, look, modifier = if (i == 0) Modifier.focusRequester(first) else Modifier) {
                            if (id !in onNow) open = if (id in open) open - id else open + id
                        }
                    }
                    if (expanded) objs(rt.optJSONArray("items")).forEach { it ->
                        val key = "$id/${it.optString("id")}"
                        val done = flipped[key] ?: it.optBoolean("done")
                        item(key = key) {
                            TickRow(it.optString("text"), whoText(listOfNotNull(it.optString("who").takeIf { w -> w.isNotEmpty() }), names), done, look, Modifier.padding(start = 28.dp), pic = it.optString("emoji")) {
                                if (viewOnly()) return@TickRow
                                flipped = flipped + (key to !done)
                                act { call("POST", "/api/routines/$id/items/${it.optString("id")}", JSONObject().put("done", !done)) }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
@OptIn(ExperimentalFoundationApi::class)
internal fun ListsTv(api: Api, board: JSONObject?, look: Look, reload: () -> Unit, onBack: () -> Unit) {
    val names = boardNames(board)
    val lists = objs(board?.optJSONObject("lists")?.optJSONArray("lists")).filter { objs(it.optJSONArray("items")).isNotEmpty() }
    var open by remember { mutableStateOf<Set<String>?>(null) }
    val shown = open ?: lists.take(2).map { it.optString("id") }.toSet() // the first two start open
    var flipped by remember { mutableStateOf(mapOf<String, Boolean>()) }
    LaunchedEffect(board) { flipped = emptyMap() }
    val act = rememberAct(api, reload)
    val viewOnly = rememberViewOnly(board, "todos")
    val first = remember { FocusRequester() }
    ViewFrame(Access.name("todos"), look, onBack, start = if (lists.isNotEmpty()) first else null, bleed = true) {
        if (lists.isEmpty()) { Empty("Nothing on the checklists.", look); return@ViewFrame }
        CompositionLocalProvider(LocalBringIntoViewSpec provides CalmScroll) {
            LazyColumn(Modifier.widthIn(max = 900.dp).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(start = 6.dp, end = 6.dp, top = 6.dp, bottom = 28.dp)) {
                lists.forEachIndexed { i, l ->
                    val id = l.optString("id")
                    val items = objs(l.optJSONArray("items")).sortedBy { if (flipped["$id/${it.optString("id")}"] ?: it.optBoolean("done")) 1 else 0 }
                    val left = items.count { !(flipped["$id/${it.optString("id")}"] ?: it.optBoolean("done")) }
                    item(key = "l$id") {
                        OpenRow(l.optString("title"), if (left == 0) "All done" else "$left left", look, modifier = if (i == 0) Modifier.focusRequester(first) else Modifier) {
                            open = if (id in shown) shown - id else shown + id
                        }
                    }
                    if (id in shown) items.forEach { it ->
                        val key = "$id/${it.optString("id")}"
                        val done = flipped[key] ?: it.optBoolean("done")
                        val due = it.optString("due").takeIf { d -> d.isNotEmpty() }?.let { d ->
                            runCatching { SimpleDateFormat("EEE d MMM", Locale.getDefault()).format(SimpleDateFormat("yyyy-MM-dd", Locale.US).parse(d)!!) }.getOrDefault(d)
                        }
                        item(key = key) {
                            TickRow(it.optString("text"), listOfNotNull(names[it.optString("who")], due, if (it.optBoolean("notYet") && !done) "not yet" else null).joinToString(" · "), done, look, Modifier.padding(start = 28.dp)) {
                                if (viewOnly()) return@TickRow
                                flipped = flipped + (key to !done)
                                act { call("POST", "/api/lists/$id/items/${it.optString("id")}", JSONObject().put("done", !done)) }
                            }
                        }
                    }
                }
            }
        }
    }
}
