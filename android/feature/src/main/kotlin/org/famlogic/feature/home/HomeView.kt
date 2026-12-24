package org.famlogic.feature.home

import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.awaitLongPressOrCancellation
import androidx.compose.foundation.gestures.awaitTouchSlopOrCancellation
import androidx.compose.foundation.gestures.drag
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.ui.semantics.role
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.key
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isAltPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.input.pointer.PointerType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.zIndex
import kotlin.math.floor
import kotlin.math.roundToInt
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.TileInfo
import org.famlogic.core.home.TileRules
import org.famlogic.core.launcher.FolderTile
import org.famlogic.feature.launcher.AppsTile
import org.famlogic.feature.launcher.FolderPicker
import org.famlogic.feature.launcher.FolderTileView
import org.famlogic.feature.launcher.LocalLauncherTiles
import org.famlogic.core.tasks.MineRules
import org.famlogic.core.tasks.MineState
import org.famlogic.core.home.HomeState
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamField
import androidx.compose.foundation.background
import kotlinx.coroutines.launch
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.relocation.BringIntoViewRequester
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
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.semantics.Role
import androidx.compose.foundation.clickable
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import kotlinx.coroutines.delay
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.PageRule
import org.famlogic.core.home.PageRules
import org.famlogic.core.home.PageRulesLogic
import org.famlogic.core.board.BoardState
import org.famlogic.core.feed.FeedState
import org.famlogic.core.home.TileCatalog
import org.famlogic.core.home.TileItem
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Where "now" comes from. Screenshots and tests supply a fixed time so what they show never changes. */
val LocalNow = staticCompositionLocalOf<() -> ZonedDateTime> { { ZonedDateTime.now() } }

private val PAGE_BREAK = 28.dp

private const val HOLD_HINT = "Press and hold a tile, then drag it. With a keyboard, hold Alt and use the arrow keys."

/**
 * Home: the person's tiles on the grid for this kind of screen, with arranging by press-hold-drag, keyboard and
 * screen reader actions, add, remove, compact and undo, and the starter picker. The rules live in [HomeEditor].
 */
@Composable
fun HomeView(state: HomeState, editor: HomeEditor, group: GroupMembership, unread: Int, modifier: Modifier = Modifier, mine: MineState = MineState(), feed: FeedState = FeedState(), onOpenFeed: () -> Unit = {}, board: BoardState = BoardState(), onOpenBoard: () -> Unit = {}, tiles: org.famlogic.core.home.TileData = org.famlogic.core.home.TileData(), onSearch: (String) -> Unit = {}, pictures: org.famlogic.core.photos.PicturesModel? = null, cameraTile: org.famlogic.core.cameras.CameraTileModel? = null, showArrange: Boolean = true) {
    val cameraPicks = cameraTile?.state?.collectAsState()?.value?.viewable.orEmpty()
    androidx.compose.runtime.CompositionLocalProvider(LocalCameraTile provides cameraTile, LocalCameraPicks provides cameraPicks, LocalPictures provides pictures, LocalTileData provides tiles, LocalOpenSearch provides onSearch, LocalNotePicks provides tiles.notePicks) {
    Column(modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        when (state) {
            HomeState.Loading -> FamSkeleton(lines = 4)
            is HomeState.Failed -> FamBanner(BannerKind.Error, state.message)
            is HomeState.Ready -> ReadyHome(state, editor, group, unread, mine, feed, onOpenFeed, board, onOpenBoard, showArrange)
        }
    }
    }
}

@Composable
private fun ReadyHome(state: HomeState.Ready, editor: HomeEditor, group: GroupMembership, unread: Int, mine: MineState, feed: FeedState, onOpenFeed: () -> Unit, board: BoardState, onOpenBoard: () -> Unit, showArrange: Boolean) {
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        when {
            state.managed -> FamText("Managed by a group admin", style = FamTextStyle.Hint, color = Fam.colors.muted)
            state.choosing -> {}
            state.arranging -> {
                FamButton("Compact", editor::compact, kind = ButtonKind.Secondary)
                if (state.undo.isNotEmpty()) FamButton("Undo", editor::undo, kind = ButtonKind.Secondary)
                FamButton("Done", { editor.arrange(false) })
            }
            else -> if (showArrange) FamButton("Arrange", { editor.arrange(true) }, kind = ButtonKind.Secondary)
        }
    }
    state.notice?.let { FamBanner(if (it.error) BannerKind.Error else BannerKind.Info, it.text) }
    if (state.choosing) StarterPicker(state, editor)
    val pages = state.shown.pages
    val pageTops = remember(pages) { List(pages) { BringIntoViewRequester() } }
    val toPage = rememberCoroutineScope()
    // Pages by time of day: applied when Home opens and when the person comes back to it, never while arranging, and they never move a tile.
    val owner = androidx.lifecycle.compose.LocalLifecycleOwner.current
    androidx.compose.runtime.LaunchedEffect(Unit) { editor.applyRules() }
    androidx.compose.runtime.DisposableEffect(owner, editor) {
        var first = true
        val observer = androidx.lifecycle.LifecycleEventObserver { _, e -> if (e == androidx.lifecycle.Lifecycle.Event.ON_START) { if (first) first = false else editor.applyRules() } }
        owner.lifecycle.addObserver(observer)
        onDispose { owner.lifecycle.removeObserver(observer) }
    }
    androidx.compose.runtime.LaunchedEffect(state.goTo, pageTops) {
        val p = state.goTo ?: return@LaunchedEffect
        pageTops.getOrNull(p)?.bringIntoView()
        editor.wentTo()
    }
    state.suggestion?.let { p ->
        if (!state.arranging) Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2)), modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite }) {
            FamText("Open ${state.shown.pageLabel(p)}?")
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Go to ${state.shown.pageLabel(p)}", editor::acceptSuggestion, kind = ButtonKind.Secondary)
                FamButton("Not now", editor::dismissSuggestion, kind = ButtonKind.Secondary)
            }
        }
    }
    if (!state.choosing && pages > 1) {
        // Jump to a page by its dot; the dots are labelled with the page's name, so this works the same by touch and by screen reader.
        var current by remember(pages) { androidx.compose.runtime.mutableIntStateOf(0) }
        Row(horizontalArrangement = Arrangement.Center, modifier = Modifier.fillMaxWidth().semantics { contentDescription = "Home pages" }) {
            for (p in 0 until pages) {
                val label = state.shown.pageLabel(p)
                Box(
                    Modifier.size(maxOf(Fam.sizes.controlMin, 48.dp))
                        .semantics { contentDescription = label; role = Role.Button }
                        .clickable(role = Role.Button, onClickLabel = "Go to $label") { current = p; toPage.launch { pageTops[p].bringIntoView() } },
                    contentAlignment = Alignment.Center,
                ) { Box(Modifier.size(11.dp).background(if (p == current) Fam.colors.accent else Fam.colors.line, CircleShape)) }
            }
        }
    }
    if (state.arranging) {
        FamText(HOLD_HINT, style = FamTextStyle.Hint, color = Fam.colors.muted)
        TileGallery(state, editor)
        PageNames(state, editor)
        PageRulesCard(state, editor)
        TileSettings(state, editor)
    }
    if (state.shown.items.isEmpty() && !state.choosing) {
        FamText("Your Home is empty on purpose. Choose Arrange to add tiles.", color = Fam.colors.muted)
    } else {
        TileGrid(state, editor, group, unread, mine, feed, onOpenFeed, board, onOpenBoard, pageTops)
    }
    // Spoken, not shown: what just happened, for screen readers.
    if (state.announce.isNotEmpty()) {
        FamText(state.announce, modifier = Modifier.size(1.dp).alpha(0f).semantics { liveRegion = LiveRegionMode.Polite })
    }
}

@Composable
private fun StarterPicker(state: HomeState.Ready, editor: HomeEditor) {
    val offer = state.starters ?: return
    FamCard(title = "Start from") {
        for (t in offer.templates) FamChoice(t.label, t.id == state.starterChoice, { editor.chooseStarter(t.id) })
        FamText("This is a preview. Any starter can be changed afterwards, and Blank keeps your Home empty.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Use this layout", editor::useStarter)
            FamButton("Not now", editor::notNow, kind = ButtonKind.Secondary)
        }
    }
}

/** Tiles whose own settings are not built yet stay out of the add list, as on the web. */
private val baseAddable = TileCatalog.tiles.filter { it.id == "clock" || it.id == "group.summary" || it.id == "tasks.mine" || it.id == "chores" || it.id == "rewards" || it.id == "meals" || it.id == "routines" || it.id == "calendar" || it.id == "countdown" || it.id == "next_meeting" || it.id == "checklists" || it.id == "shopping" || it.id == "maintenance" || it.id == "family_members" || it.id == "wake_up_clock" || it.id == "feed" || it.id == "board" || it.id == "note" || it.id == "search" || it.id == "picture_frame" || it.id == "camera.mine" || it.id == "today" || it.id == "locations" || it.id == "map" }

/** The tiles that may be added here. Apps and Folder only where the Launcher is providing them. */
@Composable
private fun addableTiles(): List<TileInfo> {
    val launcher = LocalLauncherTiles.current != null
    return if (launcher) baseAddable + TileCatalog.tiles.filter { it.id == "apps" || it.id == "folder" } else baseAddable
}

/** The settings of the tiles on this Home, as the catalog declares them. The Data source setting is kept as it is but not offered here yet. */
@Composable
private fun TileSettings(state: HomeState.Ready, editor: HomeEditor) {
    val withSettings = state.grid.items.mapNotNull { i -> TileCatalog.find(i.tile)?.settings?.filter { it.key != "board" }?.takeIf { it.isNotEmpty() }?.let { i to it } }
    if (withSettings.isEmpty()) return
    FamCard(title = "Tile settings") {
        for ((item, settings) in withSettings) {
            val label = HomeEditor.labelOf(item.tile)
            val n = withSettings.count { it.first.tile == item.tile }
            val which = if (n > 1) withSettings.filter { it.first.tile == item.tile }.indexOfFirst { it.first.id == item.id } + 1 else 0
            FamText(if (which > 0) "$label $which" else label, weight = FontWeight.SemiBold)
            val picks = LocalNotePicks.current
            val picked = (item.settings["notice"] as? String).orEmpty()
            if (settings.any { it.key == "notice" } && picks.isNotEmpty()) {
                FamText("Show a Board note", style = FamTextStyle.Hint, color = Fam.colors.muted)
                FamChoice("Write my own (only on my Home)", picked.isEmpty(), { editor.setSetting(item.id, "notice", null) })
                for ((v, l) in picks) FamChoice(l, picked == v, { editor.setSetting(item.id, "notice", v) })
                FamText("A Board note shows live and follows its permissions. Edit it on the Bulletin Board.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            }
            if (item.tile == "camera.mine") {
                val picks = LocalCameraPicks.current
                val chosen = (item.settings["camera"] as? String).orEmpty()
                FamText("Camera", style = FamTextStyle.Hint, color = Fam.colors.muted)
                if (picks.isEmpty()) FamText("No cameras are shared with you yet. A Group Admin can share one on the Cameras screen.", style = FamTextStyle.Hint, color = Fam.colors.muted)
                for ((v, l) in picks) FamChoice(l, chosen == v, { editor.setSetting(item.id, "camera", v) })
                FamText("A picture is read from the camera only when you tap, and is not kept. Only cameras you may view are listed.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            }
            if (item.tile == "folder") {
                val tiles = LocalLauncherTiles.current
                FamField("Folder name", FolderTile.name(item.settings[FolderTile.NAME_KEY] as? String), { editor.setSetting(item.id, FolderTile.NAME_KEY, it.takeIf { v -> v.isNotBlank() && v != FolderTile.DEFAULT_NAME }) })
                if (tiles != null) FolderPicker(item.settings[FolderTile.APPS_KEY] as? String, tiles.model.state.collectAsState().value.apps) { editor.setSetting(item.id, FolderTile.APPS_KEY, it.ifEmpty { null }) }
                continue
            }
            for (st in settings) {
                if (st.key == "notice" || (st.key == "text" && picked.isNotEmpty()) || (item.tile == "camera.mine" && st.key == "camera")) continue
                val current = item.settings[st.key]
                when (st.type) {
                    "boolean" -> {
                        val on = (current as? Boolean) ?: (st.default == "true")
                        FamChoice(st.label, on, { editor.setSetting(item.id, st.key, !on) })
                    }
                    "choice" -> {
                        val now = (current as? String) ?: st.default
                        FamText(st.label, style = FamTextStyle.Hint, color = Fam.colors.muted)
                        for ((v, l) in st.options) FamChoice(l, v == now, { editor.setSetting(item.id, st.key, if (v == st.default) null else v) })
                    }
                    else -> FamField(st.label, (current as? String) ?: st.default, { editor.setSetting(item.id, st.key, it.takeIf { v -> v != st.default }) })
                }
            }
        }
    }
}

/** The width of the mock Home each size is drawn on, so previews keep this device's proportions. */
private val MOCK_WIDTH = 192.dp

/** Every tile that can be added, each size drawn to scale on this device's grid with what it shows there. Choosing a size adds the tile. */
@Composable
private fun TileGallery(state: HomeState.Ready, editor: HomeEditor) {
    val columns = state.grid.columns
    var open by rememberSaveable { mutableStateOf(false) }
    if (!open) {
        FamButton("Add a tile", { open = true }, kind = ButtonKind.Secondary)
        return
    }
    FamCard(title = "Add a tile") {
        FamText("Each size is drawn to scale on this device's grid, $columns columns wide. Choose one to add it.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        for (t in addableTiles().sortedBy { it.label.lowercase() }) {
            FamText(t.label, weight = FontWeight.SemiBold)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
                for (size in t.sizes) {
                    val (w, h) = size.split("x").map(String::toInt)
                    val cell = MOCK_WIDTH / maxOf(columns, 1)
                    val shows = t.essential[size] ?: t.label
                    val words = size.replace("x", " by ")
                    val shape = RoundedCornerShape(Fam.radius("tile"))
                    Column(
                        Modifier.clickable(role = Role.Button, onClickLabel = "Add") { open = false; editor.add(t.id, size) }.semantics(mergeDescendants = true) { contentDescription = "Add ${t.label}, $words: $shows" },
                        verticalArrangement = Arrangement.spacedBy(Fam.space(1)),
                    ) {
                        Box(Modifier.width(cell * w).height(cell * h).background(Fam.colors.surface, shape).border(1.dp, Fam.colors.line, shape).padding(Fam.space(1))) {
                            FamText(shows, style = FamTextStyle.Hint, color = Fam.colors.muted)
                        }
                        FamText(words, style = FamTextStyle.Hint, color = Fam.colors.muted)
                    }
                }
            }
        }
        FamButton("Close", { open = false }, kind = ButtonKind.Secondary)
    }
}

/** Choose which of the person's pages opens first by day, time or kind of day (Proposed, as on the web). */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun PageRulesCard(state: HomeState.Ready, editor: HomeEditor) {
    var open by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableStateOf(false) }
    val kinds by editor.kinds.collectAsState()
    val now = state.grid.pageRules ?: PageRules()
    val total = minOf(maxOf(state.grid.pages, 1), HomeGrid.MAX_PAGE_NAMES)
    FamButton(if (open) "Hide pages by time of day" else "Pages by time of day", { open = !open; if (!open) Unit else editor.loadKinds() }, kind = ButtonKind.Secondary)
    if (!open) return
    FamCard(title = "Pages by time of day") {
        FamText("Choose which of your pages opens first by day, time or kind of day. This only picks a page when Home opens or you come back to it. It never moves a tile, and you can always switch page yourself.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        FamText("When it applies", weight = FontWeight.SemiBold)
        for ((id, label) in PageRulesLogic.MODES) FamChoice(label, now.mode == id, { editor.setRules(now.copy(mode = id)) })
        fun edit(i: Int, f: (PageRule) -> PageRule) = editor.setRules(now.copy(rules = now.rules.mapIndexed { j, r -> if (j == i) f(r) else r }))
        for ((i, r) in now.rules.withIndex()) {
            FamText("Rule ${i + 1}", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            FamText("Open", style = FamTextStyle.Hint, color = Fam.colors.muted)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for (p in 0 until maxOf(total, r.page + 1)) FamButton(state.grid.pageLabel(p), { edit(i) { it.copy(page = p) } }, kind = if (r.page == p) ButtonKind.Primary else ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Rule ${i + 1} opens ${state.grid.pageLabel(p)}" + if (r.page == p) ", chosen" else "" })
            }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for ((d, label) in PageRulesLogic.DAYS) FamButton(label, { edit(i) { x -> x.copy(days = PageRulesLogic.DAYS.map { it.first }.filter { id -> if (id == d) id !in x.days else id in x.days }) } }, kind = if (d in r.days) ButtonKind.Primary else ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Rule ${i + 1} on $label" + if (d in r.days) ", chosen" else "" })
            }
            var from by androidx.compose.runtime.saveable.rememberSaveable(i, r.from) { androidx.compose.runtime.mutableStateOf(r.from.orEmpty()) }
            var to by androidx.compose.runtime.saveable.rememberSaveable(i, r.to) { androidx.compose.runtime.mutableStateOf(r.to.orEmpty()) }
            FamField("Rule ${i + 1} from (such as 06:30)", from, { v -> from = v; applyTimes(editor, now, i, v, to) })
            FamField("Rule ${i + 1} to (such as 08:30)", to, { v -> to = v; applyTimes(editor, now, i, from, v) })
            if (kinds.isNotEmpty()) {
                FamText("Kind of day", style = FamTextStyle.Hint, color = Fam.colors.muted)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Any", { edit(i) { it.copy(kind = null) } }, kind = if (r.kind == null) ButtonKind.Primary else ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Rule ${i + 1} any kind of day" + if (r.kind == null) ", chosen" else "" })
                    for ((id, name) in kinds) FamButton(name, { edit(i) { it.copy(kind = id) } }, kind = if (r.kind == id) ButtonKind.Primary else ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Rule ${i + 1} on $name days" + if (r.kind == id) ", chosen" else "" })
                }
            }
            FamText(PageRulesLogic.describe(r, kinds.firstOrNull { it.first == r.kind }?.second), style = FamTextStyle.Hint, color = Fam.colors.muted)
            FamButton("Remove rule ${i + 1}", { editor.setRules(now.copy(rules = now.rules.filterIndexed { j, _ -> j != i })) }, kind = ButtonKind.Secondary)
        }
        if (now.rules.size < PageRulesLogic.MAX_RULES) FamButton("Add a rule", { editor.setRules(PageRules(if (now.mode == "off") "suggest" else now.mode, now.rules + PageRulesLogic.newRule(minOf(1, maxOf(total - 1, 0))))) }, kind = ButtonKind.Secondary)
    }
}

/** Sets a rule's window once both times read as HH:MM; clears it when both are emptied. A single valid time stands for both, as on the web. */
private fun applyTimes(editor: HomeEditor, rules: PageRules, i: Int, from: String, to: String) {
    val a = PageRulesLogic.time(from)
    val b = PageRulesLogic.time(to)
    val next = when {
        from.isEmpty() && to.isEmpty() -> rules.rules[i].copy(from = null, to = null)
        a != null && b != null -> rules.rules[i].copy(from = a, to = b)
        else -> return
    }
    editor.setRules(rules.copy(rules = rules.rules.mapIndexed { j, r -> if (j == i) next else r }))
}

/** Optional names for the Home's pages; an empty name means "Page N". */
@Composable
private fun PageNames(state: HomeState.Ready, editor: HomeEditor) {
    FamCard(title = "Page names") {
        for (p in 0 until minOf(state.grid.pages, HomeGrid.MAX_PAGE_NAMES)) {
            FamField("Name for page ${p + 1}", state.grid.pageNames.getOrNull(p).orEmpty(), { editor.renamePage(p, it) }, placeholder = "Page ${p + 1}")
        }
    }
}

@Composable
private fun TileGrid(state: HomeState.Ready, editor: HomeEditor, group: GroupMembership, unread: Int, mine: MineState, feed: FeedState, onOpenFeed: () -> Unit, board: BoardState, onOpenBoard: () -> Unit, pageTops: List<BringIntoViewRequester>) {
    val grid = state.shown
    val arranging = state.arranging
    val density = LocalDensity.current
    var drag by remember { mutableStateOf<Drag?>(null) }
    val committed by rememberUpdatedState(state.grid)

    BoxWithConstraints(Modifier.fillMaxWidth()) {
        val cellW = maxWidth / grid.columns
        val cellH = cellW.coerceIn(MIN_CELL, MAX_CELL).coerceAtLeast(if (arranging) ARRANGE_MIN_CELL else MIN_CELL)
        val pageH = cellH * grid.pageRows
        val total = pageH * grid.pages + PAGE_BREAK * (grid.pages - 1)
        val geo = Geo(with(density) { cellW.toPx() }, with(density) { cellH.toPx() }, with(density) { PAGE_BREAK.toPx() }, grid.pageRows, grid.columns)
        val geoNow by rememberUpdatedState(geo)

        Box(Modifier.fillMaxWidth().height(total)) {
            for (p in 0 until grid.pages) pageTops.getOrNull(p)?.let { Box(Modifier.offset(y = (pageH + PAGE_BREAK) * p).size(1.dp).bringIntoViewRequester(it)) }
            for (p in 1 until grid.pages) PageBreak(grid.pageLabel(p), Modifier.offset(y = (pageH + PAGE_BREAK) * p - PAGE_BREAK))
            for (item in grid.items) key(item.id) {
                val page = item.row / grid.pageRows
                val isDragged = drag?.id == item.id
                val gesture = if (arranging) {
                    Modifier
                        .pointerInput(item.id) {
                            awaitEachGesture {
                                val down = awaitFirstDown(requireUnconsumed = false)
                                val touch = down.type == PointerType.Touch
                                // On touch a short hold starts the drag, so a quick swipe still scrolls.
                                val start = if (touch) awaitLongPressOrCancellation(down.id)
                                else awaitTouchSlopOrCancellation(down.id) { c, _ -> c.consume() }
                                if (start == null) return@awaitEachGesture
                                val from = committed.items.firstOrNull { it.id == item.id } ?: return@awaitEachGesture
                                val g = geoNow
                                val origin = Offset(from.col * g.cellW, from.row * g.cellH + (from.row / g.pageRows) * g.breakH)
                                // The movement before the drag began (the touch slop, or a finger that drifted during the hold) counts too.
                                var moved = start.position - down.position
                                var last = -1 to -1
                                drag = Drag(item.id, origin, moved)
                                val finished = drag(start.id) { change ->
                                    moved += change.positionChange()   // read before consume(), which zeroes it
                                    change.consume()
                                    drag = Drag(item.id, origin, moved)
                                    val cell = g.cellAt(origin + moved)
                                    if (cell != last) { last = cell; editor.previewMove(item.id, cell.first, cell.second) }
                                }
                                val cell = geoNow.cellAt(origin + moved)
                                drag = null
                                if (finished) editor.drop(item.id, cell.first, cell.second) else editor.cancelDrag()
                            }
                        }
                        .focusable()
                        .onPreviewKeyEvent { e ->
                            if (e.type != KeyEventType.KeyDown || !e.isAltPressed) return@onPreviewKeyEvent false
                            when (e.key) {
                                Key.DirectionLeft -> editor.nudge(item.id, -1, 0)
                                Key.DirectionRight -> editor.nudge(item.id, 1, 0)
                                Key.DirectionUp -> editor.nudge(item.id, 0, -1)
                                Key.DirectionDown -> editor.nudge(item.id, 0, 1)
                                else -> return@onPreviewKeyEvent false
                            }
                            true
                        }
                        .semantics {
                            customActions = listOf(
                                CustomAccessibilityAction("Move left") { editor.nudge(item.id, -1, 0); true },
                                CustomAccessibilityAction("Move right") { editor.nudge(item.id, 1, 0); true },
                                CustomAccessibilityAction("Move up") { editor.nudge(item.id, 0, -1); true },
                                CustomAccessibilityAction("Move down") { editor.nudge(item.id, 0, 1); true },
                                CustomAccessibilityAction("Remove") { editor.remove(item.id); true },
                            )
                        }
                } else Modifier
                Box(
                    Modifier
                        .offset(x = cellW * item.col, y = cellH * item.row + PAGE_BREAK * page)
                        .width(cellW * item.w)
                        .height(cellH * item.h)
                        .padding(Fam.space(1))
                        .testTag("tile-${item.id}")
                        .then(gesture),
                ) {
                    if (isDragged) Placeholder() else Tile(item, group, unread, mine, feed, onOpenFeed, board, onOpenBoard, arranging) { editor.remove(item.id) }
                }
            }
            // The tile being dragged follows the finger on top of everything.
            drag?.let { d ->
                val item = committed.items.firstOrNull { it.id == d.id }
                if (item != null) {
                    val at = d.origin + d.moved
                    Box(
                        Modifier
                            .offset { IntOffset(at.x.roundToInt(), at.y.roundToInt()) }
                            .width(cellW * item.w)
                            .height(cellH * item.h)
                            .padding(Fam.space(1))
                            .zIndex(1f)
                            .alpha(0.92f),
                    ) { Tile(item, group, unread, mine, feed, onOpenFeed, board, onOpenBoard, true) {} }
                }
            }
        }
    }
}

private val MIN_CELL = 112.dp
private val MAX_CELL = 136.dp
private val ARRANGE_MIN_CELL = 112.dp

private data class Drag(val id: String, val origin: Offset, val moved: Offset)

/** Pixel geometry of the grid, so a finger position can be turned into a cell. */
private data class Geo(val cellW: Float, val cellH: Float, val breakH: Float, val pageRows: Int, val columns: Int) {
    fun cellAt(topLeft: Offset): Pair<Int, Int> {
        val col = (topLeft.x / cellW).roundToInt().coerceIn(0, columns - 1)
        val stride = cellH * pageRows + breakH
        val page = maxOf(0, floor(topLeft.y / stride).toInt())
        val rowInPage = ((topLeft.y - page * stride) / cellH).roundToInt().coerceIn(0, pageRows)
        return col to (page * pageRows + rowInPage)
    }
}

/** A tile is a soft raised surface: a small shadow under it. */
private fun Modifier.raised(shape: RoundedCornerShape) = this.shadow(3.dp, shape, clip = false)

@Composable
private fun Placeholder() {
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("tile"))
    Box(Modifier.fillMaxSize().background(c.accentSoft, shape).border(2.dp, c.accent, shape))
}

/** A still line with the page's name (or number), so it is clear there is more past the edge without anything moving. */
@Composable
private fun PageBreak(name: String, modifier: Modifier) {
    Box(modifier.fillMaxWidth().height(PAGE_BREAK), contentAlignment = Alignment.Center) {
        Box(Modifier.fillMaxWidth().height(2.dp).background(Fam.colors.line))
        FamText(name, style = FamTextStyle.Hint, color = Fam.colors.muted, modifier = Modifier.background(Fam.colors.bg).padding(horizontal = Fam.space(2)))
    }
}

@Composable
private fun Tile(item: TileItem, group: GroupMembership, unread: Int, mine: MineState, feed: FeedState, onOpenFeed: () -> Unit, board: BoardState, onOpenBoard: () -> Unit, arranging: Boolean, onRemove: () -> Unit) {
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("tile"))
    Box(
        Modifier
            .fillMaxSize()
            .raised(shape)
            .background(c.surface, shape)
            .border(1.dp, c.line, shape)
            .padding(Fam.space(3)),
    ) {
        if (arranging) {
            Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.SpaceBetween) {
                FamText(HomeEditor.labelOf(item.tile), style = FamTextStyle.Hint, weight = FontWeight.Bold)
                FamButton("Remove", onRemove, kind = ButtonKind.Secondary)
            }
        } else TileBody(item, group, unread, mine, feed, onOpenFeed, board, onOpenBoard)
    }
}

@Composable
private fun TileBody(item: TileItem, group: GroupMembership, unread: Int, mine: MineState, feed: FeedState, onOpenFeed: () -> Unit, board: BoardState, onOpenBoard: () -> Unit) =
    TileContent(item, group, unread, mine, feed, onOpenFeed, board, onOpenBoard)

/** A tile's header: its icon in a small round chip, then its name in the serif, as on the web. */
@Composable
internal fun TileHead(id: String, title: String) {
    val c = Fam.colors
    Row(Modifier.padding(bottom = Fam.space(2)), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        Box(Modifier.size(28.dp).background(c.accentSoft, androidx.compose.foundation.shape.CircleShape), contentAlignment = Alignment.Center) {
            org.famlogic.core.ui.FamIcon(listOf(TileIcons.path(id)), size = 16.dp, color = c.secondary)
        }
        FamText(title, style = FamTextStyle.Head, maxLines = 1, modifier = Modifier.semantics { heading() })
    }
}

@Composable
private fun TileContent(item: TileItem, group: GroupMembership, unread: Int, mine: MineState, feed: FeedState, onOpenFeed: () -> Unit, board: BoardState, onOpenBoard: () -> Unit) {
    run {
        when (item.tile) {
            "clock" -> ClockTile(item)
            "group.summary" -> GroupTile(item, group, unread)
            "tasks.mine" -> MineTile(item, mine, TileCatalog.find(item.tile)?.empty ?: "")
            "chores" -> ChoresTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "rewards" -> StarsTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "meals" -> MealsTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "routines" -> RoutinesTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "countdown" -> CountdownTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "next_meeting" -> NextMeetingTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "calendar" -> EventsTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "today" -> TodayTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "locations" -> LocationsTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "map" -> MapTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "checklists" -> ChecklistsTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "shopping" -> ShoppingTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "maintenance" -> MaintenanceTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "family_members" -> PeopleTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "wake_up_clock" -> WakeTile(item, LocalTileData.current, TileCatalog.find(item.tile)?.empty ?: "")
            "feed" -> FeedTile(item, feed, TileCatalog.find(item.tile)?.empty ?: "", onOpenFeed)
            "board" -> BoardTile(item, board, TileCatalog.find(item.tile)?.empty ?: "", onOpenBoard)
            "picture_frame" -> PictureFrameTile(item, TileCatalog.find(item.tile)?.empty ?: "")
            "apps" -> LocalLauncherTiles.current?.let { AppsTile(item, it) } ?: EmptyTile(TileCatalog.find(item.tile)?.empty ?: "")
            "folder" -> LocalLauncherTiles.current?.let { FolderTileView(item, it, TileCatalog.find(item.tile)?.empty ?: "") } ?: EmptyTile(TileCatalog.find(item.tile)?.empty ?: "")
            "camera.mine" -> CameraTileView(item, LocalCameraTile.current)
            "search" -> SearchTile(item, LocalTileData.current.recentSearches, LocalOpenSearch.current)
            "note" -> {
                val ref = (item.settings["notice"] as? String)?.takeIf { TileRules.splitNotice(it) != null }
                val own = (item.settings["text"] as? String)?.takeIf { it.isNotBlank() }
                val data = LocalTileData.current
                when {
                    ref != null && !data.notes.containsKey(ref) -> EmptyTile("Loading")
                    ref != null -> data.notes[ref]?.let { NoteTile(item, listOf(it.title, it.text).filter(String::isNotEmpty).joinToString("\n")) } ?: EmptyTile("This note is private")
                    own != null -> NoteTile(item, own)
                    else -> EmptyTile(TileCatalog.find(item.tile)?.empty ?: "")
                }
            }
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
        val hour24 = item.settings["hour24"] == true
        FamText(t.format(if (hour24) DateTimeFormatter.ofPattern("HH:mm") else DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT)), style = if (item.w >= 2) FamTextStyle.Card else FamTextStyle.Body, weight = androidx.compose.ui.text.font.FontWeight.Bold, maxLines = 1, softWrap = false)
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

/** A note: the first line on a small tile, the whole text wrapped on a tall one. */
@Composable
private fun NoteTile(item: TileItem, text: String) {
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.Center) {
        FamText(if (item.h >= 2) text else text.lineSequence().first(), maxLines = if (item.h >= 2) Int.MAX_VALUE else 1)
    }
}

@Composable
internal fun EmptyTile(text: String) {
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.Center) { FamText(text, style = FamTextStyle.Hint, color = Fam.colors.muted) }
}

/** The most important notices across the boards this person can read (two on a wide tile, one otherwise). Tapping the tile opens the Bulletin Board. */
@Composable
private fun BoardTile(item: TileItem, board: BoardState, empty: String, onOpen: () -> Unit) {
    val c = Fam.colors
    Column(
        Modifier.fillMaxSize().clickable(role = Role.Button, onClickLabel = "Open the Bulletin Board", onClick = onOpen),
        verticalArrangement = Arrangement.spacedBy(Fam.space(1)),
    ) {
        TileHead(item.tile, TileCatalog.find(item.tile)?.label ?: "")
        when {
            !board.topLoaded -> FamText("Loading", style = FamTextStyle.Hint, color = c.muted)
            board.topFailed -> FamText("Could not load the board.", style = FamTextStyle.Hint, color = c.muted)
            board.top.isEmpty() -> FamText(empty, style = FamTextStyle.Hint, color = c.muted)
            else -> for (n in board.top.take(if (item.w >= 4) 2 else 1)) {
                FamText(n.title.ifEmpty { "Notice" }, weight = FontWeight.Bold, maxLines = 1)
                FamText(n.text, maxLines = 3)
            }
        }
    }
}

/** The newest posts in the Family Feed (two on a wide tile, one otherwise). Tapping the tile opens the feed. */
@Composable
private fun FeedTile(item: TileItem, feed: FeedState, empty: String, onOpen: () -> Unit) {
    val c = Fam.colors
    Column(
        Modifier.fillMaxSize().clickable(role = Role.Button, onClickLabel = "Open the Family Feed", onClick = onOpen),
        verticalArrangement = Arrangement.spacedBy(Fam.space(1)),
    ) {
        TileHead(item.tile, TileCatalog.find(item.tile)?.label ?: "")
        when {
            !feed.loaded -> FamText("Loading", style = FamTextStyle.Hint, color = c.muted)
            feed.failed -> FamText("Could not load the feed.", style = FamTextStyle.Hint, color = c.muted)
            feed.posts.isEmpty() -> FamText(empty, style = FamTextStyle.Hint, color = c.muted)
            else -> for (p in feed.posts.take(if (item.w >= 4) 2 else 1)) {
                FamText(feed.nameOf(p.author), weight = FontWeight.Bold, maxLines = 1)
                FamText(p.text, maxLines = 3)
            }
        }
    }
}

/** The open tasks that are mine: four titles on a tall tile, a count on a short one, with "more" when there are others. */
@Composable
private fun MineTile(item: TileItem, mine: MineState, empty: String) {
    val c = Fam.colors
    val rows = MineRules.rows(item.h)
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        TileHead(item.tile, TileCatalog.find(item.tile)?.label ?: "")
        when {
            !mine.loaded -> FamText("Loading", style = FamTextStyle.Hint, color = c.muted)
            mine.failed -> FamText("Could not load tasks.", style = FamTextStyle.Hint, color = c.muted)
            mine.tasks.isEmpty() -> FamText(empty, style = FamTextStyle.Hint, color = c.muted)
            else -> {
                if (item.h < 2) FamText("${mine.tasks.size} open", style = FamTextStyle.Card)
                ActionBadge(TileRules.late(LocalTileData.current.badges, TileRules.tasksLate(mine.tasks, java.time.OffsetDateTime.now())), "overdue")
                for (t in mine.tasks.take(rows)) FamText(t.title, maxLines = 1)
                val more = mine.tasks.size - rows
                if (more > 0) FamText("$more more", style = FamTextStyle.Hint, color = c.muted)
            }
        }
    }
}

/** A search box: the typed words open Universal Search, and a wide tile lists the latest searches. */
@Composable
private fun SearchTile(item: TileItem, recent: List<String>, onSearch: (String) -> Unit) {
    var words by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableStateOf("") }
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        FamField("Search", words, { words = it.take(200) })
        FamButton("Search", { onSearch(words.trim()) }, kind = ButtonKind.Secondary)
        if (item.h >= 2) for (r in recent.take(3)) FamButton(r, { onSearch(r) }, kind = ButtonKind.Secondary)
    }
}
