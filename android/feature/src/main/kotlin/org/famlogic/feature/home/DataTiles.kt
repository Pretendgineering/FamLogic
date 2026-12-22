package org.famlogic.feature.home

import androidx.compose.foundation.layout.Arrangement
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

private const val TITLE_ROWS = 1

/** The tile's name in a still hint line at the top, then [body] under it, as on the web. */
@Composable
private fun TileFrame(item: TileItem, body: @Composable () -> Unit) {
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        FamText(TileCatalog.find(item.tile)?.label ?: "", style = FamTextStyle.Hint, color = Fam.colors.muted, weight = FontWeight.Bold, maxLines = TITLE_ROWS)
        body()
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
    Loaded(data.events, "Could not load the calendar.", empty, { TileRules.nextUp(it, now.toOffsetDateTime(), 1).isEmpty() }) { list ->
        for (o in TileRules.nextUp(list, now.toOffsetDateTime(), TileRules.eventRows(item.w, item.h))) Column {
            FamText(o.title, weight = FontWeight.Bold, maxLines = 1)
            Quiet(TileRules.whenText(o, now.toLocalDate(), now.zone))
        }
    }
}
