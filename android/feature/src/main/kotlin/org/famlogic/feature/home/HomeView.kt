package org.famlogic.feature.home

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.State
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import kotlinx.coroutines.delay
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.TileCatalog
import org.famlogic.core.home.TileItem
import org.famlogic.core.session.HomeState
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Where "now" comes from. Screenshots and tests supply a fixed time so what they show never changes. */
val LocalNow = staticCompositionLocalOf<() -> ZonedDateTime> { { ZonedDateTime.now() } }

private val MIN_CELL = 112.dp
private val MAX_CELL = 136.dp
private val PAGE_BREAK = 28.dp

/** Home: the person's saved tiles on the grid for this kind of screen. Arranging comes later. */
@Composable
fun HomeView(state: HomeState, group: GroupMembership, unread: Int, modifier: Modifier = Modifier) {
    Column(modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        when (state) {
            HomeState.Loading -> FamSkeleton(lines = 4)
            is HomeState.Failed -> FamBanner(BannerKind.Error, state.message)
            is HomeState.Ready -> {
                if (state.managed) FamText("Managed by a group admin", style = FamTextStyle.Hint, color = Fam.colors.muted)
                if (state.grid.items.isEmpty()) {
                    FamText("Your Home is empty on purpose. Arranging tiles comes to this app soon; use the web app to add tiles for now.", color = Fam.colors.muted)
                } else {
                    TileGrid(state.grid, group, unread)
                }
            }
        }
    }
}

@Composable
private fun TileGrid(grid: HomeGrid, group: GroupMembership, unread: Int) {
    BoxWithConstraints(Modifier.fillMaxWidth()) {
        val cellW = maxWidth / grid.columns
        val cellH = cellW.coerceIn(MIN_CELL, MAX_CELL)
        val pageH = cellH * grid.pageRows
        val total = pageH * grid.pages + PAGE_BREAK * (grid.pages - 1)
        Box(Modifier.fillMaxWidth().height(total)) {
            for (p in 1 until grid.pages) PageBreak(p + 1, Modifier.offset(y = (pageH + PAGE_BREAK) * p - PAGE_BREAK))
            for (item in grid.items) {
                val page = item.row / grid.pageRows
                Box(
                    Modifier
                        .offset(x = cellW * item.col, y = cellH * item.row + PAGE_BREAK * page)
                        .width(cellW * item.w)
                        .height(cellH * item.h)
                        .padding(Fam.space(1)),
                ) { Tile(item, group, unread) }
            }
        }
    }
}

/** A still line with the page number, so it is clear there is more past the edge without anything moving. */
@Composable
private fun PageBreak(number: Int, modifier: Modifier) {
    Box(modifier.fillMaxWidth().height(PAGE_BREAK), contentAlignment = Alignment.Center) {
        Box(Modifier.fillMaxWidth().height(2.dp).background(Fam.colors.line))
        FamText("Page $number", style = FamTextStyle.Hint, color = Fam.colors.muted, modifier = Modifier.background(Fam.colors.bg).padding(horizontal = Fam.space(2)))
    }
}

@Composable
private fun Tile(item: TileItem, group: GroupMembership, unread: Int) {
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("tile"))
    Box(
        Modifier
            .fillMaxSize()
            .background(c.surface, shape)
            .border(1.dp, c.line, shape)
            .padding(Fam.space(3)),
    ) {
        when (item.tile) {
            "clock" -> ClockTile(item)
            "group.summary" -> GroupTile(item, group, unread)
            else -> EmptyTile(TileCatalog.find(item.tile)?.empty ?: "")
        }
    }
}

@Composable
private fun ClockTile(item: TileItem) {
    val clock = LocalNow.current
    // Re-read every few seconds, but only the minute changes what is drawn.
    val now: State<ZonedDateTime> = produceState(clock()) {
        while (true) { delay(5_000); value = clock() }
    }
    val t = now.value
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.Center, horizontalAlignment = Alignment.CenterHorizontally) {
        FamText(t.format(DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT)), style = FamTextStyle.Card)
        if (item.w >= 2) FamText(t.format(DateTimeFormatter.ofPattern("MMMM d")), style = FamTextStyle.Hint, color = Fam.colors.muted)
        if (item.w >= 2 && item.h >= 2) FamText(t.format(DateTimeFormatter.ofPattern("EEEE")), style = FamTextStyle.Hint, color = Fam.colors.muted)
    }
}

@Composable
private fun GroupTile(item: TileItem, group: GroupMembership, unread: Int) {
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.Center) {
        FamText(group.groupName, style = FamTextStyle.Card)
        FamText("You are ${group.displayName}", style = FamTextStyle.Hint, color = Fam.colors.muted)
        if (item.w >= 2 && item.h >= 2) FamText(if (unread == 0) "Nothing unread" else "$unread unread", style = FamTextStyle.Hint, color = Fam.colors.muted)
    }
}

@Composable
private fun EmptyTile(text: String) {
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.Center) { FamText(text, style = FamTextStyle.Hint, color = Fam.colors.muted) }
}
