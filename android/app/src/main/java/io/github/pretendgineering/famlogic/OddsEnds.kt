package io.github.pretendgineering.famlogic

import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.lazy.staggeredgrid.rememberLazyStaggeredGridState
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.zIndex
import androidx.compose.foundation.lazy.staggeredgrid.LazyVerticalStaggeredGrid
import androidx.compose.foundation.lazy.staggeredgrid.StaggeredGridCells
import androidx.compose.foundation.lazy.staggeredgrid.StaggeredGridItemSpan
import androidx.compose.foundation.lazy.staggeredgrid.itemsIndexed
import androidx.compose.material3.Checkbox
import androidx.compose.material3.FilterChip
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.PushPin
import androidx.compose.material.icons.outlined.PushPin as PushPinOutline
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject

/**
 * Lists: shared lists (shopping, packing) and to-dos. Each is a Markdown note
 * in the vault (Lists/, To-dos/), so the console, Obsidian and an AI agent all see
 * the same items.
 */
data class ListItem(val id: String, val text: String, val done: Boolean, val who: String, val due: String, val section: String,
    /** Routines: the item's picture (an emoji), for children who don't read yet. */
    val emoji: String = "",
    /** A fence's name: arriving there while it's not done sends a reminder. */
    val fence: String = "",
    /** The fence reminder is for leaving there, not arriving. */
    val fenceLeave: Boolean = false,
    /** The person may delete it: who added it, or an admin (being able to tick it isn't enough). */
    val canDelete: Boolean = false,
    /** A link that goes with it, opened by tapping the link itself (not the tick). */
    val url: String = "",
    /** Points for doing it, paid once to whoever it's for (or whoever ticks it). */
    val points: Int = 0,
    /** A routine for several people: who has done this step this time round (each ticks their own). */
    val doneBy: List<String> = emptyList(),
    /** A routine's step that wasn't done last time it was on (for this person). */
    val missed: Boolean = false,
    /** Not before this day (YYYY-MM-DD); until then [notYet], and left out of what's to do now. */
    val starts: String = "", val notYet: Boolean = false,
    /** Its other starts and ends: at a time on its start day, once someone it's for gets somewhere,
     *  by a day (and time), or when they leave somewhere. [ended]: why it ended without being done
     *  (still not done, and [notYet]: out of what's to do now). None of these is a reminder. */
    val startTime: String = "", val startArrive: String = "", val endsAt: String = "", val endLeave: String = "", val ended: String = "",
    /** The items on this list it waits for, and whether one of them is still to do ([notYet] until then). */
    val after: List<String> = emptyList(), val waiting: Boolean = false)
/** A plain line on a list, kept for reference (a gate code, a link): nothing to tick. */
data class ListRef(val id: String, val text: String, val url: String = "", val section: String = "")
data class FamilyList(val id: String, val title: String, val kind: String, val who: List<String>, val items: List<ListItem>,
    /** Pinned to the top by this person (each person pins their own). */
    val pinned: Boolean = false,
    /** The person may retire it: who made it, or an admin. */
    val canDelete: Boolean = false,
    /** Someone's own To-Do list (theirs alone; [who] says whose). */
    val personal: Boolean = false,
    /** Your own list: who you let look at it, and who may also change it. */
    val view: List<String> = emptyList(), val edit: List<String> = emptyList(),
    /** Someone else's list you have only because they shared it: "view" or "edit" ("" otherwise). */
    val access: String = "",
    /** A bonus for finishing the whole list, paid once. */
    val points: Int = 0,
    /** A list for several people that each of them does: each ticks their own. */
    val each: Boolean = false,
    /** Lines kept for reference, not ticked. */
    val refs: List<ListRef> = emptyList(),
    /** Starts once someone it's for gets to one of these places; until then it's [waiting]. [started]: the day it did. */
    val startArrive: List<String> = emptyList(), val waiting: Boolean = false, val started: String = "",
    /** Ends at a day (and time), or once someone it's for leaves one of [endLeave]; [endedWhy]: why it did
     *  (its items not done ended with it). */
    val ends: String = "", val endLeave: List<String> = emptyList(), val endedWhy: String = "",
    /** Unticks itself to be used again: a repeat as chores have, or "done" for once it's all done. [resetsOn]: the next day it will. */
    val resets: String = "", val resetsOn: String = "")
data class ListsData(val lists: List<FamilyList>, val canEdit: Boolean, val canAdd: Boolean,
    /** This person is an admin who can turn on Admin Mode, and whether it's on for this answer. */
    val canAdminMode: Boolean = false, val adminMode: Boolean = false,
    /** A parent, who puts points on items and lists. */
    val canPoints: Boolean = false,
    /** The order this person dragged their checklists into (empty: never). */
    val order: List<String> = emptyList()) {
    /** The lists' ids as shown: the person's own checklist leads (after pinned ones) until they drag it elsewhere. */
    fun shownOrder(me: String): List<String> {
        val ids = lists.map { it.id }.toMutableList()
        val own = lists.indexOfFirst { it.personal && it.who.firstOrNull() == me }
        if (me.isEmpty() || own <= 0 || lists[own].id in order) return ids
        val l = lists[own]
        ids.removeAt(own)
        val to = if (l.pinned) 0 else lists.filter { it.id != l.id }.indexOfFirst { !it.pinned }.let { if (it < 0) ids.size else it }
        ids.add(to, l.id)
        return ids
    }
}

/**
 * Admin Mode: an admin's admin authority, used only when they turn it on. Off, they're like any
 * grown-up: To-Do shows their own lists and the shared ones, and they delete only what they added.
 * On, To-Do also shows children's own checklists (with whose each is), and they can delete what others
 * added to the family's and children's things, everywhere (Steward too). Another grown-up's own
 * things stay theirs, Admin Mode or not. It takes their password (AdminModeHost asks), and lasts until
 * turned off, the app is closed or its time is up; a banner shows while it's on, and the server checks
 * it on every request.
 */
object AdminMode {
    var on by mutableStateOf(false)
    /** The password is being asked for. */
    var asking by mutableStateOf(false)
    /** How long it lasts from when it was switched on, as the server said. */
    var seconds by mutableStateOf(0)

    fun ask() { asking = true }
    suspend fun enter(prefs: Prefs, password: String) {
        seconds = Api(prefs.serverUrl, prefs.token).enterAdminMode(password)
        on = true; asking = false
    }
    /** Off here at once, and the server is told. */
    suspend fun leave(prefs: Prefs) {
        on = false
        runCatching { Api(prefs.serverUrl, prefs.token).leaveAdminMode() }
    }
}

private fun parseList(o: JSONObject): FamilyList {
    val items = o.optJSONArray("items") ?: JSONArray()
    val who = o.optJSONArray("who") ?: JSONArray()
    return FamilyList(
        o.optString("id"), o.optString("title"), o.optString("kind"),
        (0 until who.length()).map { who.getString(it) },
        (0 until items.length()).map { i ->
            items.getJSONObject(i).let { ListItem(it.optString("id"), it.optString("text"), it.optBoolean("done"), it.optString("who"), it.optString("due"), it.optString("section"), it.optString("emoji"), it.optString("fence"), it.optBoolean("fenceLeave"), it.optBoolean("canDelete"), it.optString("url"), it.optInt("points"),
                doneBy = ids(it.optJSONArray("doneBy")), starts = it.optString("starts"), notYet = it.optBoolean("notYet"),
                startTime = it.optString("startTime"), startArrive = it.optString("startArrive"), endsAt = it.optString("endsAt"), endLeave = it.optString("endLeave"), after = ids(it.optJSONArray("after")), waiting = it.optBoolean("waiting"), ended = it.optString("ended")) }
        },
        o.optBoolean("pinned"),
        o.optBoolean("canDelete"),
        o.optBoolean("personal"),
        ids(o.optJSONArray("view")), ids(o.optJSONArray("edit")),
        o.optString("access"),
        o.optInt("points"),
        o.optBoolean("each"),
        (o.optJSONArray("refs") ?: JSONArray()).let { a -> (0 until a.length()).map { i -> a.getJSONObject(i).let { ListRef(it.optString("id"), it.optString("text"), it.optString("url"), it.optString("section")) } } },
        ids(o.optJSONArray("startArrive")), o.optBoolean("waiting"), o.optString("started"),
        if (o.optString("kind") == "routine") "" else o.optString("ends"), ids(o.optJSONArray("endLeave")), o.optString("endedWhy"),
        o.optString("resets"), o.optString("resetsOn"),
    )
}

private fun ids(a: JSONArray?): List<String> = (0 until (a?.length() ?: 0)).map { a!!.getString(it) }

/** Shares your own list (the whole choice each time); the names a role keeps to looking come back too. */
suspend fun Api.shareList(id: String, view: List<String>, edit: List<String>): Pair<FamilyList, List<String>> {
    val o = call("PUT", "/api/lists/$id/sharing", JSONObject().put("view", JSONArray(view)).put("edit", JSONArray(edit)))
    return parseList(o.getJSONObject("list")) to ids(o.optJSONArray("viewOnly"))
}

suspend fun Api.lists(): ListsData {
    val o = call("GET", "/api/lists")
    val arr = o.optJSONArray("lists") ?: JSONArray()
    return ListsData((0 until arr.length()).map { parseList(arr.getJSONObject(it)) }, o.optBoolean("canEdit"), o.optBoolean("canAdd"),
        o.optBoolean("canAdminMode"), o.optBoolean("adminMode"), o.optBoolean("canPoints"),
        o.optJSONArray("order")?.let { a -> (0 until a.length()).map { a.getString(it) } }.orEmpty())
}
suspend fun Api.createList(title: String, kind: String, who: List<String>): FamilyList =
    parseList(call("POST", "/api/lists", JSONObject().put("title", title).put("kind", kind).put("who", JSONArray(who))))
suspend fun Api.addListItem(id: String, text: String, who: String = "", section: String = "", fence: String = ""): FamilyList =
    parseList(call("POST", "/api/lists/$id/items", JSONObject().put("text", text).put("who", who).put("section", section).put("fence", fence)))
/** Adds a line kept for reference (no tick box). */
suspend fun Api.addListRef(id: String, text: String): FamilyList =
    parseList(call("POST", "/api/lists/$id/items", JSONObject().put("text", text).put("ref", true)))
/** Changes a reference line's words (its link stays). */
suspend fun Api.editListRef(id: String, ref: String, text: String): FamilyList =
    parseList(call("POST", "/api/lists/$id/items/$ref", JSONObject().put("text", text)))
/** Sets (or, with "", clears) an item's fence reminder: on arriving there, or on [leave]. */
suspend fun Api.setItemFence(id: String, item: String, fence: String, leave: Boolean = false): FamilyList =
    parseList(call("POST", "/api/lists/$id/items/$item", JSONObject().put("fence", fence).put("fenceLeave", leave)))
suspend fun Api.tickListItem(id: String, item: String, done: Boolean): FamilyList =
    parseList(call("POST", "/api/lists/$id/items/$item", JSONObject().put("done", done)))
/** Changes an item's words, who it's for and its day (fence and ticked stay). */
suspend fun Api.editListItem(id: String, item: String, text: String, who: String, due: String, url: String? = null, points: Int? = null, starts: String? = null,
                             conds: ItemConds? = null): FamilyList =
    parseList(call("POST", "/api/lists/$id/items/$item", JSONObject().put("text", text).put("who", who).put("due", due).apply {
        if (starts != null) put("starts", starts)
        if (conds != null) put("startTime", conds.startTime).put("startArrive", conds.startArrive).put("endsAt", conds.endsAt).put("endLeave", conds.endLeave)
        conds?.after?.let { put("after", JSONArray(it)) }
        if (url != null) put("url", url)
        if (points != null) put("points", points)
    }))
/** "Make it a checklist": the item becomes a list of its own (returned), named after it, and comes off this one. */
suspend fun Api.itemToList(id: String, item: String): FamilyList =
    parseList(call("POST", "/api/lists/$id/items/$item/list").getJSONObject("list"))
/** A bonus for finishing the whole list (0: none); a parent sets it. */
suspend fun Api.setListPoints(id: String, points: Int): FamilyList =
    parseList(call("POST", "/api/lists/$id/points", JSONObject().put("points", points)))
/** Whether each person a list is for does it (their own ticks), or any one of them for everyone. */
suspend fun Api.setListEach(id: String, each: Boolean): FamilyList =
    parseList(call("PUT", "/api/lists/$id/each", JSONObject().put("each", each)))
/** The list waits until someone it's for gets to [place] ("": it doesn't wait). */
suspend fun Api.setListStart(id: String, place: String): FamilyList =
    parseList(call("PUT", "/api/lists/$id/start", JSONObject().put("arrive", JSONArray(listOfNotNull(place.ifEmpty { null })))))
/** When a list ends: a day ("YYYY-MM-DD" or "YYYY-MM-DD HH:MM", "" for none) and/or on leaving a place ("" for none). */
suspend fun Api.setListEnd(id: String, ends: String, leave: String): FamilyList =
    parseList(call("PUT", "/api/lists/$id/start", JSONObject().put("ends", ends).put("endLeave", JSONArray(listOfNotNull(leave.ifEmpty { null })))))

/** When a list unticks itself ("" for never); [on]: the first day it does ("": one repeat from today). */
suspend fun Api.setListResets(id: String, every: String, on: String = ""): FamilyList =
    parseList(call("PUT", "/api/lists/$id/resets", JSONObject().put("every", every).put("on", on)))
/** Unticks everything on it now. */
suspend fun Api.resetList(id: String): FamilyList = parseList(call("POST", "/api/lists/$id/reset", JSONObject()))

internal val RESETS = listOf("" to "Never", "done" to "The day after it's all done", "day" to "Every day", "weekdays" to "Weekdays", "week" to "Every week", "2 weeks" to "Every 2 weeks", "month" to "Every month")

/** When a list unticks itself, in words; null if it doesn't. */
internal fun resetsText(l: FamilyList): String? = when {
    l.resets.isEmpty() -> null
    l.resets == "done" -> "Resets " + l.resetsOn.ifEmpty { "the day after it's all done" }
    else -> "Resets ${ChoreBoard.repeatText(l.resets).lowercase()}" + if (l.resetsOn.isEmpty()) "" else ", next ${l.resetsOn}"
}

/** An item's other starts and ends (see [ListItem]); "" for none. */
data class ItemConds(val startTime: String, val startArrive: String, val endsAt: String, val endLeave: String,
                     /** What it waits for; null: as it was. */
                     val after: List<String>? = null)

/** What a task waits for, in words: "waiting for Run the machine". [names]: id → what it's called, for those this person sees. */
internal fun waitsText(after: List<String>, waiting: Boolean, names: Map<String, String>): String? =
    if (after.isEmpty()) null else (if (waiting) "waiting for " else "after ") + after.joinToString(" and ") { names[it] ?: "something else" }

/** Choosing what a task waits for: one of [options] (id → what it's called), or nothing. */
@Composable
internal fun AfterPicker(options: Map<String, String>, chosen: String, onPick: (String) -> Unit) {
    if (options.isEmpty() && chosen.isEmpty()) return
    OptionPicker("Waits for", listOf("") + (options.keys + listOfNotNull(chosen.ifEmpty { null })), chosen, onPick) { if (it.isEmpty()) "Nothing" else options[it] ?: "Something else" }
}

/** A to-do's starts and ends, in words: "once at School", "ended: left School"… */
fun condText(it: ListItem): List<String> = if (it.done) emptyList() else listOfNotNull(
    it.startTime.ifEmpty { null }?.takeIf { _ -> it.ended.isEmpty() }?.let { t -> "starts at $t" },
    it.startArrive.ifEmpty { null }?.takeIf { _ -> it.ended.isEmpty() }?.let { p -> if (it.notYet) "once at $p" else "started at $p" },
    it.ended.ifEmpty { null }?.let { w -> "ended: $w" },
    it.endsAt.ifEmpty { null }?.takeIf { _ -> it.ended.isEmpty() }?.let { e -> "ends $e" },
    it.endLeave.ifEmpty { null }?.takeIf { _ -> it.ended.isEmpty() }?.let { p -> "ends on leaving $p" },
)
/** The order this person keeps their lists in (theirs, on every device; pinned ones stay first). */
suspend fun Api.setListOrder(ids: List<String>) { call("PUT", "/api/me/list-order", JSONObject().put("order", JSONArray(ids))) }
/** A list's name, kind and who it's for, after it's made (null: unchanged). Someone's own list only renames. */
suspend fun Api.editListDetails(id: String, title: String, kind: String?, who: List<String>?): FamilyList =
    parseList(call("PATCH", "/api/lists/$id", JSONObject().put("title", title).apply {
        if (kind != null) put("kind", kind)
        if (who != null) put("who", JSONArray(who))
    }))
suspend fun Api.pinList(id: String, pinned: Boolean) { call("POST", "/api/lists/$id/pin", JSONObject().put("pinned", pinned)) }
suspend fun Api.removeListItem(id: String, item: String): FamilyList = parseList(call("POST", "/api/lists/$id/items/$item/delete"))
suspend fun Api.clearList(id: String): FamilyList = parseList(call("POST", "/api/lists/$id/clear"))
suspend fun Api.archiveList(id: String) { call("POST", "/api/lists/$id/delete") }

object OddsEnds {
    var data by mutableStateOf<ListsData?>(null)
    /** A checklist to open when Checklists next shows (from its own Home tile). */
    var openList by mutableStateOf<String?>(null)
    suspend fun refresh(prefs: Prefs) {
        val got = runCatching { Api(prefs.serverUrl, prefs.token).lists() }
        // No longer an admin: Admin Mode goes off, and the usual view comes back.
        if (AdminMode.on && got.exceptionOrNull()?.message.orEmpty().contains("Admin Mode")) { AdminMode.on = false; return refresh(prefs) }
        data = got.getOrDefault(data)
        if (AdminMode.on && data?.canAdminMode == false) AdminMode.on = false
    }
    fun replace(l: FamilyList) {
        val d = data ?: return
        data = d.copy(lists = d.lists.map { if (it.id == l.id) l.copy(pinned = it.pinned) else it })
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ListsScreen(prefs: Prefs, openList: String? = null) {
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    var open by remember { mutableStateOf(openList) }
    LaunchedEffect(OddsEnds.openList) { OddsEnds.openList?.let { open = it; OddsEnds.openList = null } }
    var making by remember { mutableStateOf(false) }
    var people by remember { mutableStateOf<List<Member>>(emptyList()) }
    LaunchedEffect(Unit) { runCatching { people = Api(prefs.serverUrl, prefs.token).members(Long.MAX_VALUE / 2).members } }
    LaunchedEffect(AdminMode.on) { // again at once when Admin Mode is turned on or off (from anywhere)
        while (true) {
            OddsEnds.refresh(prefs)
            delay(15_000)
        }
    }
    val data = OddsEnds.data
    data?.lists?.find { it.id == open }?.let { l ->
        ListView(prefs, l, data, people) { open = null }
        return
    }
    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(Access.name("todos")) },
                actions = {
                    LocalTasksFilter.current?.invoke()
                    if (data?.canAdminMode == true) TextButton(onClick = { if (AdminMode.on) scope.launch { AdminMode.leave(prefs); OddsEnds.refresh(prefs) } else AdminMode.ask() }) {
                        Text(if (AdminMode.on) "Leave Admin Mode" else "Admin Mode")
                    }
                },
            )
        },
        floatingActionButton = {
            if (data?.canEdit == true || data?.canAdd == true) {
                ExtendedFloatingActionButton(onClick = { making = true }, icon = { Icon(Icons.Filled.Add, null) }, text = { Text("New checklist") }, modifier = Modifier.pageFab())
            }
        },
    ) { padding ->
        if (data == null) {
            Box(Modifier.padding(padding).fillMaxSize(), contentAlignment = Alignment.Center) { Text("Loading…") }
            return@Scaffold
        }
        // Each list is a box, like a note on a board: its name and first few things, tickable here.
        // Tap a box to open it full screen; press and hold it, then drag, to move it (your own
        // order, kept on every device; pinned lists stay first).
        val grid = rememberLazyStaggeredGridState()
        val haptics = LocalHapticFeedback.current
        // While dragging, the boxes follow this order; it's saved when the box is let go.
        var order by remember { mutableStateOf(data.shownOrder(prefs.memberId)) }
        var dragging by remember { mutableStateOf<String?>(null) }
        val latest by rememberUpdatedState(data)
        // A refresh (every 15 s) brings the saved order, but never moves a box out from under a finger.
        LaunchedEffect(data.lists) { if (dragging == null) order = data.shownOrder(prefs.memberId) }
        var dragBy by remember { mutableStateOf(Offset.Zero) }
        val shown = order.mapNotNull { id -> data.lists.find { it.id == id } } + data.lists.filter { it.id !in order }
        fun save(ids: List<String>) = scope.launch {
            runCatching { Api(prefs.serverUrl, prefs.token).setListOrder(ids) }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
            OddsEnds.refresh(prefs)
        }
        fun move(id: String, to: Int) {
            val ids = shown.map { it.id }.filter { it != id }.toMutableList()
            ids.add(to.coerceIn(0, ids.size), id)
            order = ids
            save(ids)
        }
        // The dragged box swaps places with the box under its middle as it goes (pinned and
        // unpinned lists don't mix: pinned ones always come first).
        fun dragTo(id: String) {
            val info = grid.layoutInfo.visibleItemsInfo
            val me = info.find { it.key == id } ?: return
            val mid = Offset(me.offset.x + dragBy.x + me.size.width / 2f, me.offset.y + dragBy.y + me.size.height / 2f)
            val over = info.find { it.key != id && it.key is String && (it.key as String) in order &&
                mid.x >= it.offset.x && mid.x <= it.offset.x + it.size.width && mid.y >= it.offset.y && mid.y <= it.offset.y + it.size.height } ?: return
            val pinned = { k: Any -> latest.lists.find { it.id == k }?.pinned == true }
            if (pinned(over.key) != pinned(id)) return
            val ids = order.toMutableList()
            val to = ids.indexOf(over.key as String)
            ids.remove(id); ids.add(to, id)
            order = ids
            // The box now sits where the other one was: keep it under the finger.
            dragBy += Offset((me.offset.x - over.offset.x).toFloat(), (me.offset.y - over.offset.y).toFloat())
            haptics.performHapticFeedback(HapticFeedbackType.SegmentTick)
        }
        LazyVerticalStaggeredGrid(StaggeredGridCells.Adaptive(160.dp), Modifier.padding(padding).fillMaxSize(), state = grid, contentPadding = PaddingValues(12.dp, 8.dp, 12.dp, 96.dp),
            verticalItemSpacing = 10.dp, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            // (while Admin Mode is on, the banner along the bottom says so, on every screen)
            if (AdminMode.on && data.canAdminMode) item(key = "admin-mode", span = StaggeredGridItemSpan.FullLine) {
                Text("Children's own checklists are shown too, with whose each is. Other grown-ups' own checklists stay theirs.", style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if (data.lists.isEmpty()) item(key = "none", span = StaggeredGridItemSpan.FullLine) { Text("No checklists yet.", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            itemsIndexed(shown, key = { _, it -> it.id }) { at, l ->
                val left = l.items.count { !it.done }
                val whose = if (l.personal || l.access.isNotEmpty()) {
                    if (l.who.firstOrNull() == prefs.memberId) "your own checklist" + (if (l.view.size + l.edit.size > 0) " · shared" else "")
                    else (people.find { it.id == l.who.firstOrNull() }?.name ?: "Someone") + "'s own checklist" + when (l.access) {
                        "view" -> " · shared with you to look at"; "edit" -> " · shared with you to change"; else -> ""
                    }
                } else l.who.mapNotNull { id -> people.find { it.id == id }?.name }.joinToString(", ")
                val meta = listOfNotNull(if (l.kind == "todos") "To-dos" else "List", whose.ifEmpty { null }, if (left == 0) "all done" else "$left to go").joinToString(" · ")
                val canMove = !Access.isDisplay && shown.size > 1
                val held = dragging == l.id
                ElevatedCard(shape = RoundedCornerShape(20.dp), modifier = Modifier.fillMaxWidth()
                    .then(if (canMove) Modifier.pointerInput(l.id) {
                        detectDragGesturesAfterLongPress(
                            onDragStart = { dragging = l.id; dragBy = Offset.Zero; haptics.performHapticFeedback(HapticFeedbackType.LongPress) },
                            onDrag = { change, amount -> change.consume(); dragBy += amount; dragTo(l.id) },
                            onDragEnd = { dragging = null; dragBy = Offset.Zero; if (order != latest.shownOrder(prefs.memberId)) save(order) },
                            onDragCancel = { dragging = null; dragBy = Offset.Zero; order = latest.shownOrder(prefs.memberId) },
                        )
                    } else Modifier)
                    // The held box lifts and follows the finger (the gesture above isn't moved by this).
                    .then(if (held) Modifier.zIndex(1f).graphicsLayer { translationX = dragBy.x; translationY = dragBy.y; scaleX = 1.04f; scaleY = 1.04f; shadowElevation = 16f } else Modifier.animateItem())
                    .clip(RoundedCornerShape(20.dp))
                    // A hold without a drag does nothing (so it never opens the list by surprise).
                    .combinedClickable(onClickLabel = "Open ${l.title}", onLongClick = if (canMove) ({}) else null, onClick = { open = l.id })
                    .semantics {
                        if (canMove) customActions = listOfNotNull(
                            if (at > 0) CustomAccessibilityAction("Move earlier") { move(l.id, at - 1); true } else null,
                            if (at < shown.size - 1) CustomAccessibilityAction("Move later") { move(l.id, at + 1); true } else null,
                        )
                    }) {
                    Column(Modifier.padding(start = 14.dp, end = 4.dp, top = 10.dp, bottom = 12.dp)) {
                        Row(verticalAlignment = Alignment.Top) {
                            Text(l.title, style = MaterialTheme.typography.titleMedium, modifier = Modifier.weight(1f).padding(top = 6.dp))
                            // Each person pins their own lists to the top (not in easy view, which keeps things still).
                            if (!Access.big && !Access.isDisplay) IconButton(onClick = {
                                scope.launch { runCatching { Api(prefs.serverUrl, prefs.token).pinList(l.id, !l.pinned) }; OddsEnds.refresh(prefs) }
                            }) {
                                Icon(if (l.pinned) Icons.Filled.PushPin else Icons.Outlined.PushPinOutline, contentDescription = if (l.pinned) "Unpin" else "Pin to the top",
                                    tint = if (l.pinned) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = .6f),
                                    modifier = Modifier.size(18.dp))
                            }
                        }
                        Text(meta, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(end = 10.dp))
                        // The first few things still to do, ticked right here (not on a list shared with you to look at).
                        val todo = l.items.filter { !it.done }
                        todo.take(5).forEach { it ->
                            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(end = 8.dp)) {
                                Checkbox(checked = false, enabled = l.access != "view", modifier = Modifier.size(36.dp), onCheckedChange = { _ ->
                                    scope.launch {
                                        runCatching { Api(prefs.serverUrl, prefs.token).tickListItem(l.id, it.id, true) }
                                            .onSuccess { got -> OddsEnds.replace(got) }.onFailure { e -> Toast.makeText(context, e.message, Toast.LENGTH_LONG).show() }
                                    }
                                })
                                Text(it.text, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium,
                                    color = if (it.notYet) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface)
                            }
                        }
                        if (todo.size > 5) Text("+${todo.size - 5} more", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 2.dp))
                    }
                }
            }
        }
    }
    if (making) NewListDialog(prefs, people, data?.canEdit == true) { made ->
        making = false
        if (made != null) scope.launch { OddsEnds.refresh(prefs); open = made.id }
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
private fun ListView(prefs: Prefs, l: FamilyList, data: ListsData, people: List<Member>, onBack: () -> Unit) {
    BackHandler(onBack = onBack)
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var text by remember { mutableStateOf("") }
    var menu by remember { mutableStateOf(false) }
    var editing by remember { mutableStateOf<ListItem?>(null) }
    var refEditing by remember { mutableStateOf<ListRef?>(null) }
    var addingRef by remember { mutableStateOf(false) }
    var sharing by remember { mutableStateOf(false) }
    var details by remember { mutableStateOf(false) }
    var settingPoints by remember { mutableStateOf(false) }
    var settingResets by remember { mutableStateOf(false) }
    val uri = androidx.compose.ui.platform.LocalUriHandler.current
    val api = { Api(prefs.serverUrl, prefs.token) }
    // Shared with you to look at: no ticking, adding or changing (the server holds to it too).
    val viewOnly = l.access == "view"
    val mine = l.personal && l.who.firstOrNull() == prefs.memberId
    val big = Access.big || Access.younger
    fun act(block: suspend () -> FamilyList) = scope.launch {
        runCatching { block() }.onSuccess { OddsEnds.replace(it) }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
    }
    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(l.title) },
                navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back") } },
                actions = {
                    if (data.canAdd && !viewOnly) Box {
                        IconButton(onClick = { menu = true }) { Icon(Icons.Filled.MoreVert, contentDescription = "More") }
                        DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                            if (data.canEdit) DropdownMenuItem(text = { Text(if (l.personal) "Rename…" else "Name, kind and who it's for…") }, onClick = { menu = false; details = true })
                            if (mine) DropdownMenuItem(text = { Text(if (l.view.size + l.edit.size > 0) "Sharing…" else "Share this checklist…") }, onClick = { menu = false; sharing = true })
                            DropdownMenuItem(text = { Text("Add a line for reference…") }, onClick = { menu = false; addingRef = true })
                            if (data.canPoints) DropdownMenuItem(text = { Text(if (l.points > 0) "Points for finishing: ${l.points}…" else "Points for finishing…") }, onClick = { menu = false; settingPoints = true })
                            // A list for several people: done once by any of them, or by each of them.
                            if (data.canEdit && l.who.size >= 2) DropdownMenuItem(
                                text = { Text(if (l.each) "Done once, by any of them" else "Each of them does it") },
                                onClick = { menu = false; act { api().setListEach(l.id, !l.each) } },
                            )
                            // A list that waits until someone it's for gets to a place (nothing is sent when it starts).
                            if (data.canEdit && l.access != "view") {
                                prefs.fenceNames.values.distinct().sorted().forEach { f ->
                                    if (f !in l.startArrive) DropdownMenuItem(text = { Text("Start once someone gets to $f") }, onClick = { menu = false; act { api().setListStart(l.id, f) } })
                                }
                                if (l.startArrive.isNotEmpty()) DropdownMenuItem(text = { Text("Start any time (don't wait)") }, onClick = { menu = false; act { api().setListStart(l.id, "") } })
                                // And end: on a day, or once someone it's for leaves a place. What isn't done ends with it.
                                DropdownMenuItem(text = { Text(if (l.ends.isEmpty()) "End on a day…" else "Ends ${l.ends}: change…") }, onClick = {
                                    menu = false
                                    pickDayTime(context, l.ends) { v -> act { api().setListEnd(l.id, v, l.endLeave.firstOrNull() ?: "") } }
                                })
                                prefs.fenceNames.values.distinct().sorted().forEach { f ->
                                    if (f !in l.endLeave) DropdownMenuItem(text = { Text("End once someone leaves $f") }, onClick = { menu = false; act { api().setListEnd(l.id, l.ends, f) } })
                                }
                                if (l.ends.isNotEmpty() || l.endLeave.isNotEmpty()) DropdownMenuItem(text = { Text("Don't end on its own") }, onClick = { menu = false; act { api().setListEnd(l.id, "", "") } })
                            }
                            // It can untick itself, to be used again. (Not someone's own list, where one-off things go.)
                            if (data.canEdit && !l.personal) DropdownMenuItem(text = { Text(if (l.resets.isEmpty()) "Reset itself…" else "${resetsText(l)}…") }, onClick = { menu = false; settingResets = true })
                            if (data.canEdit && l.items.any { it.done || it.doneBy.isNotEmpty() }) DropdownMenuItem(text = { Text("Untick everything") }, onClick = { menu = false; act { api().resetList(l.id) } })
                            // Clearing takes away the ticked items this person may delete; others' stay.
                            if (l.items.any { it.done && it.canDelete }) DropdownMenuItem(text = { Text("Clear ticked items") }, onClick = { menu = false; act { api().clearList(l.id) } })
                            if (l.canDelete) DropdownMenuItem(text = { Text("Retire this checklist") }, onClick = {
                                menu = false
                                scope.launch { runCatching { api().archiveList(l.id) }; OddsEnds.refresh(prefs); onBack() }
                            })
                        }
                    }
                },
            )
        },
    ) { padding ->
        Column(Modifier.padding(padding).fillMaxSize().imePadding()) {
            LazyColumn(Modifier.weight(1f).fillMaxWidth(), contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 16.dp)) {
                if (l.endedWhy.isNotEmpty() || l.ends.isNotEmpty() || l.endLeave.isNotEmpty()) item(key = "ends") {
                    Text(if (l.endedWhy.isNotEmpty()) "Ended (${l.endedWhy}): what wasn't done stays not done. Change when it ends to open it again."
                        else listOfNotNull(l.ends.ifEmpty { null }?.let { "Ends $it" }, l.endLeave.ifEmpty { null }?.let { "ends once someone leaves ${it.joinToString(" or ")}" }).joinToString(", ") + ".",
                        style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(vertical = 4.dp))
                }
                resetsText(l)?.let { t -> item(key = "resets") {
                    Text("$t.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(vertical = 4.dp))
                } }
                if (l.startArrive.isNotEmpty()) item(key = "waiting") {
                    Text(if (l.waiting) "Waiting: starts once someone it's for gets to ${l.startArrive.joinToString(" or ")}."
                        else "Started ${l.started} (on getting to ${l.startArrive.joinToString(" or ")}).",
                        style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(vertical = 4.dp))
                }
                val sections = (l.items.filter { !it.done } + l.items.filter { it.done }).groupBy { if (it.done) "\u0000done" else it.section }
                sections.forEach { (section, its) ->
                    if (section == "\u0000done") item(key = "hd") { Text("Done", style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.primary, modifier = Modifier.padding(top = 12.dp)) }
                    else if (section.isNotEmpty()) item(key = "h$section") { Text(section, style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.primary, modifier = Modifier.padding(top = 12.dp)) }
                    items(its, key = { it.id }) { it ->
                        var itemMenu by remember { mutableStateOf(false) }
                        Box {
                            // A list each person does, seen by someone it isn't for: who's done it so far.
                            val doneBy = if (l.each && !it.done && it.doneBy.isNotEmpty() && prefs.memberId !in l.who)
                                "done by " + it.doneBy.mapNotNull { id -> people.find { p -> p.id == id }?.name }.joinToString(", ") else null
                            val sub = listOfNotNull(people.find { p -> p.id == it.who }?.name, it.starts.takeIf { s -> s.isNotEmpty() && !it.done && it.ended.isEmpty() }?.let { s -> (if (it.notYet) "from " else "since ") + s }, if (it.done || it.ended.isNotEmpty()) null else waitsText(it.after, it.waiting, l.items.associate { x -> x.id to x.text }), *condText(it).toTypedArray(), it.due.ifEmpty { null }?.let { d -> "due $d" }, it.fence.ifEmpty { null }?.let { f -> if (it.fenceLeave) "leaving $f" else "at $f" }, doneBy).joinToString(" · ")
                            ListItemRow(it.text, it.done, it.url, sub, it.points, big, tickable = !viewOnly,
                                onTick = { act { api().tickListItem(l.id, it.id, !it.done) } },
                                onLongPress = { if (data.canAdd) itemMenu = true },
                                onOpenLink = { u -> runCatching { uri.openUri(u) } })
                            DropdownMenu(expanded = itemMenu, onDismissRequest = { itemMenu = false }) {
                                // A fence: arriving there while it's not done sends a reminder.
                                // It goes off the moment you get there (or go), each visit until it's ticked.
                                prefs.fenceNames.values.distinct().sorted().forEach { f ->
                                    if (f != it.fence || it.fenceLeave) DropdownMenuItem(text = { Text("Remind at $f") }, onClick = { itemMenu = false; act { api().setItemFence(l.id, it.id, f) } })
                                    if (f != it.fence || !it.fenceLeave) DropdownMenuItem(text = { Text("Remind leaving $f") }, onClick = { itemMenu = false; act { api().setItemFence(l.id, it.id, f, leave = true) } })
                                }
                                if (it.fence.isNotEmpty()) DropdownMenuItem(text = { Text("No fence reminder") }, onClick = { itemMenu = false; act { api().setItemFence(l.id, it.id, "") } })
                                DropdownMenuItem(text = { Text("Change…") }, onClick = { itemMenu = false; editing = it })
                                if (it.canDelete && !it.done) DropdownMenuItem(text = { Text("Make it a checklist") }, onClick = {
                                    itemMenu = false
                                    scope.launch {
                                        runCatching { api().itemToList(l.id, it.id) }
                                            .onSuccess { made -> OddsEnds.refresh(prefs); Toast.makeText(context, "\"${made.title}\" is a checklist now", Toast.LENGTH_SHORT).show() }
                                            .onFailure { e -> Toast.makeText(context, e.message, Toast.LENGTH_LONG).show() }
                                    }
                                })
                                if (it.canDelete) DropdownMenuItem(text = { Text("Remove") }, onClick = { itemMenu = false; act { api().removeListItem(l.id, it.id) } })
                            }
                        }
                    }
                }
                // Lines kept for reference: no tick; a long press changes or removes one.
                if (l.refs.isNotEmpty()) item(key = "refs-h") { Text("For reference", style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.primary, modifier = Modifier.padding(top = 12.dp)) }
                items(l.refs, key = { it.id }) { rf ->
                    var refMenu by remember { mutableStateOf(false) }
                    Box {
                        Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp))
                            .combinedClickable(enabled = data.canAdd && !viewOnly, onClick = {}, onLongClick = { refMenu = true })
                            .padding(vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                            Text("•", modifier = Modifier.padding(horizontal = 8.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
                            Column(Modifier.weight(1f)) {
                                Text(rf.text, style = MaterialTheme.typography.bodyLarge)
                                if (rf.section.isNotEmpty()) Text(rf.section, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                if (rf.url.isNotEmpty()) {
                                    val host = runCatching { android.net.Uri.parse(rf.url).host?.removePrefix("www.") }.getOrNull() ?: rf.url
                                    Text("🔗 $host", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.primary, textDecoration = TextDecoration.Underline,
                                        modifier = Modifier.clip(RoundedCornerShape(6.dp)).clickable(onClickLabel = "Open the link") { runCatching { uri.openUri(rf.url) } }.padding(vertical = 6.dp, horizontal = 2.dp))
                                }
                            }
                        }
                        DropdownMenu(expanded = refMenu, onDismissRequest = { refMenu = false }) {
                            DropdownMenuItem(text = { Text("Change…") }, onClick = { refMenu = false; refEditing = rf })
                            DropdownMenuItem(text = { Text("Remove") }, onClick = { refMenu = false; act { api().removeListItem(l.id, rf.id) } })
                        }
                    }
                }
                if (l.items.isEmpty()) item { Text("Nothing on this checklist yet.", color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 8.dp)) }
                if (viewOnly) item(key = "view-only") {
                    Text("Shared with you to look at. Only its owner changes it.", style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 12.dp))
                }
            }
            if (data.canAdd && !viewOnly) Row(Modifier.fillMaxWidth().padding(8.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                OutlinedTextField(text, { text = it.take(200) }, Modifier.weight(1f), placeholder = { Text("Add an item") }, singleLine = true, shape = RoundedCornerShape(24.dp))
                if (text.isBlank() && Access.can("voice") && Voice.listener(context, prefs.serverFeatures) != null) {
                    TalkButton(prefs, 48.dp, onText = { said -> if (said.isNotBlank()) act { api().addListItem(l.id, said) } })
                } else IconButton(onClick = { val t = text.trim(); text = ""; if (t.isNotEmpty()) act { api().addListItem(l.id, t) } }) {
                    Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "Add")
                }
            }
        }
    }
    editing?.let { e ->
        EditItemDialog(e, people, data.canPoints, prefs.fenceNames.values.distinct().sorted(),
            others = l.items.filter { it.id != e.id && !it.done }.associate { it.id to it.text }, onDismiss = { editing = null }) { t, w, d, u, p, st, c ->
            editing = null
            act { api().editListItem(l.id, e.id, t, w, d, u, p, st, c) }
        }
    }
    if (addingRef || refEditing != null) {
        val was = refEditing
        var t by remember(was) { mutableStateOf(was?.text ?: "") }
        AlertDialog(
            onDismissRequest = { addingRef = false; refEditing = null },
            title = { Text(if (was == null) "A line for reference" else "Change the line") },
            text = {
                OutlinedTextField(t, { t = it.take(200) }, label = { Text("Words") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
                    supportingText = { Text("Kept with the checklist to look at, like a code or where something is. Nothing to tick.") })
            },
            confirmButton = {
                TextButton(enabled = t.isNotBlank(), onClick = {
                    val words = t.trim(); addingRef = false; refEditing = null
                    act { if (was == null) api().addListRef(l.id, words) else api().editListRef(l.id, was.id, words) }
                }) { Text("Save") }
            },
            dismissButton = { TextButton(onClick = { addingRef = false; refEditing = null }) { Text("Cancel") } },
        )
    }
    if (settingPoints) {
        var n by remember { mutableStateOf(if (l.points > 0) l.points.toString() else "") }
        AlertDialog(
            onDismissRequest = { settingPoints = false },
            title = { Text("Points for finishing") },
            text = {
                OutlinedTextField(n, { n = it.filter(Char::isDigit).take(4) }, label = { Text("Points (0 for none)") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                    supportingText = { Text("Paid once when every item is done, to whoever the checklist is for (or whoever finishes it).") })
            },
            confirmButton = { TextButton(onClick = { settingPoints = false; act { api().setListPoints(l.id, (n.toIntOrNull() ?: 0).coerceIn(0, 1000)) } }) { Text("Save") } },
            dismissButton = { TextButton(onClick = { settingPoints = false }) { Text("Cancel") } },
        )
    }
    if (settingResets) ResetsDialog(l, onDismiss = { settingResets = false }) { every, on ->
        settingResets = false
        act { api().setListResets(l.id, every, on) }
    }
    if (details) ListDetailsDialog(l, people.filter { it.usesTasks && !it.display }, onDismiss = { details = false }) { title, kind, who ->
        details = false
        act { api().editListDetails(l.id, title, kind, who) }
    }
    if (sharing) ShareListDialog(l, people.filter { it.id != prefs.memberId && it.usesTasks && !it.display }, onDismiss = { sharing = false }) { view, edit ->
        sharing = false
        scope.launch {
            runCatching { api().shareList(l.id, view, edit) }
                .onSuccess { (got, limited) ->
                    OddsEnds.replace(got)
                    if (limited.isNotEmpty()) Toast.makeText(context, limited.joinToString(", ") + " can only look: their access doesn't allow changing checklists", Toast.LENGTH_LONG).show()
                }
                .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
        }
    }
}

/** Sharing your own list: each person can look at it, or also change it; admins get only what you share. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ShareListDialog(l: FamilyList, people: List<Member>, onDismiss: () -> Unit, onSave: (List<String>, List<String>) -> Unit) {
    var choice by remember { mutableStateOf(people.associate { p -> p.id to (if (p.id in l.edit) "edit" else if (p.id in l.view) "view" else "") }) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Share ${l.title}") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text("Only the people you choose see your own checklist. \"Look and change\" lets them tick, add and change things, not delete yours or share it on.",
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                if (people.isEmpty()) Text("There's nobody else in the family to share with yet.")
                people.forEach { p ->
                    Column {
                        Text(p.name, style = MaterialTheme.typography.labelLarge)
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            listOf("" to "Not shared", "view" to "Look", "edit" to "Look and change").forEach { (k, t) ->
                                FilterChip(selected = choice[p.id] == k, onClick = { choice = choice + (p.id to k) }, label = { Text(t) })
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = { onSave(choice.filterValues { it == "view" }.keys.toList(), choice.filterValues { it == "edit" }.keys.toList()) }) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
    )
}

/** When a checklist unticks itself: how often, and the next day it will. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun ResetsDialog(l: FamilyList, onDismiss: () -> Unit, onSave: (String, String) -> Unit) {
    val context = LocalContext.current
    var every by remember { mutableStateOf(l.resets) }
    var on by remember { mutableStateOf(l.resetsOn) }
    val repeats = every.isNotEmpty() && every != "done"
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Reset itself") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Everything on it is unticked, ready to use again." + if (l.points > 0 || l.items.any { it.points > 0 }) " Its points can be earned again each time." else "",
                    style = MaterialTheme.typography.bodyMedium)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    (RESETS + listOfNotNull(l.resets.takeIf { r -> RESETS.none { it.first == r } }?.let { it to ChoreBoard.repeatText(it) })).forEach { (id, label) ->
                        FilterChip(selected = every == id, onClick = { every = id; on = if (id == l.resets) l.resetsOn else "" }, label = { Text(label) })
                    }
                }
                if (repeats) TextButton(onClick = {
                    val d = runCatching { java.time.LocalDate.parse(on) }.getOrElse { java.time.LocalDate.now().plusDays(1) }
                    android.app.DatePickerDialog(context, { _, y, m, day -> on = "%04d-%02d-%02d".format(y, m + 1, day) }, d.year, d.monthValue - 1, d.dayOfMonth)
                        .apply { datePicker.minDate = System.currentTimeMillis() + 24 * 3600_000L }.show()
                }) { Text(if (on.isEmpty()) "Choose the first day…" else "Next: $on") }
            }
        },
        confirmButton = { TextButton(onClick = { onSave(every, if (repeats) on else "") }) { Text("Save") } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
    )
}

/** Changing an item after it's made: its words, who it's for and its day. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun EditItemDialog(item: ListItem, people: List<Member>, canPoints: Boolean, places: List<String>, others: Map<String, String>, onDismiss: () -> Unit,
                           onSave: (String, String, String, String, Int?, String, ItemConds) -> Unit) {
    val context = LocalContext.current
    var text by remember { mutableStateOf(item.text) }
    var url by remember { mutableStateOf(item.url) }
    var points by remember { mutableStateOf(if (item.points > 0) item.points.toString() else "") }
    var who by remember { mutableStateOf(item.who) }
    var due by remember { mutableStateOf(item.due) }
    var starts by remember { mutableStateOf(item.starts) }
    var startTime by remember { mutableStateOf(item.startTime) }
    var startArrive by remember { mutableStateOf(item.startArrive) }
    var endsAt by remember { mutableStateOf(item.endsAt) }
    var endLeave by remember { mutableStateOf(item.endLeave) }
    var after by remember { mutableStateOf(item.after.firstOrNull() ?: "") }
    var more by remember { mutableStateOf(item.startTime.isNotEmpty() || item.startArrive.isNotEmpty() || item.endsAt.isNotEmpty() || item.endLeave.isNotEmpty()) }
    fun pick(cur: String, set: (String) -> Unit) {
        val c = java.util.Calendar.getInstance()
        val p = cur.split("-").mapNotNull { it.toIntOrNull() }
        val (y, m, d) = if (p.size == 3) Triple(p[0], p[1] - 1, p[2]) else Triple(c.get(java.util.Calendar.YEAR), c.get(java.util.Calendar.MONTH), c.get(java.util.Calendar.DAY_OF_MONTH))
        android.app.DatePickerDialog(context, { _, yy, mm, dd -> set("%04d-%02d-%02d".format(yy, mm + 1, dd)) }, y, m, d).show()
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Change item") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(text, { text = it.take(200) }, label = { Text("Item") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                val whoCan = people.filter { it.usesTasks && !it.display }
                OptionPicker("Who", listOf("") + whoCan.map { it.id }, who, { who = it }) { id -> whoCan.find { it.id == id }?.name ?: "Anyone" }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    TextButton(onClick = {
                        val c = java.util.Calendar.getInstance()
                        val p = due.split("-").mapNotNull { it.toIntOrNull() }
                        val (y, m, d) = if (p.size == 3) Triple(p[0], p[1] - 1, p[2]) else Triple(c.get(java.util.Calendar.YEAR), c.get(java.util.Calendar.MONTH), c.get(java.util.Calendar.DAY_OF_MONTH))
                        android.app.DatePickerDialog(context, { _, yy, mm, dd -> due = "%04d-%02d-%02d".format(yy, mm + 1, dd) }, y, m, d).show()
                    }) { Text(if (due.isEmpty()) "Add a day" else "Due: $due") }
                    if (due.isNotEmpty()) TextButton(onClick = { due = "" }) { Text("No day") }
                }
                // Not before a day: until then it isn't on anyone's to-dos now, and its fence stays quiet.
                Row(verticalAlignment = Alignment.CenterVertically) {
                    TextButton(onClick = { pick(starts) { starts = it } }) { Text(if (starts.isEmpty()) "Starts on a day…" else "Starts: $starts") }
                    if (starts.isNotEmpty()) TextButton(onClick = { starts = ""; startTime = "" }) { Text("Now") }
                }
                // Another item on the list first: until that's done, this isn't something to do now.
                AfterPicker(others, after) { after = it }
                // Its other starts and ends. None is a reminder: until it starts, and once it ends, it's
                // simply not on anyone's to-do now. Ending isn't doing: it stays not done.
                if (!more) TextButton(onClick = { more = true }) { Text("Starts and ends…") }
                else {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        TextButton(onClick = {
                            val (h, m) = startTime.split(":").mapNotNull { it.toIntOrNull() }.let { if (it.size == 2) it[0] to it[1] else 15 to 0 }
                            android.app.TimePickerDialog(context, { _, hh, mm -> startTime = "%02d:%02d".format(hh, mm); if (starts.isEmpty()) starts = java.time.LocalDate.now().toString() }, h, m, android.text.format.DateFormat.is24HourFormat(context)).show()
                        }) { Text(if (startTime.isEmpty()) "Starts at a time…" else "Starts at $startTime") }
                        if (startTime.isNotEmpty()) TextButton(onClick = { startTime = "" }) { Text("Any time") }
                    }
                    if (places.isNotEmpty() || startArrive.isNotEmpty()) {
                        OptionPicker("Starts once they get to", listOf("") + (places + listOfNotNull(startArrive.ifEmpty { null })).distinct(), startArrive, { startArrive = it }) { it.ifEmpty { "Anywhere" } }
                    }
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        TextButton(onClick = { pickDayTime(context, endsAt) { endsAt = it } }) { Text(if (endsAt.isEmpty()) "Ends on a day…" else "Ends $endsAt") }
                        if (endsAt.isNotEmpty()) TextButton(onClick = { endsAt = "" }) { Text("Doesn't end") }
                    }
                    if (places.isNotEmpty() || endLeave.isNotEmpty()) {
                        OptionPicker("Ends when they leave", listOf("") + (places + listOfNotNull(endLeave.ifEmpty { null })).distinct(), endLeave, { endLeave = it }) { it.ifEmpty { "Nowhere" } }
                    }
                }
                OutlinedTextField(url, { url = it.take(500).trim() }, label = { Text("Link (optional)") }, placeholder = { Text("https://…") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri), modifier = Modifier.fillMaxWidth())
                if (canPoints) OutlinedTextField(points, { points = it.filter(Char::isDigit).take(4) }, label = { Text("Points for doing it") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = { TextButton(enabled = text.isNotBlank(), onClick = { onSave(text.trim(), who, due, url.trim(), if (canPoints) (points.toIntOrNull() ?: 0).coerceIn(0, 1000) else null, starts,
            ItemConds(if (starts.isEmpty()) "" else startTime, startArrive, endsAt, endLeave,
                listOfNotNull(after.ifEmpty { null }).takeIf { after != (item.after.firstOrNull() ?: "") })) }) { Text("Save") } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
    )
}

/** One list item: tapping the row ticks it; its link (if any) is its own tap target and only
 *  opens the link, never ticks (see ListItemRowTest). */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun ListItemRow(text: String, done: Boolean, url: String, sub: String, points: Int, big: Boolean, tickable: Boolean,
                onTick: () -> Unit, onLongPress: () -> Unit, onOpenLink: (String) -> Unit) {
    Row(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp))
            .combinedClickable(enabled = tickable, onClickLabel = if (done) "Untick" else "Tick off", onClick = onTick, onLongClick = onLongPress)
            .padding(vertical = if (big) 12.dp else 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        TickCircle(done, if (big) 34.dp else 26.dp)
        Column(Modifier.padding(start = 12.dp).weight(1f)) {
            Text(text, style = if (big) MaterialTheme.typography.titleLarge else MaterialTheme.typography.bodyLarge,
                textDecoration = if (done) TextDecoration.LineThrough else null,
                color = if (done) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface)
            if (sub.isNotEmpty()) Text(sub, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            // A link: its own tap target, apart from ticking the item.
            if (url.isNotEmpty()) {
                val host = runCatching { android.net.Uri.parse(url).host?.removePrefix("www.") }.getOrNull() ?: url
                Text("🔗 $host", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.primary,
                    textDecoration = TextDecoration.Underline,
                    modifier = Modifier.clip(RoundedCornerShape(6.dp)).clickable(onClickLabel = "Open the link") { onOpenLink(url) }
                        .padding(vertical = 6.dp, horizontal = 2.dp))
            }
        }
        if (points > 0) Text("⭐ $points", style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(start = 8.dp))
    }
}

@Composable
fun TickCircle(done: Boolean, size: Dp) {
    Box(
        Modifier.size(size).clip(CircleShape)
            .background(if (done) MaterialTheme.colorScheme.primary else androidx.compose.ui.graphics.Color.Transparent)
            .border(2.5.dp, if (done) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline, CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        if (done) Icon(Icons.Filled.Check, contentDescription = "Done", tint = MaterialTheme.colorScheme.onPrimary, modifier = Modifier.size(size * 0.65f))
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ListDetailsDialog(l: FamilyList, people: List<Member>, onDismiss: () -> Unit, onSave: (String, String?, List<String>?) -> Unit) {
    var title by remember { mutableStateOf(l.title) }
    var kind by remember { mutableStateOf(if (l.kind == "todos") "todos" else "list") }
    var who by remember { mutableStateOf(l.who.toSet()) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(if (l.personal) "Rename" else "Name, kind and who it's for") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.verticalScroll(rememberScrollState())) {
                OutlinedTextField(title, { title = it.take(60) }, label = { Text("Name") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                if (l.personal) Text("An own checklist stays its owner's: only its name changes.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                else {
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        FilterChip(selected = kind == "list", onClick = { kind = "list" }, label = { Text("Shared list") })
                        FilterChip(selected = kind == "todos", onClick = { kind = "todos" }, label = { Text("To-dos") })
                    }
                    PeoplePicker(people, who, { who = it }, label = "For", none = "The whole family")
                }
            }
        },
        confirmButton = {
            TextButton(enabled = title.isNotBlank(), onClick = {
                if (l.personal) onSave(title.trim(), null, null)
                else onSave(title.trim(), kind.takeIf { it != l.kind }, who.toList().takeIf { who != l.who.toSet() })
            }) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
    )
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun NewListDialog(prefs: Prefs, people: List<Member>, canEdit: Boolean, onDone: (FamilyList?) -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var title by remember { mutableStateOf("") }
    var kind by remember { mutableStateOf(if (canEdit) "list" else "todos") }
    var who by remember { mutableStateOf(setOfNotNull(prefs.memberId.ifBlank { null })) }
    AlertDialog(
        onDismissRequest = { onDone(null) },
        title = { Text("New checklist") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(title, { title = it.take(60) }, label = { Text("Name") }, placeholder = { Text("e.g. Shopping, Beach trip") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                if (canEdit) {
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        FilterChip(selected = kind == "list", onClick = { kind = "list" }, label = { Text("Shared list") })
                        FilterChip(selected = kind == "todos", onClick = { kind = "todos" }, label = { Text("To-dos") })
                    }
                    if (kind == "todos") {
                        PeoplePicker(people.filter { it.role != "dependent" }, who, { who = it }, label = "Whose", none = "The family's")
                    }
                }
            }
        },
        confirmButton = {
            TextButton(enabled = title.isNotBlank(), onClick = {
                scope.launch {
                    runCatching { Api(prefs.serverUrl, prefs.token).createList(title.trim(), kind, if (kind == "todos") who.toList() else emptyList()) }
                        .onSuccess { onDone(it) }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
                }
            }) { Text("Make it") }
        },
        dismissButton = { TextButton(onClick = { onDone(null) }) { Text("Cancel") } },
    )
}

/** The home tile: the first list's open items (a mini checklist when big enough). */
@Composable
fun ListsTile(prefs: Prefs, height: Dp, wide: Int, tall: Int, big: Boolean, listId: String? = null, onOpen: () -> Unit) {
    val scope = rememberCoroutineScope()
    LaunchedEffect(Unit) {
        while (true) {
            OddsEnds.refresh(prefs)
            delay(60_000)
        }
    }
    // One chosen checklist (gone or no longer yours: says so), or else your first one.
    val l = if (listId == null) OddsEnds.data?.lists?.firstOrNull() else OddsEnds.data?.lists?.find { it.id == listId }
    val open = l?.items?.filter { !it.done }.orEmpty()
    Column(Modifier.fillMaxWidth().height(height).clickable(onClickLabel = "Open ${Access.name("todos")}", onClick = onOpen).padding(14.dp)) {
        TileHead(wide, big, l?.title ?: Access.name("todos"), icon = { ModuleIcon("todos", if (big) 32.dp else 26.dp) })
        if (l == null) {
            Spacer(Modifier.weight(1f)); Text(if (listId != null && OddsEnds.data != null) "This checklist is gone or isn't shared with you" else "No checklists yet", color = MaterialTheme.colorScheme.onSurfaceVariant); return@Column
        }
        if (tall >= 2 || wide >= 2) {
            androidx.compose.foundation.layout.BoxWithConstraints(Modifier.fillMaxWidth().weight(1f).padding(top = 6.dp)) {
                val fit = (maxHeight / 32.dp).toInt().coerceAtLeast(1) * (if (tall == 1) 1 else 1)
                Column {
                    if (open.isEmpty()) Text("All done", color = MaterialTheme.colorScheme.onSurfaceVariant)
                    val n = if (open.size > fit) fit - 1 else fit
                    open.take(n).forEach { it ->
                        Row(Modifier.fillMaxWidth().height(32.dp).clickable {
                            scope.launch { runCatching { Api(prefs.serverUrl, prefs.token).tickListItem(l.id, it.id, true) }.onSuccess { OddsEnds.replace(it) } }
                        }, verticalAlignment = Alignment.CenterVertically) {
                            TickCircle(false, 22.dp)
                            Text(it.text, Modifier.padding(start = 10.dp), maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                    }
                    if (open.size > n) Text("and ${open.size - n} more", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        } else {
            Spacer(Modifier.weight(1f))
            // "3 to do" for a to-do list, "3 left" for a list like Shopping.
            Text(if (open.isEmpty()) "All done" else if (l?.kind == "todos") "${open.size} to do" else "${open.size} left", style = if (big) MaterialTheme.typography.headlineSmall else MaterialTheme.typography.titleLarge)
        }
    }
}

/** Picks a day, then (optionally) a time: "YYYY-MM-DD" if the time is cancelled, else "YYYY-MM-DD HH:MM". */
fun pickDayTime(context: android.content.Context, cur: String, set: (String) -> Unit) {
    val now = java.util.Calendar.getInstance()
    val p = cur.take(10).split("-").mapNotNull { it.toIntOrNull() }
    val (y, m, d) = if (p.size == 3) Triple(p[0], p[1] - 1, p[2]) else Triple(now.get(java.util.Calendar.YEAR), now.get(java.util.Calendar.MONTH), now.get(java.util.Calendar.DAY_OF_MONTH))
    android.app.DatePickerDialog(context, { _, yy, mm, dd ->
        val day = "%04d-%02d-%02d".format(yy, mm + 1, dd)
        val t = cur.drop(11).split(":").mapNotNull { it.toIntOrNull() }
        android.app.TimePickerDialog(context, { _, hh, mi -> set("$day %02d:%02d".format(hh, mi)) },
            if (t.size == 2) t[0] else 18, if (t.size == 2) t[1] else 0, android.text.format.DateFormat.is24HourFormat(context))
            .apply { setOnCancelListener { set(day) } }.show()
    }, y, m, d).show()
}
