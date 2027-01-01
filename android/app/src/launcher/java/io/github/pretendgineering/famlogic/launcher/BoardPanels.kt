package io.github.pretendgineering.famlogic.launcher

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale
import org.json.JSONArray
import org.json.JSONObject

// The board's panels and what each one lists.

/** Where panels go: side by side on a wide screen, stacked on an upright one. [part] is a panel's share of the room. */
private class PanelScope(val part: (Float) -> Modifier)

@Composable
private fun Panels(modifier: Modifier, content: @Composable PanelScope.() -> Unit) {
    if (LocalUpright.current) Column(modifier, verticalArrangement = Arrangement.spacedBy(14.dp)) {
        PanelScope { Modifier.weight(it).fillMaxWidth() }.content()
    } else Row(modifier, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
        PanelScope { Modifier.weight(it).fillMaxHeight() }.content()
    }
}

/**
 * Routines, Chores and the Lists: the family's day at a glance ([b], the board, once it's here).
 * A kids' tablet shows its child's day in larger type, with what's coming up in place of the lists.
 */
@Composable
internal fun DayPanels(b: JSONObject?, kidsHome: Boolean, names: Map<String, String>, look: Look, modifier: Modifier, onOpen: (String) -> Unit) {
    val density = LocalDensity.current
    CompositionLocalProvider(LocalDensity provides if (kidsHome) Density(density.density, density.fontScale * 1.2f) else density) {
        Panels(modifier) {
            if (b != null && kidsHome) {
                val routines = b.optJSONObject("routines")
                val chores = b.optJSONObject("chores")
                val events = b.optJSONObject("events")
                if (routines != null) Panel("Routines", look, 1.2f, onOpen = { onOpen("routines") }) { RoutineLines(routines, b.optJSONArray("routinesLater"), names, look) }
                if (chores != null) Panel("Chores", look, onOpen = { onOpen("chores") }) { ChoreLines(chores, names, look) }
                if (events != null) Panel("Coming up", look, onOpen = { onOpen("calendar") }) { EventLines(events, look) }
                val posts = objs(b.optJSONObject("bulletin")?.optJSONArray("posts"))
                if (posts.isNotEmpty()) Panel("Bulletin Board", look) { BulletinLines(posts, look) }
                if (routines == null && chores == null && events == null && posts.isEmpty()) Panel("Today", look, onOpen = { onOpen("feed") }) { FeedLines(b.optJSONObject("feed"), look) }
            } else if (b != null) {
                val routines = b.optJSONObject("routines")
                val chores = b.optJSONObject("chores")
                val lists = b.optJSONObject("lists")
                if (routines != null) Panel("Routines", look, 1.35f, onOpen = { onOpen("routines") }) { RoutineLines(routines, b.optJSONArray("routinesLater"), names, look) }
                if (chores != null) Panel("Chores", look, onOpen = { onOpen("chores") }) { ChoreLines(chores, names, look) }
                if (lists != null) Panel(Access.name("todos"), look, onOpen = { onOpen("lists") }) { TodosLines(lists, names, look) }
                if (routines == null && chores == null && lists == null) Panel("Today", look, onOpen = { onOpen("feed") }) { FeedLines(b.optJSONObject("feed"), look) }
                val posts = objs(b.optJSONObject("bulletin")?.optJSONArray("posts"))
                if (posts.isNotEmpty()) Panel("Bulletin Board", look) { BulletinLines(posts, look) }
            }
        }
    }
}

@Composable
private fun PanelScope.Panel(title: String, look: Look, weight: Float = 1f, onOpen: (() -> Unit)? = null, content: @Composable () -> Unit) {
    // With [onOpen], the remote can select the panel and press OK to open it full screen.
    val base = if (onOpen == null) Modifier.clip(RoundedCornerShape(28.dp)).background(look.card)
        else Modifier.tvFocus(look, look.card, 28.dp, grow = 1.015f).clickable(onClickLabel = "Open $title", onClick = onOpen)
    Column(part(weight).then(base).padding(horizontal = 20.dp, vertical = 14.dp)) {
        Text(title, color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 22.sp)
        Spacer(Modifier.height(4.dp))
        FitColumn(Modifier.weight(1f), content)
    }
}

/** A column that shows only the entries that fit whole; the rest wait for more room. */
@Composable
private fun FitColumn(modifier: Modifier, content: @Composable () -> Unit) {
    Layout(content, modifier) { parts, c ->
        val placed = parts.map { it.measure(c.copy(minHeight = 0, maxHeight = Constraints.Infinity)) }
        var used = 0
        val shown = placed.takeWhile { p -> (used + p.height <= c.maxHeight).also { if (it) used += p.height } }
        layout(c.maxWidth, c.maxHeight) {
            var y = 0
            shown.forEach { it.place(0, y); y += it.height }
        }
    }
}

@Composable
private fun Line(main: String, sub: String, look: Look, mark: String = "", markColor: Color = look.ink, pic: String = "") {
    Row(Modifier.padding(vertical = 3.dp), verticalAlignment = Alignment.CenterVertically) {
        if (mark.isNotEmpty()) Text(mark, Modifier.width(24.dp), color = markColor, fontSize = 17.sp)
        // A routine step's picture, so younger children can follow it without reading.
        if (pic.isNotEmpty()) Text(pic, Modifier.width(30.dp), fontSize = 20.sp)
        Column {
            Text(main, color = look.ink, fontSize = 17.sp, lineHeight = 21.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (sub.isNotEmpty()) Text(sub, color = look.soft, fontSize = 13.sp, lineHeight = 16.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

@Composable
internal fun Heading(text: String, look: Look) =
    Text(text, Modifier.padding(top = 6.dp, bottom = 1.dp), color = look.accent, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)

@Composable
internal fun Empty(text: String, look: Look) = Text(text, color = look.soft, fontSize = 17.sp)

internal fun whoText(ids: List<String>, names: Map<String, String>) = ids.mapNotNull { names[it] }.joinToString(", ")

@Composable
internal fun RoutineLines(r: JSONObject, later: JSONArray?, names: Map<String, String>, look: Look) {
    val now = r.optJSONObject("now") ?: JSONObject()
    val routines = objs(r.optJSONArray("routines")).associateBy { it.optString("id") }
    // Who's on each routine right now (people sharing one see the same checklist).
    val on = now.keys().asSequence().groupBy({ now.optString(it) }, { it }).filterKeys { it in routines }
    val next = objs(later)
    if (on.isEmpty() && next.isEmpty()) { Empty("No routines today.", look); return }
    if (on.isEmpty()) Empty("No routine on right now.", look)
    on.forEach { (id, who) ->
        val rt = routines.getValue(id)
        Heading(listOf(rt.optString("title"), if (who.size >= names.size) "Everyone" else whoText(who, names)).filter { it.isNotEmpty() }.joinToString(" · "), look)
        objs(rt.optJSONArray("items")).forEach { i ->
            val done = i.optBoolean("done")
            Line(i.optString("text"), whoText(listOfNotNull(i.optString("who").takeIf { it.isNotEmpty() }), names), look,
                mark = if (done) "✓" else "○", markColor = if (done) look.accent else look.soft, pic = i.optString("emoji"))
        }
    }
    // "Later today" and its first entry go together, so the heading is never left on its own.
    next.forEachIndexed { i, n ->
        Column {
            if (i == 0) Heading("Later today", look)
            Line(n.optString("title"), listOf(clock(n.optString("at")), whoText(strs(n.optJSONArray("who")), names)).filter { it.isNotEmpty() }.joinToString(" · "), look)
        }
    }
}

@Composable
internal fun ChoreLines(c: JSONObject, names: Map<String, String>, look: Look) {
    val today = c.optString("today")
    val due = objs(c.optJSONArray("chores"))
        .filter { !it.optBoolean("finished") && !it.optBoolean("notYet") && (it.optString("due").isEmpty() || it.optString("due") <= today) }
        .sortedBy { it.optString("due") }
    if (due.isEmpty()) { Empty("All done for today.", look); return }
    due.forEach { ch ->
        val who = whoText(strs(ch.optJSONArray("who")), names).ifEmpty { "Anyone" }
        val late = ch.optString("due").let { it.isNotEmpty() && it < today }
        Line(ch.optString("title"), listOfNotNull(who, if (late) "overdue" else null, ch.optInt("stars").takeIf { it > 0 }?.let { "★ $it" }).joinToString(" · "), look,
            mark = "○", markColor = if (late) Color(0xFFE0815F) else look.soft)
    }
}

@Composable
internal fun TodosLines(l: JSONObject, names: Map<String, String>, look: Look) {
    val lists = objs(l.optJSONArray("lists"))
    val todos = lists.filter { it.optString("kind") == "todos" }
        .flatMap { list -> objs(list.optJSONArray("items")).filter { !it.optBoolean("done") && !it.optBoolean("notYet") }.map { list.optString("title") to it } }
        .sortedBy { it.second.optString("due").ifEmpty { "9999" } }
    val others = lists.filter { it.optString("kind") != "todos" }.mapNotNull { list ->
        val left = objs(list.optJSONArray("items")).count { !it.optBoolean("done") }
        if (left > 0) list.optString("title") to left else null
    }
    if (todos.isEmpty() && others.isEmpty()) { Empty("Nothing on the docket.", look); return }
    todos.forEach { (title, i) ->
        val due = i.optString("due").takeIf { it.isNotEmpty() }?.let { d ->
            runCatching { SimpleDateFormat("EEE d MMM", Locale.getDefault()).format(SimpleDateFormat("yyyy-MM-dd", Locale.US).parse(d)!!) }.getOrDefault(d)
        }
        Line(i.optString("text"), listOfNotNull(title, names[i.optString("who")], due).joinToString(" · "), look, mark = "○", markColor = look.soft)
    }
    others.forEach { (title, left) -> Line(title, "$left left", look, mark = "≡", markColor = look.soft) }
}

// The family's newest announcements, as they were posted.
@Composable
internal fun BulletinLines(posts: List<JSONObject>, look: Look) {
    posts.take(4).forEach { p -> Line(p.optString("text"), "— " + p.optString("byName"), look, mark = "📌") }
}

@Composable
internal fun FeedLines(feed: JSONObject?, look: Look, all: Boolean = false) {
    val items = objs(feed?.optJSONArray("items")).sortedByDescending { it.optLong("time") }.let { if (all) it else it.take(8) }
    if (items.isEmpty()) { Empty("A quiet day so far.", look); return }
    items.forEach { e ->
        val what = when (e.optString("type")) {
            "arrived" -> "got to ${e.optString("place", "a place")}"
            "left" -> "left ${e.optString("place", "a place")}"
            "checkin" -> "checked in"
            "chore_done" -> "did ${e.optString("title")}"
            "reward_spent" -> "got ${e.optString("title")}"
            "trip" -> "finished a trip"
            "drive_start" -> "started driving"
            "sos" -> "sent an SOS"
            "sos_end" -> "is OK"
            else -> e.optString("type")
        }
        Line("${e.optString("name")} $what", time(e.optLong("time")), look)
    }
}

@Composable
internal fun EventLines(ev: JSONObject, look: Look) {
    val list = objs(ev.optJSONArray("events"))
    if (list.isEmpty()) { Empty("No events.", look); return }
    val today = Calendar.getInstance().get(Calendar.DAY_OF_YEAR)
    list.forEach { e ->
        val start = e.optLong("start")
        val c = Calendar.getInstance().apply { timeInMillis = start }
        val day = when (c.get(Calendar.DAY_OF_YEAR) - today) {
            0 -> "Today"; 1 -> "Tomorrow"; else -> SimpleDateFormat("EEEE", Locale.getDefault()).format(Date(start))
        }
        Line(e.optString("title"), listOf(day, if (e.optBoolean("allDay")) "all day" else time(start), e.optString("calendar")).filter { it.isNotEmpty() }.joinToString(" · "), look)
    }
}

@Composable
internal fun MealLines(m: JSONObject, look: Look) {
    val today = SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date())
    val days = objs(m.optJSONArray("days")).filter { it.optString("date") >= today }
    if (days.isEmpty()) { Empty("Nothing planned.", look); return }
    days.forEach { d ->
        val meals = d.optJSONObject("meals") ?: JSONObject()
        val day = if (d.optString("date") == today) "Today" else runCatching {
            SimpleDateFormat("EEEE", Locale.getDefault()).format(SimpleDateFormat("yyyy-MM-dd", Locale.US).parse(d.optString("date"))!!)
        }.getOrDefault(d.optString("date"))
        listOf("Breakfast", "Lunch", "Dinner").forEach { k -> meals.optString(k).takeIf { it.isNotEmpty() }?.let { Line(it, "$day · $k", look) } }
    }
}
