package org.famlogic.feature.home

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.ui.Alignment
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.Arrangement.SpaceBetween
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.home.TileData
import org.famlogic.core.home.TileItem
import org.famlogic.core.home.TileLoad
import org.famlogic.core.home.TileRules
import org.famlogic.core.home.TileCatalog
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** What the data tiles (chores, stars, meals, routines, events) show, provided once by [HomeView]. */
val LocalTileData = compositionLocalOf { TileData() }

/** Opens Universal Search with these words, from the Search tile. */
val LocalOpenSearch = compositionLocalOf<(String) -> Unit> { {} }

/** Board notes a Note tile can show, as (boardId/noticeId, label). */
val LocalNotePicks = compositionLocalOf<List<Pair<String, String>>> { emptyList() }

private const val TITLE_ROWS = 1

/** The tile's name in a still hint line at the top, then [body] under it, as on the web. */
@Composable
private fun TileFrame(item: TileItem, body: @Composable () -> Unit) {
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        TileHead(item.tile, TileCatalog.find(item.tile)?.label ?: "")
        body()
    }
}

/** Marks what needs this person: a symbol and words, never colour alone. Nothing is drawn for zero (06D, IDEA-024). */
@Composable
internal fun ActionBadge(count: Int, what: String) {
    if (count <= 0) return
    val c = Fam.colors
    val shape = androidx.compose.foundation.shape.RoundedCornerShape(Fam.radius("badge"))
    Row(Modifier.border(2.dp, c.danger, shape).padding(horizontal = Fam.space(2)).semantics { contentDescription = TileRules.badgeWords(count, what) }, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        Box(Modifier.size(16.dp).background(c.danger, CircleShape), contentAlignment = Alignment.Center) { FamText("!", style = FamTextStyle.Hint, color = c.onDanger, weight = FontWeight.Bold) }
        FamText(TileRules.badgeWords(count, what), style = FamTextStyle.Hint)
    }
}

@Composable
private fun Quiet(text: String) = FamText(text, style = FamTextStyle.Hint, color = Fam.colors.muted)

/** Shows Loading, the failure line or the empty line, else [content]. Returns true when it drew [content]. */
@Composable
private fun <T> Loaded(load: TileLoad<T>, failedText: String, empty: String, isEmpty: (T) -> Boolean, content: @Composable (T) -> Unit) {
    when {
        !load.loaded -> Quiet("Loading")
        load.failed -> Quiet(failedText)
        isEmpty(load.value) -> Quiet(empty)
        else -> content(load.value)
    }
}

@Composable
fun ChoresTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    Loaded(data.chores, "Could not load chores.", empty, { it.isEmpty() }) { list ->
        val rows = TileRules.rows(item.h)
        if (item.h < 2) FamText("${list.size} open", style = FamTextStyle.Card)
        ActionBadge(TileRules.late(data.badges, TileRules.choresLate(list, java.time.OffsetDateTime.now())), "overdue")
        for (o in list.take(rows)) Row(Modifier.fillMaxWidth(), horizontalArrangement = SpaceBetween) {
            FamText(o.title, maxLines = 1, modifier = Modifier.weight(1f, fill = false))
            o.stars?.takeIf { it > 0 }?.let { Quiet("$it stars") }
        }
        val more = list.size - rows
        if (more > 0) Quiet("$more more")
    }
}

@Composable
fun StarsTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    Loaded(data.stars, "Could not load stars.", empty, { it.balance == 0 && it.latest.isEmpty() }) { s ->
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(1))) {
            FamText("${s.balance}", style = FamTextStyle.Card)
            FamText(TileRules.starsLabel(s.balance))
        }
        if (item.h >= 2 && s.latest.isNotEmpty()) Quiet(s.latest)
    }
}

@Composable
fun MealsTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    Loaded(data.meals, "Could not load the meal plan.", empty, { it.isEmpty() }) { list ->
        for (m in list.take(TileRules.rows(item.h))) Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(1))) {
            Quiet(m.slot)
            FamText(m.title, weight = FontWeight.Bold, maxLines = 1)
        }
    }
}

@Composable
fun RoutinesTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    Loaded(data.routines, "Could not load routines.", empty, { it.isEmpty() }) { list ->
        val rows = TileRules.rows(item.h)
        for (r in list.take(rows)) Row(Modifier.fillMaxWidth(), horizontalArrangement = SpaceBetween) {
            FamText((r.emoji?.takeIf { it.isNotBlank() }?.let { "$it " } ?: "") + r.title, maxLines = 1, modifier = Modifier.weight(1f, fill = false))
            r.start?.let { Quiet(it) }
        }
        val more = list.size - rows
        if (more > 0) Quiet("$more more")
    }
}

@Composable
fun EventsTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    val clock = LocalNow.current
    val now = clock()
    ActionBadge(TileRules.late(data.badges, data.waiting), "to answer")
    Loaded(data.events, "Could not load the calendar.", empty, { TileRules.nextUp(it, now.toOffsetDateTime(), 1).isEmpty() }) { list ->
        for (o in TileRules.nextUp(list, now.toOffsetDateTime(), TileRules.eventRows(item.w, item.h))) Column {
            FamText(o.title, weight = FontWeight.Bold, maxLines = 1)
            Quiet(TileRules.whenText(o, now.toLocalDate(), now.zone))
        }
    }
}

@Composable
fun TodayTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    val clock = LocalNow.current
    val now = clock()
    Loaded(data.events, "Could not load today.", empty, { TileRules.onToday(it, now.toLocalDate(), now.zone).isEmpty() }) { list ->
        val rows = TileRules.onToday(list, now.toLocalDate(), now.zone)
        val room = TileRules.listRows(item.w, item.h)
        for (o in rows.take(room)) Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            Box(Modifier.widthIn(min = 72.dp)) { Quiet(TileRules.todayTime(o, now.zone)) }
            FamText(o.title, weight = FontWeight.Bold, maxLines = 1, modifier = Modifier.weight(1f, fill = false))
        }
        if (rows.size > room) Quiet("${rows.size - room} more")
    }
}

@Composable
fun LocationsTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    Loaded(data.where, "Could not load locations.", empty, { it.people.isEmpty() }) { w ->
        val room = TileRules.listRows(item.w, item.h)
        for (p in w.people.take(room)) Column {
            FamText(p.name, weight = FontWeight.Bold, maxLines = 1)
            Quiet((p.where.ifEmpty { p.fresh }) + if (item.w >= 4 && p.where.isNotEmpty()) " · ${p.fresh}" else "")
        }
        if (w.people.size > room) Quiet("${w.people.size - room} more")
    }
}

@Composable
fun MapTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    Loaded(data.where, "Could not load the map.", empty, { it.people.isEmpty() && it.places.isEmpty() }) { w ->
        FamText("${w.sharing}", style = FamTextStyle.Card)
        Quiet(if (w.sharing == 1) "person sharing with you" else "people sharing with you")
        if (item.w >= 4 && w.places.isNotEmpty()) Quiet(w.places.take(4).joinToString(", "))
    }
}

@Composable
fun ChecklistsTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    Loaded(data.checklists, "Could not load checklists.", empty, { TileRules.openLists(it).isEmpty() }) { tasks ->
        val lists = TileRules.openLists(tasks)
        if (item.h < 2) {
            val total = lists.sumOf { it.open }
            FamText("$total", style = FamTextStyle.Card)
            Quiet(if (total == 1) "line left" else "lines left")
        } else {
            for (l in lists.take(3)) {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = SpaceBetween) {
                    FamText(l.title, maxLines = 1, modifier = Modifier.weight(1f, fill = false))
                    Quiet("${l.open} left")
                }
                Quiet(l.lines.take(2).joinToString(", "))
            }
            if (lists.size > 3) Quiet("${lists.size - 3} more")
        }
    }
}

@Composable
fun ShoppingTile(item: TileItem, data: TileData, empty: String) {
    val view = TileRules.shoppingList(data.checklists.value, (item.settings["list"] as? String).orEmpty())
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        TileHead(item.tile, view?.title ?: (TileCatalog.find(item.tile)?.label ?: ""))
        val load = data.checklists
        when {
            !load.loaded -> Quiet("Loading")
            load.failed -> Quiet("Could not load the shopping list.")
            view == null || view.open == 0 -> Quiet(empty)
            else -> {
                val room = TileRules.shoppingRoom(item.w, item.h)
                for (line in view.lines.take(room)) FamText(line)
                if (view.open > room) Quiet("${view.open - room} more")
            }
        }
    }
}

@Composable
fun MaintenanceTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    Loaded(data.maintenance, "Could not load maintenance.", empty, { it.isEmpty() }) { rows ->
        val rowsShown = TileRules.rows(item.h)
        ActionBadge(TileRules.late(data.badges, TileRules.maintenanceLate(rows)), "overdue")
        for (d in rows.take(rowsShown)) Column {
            FamText("${d.assetName}: ${d.title}", maxLines = 2)
            Row {
                Quiet(TileRules.dueText(d))
            }
        }
        val more = rows.size - rowsShown
        if (more > 0) Quiet("$more more")
    }
}

@Composable
fun PeopleTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    Loaded(data.people, "Could not load people.", empty, { it.isEmpty() }) { people ->
        val named = item.h >= 2
        val room = TileRules.peopleRoom(item.w, item.h)
        androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
            for (p in people.take(room)) Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(1)),
                modifier = Modifier.semantics(mergeDescendants = true) { contentDescription = TileRules.shownName(p) }) {
                val ring = p.color.takeIf { Regex("^#[0-9a-fA-F]{6}$").matches(it) }?.let { Color(android.graphics.Color.parseColor(it)) } ?: Fam.colors.line
                Box(Modifier.size(32.dp).border(2.dp, ring, CircleShape).background(Fam.colors.surface, CircleShape), contentAlignment = Alignment.Center) {
                    FamText(TileRules.badgeOf(p), style = FamTextStyle.Hint)
                }
                if (named) FamText(TileRules.shownName(p), maxLines = 1)
            }
        }
        if (people.size > room) Quiet("${people.size - room} more")
    }
}

@Composable
fun WakeTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    val load = data.wake
    when {
        !load.loaded -> Quiet("Loading")
        load.failed -> Quiet("Could not load the clock.")
        load.value.isEmpty() -> Quiet(empty)
        else -> for (s in load.value.take(if (item.h >= 2) 3 else 1)) {
            val tint = runCatching { Color(android.graphics.Color.parseColor(s.color)) }.getOrDefault(Fam.colors.text)
            val state = when (s.state) {
                org.famlogic.core.api.models.WakeState.State.stay -> org.famlogic.core.wake.WakeNow.State.stay
                org.famlogic.core.api.models.WakeState.State.nearly -> org.famlogic.core.wake.WakeNow.State.nearly
                org.famlogic.core.api.models.WakeState.State.up -> org.famlogic.core.wake.WakeNow.State.up
            }
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2)),
                modifier = Modifier.semantics(mergeDescendants = true) { contentDescription = "${s.label}: ${s.words}" }) {
                org.famlogic.feature.wake.WakeSymbol(state, tint, symbolSize = 28.dp)
                Column {
                    FamText(s.label, weight = FontWeight.Bold, maxLines = 1)
                    Quiet(s.words)
                }
            }
        }
    }
}

@Composable
fun CountdownTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    val now = LocalNow.current()
    val sleeps = item.settings["unit"] == "sleeps"
    Loaded(data.countdown, "Could not load the calendar.", empty, { TileRules.countdownRows(it, now.toOffsetDateTime(), 1).isEmpty() }) { list ->
        for (o in TileRules.countdownRows(list, now.toOffsetDateTime(), TileRules.countdownRoom(item.w, item.h))) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalAlignment = Alignment.Bottom) {
                FamText(o.title, maxLines = 2, modifier = Modifier.weight(1f))
                FamText(TileRules.countdownText(TileRules.daysUntil(o, now.toLocalDate(), now.zone), sleeps), weight = FontWeight.Bold)
            }
        }
    }
}

@Composable
fun NextMeetingTile(item: TileItem, data: TileData, empty: String) = TileFrame(item) {
    val now = LocalNow.current()
    Loaded(data.nextMeeting, "Could not load family meetings.", empty, { it.meeting == null }) { n ->
        val m = n.meeting ?: return@Loaded
        val whenText = TileRules.whenOf(m.scheduled, now.toLocalDate(), now.zone)
        FamText(m.title, weight = FontWeight.Bold, maxLines = 2)
        Quiet(whenText)
        if (item.h >= 2) {
            if (n.chair.isNotEmpty()) Quiet("Chair: ${n.chair}")
            for (i in m.items.take(3)) FamText(i.title, maxLines = 1)
            if (m.items.size > 3) Quiet("${m.items.size - 3} more")
        }
    }
}
