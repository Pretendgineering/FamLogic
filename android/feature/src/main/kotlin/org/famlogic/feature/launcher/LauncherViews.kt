package org.famlogic.feature.launcher

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.ui.draw.shadow
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.foundation.Image
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import org.famlogic.core.launcher.AppInfo
import org.famlogic.core.launcher.Drawer
import org.famlogic.core.launcher.Placement
import org.famlogic.core.launcher.DrawerPrefs
import org.famlogic.core.launcher.Entry
import org.famlogic.core.launcher.EnforcementLevel
import org.famlogic.core.launcher.LauncherModel
import org.famlogic.core.launcher.Reason
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** What the Launcher says about how firmly it can hold the rules, in the same words on every screen. */
@Composable
fun LevelNote(level: String) {
    FamBanner(BannerKind.Info, "${EnforcementLevel.title(level)}. ${EnforcementLevel.explain(level)}")
}

/** Bedtime and the wind-down before it, then the school hours, as plain banners above the list. */
@Composable
fun StateBanners(model: LauncherModel) {
    val s by model.state.collectAsState()
    if (s.global.bedtime) FamBanner(BannerKind.Warn, "It is bedtime. Only FamLogic and calls are open.")
    else if (s.global.windDown) FamBanner(BannerKind.Info, "Bedtime is soon. Finish what you are doing.")
    if (s.global.school) FamBanner(BannerKind.Info, "It is school time. Only school apps are open.")
    if (s.stale) FamBanner(BannerKind.Warn, "Cannot reach the server. These are the last rules it sent.")
    if (s.error.isNotEmpty() && !s.stale) FamBanner(BannerKind.Error, s.error)
}

/** The calm page the wind-down and bedtime show instead of the app list. Nothing running is closed. */
@Composable
fun CalmPage(minutesLeft: String, onFamLogic: () -> Unit) {
    Column(
        Modifier.fillMaxSize().background(Fam.colors.bg).padding(Fam.space(5)),
        verticalArrangement = Arrangement.spacedBy(Fam.space(4), Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        FamText("Nearly bedtime", style = FamTextStyle.Title, modifier = Modifier.semantics { heading() })
        FamText(minutesLeft, color = Fam.colors.muted)
        FamButton("Open FamLogic", onFamLogic, kind = ButtonKind.Secondary)
    }
}

private fun Reason.short() = words

/**
 * The picture for an app, as the device's own launcher icon. Null where the device has none to give (previews,
 * tests), and then a row shows the first letter in a circle. Set by the launcher activity from the system.
 */
val LocalAppIcons = staticCompositionLocalOf<(String) -> ImageBitmap?> { { null } }

/** One row of the app list. A closed app shows a lock word and its reason, never only a faded look. */
@Composable
internal fun AppRow(entry: Entry, favourite: Boolean, onOpen: () -> Unit, onExplain: () -> Unit, onFavourite: () -> Unit, placed: Boolean = false) {
    val c = Fam.colors
    val icons = LocalAppIcons.current
    val shape = RoundedCornerShape(Fam.radius("field"))
    Row(
        Modifier.fillMaxWidth()
            .shadow(1.dp, shape, clip = false)
            .border(BorderStroke(if (entry.locked) 2.dp else 1.dp, if (entry.locked) c.secondary else c.line), shape)
            .background(c.surface, shape)
            .clickable { if (entry.locked) onExplain() else onOpen() }
            .padding(Fam.space(4))
            .semantics { contentDescription = entry.app.label + if (entry.locked) ", closed. ${entry.reason}" else "" },
        horizontalArrangement = Arrangement.spacedBy(Fam.space(3)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        // Picture first, so a person who cannot read yet can find an app by its icon. Easy Viewing makes it bigger.
        val icon = remember(entry.app.id) { icons(entry.app.id) }
        val size = if (Fam.sizes.controlMin >= 56.dp) 64.dp else 44.dp
        if (icon != null) {
            Image(icon, contentDescription = null, modifier = Modifier.size(size).clip(RoundedCornerShape(Fam.radius("field"))), alpha = if (entry.locked) 0.5f else 1f)
        } else {
            Box(Modifier.size(size).background(c.accentSoft, CircleShape), contentAlignment = Alignment.Center) {
                FamText(entry.app.label.take(1).uppercase(), weight = FontWeight.Bold)
            }
        }
        Column(Modifier.weight(1f)) {
            FamText(entry.app.label, weight = FontWeight.SemiBold)
            if (entry.locked) FamText("Closed: " + entry.reason, style = FamTextStyle.Hint, color = c.muted)
            else entry.decision.remainingMinutes?.let { FamText("$it minutes left today", style = FamTextStyle.Hint, color = c.muted) }
        }
        // An app a grown-up put on Home stays there; the person cannot take it off, so it is a word and not a button.
        if (placed) {
            Box(Modifier.defaultMinSize(Fam.sizes.controlMin, Fam.sizes.controlMin), contentAlignment = Alignment.Center) { FamText("On Home", style = FamTextStyle.Hint, color = c.secondary, weight = FontWeight.SemiBold) }
        } else Box(
            Modifier.defaultMinSize(Fam.sizes.controlMin, Fam.sizes.controlMin).clickable(onClickLabel = if (favourite) "Take off favourites" else "Add to favourites", onClick = onFavourite),
            contentAlignment = Alignment.Center,
        ) { FamText(if (favourite) "Favourite" else "Pin", style = FamTextStyle.Hint, color = if (favourite) c.secondary else c.muted, weight = FontWeight.SemiBold) }
    }
}

/**
 * The app list: search, favourites, recent apps and every app. Every row asks the model's one gate, so the list,
 * search, favourites and recents agree about what may be opened. A closed app opens an explanation, not the app.
 */
@Composable
fun AppDrawer(
    model: LauncherModel,
    myPrefs: DrawerPrefs,
    onOpen: (AppInfo) -> Unit,
    onPrefs: (DrawerPrefs) -> Unit,
    modifier: Modifier = Modifier,
) {
    val s by model.state.collectAsState()
    var query by remember { mutableStateOf("") }
    var open by remember { mutableStateOf<Entry?>(null) }
    val decide = { id: String -> model.gate(id) }
    // A grown-up's placement sits over the person's own arrangement; what the person changes is saved apart from it.
    val policy = s.snapshot?.policy
    val prefs = Placement.over(myPrefs, policy) { decide(it).essential }
    val onHome = Placement.home(policy).toSet()
    val all = Drawer.entries(s.apps, prefs, decide, model.level, query)
    val favs = if (query.isEmpty()) Drawer.favourites(s.apps, prefs, decide) else emptyList()
    val recents = if (query.isEmpty()) Drawer.recents(s.apps, prefs, decide).take(4) else emptyList()
    LazyColumn(modifier.fillMaxSize().padding(Fam.space(4)), verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
                FamText("Apps", style = FamTextStyle.Title, modifier = Modifier.semantics { heading() })
                FamText("Tap an app to open it. A closed app says why.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            }
        }
        item { StateBanners(model) }
        if (s.snapshot?.managed == true) item { LevelNote(model.level) }
        item { FamField("Search apps", query, { query = it }) }
        open?.let { e -> item { Closed(e, model) { open = null } } }
        if (favs.isNotEmpty()) {
            item { FamText("Favourites", style = FamTextStyle.Section, color = Fam.colors.muted, modifier = Modifier.semantics { heading() }) }
            items(favs, key = { "f" + it.app.id }) { e -> AppRow(e, true, { onOpen(e.app) }, { open = e }, { onPrefs(Drawer.toggleFavourite(myPrefs, e.app.id)) }, placed = e.app.id in onHome) }
        }
        if (recents.isNotEmpty()) {
            item { FamText("Recent", style = FamTextStyle.Section, color = Fam.colors.muted, modifier = Modifier.semantics { heading() }) }
            items(recents, key = { "r" + it.app.id }) { e -> AppRow(e, e.app.id in prefs.favourites, { onOpen(e.app) }, { open = e }, { onPrefs(Drawer.toggleFavourite(myPrefs, e.app.id)) }, placed = e.app.id in onHome) }
        }
        item { FamText(if (query.isEmpty()) "All apps" else "Matches", style = FamTextStyle.Section, color = Fam.colors.muted, modifier = Modifier.semantics { heading() }) }
        if (all.isEmpty()) item { FamText(if (query.isEmpty()) "No apps to show." else "Nothing matches that.", color = Fam.colors.muted) }
        items(all, key = { "a" + it.app.id }) { e -> AppRow(e, e.app.id in prefs.favourites, { onOpen(e.app) }, { open = e }, { onPrefs(Drawer.toggleFavourite(myPrefs, e.app.id)) }, placed = e.app.id in onHome) }
    }
}

/** Why an app is closed, what would open it, and how to ask. Unfinished jobs that would unlock it are listed first. */
@Composable
fun Closed(entry: Entry, model: LauncherModel, onClose: () -> Unit) {
    val s by model.state.collectAsState()
    val asked = entry.app.id in s.asked
    FamCard(title = "${entry.app.label} is closed") {
        entry.decision.reasons.forEach { r ->
            FamText(r.short())
            r.links.forEach { l -> FamText("To do first: ${l.title}", weight = FontWeight.SemiBold) }
        }
        FamText("FamLogic and calls always stay open.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        if (entry.decision.reasons.any { it.code == "needs_approval" || it.code == "blocked" }) {
            FamButton(if (asked) "Asked. A grown-up will answer." else "Ask a grown-up to open ${entry.app.label}", { model.ask(entry.app) }, enabled = !asked, kind = ButtonKind.Secondary)
        }
        if (entry.decision.reasons.any { it.code == "allowance_used" }) {
            val askedTime = "time" in s.asked
            FamButton(if (askedTime) "Asked for more time." else "Ask for 15 more minutes", { model.askTime(15) }, enabled = !askedTime, kind = ButtonKind.Secondary)
        }
        FamButton("Close", onClose, kind = ButtonKind.Secondary)
    }
}
