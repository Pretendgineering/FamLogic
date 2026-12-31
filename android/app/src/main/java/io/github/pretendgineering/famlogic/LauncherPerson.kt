package io.github.pretendgineering.famlogic

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Canvas
import android.net.Uri
import android.provider.Settings
import android.widget.Toast
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Apps
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items as rows
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.selection.toggleable
import androidx.compose.ui.semantics.Role
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.activity.compose.BackHandler
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * FamLogic Launcher in a person's mode (My phone, My tablet): the phone app's screens are the
 * home screen, with an app drawer of everything installed. What's hidden is kept on this
 * device; an app put on Home is a tile ("app.<package>") in the person's own layout.
 */
object LauncherPerson {
    /** This is FamLogic Launcher, in either edition (the FamLogic app never acts as a home screen). */
    val isLauncherBuild get() = BuildConfig.FLAVOR_app == "launcher"

    fun mode(context: Context): LauncherMode? =
        LauncherMode.of(context.getSharedPreferences("launcher", Context.MODE_PRIVATE).getString("mode", null))

    /** The Launcher running as one person's phone or tablet. */
    fun active(context: Context) = isLauncherBuild && mode(context)?.display == false

    /**
     * Location is shared from phones and tablets with a SIM only. The FamLogic app shares
     * wherever its person allows; the Launcher on a Wi-Fi-only tablet never asks.
     */
    fun mayShareLocation(context: Context) =
        !isLauncherBuild || context.packageManager.hasSystemFeature(PackageManager.FEATURE_TELEPHONY)

    /** On the intent that opens the phone screens from the Launcher's Home: go to Home. */
    const val EXTRA_HOME = "launcher_home"

    /** Whether the app drawer is open (from Home's Apps button). */
    var drawerOpen by mutableStateOf(false)

    // ---- the Launcher and the FamLogic app on one phone

    const val LAUNCHER_PACKAGE = "io.github.pretendgineering.famlogic.tv"
    const val APP_PACKAGE = "io.github.pretendgineering.famlogic"
    const val ACTION_CHANGED = "io.github.pretendgineering.famlogic.LAUNCHER_CHANGED"
    private const val PERMISSION = "io.github.pretendgineering.famlogic.permission.LAUNCHER_STATE"
    private val STATE by lazy { Uri.parse("content://$LAUNCHER_PACKAGE.state/person") }

    @Volatile private var takeoverAt = 0L
    @Volatile private var takeover = false

    fun forgetTakeover() { takeoverAt = 0L }

    /**
     * In the FamLogic app: whether FamLogic Launcher on this phone is the same person's phone
     * or tablet (same server and member). Then it shares location and gets the alerts, and the
     * app doesn't. Asked again at most once a minute (and when the Launcher says it changed).
     */
    fun takenOver(context: Context): Boolean {
        if (isLauncherBuild) return false
        val now = System.currentTimeMillis()
        if (now - takeoverAt < 60_000) return takeover
        val prefs = Prefs(context)
        takeover = prefs.joined && runCatching {
            context.contentResolver.query(STATE, null, null, null, null)?.use { c ->
                c.moveToFirst() &&
                    normalizeServerUrl(c.getString(0).orEmpty()).trimEnd('/') == normalizeServerUrl(prefs.serverUrl).trimEnd('/') &&
                    c.getString(1).orEmpty() == prefs.memberId
            } ?: false
        }.getOrDefault(false)
        takeoverAt = now
        return takeover
    }

    /** In the Launcher: tell the FamLogic app (if it's here) to check again. */
    fun tellApp(context: Context) {
        if (!isLauncherBuild) return
        runCatching { context.sendBroadcast(Intent(ACTION_CHANGED).setPackage(APP_PACKAGE), PERMISSION) }
    }

    /** In the Launcher: whether the FamLogic app is also on this phone. */
    fun appInstalled(context: Context) = isLauncherBuild &&
        runCatching { context.packageManager.getPackageInfo(APP_PACKAGE, 0); true }.getOrDefault(false)

    // ---- tiles

    const val PREFIX = "app."
    fun isAppTile(id: String) = id.startsWith(PREFIX)
    fun pkg(id: String) = id.removePrefix(PREFIX)

    /** App names seen on this device, for tile names (an app not here shows "App"). */
    val labels = mutableStateMapOf<String, String>()

    fun label(id: String): String = labels[pkg(id)] ?: "App"

    // ---- what's installed

    data class App(val pkg: String, val label: String)

    /** Everything that can be opened, by name, without FamLogic Launcher itself. */
    suspend fun installed(context: Context): List<App> = withContext(Dispatchers.IO) {
        val pm = context.packageManager
        val main = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER)
        @Suppress("DEPRECATION")
        pm.queryIntentActivities(main, 0)
            .map { App(it.activityInfo.packageName, it.loadLabel(pm).toString()) }
            .filter { it.pkg != context.packageName }
            .distinctBy { it.pkg }
            .sortedBy { it.label.lowercase() }
            .also { list -> list.forEach { labels[it.pkg] = it.label } }
    }

    fun isInstalled(context: Context, pkg: String) =
        isLauncherBuild && context.packageManager.getLaunchIntentForPackage(pkg) != null

    fun icon(context: Context, pkg: String, px: Int): ImageBitmap? = runCatching {
        val d = context.packageManager.getApplicationIcon(pkg)
        val b = Bitmap.createBitmap(px, px, Bitmap.Config.ARGB_8888)
        d.setBounds(0, 0, px, px)
        d.draw(Canvas(b))
        b.asImageBitmap()
    }.getOrNull()

    fun open(context: Context, pkg: String) {
        val i = context.packageManager.getLaunchIntentForPackage(pkg)
        if (i == null) { Toast.makeText(context, "That app isn't on this device.", Toast.LENGTH_SHORT).show(); return }
        try { context.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) } catch (_: ActivityNotFoundException) {
            Toast.makeText(context, "That app couldn't be opened.", Toast.LENGTH_SHORT).show()
        }
    }

    fun info(context: Context, pkg: String) {
        runCatching { context.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:$pkg")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
    }

    fun uninstall(context: Context, pkg: String) {
        @Suppress("DEPRECATION")
        runCatching { context.startActivity(Intent(Intent.ACTION_UNINSTALL_PACKAGE, Uri.parse("package:$pkg")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
    }

    // ---- hidden apps (this device only)

    private fun sp(context: Context) = context.getSharedPreferences("launcher_person", Context.MODE_PRIVATE)
    fun hidden(context: Context): Set<String> = sp(context).getStringSet("hidden", emptySet()).orEmpty()
    fun setHidden(context: Context, pkg: String, hide: Boolean) {
        val now = hidden(context).toMutableSet().apply { if (hide) add(pkg) else remove(pkg) }
        sp(context).edit().putStringSet("hidden", now).apply()
    }
}

/** Home's Apps button (Launcher, person modes only). */
@Composable
fun AppsButton(modifier: Modifier = Modifier) {
    IconButton(onClick = { LauncherPerson.drawerOpen = true }, modifier = modifier) {
        Icon(Icons.Filled.Apps, contentDescription = "Apps")
    }
}

/**
 * The app drawer: every app by name, a search box, and what's hidden at the end. Tap opens;
 * hold (or the screen reader's actions) for Add to Home, Hide, App info and Uninstall.
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun AppDrawer(onAddToHome: (String) -> Unit, onClose: () -> Unit) {
    val context = LocalContext.current
    var apps by remember { mutableStateOf<List<LauncherPerson.App>?>(null) }
    var hidden by remember { mutableStateOf(LauncherPerson.hidden(context)) }
    var query by remember { mutableStateOf("") }
    var showHidden by remember { mutableStateOf(false) }
    var refresh by remember { mutableStateOf(0) }
    LaunchedEffect(refresh) { apps = LauncherPerson.installed(context) }
    BackHandler(onBack = onClose)
    Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.surface) {
        Column(Modifier.fillMaxSize().padding(horizontal = 12.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                IconButton(onClick = onClose) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back to Home") }
                Text("Apps", style = MaterialTheme.typography.titleLarge, modifier = Modifier.weight(1f))
            }
            OutlinedTextField(query, { query = it }, Modifier.fillMaxWidth(), singleLine = true, placeholder = { Text("Search apps") })
            Spacer(Modifier.height(8.dp))
            val list = apps
            if (list == null) {
                Text("Loading…", color = MaterialTheme.colorScheme.onSurfaceVariant)
                return@Column
            }
            val q = query.trim().lowercase()
            val match = list.filter { q.isEmpty() || it.label.lowercase().contains(q) }
            val shown = match.filter { it.pkg !in hidden }
            val tucked = match.filter { it.pkg in hidden }
            LazyVerticalGrid(GridCells.Adaptive(88.dp), Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                items(shown, key = { it.pkg }) { a ->
                    AppCell(a, hidden = false, onAddToHome = { onAddToHome(a.pkg); onClose() },
                        onHide = { LauncherPerson.setHidden(context, a.pkg, true); hidden = LauncherPerson.hidden(context) },
                        onUninstalled = { refresh++ })
                }
                if (tucked.isNotEmpty()) {
                    item(span = { GridItemSpan(maxLineSpan) }) {
                        TextButton(onClick = { showHidden = !showHidden }) {
                            Text(if (showHidden) "Hidden apps (${tucked.size}) ▴" else "Hidden apps (${tucked.size}) ▾")
                        }
                    }
                    if (showHidden) items(tucked, key = { "h:" + it.pkg }) { a ->
                        AppCell(a, hidden = true, onAddToHome = { onAddToHome(a.pkg); onClose() },
                            onHide = { LauncherPerson.setHidden(context, a.pkg, false); hidden = LauncherPerson.hidden(context) },
                            onUninstalled = { refresh++ })
                    }
                }
                if (shown.isEmpty() && tucked.isEmpty()) item(span = { GridItemSpan(maxLineSpan) }) {
                    Text(if (q.isEmpty()) "No apps to show." else "No app called \"${query.trim()}\".", color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun AppCell(a: LauncherPerson.App, hidden: Boolean, onAddToHome: () -> Unit, onHide: () -> Unit, onUninstalled: () -> Unit) {
    val context = LocalContext.current
    var menu by remember { mutableStateOf(false) }
    val density = androidx.compose.ui.platform.LocalDensity.current
    val icon = remember(a.pkg) { with(density) { LauncherPerson.icon(context, a.pkg, 48.dp.roundToPx()) } }
    val hideLabel = if (hidden) "Show in Apps" else "Hide"
    Box {
        Column(
            Modifier.fillMaxWidth()
                .combinedClickable(onClick = { LauncherPerson.open(context, a.pkg) }, onLongClick = { menu = true }, onLongClickLabel = "More for ${a.label}")
                .semantics {
                    customActions = listOf(
                        CustomAccessibilityAction("Add to Home") { onAddToHome(); true },
                        CustomAccessibilityAction(hideLabel) { onHide(); true },
                    )
                }
                .padding(vertical = 8.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            if (icon != null) Image(icon, contentDescription = null, Modifier.size(48.dp))
            else Box(Modifier.size(48.dp))
            Spacer(Modifier.height(4.dp))
            Text(a.label, style = MaterialTheme.typography.bodySmall, maxLines = 2, overflow = TextOverflow.Ellipsis, textAlign = TextAlign.Center)
        }
        DropdownMenu(menu, { menu = false }) {
            DropdownMenuItem({ Text("Add to Home") }, onClick = { menu = false; onAddToHome() })
            DropdownMenuItem({ Text(hideLabel) }, onClick = { menu = false; onHide() })
            DropdownMenuItem({ Text("App info") }, onClick = { menu = false; LauncherPerson.info(context, a.pkg) })
            DropdownMenuItem({ Text("Uninstall") }, onClick = { menu = false; LauncherPerson.uninstall(context, a.pkg); onUninstalled() })
        }
    }
}

/**
 * An app on Home: its icon and name. On a device without it (or in the FamLogic app, which
 * can't open other apps) it says so rather than vanishing, so the layout keeps it.
 */
@Composable
fun AppTile(id: String, height: Dp, wide: Int, big: Boolean) {
    val context = LocalContext.current
    val pkg = LauncherPerson.pkg(id)
    val here = remember(pkg) { LauncherPerson.isInstalled(context, pkg) }
    val density = androidx.compose.ui.platform.LocalDensity.current
    val size = if (big) 56.dp else 44.dp
    val icon = remember(pkg, here) { if (here) with(density) { LauncherPerson.icon(context, pkg, size.roundToPx()) } else null }
    if (here && LauncherPerson.labels[pkg] == null) LaunchedEffect(pkg) {
        runCatching { context.packageManager.getApplicationLabel(context.packageManager.getApplicationInfo(pkg, 0)).toString() }.getOrNull()?.let { LauncherPerson.labels[pkg] = it }
    }
    val name = LauncherPerson.label(id)
    Surface(
        onClick = { if (here) LauncherPerson.open(context, pkg) else Toast.makeText(context, if (LauncherPerson.isLauncherBuild) "$name isn't on this device." else "Apps open from FamLogic Launcher.", Toast.LENGTH_SHORT).show() },
        modifier = Modifier.fillMaxWidth().height(height),
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surfaceVariant,
    ) {
        val content: @Composable () -> Unit = {
            if (icon != null) Image(icon, contentDescription = null, Modifier.size(size))
            else Icon(Icons.Filled.Apps, contentDescription = null, Modifier.size(size), tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (wide >= 2 && height < 120.dp) Row(Modifier.fillMaxSize().padding(horizontal = 12.dp), verticalAlignment = Alignment.CenterVertically) {
            content(); Spacer(Modifier.width(10.dp))
            Text(if (here) name else "$name (not here)", style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
        } else Column(Modifier.fillMaxSize().padding(6.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center) {
            content(); Spacer(Modifier.height(4.dp))
            Text(if (here) name else "$name (not here)", style = MaterialTheme.typography.bodySmall, maxLines = 2, overflow = TextOverflow.Ellipsis, textAlign = TextAlign.Center)
        }
    }
}

/**
 * Setting up an app folder as it's placed (or from its Edit button): a name and the apps in it,
 * from what's installed and not hidden on this device.
 */
@Composable
fun FolderTileSetup(current: String?, onSave: (String) -> Unit, onCancel: () -> Unit) {
    val context = LocalContext.current
    val was = current?.let { TileSetup.folder(it) }
    var name by remember { mutableStateOf(was?.first.orEmpty()) }
    var picked by remember { mutableStateOf(was?.second.orEmpty().toSet()) }
    var apps by remember { mutableStateOf<List<LauncherPerson.App>?>(null) }
    LaunchedEffect(Unit) {
        val hidden = LauncherPerson.hidden(context)
        apps = LauncherPerson.installed(context).filter { it.pkg !in hidden }
    }
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text("App folder") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(name, { name = it.take(30) }, label = { Text("Name (\"Games\")") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                Text("${picked.size} chosen", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                val list = apps
                if (list == null) Text("Finding apps…")
                else if (list.isEmpty()) Text("No apps to add.")
                else LazyColumn(Modifier.fillMaxWidth().heightIn(max = 360.dp)) {
                    rows(list, key = { it.pkg }) { a ->
                        val on = a.pkg in picked
                        Row(
                            Modifier.fillMaxWidth().toggleable(on, role = Role.Checkbox) { picked = if (it) picked + a.pkg else picked - a.pkg }.padding(vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Checkbox(on, onCheckedChange = null)
                            Spacer(Modifier.width(8.dp))
                            Text(a.label, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(enabled = name.isNotBlank() && picked.isNotEmpty(), onClick = {
                // Kept in the drawer's order, so the folder reads the same everywhere.
                val order = apps.orEmpty().map { it.pkg }
                onSave(TileSetup.folderId(name, picked.sortedBy { order.indexOf(it).let { i -> if (i < 0) Int.MAX_VALUE else i } }))
            }) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = onCancel) { Text("Cancel") } },
    )
}

/**
 * An app folder on Home: its name and the first few app icons; tap opens it to choose an app.
 * Apps no longer on the device, or hidden since, are left out (and say so if that's all of them).
 */
@Composable
fun FolderTile(name: String, pkgs: List<String>, height: Dp, wide: Int, big: Boolean) {
    val context = LocalContext.current
    var open by remember { mutableStateOf(false) }
    val hidden = remember(open) { LauncherPerson.hidden(context) }
    val here = remember(pkgs, hidden) { pkgs.filter { it !in hidden && LauncherPerson.isInstalled(context, it) } }
    val density = androidx.compose.ui.platform.LocalDensity.current
    val small = if (big) 28.dp else 22.dp
    val title = name.ifBlank { "Folder" }
    Surface(
        onClick = {
            if (!LauncherPerson.isLauncherBuild) Toast.makeText(context, "Apps open from FamLogic Launcher.", Toast.LENGTH_SHORT).show()
            else open = true
        },
        modifier = Modifier.fillMaxWidth().height(height).semantics { contentDescription = "$title folder, ${here.size} apps" },
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surfaceVariant,
    ) {
        val icons: @Composable () -> Unit = {
            if (here.isEmpty()) Icon(Icons.Filled.Folder, contentDescription = null, Modifier.size(small * 2), tint = MaterialTheme.colorScheme.onSurfaceVariant)
            else Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                here.take(if (wide >= 2) 4 else 2).forEach { pkg ->
                    val bmp = remember(pkg) { with(density) { LauncherPerson.icon(context, pkg, small.roundToPx()) } }
                    if (bmp != null) Image(bmp, contentDescription = null, Modifier.size(small))
                    else Icon(Icons.Filled.Apps, contentDescription = null, Modifier.size(small))
                }
            }
        }
        Column(Modifier.fillMaxSize().padding(8.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center) {
            icons(); Spacer(Modifier.height(4.dp))
            Text(title, style = if (big) MaterialTheme.typography.titleSmall else MaterialTheme.typography.bodySmall, maxLines = 1, overflow = TextOverflow.Ellipsis, textAlign = TextAlign.Center)
        }
    }
    if (open) AlertDialog(
        onDismissRequest = { open = false },
        title = { Text(title) },
        text = {
            if (here.isEmpty()) Text(if (pkgs.isEmpty()) "No apps in this folder yet. Arrange Home and press Edit to add some." else "None of this folder's apps are on this device now.")
            else LazyVerticalGrid(GridCells.Adaptive(88.dp), Modifier.heightIn(max = 420.dp)) {
                items(here, key = { it }) { pkg ->
                    val bmp = remember(pkg) { with(density) { LauncherPerson.icon(context, pkg, 44.dp.roundToPx()) } }
                    Column(
                        Modifier.padding(6.dp).clickable(onClickLabel = "Open") { open = false; LauncherPerson.open(context, pkg) },
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        if (bmp != null) Image(bmp, contentDescription = null, Modifier.size(44.dp)) else Icon(Icons.Filled.Apps, contentDescription = null, Modifier.size(44.dp))
                        Text(LauncherPerson.labels[pkg] ?: runCatching { context.packageManager.getApplicationLabel(context.packageManager.getApplicationInfo(pkg, 0)).toString() }.getOrDefault("App"),
                            style = MaterialTheme.typography.bodySmall, maxLines = 2, overflow = TextOverflow.Ellipsis, textAlign = TextAlign.Center)
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = { open = false }) { Text("Close") } },
    )
}
