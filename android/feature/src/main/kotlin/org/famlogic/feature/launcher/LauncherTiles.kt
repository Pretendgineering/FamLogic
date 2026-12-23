package org.famlogic.feature.launcher

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.window.Dialog
import org.famlogic.core.home.TileItem
import org.famlogic.core.launcher.AppInfo
import org.famlogic.core.launcher.Drawer
import org.famlogic.core.launcher.DrawerPrefs
import org.famlogic.core.launcher.Entry
import org.famlogic.core.launcher.FolderTile
import org.famlogic.core.launcher.LauncherModel
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * What the Launcher gives Home so the Apps and Folder tiles can work. Only the Launcher app provides it; the
 * ordinary app leaves it unset, so those tiles are not offered there. Every open goes through [model]'s one gate.
 */
class LauncherTiles(
    val model: LauncherModel,
    val prefs: () -> DrawerPrefs,
    val open: (AppInfo) -> Unit,
    val openDrawer: () -> Unit,
)

val LocalLauncherTiles = staticCompositionLocalOf<LauncherTiles?> { null }

/** The Apps tile: one press opens the app list. Larger sizes say how many apps are open and show favourites. */
@Composable
fun AppsTile(item: TileItem, tiles: LauncherTiles) {
    val s by tiles.model.state.collectAsState()
    val prefs = tiles.prefs()
    val entries = Drawer.entries(s.apps, prefs, { tiles.model.gate(it) }, tiles.model.level)
    val openCount = entries.count { !it.locked }
    Column(
        Modifier.fillMaxSize()
            .clickable(onClickLabel = "Open the app list", onClick = tiles.openDrawer)
            .semantics { role = Role.Button; contentDescription = "Apps, $openCount open" },
        verticalArrangement = Arrangement.spacedBy(Fam.space(2)),
    ) {
        FamText("Apps", style = FamTextStyle.Card, weight = FontWeight.Bold)
        if (item.w >= 2 && item.h == 1) FamText("$openCount open", style = FamTextStyle.Hint, color = Fam.colors.muted)
        if (item.h >= 2) {
            val favs = Drawer.favourites(s.apps, prefs) { tiles.model.gate(it) }.filter { !it.locked }.take(4)
            if (favs.isEmpty()) FamText("$openCount open", style = FamTextStyle.Hint, color = Fam.colors.muted)
            favs.forEach { FamText(it.app.label, style = FamTextStyle.Hint) }
        }
    }
}

/** The Folder tile: its name and apps; a press opens the folder. A closed app inside is explained, never opened. */
@Composable
fun FolderTileView(item: TileItem, tiles: LauncherTiles, empty: String) {
    val s by tiles.model.state.collectAsState()
    val prefs = tiles.prefs()
    val name = FolderTile.name(item.settings[FolderTile.NAME_KEY] as? String)
    val entries = FolderTile.entries(item.settings[FolderTile.APPS_KEY] as? String, s.apps, prefs, { tiles.model.gate(it) }, tiles.model.level)
    var open by remember { mutableStateOf(false) }
    var closed by remember { mutableStateOf<Entry?>(null) }
    Column(
        Modifier.fillMaxSize()
            .clickable(onClickLabel = "Open the folder", onClick = { open = true })
            .semantics { role = Role.Button; contentDescription = "$name folder, ${entries.size} apps" },
        verticalArrangement = Arrangement.spacedBy(Fam.space(2)),
    ) {
        FamText(name, style = FamTextStyle.Card, weight = FontWeight.Bold)
        if (entries.isEmpty()) FamText(empty, style = FamTextStyle.Hint, color = Fam.colors.muted)
        else if (item.h < 2) FamText("${entries.size} apps", style = FamTextStyle.Hint, color = Fam.colors.muted)
        else entries.take(4).forEach { FamText(it.app.label, style = FamTextStyle.Hint) }
    }
    if (open) {
        Dialog(onDismissRequest = { open = false; closed = null }) {
            FamCard(title = name) {
                closed?.let { e -> Closed(e, tiles.model) { closed = null } }
                if (entries.isEmpty()) FamText(empty, color = Fam.colors.muted)
                entries.forEach { e ->
                    AppRow(e, e.app.id in prefs.favourites, { open = false; tiles.open(e.app) }, { closed = e }, {})
                }
                FamButton("Close", { open = false; closed = null }, kind = ButtonKind.Secondary, modifier = Modifier.padding(top = Fam.space(2)))
            }
        }
    }
}

/** Choosing a folder's name and apps in the tile settings: every app the device lists, ticked in the order chosen. */
@Composable
fun FolderPicker(setting: String?, apps: List<AppInfo>, onChange: (String) -> Unit) {
    FamText("Apps in this folder", style = FamTextStyle.Hint, color = Fam.colors.muted)
    if (apps.isEmpty()) FamText("No apps to choose from.", color = Fam.colors.muted)
    val chosen = FolderTile.ids(setting)
    for (a in apps.sortedBy { it.label.lowercase() }) FamChoice(a.label, a.id in chosen, { onChange(FolderTile.toggle(setting, a.id)) })
}
