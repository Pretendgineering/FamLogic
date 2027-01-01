package io.github.pretendgineering.famlogic

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.systemGestures
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.positionChange
import kotlin.math.abs
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandHorizontally
import androidx.compose.animation.expandVertically
import androidx.compose.animation.shrinkHorizontally
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.slideOutVertically
import androidx.compose.ui.Alignment
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.ui.unit.coerceIn
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.clickable
import androidx.compose.foundation.background
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.material3.NavigationRail
import androidx.compose.material3.NavigationRailItem
import androidx.compose.material3.NavigationRailItemDefaults
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Email
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.outlined.Email
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.LocationOn
import androidx.compose.material.icons.outlined.Star
import androidx.compose.material.icons.filled.Star
import androidx.compose.ui.graphics.Color
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch

/** The app's sections: the home screen, then each module that's on (and that this person may use). */
enum class Tab { Home, Map, Chat, Chores, Lists, Calendar, Routines, Meals, Budget, Tasks, Maintenance, Tools, Profiles, Meetings }

/**
 * Sections that are on the bottom bar only when someone puts them there (Settings → Look and
 * Feel → Bottom Bar), so bars nobody arranged stay as they were.
 */
val CHOSEN_ONLY_TABS = setOf(Tab.Maintenance, Tab.Tools, Tab.Profiles, Tab.Meetings)

/**
 * Tasks: To-Do (Lists), Chores and Routines are one section with a tab for each part. The parts
 * stay as tabs to open ("open Chores" from a tile or a notification): [toTasks] turns them into
 * Tasks, on that part.
 */
val TASK_TABS = listOf(Tab.Lists, Tab.Chores, Tab.Routines)

object TasksNav {
    var part by androidx.compose.runtime.mutableStateOf<Tab?>(null)
    /** Mine: what's yours today, from every part (where Tasks opens, unless sent to a part). */
    var mine by androidx.compose.runtime.mutableStateOf(true)
    /** What Mine shows: everything (null) or one part. */
    var mineShows by androidx.compose.runtime.mutableStateOf<Tab?>(null)
}

/** Tasks' parts this person has (each still has its own switch for a child). */
fun taskParts(features: Set<String>, prefs: Prefs): List<Tab> = buildList {
    if (prefs.access == "dependent") return@buildList
    if (Modules.has(features, Modules.TODOS) && Access.can("todos")) add(Tab.Lists)
    if (Modules.has(features, Modules.CHORES) && Access.can("chores")) add(Tab.Chores)
    if (Modules.has(features, Modules.ROUTINES) && Access.can("routines")) add(Tab.Routines)
}

/** A part of Tasks opens Tasks on that part; any other tab is itself. */
fun toTasks(t: Tab): Tab = if (t in TASK_TABS) { TasksNav.part = t; TasksNav.mine = false; Tab.Tasks } else t

/** The sections on the bottom bar: Home, then the ones this person chose in Settings (the usual ones if none). */
fun barTabs(features: Set<String>, prefs: Prefs): List<Tab> {
    val all = visibleTabs(features, prefs)
    // Chosen before Tasks: To-Do, Chores or Routines on the bar are Tasks now (in the first one's place).
    val chosen = prefs.navTabs.split(",").mapNotNull { n -> runCatching { Tab.valueOf(n) }.getOrNull() }
        .map { if (it in TASK_TABS) Tab.Tasks else it }.distinct().filter { it in all && it != Tab.Home }
    return listOf(Tab.Home) + (if (prefs.navTabs.isEmpty()) all.filter { it != Tab.Home && it !in CHOSEN_ONLY_TABS } else chosen)
}

/** The tabs this person sees, in order. */
fun visibleTabs(features: Set<String>, prefs: Prefs): List<Tab> = buildList {
    add(Tab.Home)
    if (Modules.on(features, Modules.THEREABOUTS) && Access.can("map")) add(Tab.Map)
    if (Modules.has(features, Modules.CHAT) && prefs.access != "dependent" && Access.can("chat")) add(Tab.Chat)
    if (taskParts(features, prefs).isNotEmpty()) add(Tab.Tasks)
    if (Modules.has(features, Modules.CALENDAR) && prefs.access != "dependent" && Access.can("calendar")) add(Tab.Calendar)
    if (Modules.has(features, Modules.MEALS) && prefs.access != "dependent" && Access.can("meals")) add(Tab.Meals)
    if (billsForMe(prefs, features)) add(Tab.Budget) // Bills, with or without a home tile
    // The rest of the console's modules (each also opens from its home tile).
    if (Access.isDisplay || prefs.access == "dependent") return@buildList
    if (Modules.has(features, "maintenance") && Access.can("maintenance")) add(Tab.Maintenance)
    if (TOOL_IDS.any { Modules.has(features, it) && Access.can(it) }) add(Tab.Tools)
    if (Modules.has(features, "profiles") && Access.can("profiles")) add(Tab.Profiles)
    if (Modules.has(features, "meetings") && Access.can("meetings")) add(Tab.Meetings)
}

@Composable
fun HomeShell(prefs: Prefs, features: Set<String>, tab: Tab, onTab: (Tab) -> Unit, content: @Composable (Tab) -> Unit) {
    val haptics = LocalHapticFeedback.current
    AdminModeHost(prefs)
    val tabs = visibleTabs(features, prefs)
    val bar = barTabs(features, prefs)
    // Grown-ups' assistant button sits in the bottom bar (or the rail on a tablet); it floats only when there is no bar.
    val assistantInBar = Assistant.available(prefs) && !Access.isChild && !Access.isDisplay
    // A section that was switched off goes back home. (Map still hosts settings for
    // people without the map: MainActivity sends them back when they close it.)
    val asked = if (tab in TASK_TABS) Tab.Tasks else tab
    val current = if (asked in tabs || asked == Tab.Map) asked else Tab.Home
    // Back from a section goes home first.
    if (current != Tab.Home) BackHandler { onTab(Tab.Home) }
    // A family display is all home screen; tiles open sections, Back returns.
    if (Access.isDisplay || tabs.size < 2) {
        // A family display (or a home with one section): Steward in the corner, a full circle,
        // bigger on a display so he's easy to see and tap from across the room.
        Box(Modifier.fillMaxSize().stewardWatches()) { content(current); AssistantButton(prefs, tileFor(current)) }
        return
    }
    // Children: the sections down the left side, every one of them (squeezed to fit, never scrolled), each a plain
    // circle round its picture, with Assistant at the bottom. The same on a phone and a tablet.
    if (Access.isChild) {
        val assistant = Assistant.available(prefs) && Access.can("steward")
        Row(Modifier.fillMaxSize()) {
            androidx.compose.foundation.layout.BoxWithConstraints(Modifier.fillMaxHeight().width(76.dp).windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Start + WindowInsetsSides.Vertical))) {
                val count = bar.size + if (assistant) 1 else 0
                val slot = (maxHeight - 16.dp) / count
                val circle = minOf(56.dp, slot - 4.dp)
                Column(Modifier.fillMaxSize().padding(vertical = 8.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.SpaceEvenly) {
                    bar.forEach { t ->
                        val on = current == t
                        Box(
                            Modifier.size(circle).clip(androidx.compose.foundation.shape.CircleShape)
                                .background(if (on) MaterialTheme.colorScheme.primary else androidx.compose.ui.graphics.Color.Transparent)
                                .clickable(onClickLabel = tabLook(t).third) { if (!on) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick); onTab(t) },
                            contentAlignment = Alignment.Center,
                        ) {
                            androidx.compose.runtime.CompositionLocalProvider(androidx.compose.material3.LocalContentColor provides if (on) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurfaceVariant) {
                                TabIcon(t, on, circle * .55f)
                            }
                        }
                    }
                    // Steward himself, the same lively face as everywhere: tap to open, hold to talk.
                    if (assistant) StewardOrb(prefs, tileFor(current), circle, ring = false)
                }
            }
            Box(Modifier.weight(1f).fillMaxHeight().stewardWatches()) {
                content(current); AssistantButton(prefs, tileFor(current))
                if (assistant) StewardBubble(Alignment.BottomStart, 16.dp)
            }
        }
        return
    }
    // The selected tab is unmistakable, even for someone who can't read yet: a solid filled icon on a
    // bold colored pill, a bold underlined label; the others are outlines in a muted color.
    val colors = NavigationBarItemDefaults.colors(
        selectedIconColor = MaterialTheme.colorScheme.onPrimary,
        indicatorColor = MaterialTheme.colorScheme.primary,
        selectedTextColor = MaterialTheme.colorScheme.primary,
        unselectedIconColor = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = .7f),
        unselectedTextColor = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = .7f),
    )
    val big = Access.big
    // The bar stays on Home too (Settings → Look → Bottom Bar can slide it away there).
    val showNav = current != Tab.Home || prefs.navOnHome
    // Tablets: the sections stay visible down the right-hand side (a rail), where most
    // people's thumb or pointing hand already is.
    if (LocalConfiguration.current.screenWidthDp >= 600) {
        val railColors = NavigationRailItemDefaults.colors(
            selectedIconColor = MaterialTheme.colorScheme.onPrimary,
            indicatorColor = MaterialTheme.colorScheme.primary,
            selectedTextColor = MaterialTheme.colorScheme.primary,
            unselectedIconColor = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = .7f),
            unselectedTextColor = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = .7f),
        )
        Row(Modifier.fillMaxSize()) {
            Box(Modifier.weight(1f).fillMaxHeight()) {
                content(current)
                if (!(assistantInBar && showNav)) AssistantButton(prefs, tileFor(current))
                else StewardBubble(Alignment.BottomEnd, 16.dp)
            }
            if (assistantInBar && showNav) AssistantSheet(prefs, tileFor(current))
            AnimatedVisibility(
                showNav,
                enter = slideInHorizontally(tween(260)) { it } + expandHorizontally(tween(260), expandFrom = Alignment.Start),
                exit = slideOutHorizontally(tween(220)) { it } + shrinkHorizontally(tween(220), shrinkTowards = Alignment.Start),
            ) {
            NavigationRail(Modifier.fillMaxHeight().windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.End + WindowInsetsSides.Vertical))) {
                Spacer(Modifier.weight(1f))
                bar.forEach { t ->
                    val on = current == t
                    val label = tabLook(t).third
                    NavigationRailItem(
                        selected = on,
                        onClick = { if (!on) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick); onTab(t) },
                        icon = { TabIcon(t, on, if (big) 36.dp else 24.dp) },
                        label = {
                            // One line, shrinking to fit ("Map" on a narrow phone).
                            val size = if (big) 16.sp else 12.sp
                            androidx.compose.foundation.text.BasicText(
                                label, maxLines = 1,
                                style = androidx.compose.ui.text.TextStyle(
                                    fontWeight = if (on) FontWeight.Bold else FontWeight.Normal,
                                    textDecoration = if (on) TextDecoration.Underline else null,
                                    fontSize = size, color = androidx.compose.material3.LocalContentColor.current,
                                ),
                                autoSize = androidx.compose.foundation.text.TextAutoSize.StepBased(minFontSize = 8.sp, maxFontSize = size, stepSize = 0.5.sp),
                            )
                        },
                        alwaysShowLabel = true,
                        colors = railColors,
                        modifier = Modifier.padding(vertical = if (big) 12.dp else 6.dp),
                    )
                }
                Spacer(Modifier.weight(1f))
                if (assistantInBar) androidx.compose.foundation.layout.Box(Modifier.padding(bottom = 16.dp)) { StewardOrb(prefs, tileFor(current), 64.dp) }
            }
            }
        }
        return
    }
    // The corner eye stays put whether or not the bar is showing (on Home the bar can slide away).
    val orbInBar = assistantInBar
    val orbRight = prefs.assistantSide != "left"
    androidx.compose.runtime.SideEffect { FabSpot.orbOnRight = orbInBar && orbRight }
    androidx.compose.runtime.DisposableEffect(Unit) { onDispose { FabSpot.orbOnRight = false } }
    // Every section picked in Look and Feel; the bar scrolls sideways when they don't all fit.
    val shown = if (current in bar || current !in tabs) bar else bar + current
    var swipeDx by androidx.compose.runtime.remember { androidx.compose.runtime.mutableFloatStateOf(0f) }
    var preview by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf<Tab?>(null) }
    Box(Modifier.fillMaxSize().stewardWatches()) {
    Scaffold(
        bottomBar = {
            androidx.compose.foundation.layout.Column {
            AnimatedVisibility(
                showNav,
                enter = slideInVertically(tween(260)) { it } + expandVertically(tween(260), expandFrom = Alignment.Top),
                exit = slideOutVertically(tween(220)) { it } + shrinkVertically(tween(220), shrinkTowards = Alignment.Top),
            ) {
                AssistantNavBar(shown, preview ?: current, big, haptics, orbInBar, orbRight, onTab)
            }
            }
        },
    ) { padding ->
        // The screens have their own top bars; this just keeps them above the tab bar.
        // A sideways swipe moves to the next or previous section, in the bar's order. On the header
        // (each screen's top bar) it always does, on every section, the Map too: it's taken before the
        // screen sees it, once it's clearly sideways, and never from the screen's edges (the phone's
        // Back gesture lives there). Below the header, anything that swipes sideways itself (the
        // calendar, the feed, chat bubbles) gets the swipe first, and the Map keeps all of its own.
        val density = androidx.compose.ui.platform.LocalDensity.current
        val swipeAt = with(density) { 96.dp.toPx() }
        val headerBand = with(density) { (WindowInsets.statusBars.asPaddingValues().calculateTopPadding() + 64.dp).toPx() }
        val layoutDir = androidx.compose.ui.platform.LocalLayoutDirection.current
        val minEdge = with(density) { 24.dp.toPx() }
        val edgeL = WindowInsets.systemGestures.getLeft(density, layoutDir).toFloat().coerceAtLeast(minEdge)
        val edgeR = WindowInsets.systemGestures.getRight(density, layoutDir).toFloat().coerceAtLeast(minEdge)
        // On Home, the family feed sits to Home's left: a swipe right turns to it, a swipe left from it
        // comes back to Home; past those, swipes go on to the other sections as everywhere else.
        val feedTurn = { dx: Float, header: Boolean ->
            when {
                header || current != Tab.Home || !FeedNav.available -> 0
                dx > swipeAt && !FeedNav.showing -> 1
                dx < -swipeAt && FeedNav.showing -> -1
                else -> 0
            }
        }
        // (A swipe along the header always goes to the next or previous section.)
        val previewFor = { dx: Float, header: Boolean ->
            val i = shown.indexOf(current)
            val j = if (dx < -swipeAt) i + 1 else if (dx > swipeAt) i - 1 else i
            shown.getOrNull(j)?.takeIf { i >= 0 && j != i && feedTurn(dx, header) == 0 }
        }
        val headerHeld = androidx.compose.runtime.remember { booleanArrayOf(false) }
        val finishSwipe = { header: Boolean ->
            val to = preview
            val turn = feedTurn(swipeDx, header)
            swipeDx = 0f; preview = null
            when {
                turn > 0 -> { haptics.performHapticFeedback(HapticFeedbackType.SegmentTick); FeedNav.ask++ }
                turn < 0 -> { haptics.performHapticFeedback(HapticFeedbackType.SegmentTick); FeedNav.back++ }
                to != null && to != current -> { haptics.performHapticFeedback(HapticFeedbackType.SegmentTick); onTab(to) }
            }
        }
        Box(
            Modifier.fillMaxSize().padding(padding).consumeWindowInsets(padding)
                .pointerInput(shown, current, headerBand, edgeL, edgeR) {
                    awaitEachGesture {
                        val down = awaitFirstDown(requireUnconsumed = false, pass = PointerEventPass.Initial)
                        if (down.position.y > headerBand || down.position.x < edgeL || down.position.x > size.width - edgeR) return@awaitEachGesture
                        // Arranging the home screen: a tile carried up to the top isn't a swipe to another section.
                        if (HomeEditor.arranging) return@awaitEachGesture
                        headerHeld[0] = true // the body's own swipe leaves this one alone
                        val slop = viewConfiguration.touchSlop
                        var moved = Offset.Zero
                        var dragging = false
                        try {
                            while (true) {
                                val ev = awaitPointerEvent(PointerEventPass.Initial)
                                if (ev.changes.count { it.pressed } > 1) break // a pinch: not ours
                                val ch = ev.changes.firstOrNull { it.id == down.id } ?: break
                                if (HomeEditor.arranging) break // a held tile started arranging
                                if (!ch.pressed) {
                                    if (dragging) finishSwipe(true)
                                    break
                                }
                                val d = ch.positionChange()
                                if (!dragging) {
                                    moved += d
                                    if (abs(moved.y) > slop && abs(moved.y) >= abs(moved.x)) break // up or down: the screen's
                                    if (abs(moved.x) <= slop) continue
                                    dragging = true
                                    swipeDx = moved.x
                                } else {
                                    swipeDx += d.x
                                }
                                ch.consume()
                                preview = previewFor(swipeDx, true)
                            }
                        } finally {
                            headerHeld[0] = false
                            if (dragging && (swipeDx != 0f || preview != null)) { swipeDx = 0f; preview = null } // cut short
                        }
                    }
                }
                .pointerInput(shown, current) {
                    if (current == Tab.Map) return@pointerInput
                    detectHorizontalDragGestures(
                        onDragStart = { if (!headerHeld[0]) swipeDx = 0f },
                        onDragCancel = { if (!headerHeld[0]) { swipeDx = 0f; preview = null } },
                        onDragEnd = { if (!headerHeld[0]) finishSwipe(false) },
                    ) { change, dx ->
                        if (headerHeld[0]) return@detectHorizontalDragGestures
                        if (HomeEditor.arranging) { swipeDx = 0f; preview = null; return@detectHorizontalDragGestures }
                        change.consume()
                        swipeDx += dx
                        preview = previewFor(swipeDx, false)
                    }
                },
        ) {
            androidx.compose.animation.AnimatedContent(
                current,
                Modifier.fillMaxSize().graphicsLayer { translationX = swipeDx * .25f },
                transitionSpec = {
                    // Slides the way the bar runs, so a jump to a far section slides straight there.
                    val dir = if (shown.indexOf(targetState) >= shown.indexOf(initialState)) 1 else -1
                    (slideInHorizontally(tween(260)) { it * dir / 3 } + androidx.compose.animation.fadeIn(tween(220))) togetherWith
                        (slideOutHorizontally(tween(260)) { -it * dir / 3 } + androidx.compose.animation.fadeOut(tween(180)))
                },
                label = "section",
            ) { t -> content(t) }
            if (!orbInBar) AssistantButton(prefs, tileFor(current))
        }
    }
    if (orbInBar) {
        // Layered over the bar's top edge, in the corner the person chose, so the sections scroll by underneath.
        // A big circle with most of it off the screen's corner, like the sun and moon on the TV: only a
        // quarter or so shows, standing up over the bar's top edge. Its center is 30 dp in from the corner.
        // Its top stands a little above the bar's top edge (16 dp), whatever the phone's own
        // bottom bar takes (gesture line or buttons), rather than level with it.
        val sysBottom = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
        val showing = 80.dp + sysBottom + 16.dp // how much of the circle stands up from the bottom
        val drop = (150.dp - showing).coerceIn(0.dp, 60.dp)
        Box(Modifier.align(if (orbRight) Alignment.BottomEnd else Alignment.BottomStart).offset(x = if (orbRight) 45.dp else (-45).dp, y = drop)) {
            StewardOrb(prefs, tileFor(current), 150.dp, peeking = true, onRight = orbRight)
        }
        StewardBubble(if (orbRight) Alignment.BottomEnd else Alignment.BottomStart, 150.dp - drop + 10.dp)
        AssistantSheet(prefs, tileFor(current))
    }
    if (AdminMode.on) AdminModeBadge(prefs, Modifier.align(Alignment.TopCenter))
    }
}

/**
 * The bottom bar of a grown-up's phone: the sections in a row that scrolls sideways when they don't fit, with room
 * kept at one end so they slide in under the assistant's button, which stands up over the bar's top edge.
 */
@Composable
private fun AssistantNavBar(
    shown: List<Tab>, current: Tab, big: Boolean, haptics: androidx.compose.ui.hapticfeedback.HapticFeedback,
    reserve: Boolean, orbRight: Boolean, onTab: (Tab) -> Unit,
) {
    val density = androidx.compose.ui.platform.LocalDensity.current
    androidx.compose.material3.Surface(Modifier.fillMaxWidth(), color = androidx.compose.material3.NavigationBarDefaults.containerColor, tonalElevation = androidx.compose.material3.NavigationBarDefaults.Elevation) {
        androidx.compose.foundation.layout.BoxWithConstraints(Modifier.windowInsetsPadding(WindowInsets.navigationBars).fillMaxWidth().height(80.dp)) {
            val room = if (reserve) 112.dp else 0.dp
            val itemW = maxOf(76.dp, (maxWidth - room) / shown.size)
            val scroll = androidx.compose.foundation.rememberScrollState()
            // Keeps the picked section in view (after a swipe, say).
            val at = shown.indexOf(current)
            androidx.compose.runtime.LaunchedEffect(at, scroll.maxValue) {
                if (at < 0 || scroll.maxValue == 0) return@LaunchedEffect
                val w = with(density) { itemW.toPx() }
                val view = with(density) { (maxWidth - room).toPx() }
                val left = at * w + (if (reserve && !orbRight) with(density) { room.toPx() } else 0f)
                val target = when {
                    left < scroll.value -> left
                    left + w > scroll.value + view -> left + w - view
                    else -> return@LaunchedEffect
                }
                scroll.animateScrollTo(target.toInt().coerceIn(0, scroll.maxValue))
            }
            Row(
                Modifier.fillMaxSize().navFade(scroll, if (reserve) room else 0.dp, orbRight)
                    .horizontalScroll(scroll)
                    .padding(start = if (reserve && !orbRight) room else 0.dp, end = if (reserve && orbRight) room else 0.dp),
            ) {
                shown.forEach { t ->
                    val on = current == t
                    Column(
                        // On Home with the phone turned, each button stays put and its icon and name turn upright.
                        Modifier.width(itemW).fillMaxHeight().upright(Upright.turn).clickable(onClickLabel = tabLook(t).third) { if (!on) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick); onTab(t) },
                        horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center,
                    ) {
                        androidx.compose.runtime.CompositionLocalProvider(androidx.compose.material3.LocalContentColor provides if (on) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = .75f)) {
                            Box(
                                Modifier.size(width = 60.dp, height = 32.dp).clip(androidx.compose.foundation.shape.RoundedCornerShape(16.dp))
                                    .background(if (on) MaterialTheme.colorScheme.primary else Color.Transparent),
                                contentAlignment = Alignment.Center,
                            ) {
                                androidx.compose.runtime.CompositionLocalProvider(androidx.compose.material3.LocalContentColor provides if (on) MaterialTheme.colorScheme.onPrimary else androidx.compose.material3.LocalContentColor.current) {
                                    TabIcon(t, on, if (big) 30.dp else 24.dp)
                                }
                            }
                            val size = if (big) 15.sp else 12.sp
                            androidx.compose.foundation.text.BasicText(
                                tabLook(t).third, maxLines = 1, modifier = Modifier.padding(top = 2.dp, start = 4.dp, end = 4.dp),
                                style = androidx.compose.ui.text.TextStyle(
                                    fontWeight = if (on) FontWeight.Bold else FontWeight.Normal,
                                    textDecoration = if (on) TextDecoration.Underline else null,
                                    fontSize = size, color = androidx.compose.material3.LocalContentColor.current,
                                ),
                                autoSize = androidx.compose.foundation.text.TextAutoSize.StepBased(minFontSize = 8.sp, maxFontSize = size, stepSize = 0.5.sp),
                            )
                        }
                    }
                }
            }
            // A small, still arrow at each end that has more sections past it, so it's plain the bar
            // scrolls (TalkBack already offers scrolling the row).
            val more = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = .7f)
            val startPad = if (reserve && !orbRight) room else 0.dp
            val endPad = if (reserve && orbRight) room else 0.dp
            if (scroll.value > 0) Icon(Icons.AutoMirrored.Filled.KeyboardArrowLeft, contentDescription = null, tint = more,
                modifier = Modifier.align(Alignment.CenterStart).padding(start = startPad).size(18.dp))
            if (scroll.value < scroll.maxValue) Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = more,
                modifier = Modifier.align(Alignment.CenterEnd).padding(end = endPad).size(18.dp))
        }
    }
}

/**
 * Fades the bar's sections out as they slide under the assistant's circle, and at the far edge when there's
 * more to scroll that way, so it's plain the bar scrolls.
 */
private fun Modifier.navFade(scroll: androidx.compose.foundation.ScrollState, room: androidx.compose.ui.unit.Dp, orbRight: Boolean): Modifier =
    graphicsLayer { compositingStrategy = androidx.compose.ui.graphics.CompositingStrategy.Offscreen }
        .drawWithContent {
            drawContent()
            if (scroll.maxValue == 0) return@drawWithContent
            val w = size.width
            val edge = 28.dp.toPx()
            val orb = room.toPx()
            // Toward the circle: sections fade as they go under it, while more waits that way.
            val moreOrbSide = if (orbRight) scroll.value < scroll.maxValue else scroll.value > 0
            val moreFarSide = if (orbRight) scroll.value > 0 else scroll.value < scroll.maxValue
            val clear = Color.Black
            val gone = Color.Transparent
            if (moreOrbSide) {
                val (a, b) = if (orbRight) (w - orb - edge) to (w - orb * .45f) else (orb + edge) to (orb * .45f)
                drawRect(
                    androidx.compose.ui.graphics.Brush.horizontalGradient(0f to clear, 1f to gone, startX = a, endX = b),
                    blendMode = androidx.compose.ui.graphics.BlendMode.DstIn,
                )
            }
            if (moreFarSide) {
                val (a, b) = if (orbRight) edge to 0f else (w - edge) to w
                drawRect(
                    androidx.compose.ui.graphics.Brush.horizontalGradient(0f to clear, 1f to gone, startX = a, endX = b),
                    blendMode = androidx.compose.ui.graphics.BlendMode.DstIn,
                )
            }
        }

/** The home tile that opens a section. */
private fun tileFor(t: Tab) = when (t) {
    Tab.Home -> "home"
    Tab.Map -> "map"
    Tab.Chat -> "chat"
    Tab.Chores -> "chores"
    Tab.Lists -> "todos"
    Tab.Calendar -> "calendar"
    Tab.Routines -> "routines"
    Tab.Meals -> "meals"
    Tab.Budget -> "ledger"
    Tab.Tasks -> when (TasksNav.part) { Tab.Chores -> "chores"; Tab.Routines -> "routines"; else -> "todos" }
    Tab.Maintenance -> "maintenance"
    Tab.Tools -> "tools"
    Tab.Profiles -> "profiles"
    Tab.Meetings -> "meetings"
}

fun tabLook(t: Tab): Triple<ImageVector, ImageVector, String> = when (t) {
    Tab.Home -> Triple(Icons.Filled.Home, Icons.Outlined.Home, "Home")
    Tab.Map -> Triple(Icons.Filled.LocationOn, Icons.Outlined.LocationOn, Access.name("map"))
    Tab.Chat -> Triple(Icons.Filled.Email, Icons.Outlined.Email, Access.name("chat"))
    Tab.Chores -> Triple(FamIcons.Chore, FamIcons.Chore, Access.name("chores"))
    Tab.Lists -> Triple(tileIcon("todos"), tileIcon("todos"), Access.name("todos"))
    Tab.Calendar -> Triple(tileIcon("calendar"), tileIcon("calendar"), Access.name("calendar"))
    Tab.Routines -> Triple(tileIcon("routines"), tileIcon("routines"), Access.name("routines"))
    Tab.Meals -> Triple(tileIcon("meals"), tileIcon("meals"), Access.name("meals"))
    Tab.Budget -> Triple(tileIcon("ledger"), tileIcon("ledger"), Access.name("ledger"))
    Tab.Tasks -> Triple(FamIcons.ToDo, FamIcons.ToDo, Access.name("tasks"))
    Tab.Maintenance -> Triple(tileIcon("maintenance"), tileIcon("maintenance"), Access.name("maintenance"))
    Tab.Tools -> Triple(tileIcon("tools"), tileIcon("tools"), Access.name("tools"))
    Tab.Profiles -> Triple(tileIcon("profiles"), tileIcon("profiles"), Access.name("profiles"))
    Tab.Meetings -> Triple(tileIcon("meetings"), tileIcon("meetings"), Access.name("meetings"))
}

/** A tab's icon: the usual symbol (filled when selected), or a picture for people who use picture icons. */
@Composable
fun TabIcon(t: Tab, on: Boolean, size: androidx.compose.ui.unit.Dp) {
    if (Access.pictures) {
        val s = size + 8.dp
        when (t) {
            Tab.Home -> Pictures.Home(s)
            Tab.Map -> Pictures.Map(s)
            Tab.Chat -> Pictures.Talk(s)
            Tab.Chores -> Pictures.ChoreBoard(s)
            Tab.Lists -> Pictures.Todos(s)
            Tab.Calendar -> Pictures.Calendar(s)
            Tab.Routines -> Pictures.RoutinePlans(s)
            Tab.Meals -> Pictures.MealBook(s)
            Tab.Budget -> Pictures.Budget(s)
            Tab.Tasks -> Pictures.Todos(s)
            Tab.Maintenance -> Pictures.Home(s)
            Tab.Tools -> Pictures.VehicleLog(s)
            Tab.Profiles -> Pictures.ProfileBook(s)
            Tab.Meetings -> Pictures.MeetingRoom(s)
        }
        return
    }
    val (filled, outlined) = tabLook(t)
    Icon(if (on) filled else outlined, contentDescription = null, modifier = Modifier.size(size))
}

/** Shown on every screen while Admin Mode is on, so it's never on by accident. */
@Composable
internal fun AdminModeBadge(prefs: Prefs, modifier: Modifier = Modifier) {
    val scope = androidx.compose.runtime.rememberCoroutineScope()
    // A small pill just under the status bar, over the top bar's upper edge (titles sit lower and to
    // the left), so nothing below moves. Tap it to turn Admin Mode off.
    var open by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf(false) }
    val top = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    Box(modifier.padding(top = top)) {
        androidx.compose.material3.Surface(
            onClick = { open = true },
            shape = androidx.compose.foundation.shape.RoundedCornerShape(50),
            color = MaterialTheme.colorScheme.tertiary, contentColor = MaterialTheme.colorScheme.onTertiary,
            shadowElevation = 2.dp,
            modifier = Modifier.semantics { contentDescription = "Admin Mode is on. Tap to turn it off." },
        ) {
            androidx.compose.material3.Text("Admin Mode", Modifier.padding(horizontal = 12.dp, vertical = 2.dp), style = MaterialTheme.typography.labelMedium)
        }
        androidx.compose.material3.DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
            androidx.compose.material3.DropdownMenuItem(text = { androidx.compose.material3.Text("Turn off Admin Mode") }, onClick = { open = false; scope.launch { AdminMode.leave(prefs) } })
        }
    }
}
