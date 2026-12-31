package io.github.pretendgineering.famlogic.launcher

import android.content.Context
import android.content.Intent
import android.graphics.BitmapFactory
import android.net.Uri
import android.provider.Settings
import android.widget.Toast
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.itemsIndexed
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Apps
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.graphics.drawable.toBitmap
import io.github.pretendgineering.famlogic.*
import java.io.File
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONArray

// This device's apps: the row on the board, the drawer and each app's menu.

/** A picture from the TV's files, made a sensible size for a tile (at most 1280 wide, as a JPEG). */
internal fun shrinkPicture(context: Context, uri: Uri): ByteArray {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    context.contentResolver.openInputStream(uri)!!.use { BitmapFactory.decodeStream(it, null, bounds) }
    var sample = 1
    while (bounds.outWidth / (sample * 2) >= 1280) sample *= 2
    val bmp = context.contentResolver.openInputStream(uri)!!.use { BitmapFactory.decodeStream(it, null, BitmapFactory.Options().apply { inSampleSize = sample }) }
        ?: throw IllegalArgumentException("That file isn't a picture")
    val scaled = if (bmp.width > 1280) android.graphics.Bitmap.createScaledBitmap(bmp, 1280, bmp.height * 1280 / bmp.width, true) else bmp
    return java.io.ByteArrayOutputStream().also { scaled.compress(android.graphics.Bitmap.CompressFormat.JPEG, 88, it) }.toByteArray()
}

@Composable
@OptIn(ExperimentalFoundationApi::class)
internal fun AppDrawer(installed: List<TvApp>, look: Look, pickFor: Int?, onPick: (String) -> Unit, onMenu: (String) -> Unit, onBack: () -> Unit) {
    val context = LocalContext.current
    val first = remember { FocusRequester() }
    ViewFrame(if (pickFor != null) "Choose an app for tile ${pickFor + 1}" else "Apps", look, onBack, start = if (installed.isNotEmpty()) first else null) {
        CompositionLocalProvider(LocalBringIntoViewSpec provides CalmScroll) {
        LazyVerticalGrid(GridCells.Fixed(5), horizontalArrangement = Arrangement.spacedBy(18.dp), verticalArrangement = Arrangement.spacedBy(18.dp), contentPadding = PaddingValues(8.dp)) {
            itemsIndexed(installed, key = { _, a -> a.pkg }) { i, app ->
                DrawerTile(app, look, (if (i == 0) Modifier.focusRequester(first) else Modifier).alpha(if (app.pkg in ScreenGuard.closed) 0.4f else 1f), onClick = { if (pickFor != null) onPick(app.pkg) else launch(context, app.pkg) }, onLongClick = { onMenu(app.pkg) })
            }
        }
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun DrawerTile(app: TvApp, look: Look, modifier: Modifier, onClick: () -> Unit, onLongClick: () -> Unit) {
    val banner = app.banner
    val icon = app.icon
    Column(
        modifier.tvFocus(look, Color.Transparent, 16.dp, grow = 1.08f).tvClickable(onClick, onLongClick).padding(6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(Modifier.fillMaxWidth().aspectRatio(16f / 9f).clip(RoundedCornerShape(12.dp)).background(look.card), contentAlignment = Alignment.Center) {
            when {
                banner != null -> Image(banner, null, Modifier.fillMaxSize(), contentScale = ContentScale.Crop)
                icon != null -> Image(icon, null, Modifier.fillMaxSize().padding(10.dp), contentScale = ContentScale.Fit)
            }
        }
        Text(app.label, Modifier.padding(top = 4.dp), color = look.ink, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

/** An app in a list: a small copy of its banner (or icon) and its name. */
@Composable
internal fun AppRow(app: TvApp, look: Look, modifier: Modifier = Modifier, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    Row(
        modifier.fillMaxWidth().tvFocus(look, look.card, 16.dp, grow = 1.02f, fill = true) { focused = it }.clickable(onClick = onClick).padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.width(80.dp).height(45.dp).clip(RoundedCornerShape(8.dp)).background(look.bg), contentAlignment = Alignment.Center) {
            val banner = app.banner
            val icon = app.icon
            when {
                banner != null -> Image(banner, null, Modifier.fillMaxSize(), contentScale = ContentScale.Crop)
                icon != null -> Image(icon, null, Modifier.fillMaxSize().padding(4.dp), contentScale = ContentScale.Fit)
            }
        }
        Text(app.label, Modifier.padding(start = 14.dp).weight(1f), color = if (focused) look.onAccent else look.ink, fontSize = 18.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text("›", color = if (focused) look.onAccent else look.ink, fontSize = 26.sp)
    }
}

/** Hold OK on an app (in the drawer or on the launcher): open, add or remove, move, app info, uninstall. */
@Composable
internal fun AppMenu(app: TvApp, config: TvConfig, look: Look, hasPicture: Boolean, onPicture: () -> Unit, onOwnPicture: () -> Unit, onDone: () -> Unit) {
    val context = LocalContext.current
    val shown = (config.apps ?: emptyList()).take(config.slots)
    val i = shown.indexOf(app.pkg)
    fun start(intent: Intent) { runCatching { context.startActivity(intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) } }
    val options = buildList<Pair<String, () -> Unit>> {
        add("Open" to { launch(context, app.pkg) })
        if (i >= 0) {
            add("Remove from the launcher" to { config.removeApp(app.pkg) })
            if (i > 0) add("Move left" to { config.move(i, -1) })
            if (i < config.slots - 1) add("Move right" to { config.move(i, 1) })
            add("Change picture" to onPicture)
            if (hasPicture) add("Use the app's own picture" to onOwnPicture)
        } else {
            add("Add to the launcher" to {
                if (!config.addApp(app.pkg)) Toast.makeText(context, "The launcher is full: remove a tile first", Toast.LENGTH_LONG).show()
            })
            add("Hide from Apps" to { config.hide(app.pkg) })
        }
        add("App info" to { start(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:${app.pkg}"))) })
        add("Uninstall" to { start(Intent(Intent.ACTION_DELETE, Uri.parse("package:${app.pkg}"))) })
    }
    TvMenu(app.label, options, look, onDone)
}

/** Apps to start with, if the TV has them: Jellyfin, Spotify and SmartTube. */
internal val SUGGESTED_APPS = listOf("org.jellyfin.androidtv", "com.spotify.tv.android", "com.teamsmart.videomanager.tv", "com.liskovsoft.smarttubetv.beta", "com.liskovsoft.smarttubetv")

/** An app on the TV, with its banner (or, without one, its icon) ready to draw. */
internal data class TvApp(val pkg: String, val label: String, val banner: ImageBitmap?, val icon: ImageBitmap?)

internal fun installedApps(context: Context): List<TvApp> {
    val pm = context.packageManager
    val seen = linkedMapOf<String, TvApp>()
    for (cat in listOf(Intent.CATEGORY_LEANBACK_LAUNCHER, Intent.CATEGORY_LAUNCHER)) {
        for (ri in pm.queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(cat), 0)) {
            val pkg = ri.activityInfo.packageName
            if (pkg == context.packageName || pkg in seen) continue
            val banner = runCatching { pm.getApplicationBanner(pkg)?.toBitmap(512, 288)?.asImageBitmap() }.getOrNull()
            val icon = if (banner != null) null else runCatching { pm.getApplicationIcon(pkg).toBitmap(192, 192).asImageBitmap() }.getOrNull()
            seen[pkg] = TvApp(pkg, ri.loadLabel(pm).toString(), banner, icon)
        }
    }
    return seen.values.sortedBy { it.label.lowercase() }
}

internal fun launch(context: Context, pkg: String) {
    val pm = context.packageManager
    if (!ScreenGuard.mayOpen(context, pkg, runCatching { pm.getApplicationLabel(pm.getApplicationInfo(pkg, 0)).toString() }.getOrDefault("this app"))) return
    val i = pm.getLeanbackLaunchIntentForPackage(pkg) ?: pm.getLaunchIntentForPackage(pkg) ?: return
    context.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
}

@Composable
internal fun Launcher(api: Api, config: TvConfig, installed: List<TvApp>, serverApps: JSONArray?, look: Look, onMenu: (String) -> Unit) {
    val context = LocalContext.current
    val pictures = objs(serverApps).associate { it.optString("pkg") to it.optLong("image") }
    val apps = launcherApps(config, installed)
    BoxWithConstraints(Modifier.fillMaxWidth()) {
        val gap = 12.dp
        val n = config.slots
        // Tiles are sized for the chosen number, 16:9 like the apps' own banners, and no taller than 100dp.
        val w: Dp = minOf((maxWidth - gap * (n - 1)) / n, 100.dp * 16 / 9)
        if (apps.isEmpty()) {
            Box(Modifier.fillMaxWidth().height(w * 9 / 16), contentAlignment = Alignment.Center) {
                Text("To add apps here, open Apps, press and hold one, and choose Add to the launcher.", color = look.soft, fontSize = 15.sp)
            }
        } else Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(gap, Alignment.CenterHorizontally)) {
            // Centered as a group, however many there are.
            apps.forEach { app ->
                AppTile(api, app, pictures[app.pkg] ?: 0L, w, look, onClick = { launch(context, app.pkg) }, onLongClick = { onMenu(app.pkg) })
            }
        }
    }
}

/** The apps on the launcher, in order (ones since uninstalled are left out). */
internal fun launcherApps(config: TvConfig, installed: List<TvApp>): List<TvApp> =
    (config.apps ?: emptyList()).take(config.slots).filter { it.isNotEmpty() && it !in config.serverHidden }.mapNotNull { p -> installed.find { it.pkg == p } }

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun AppTile(api: Api, app: TvApp?, picture: Long, width: Dp, look: Look, onClick: () -> Unit, onLongClick: () -> Unit) {
    val context = LocalContext.current
    var custom by remember(app?.pkg, picture) { mutableStateOf<ImageBitmap?>(null) }
    LaunchedEffect(app?.pkg, picture) { if (app != null && picture != 0L) custom = loadPicture(context, api, app.pkg, picture) }
    val banner = app?.banner
    val icon = app?.icon
    val shape = RoundedCornerShape(18.dp)
    Box(
        Modifier.width(width).height(width * 9 / 16).tvFocus(look, look.card, 18.dp, grow = 1.08f).clip(shape).tvClickable(onClick, onLongClick),
        contentAlignment = Alignment.Center,
    ) {
        when {
            app == null -> Icon(Icons.Filled.Add, "Add an app", tint = look.soft, modifier = Modifier.size(36.dp))
            custom != null -> Image(custom!!, app.label, Modifier.fillMaxSize(), contentScale = ContentScale.Crop)
            banner != null -> Image(banner, app.label, Modifier.fillMaxSize(), contentScale = ContentScale.Crop)
            icon != null -> Image(icon, app.label, Modifier.fillMaxSize().padding(10.dp), contentScale = ContentScale.Fit)
            else -> Text(app.label, color = look.ink, fontSize = 18.sp, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(8.dp))
        }
    }
}

/** A picture uploaded on the console for an app's tile, kept on the TV until it changes. */
private suspend fun loadPicture(context: Context, api: Api, pkg: String, stamp: Long): ImageBitmap? = withContext(Dispatchers.IO) {
    val dir = File(context.filesDir, "tiles").apply { mkdirs() }
    val file = File(dir, "$pkg-$stamp")
    if (!file.exists()) {
        val bytes = runCatching { api.bytes("/api/display/apps/$pkg/image") }.getOrNull() ?: return@withContext null
        dir.listFiles { f -> f.name.startsWith("$pkg-") }?.forEach { it.delete() }
        file.writeBytes(bytes)
    }
    BitmapFactory.decodeFile(file.path)?.asImageBitmap()
}
