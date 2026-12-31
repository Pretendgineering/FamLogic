package io.github.pretendgineering.famlogic.launcher

import android.content.ActivityNotFoundException
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.SystemClock
import android.provider.Settings
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Apps
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import io.github.pretendgineering.famlogic.*
import java.io.File
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

// The board: the family's day at a glance, and what opens over it.

private fun greeting(now: Long): String = when (Calendar.getInstance().apply { timeInMillis = now }.get(Calendar.HOUR_OF_DAY)) {
    in 5..11 -> "Good morning"
    in 12..16 -> "Good afternoon"
    in 17..21 -> "Good evening"
    else -> "Good night"
}

@Composable
internal fun TvBoard(prefs: Prefs, config: TvConfig) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val api = remember { Api(prefs.serverUrl, prefs.token) }
    var board by remember { mutableStateOf<JSONObject?>(null) }
    var problem by remember { mutableStateOf("") }
    var now by remember { mutableLongStateOf(System.currentTimeMillis()) }
    var dismissed by remember { mutableStateOf(setOf<String>()) }
    // What's open over the board. Kept in a holder the board itself never reads, so opening
    // a view doesn't redraw the board underneath it.
    val nav = remember { BoardNav() }
    suspend fun load() {
        runCatching { api.call("GET", "/api/display/board") }
            .onSuccess { board = it; problem = ""; Clock.style = it.optString("clock") }
            .onFailure { e ->
                problem = "Can't reach FamLogic right now"
                // Signed out by a parent (reset from afar, or removed): wipe this device and start
                // setup again in the same mode, so it can be paired again.
                if (e is UnauthorizedException) {
                    val mode = LauncherDevice.mode(context)
                    LauncherDevice.forgetEverything(context)
                    if (mode != null) LauncherDevice.setMode(context, mode)
                    (context as? android.app.Activity)?.recreate()
                }
            }
    }
    LaunchedEffect(Unit) {
        // What the server can do (its voices, for Assistant's answers).
        runCatching { api.members(0) }.onSuccess { prefs.serverFeatures = it.features }
        // So the console knows this is a TV (and names it "Living room", not someone's phone).
        runCatching { api.sendStatus(BuildConfig.VERSION_NAME, emptyList(), "tv") }
        while (true) { load(); delay(20_000) }
    }
    // Home (with the remote helper) closes whatever is open; a remapped button can ask Assistant.
    LaunchedEffect(TvNav.seq) {
        if (TvNav.open != null) TvSaver.on = false
        when (TvNav.open) {
            "home" -> { nav.view = null; nav.menuFor = null; nav.pickFor = null }
            "steward" -> nav.view = "steward"
        }
        TvNav.open = null
    }
    LaunchedEffect(Unit) { while (true) { now = System.currentTimeMillis(); delay(15_000) } }

    // The TV's apps, kept up to date as apps are installed and removed.
    // (Read off the main thread: loading every app's banner takes a moment.)
    var installed by remember { mutableStateOf(emptyList<TvApp>()) }
    var appsChanged by remember { mutableIntStateOf(0) }
    LaunchedEffect(appsChanged) { installed = withContext(Dispatchers.IO) { installedApps(context) } }
    DisposableEffect(Unit) {
        val receiver = object : BroadcastReceiver() {
            override fun onReceive(c: Context, i: Intent) { appsChanged++ }
        }
        val filter = IntentFilter().apply {
            addAction(Intent.ACTION_PACKAGE_ADDED); addAction(Intent.ACTION_PACKAGE_REMOVED); addAction(Intent.ACTION_PACKAGE_CHANGED); addDataScheme("package")
        }
        ContextCompat.registerReceiver(context, receiver, filter, ContextCompat.RECEIVER_NOT_EXPORTED)
        onDispose { context.unregisterReceiver(receiver) }
    }
    // The first time, the launcher starts with Jellyfin, Spotify and SmartTube if the TV has them.
    LaunchedEffect(installed) {
        if (config.apps == null && installed.isNotEmpty()) SUGGESTED_APPS.filter { p -> installed.any { it.pkg == p } }.take(config.slots).forEachIndexed { i, p -> config.setApp(i, p) }
    }
    // The launcher's apps on the server (FamLogic Launcher): say what's installed (and, once, how
    // this TV already had them), then follow the places a grown-up set: hidden, or the home row.
    LaunchedEffect(installed) {
        if (installed.isEmpty()) return@LaunchedEffect
        val seed = JSONObject()
        launcherApps(config, installed).forEach { seed.put(it.pkg, "home") }
        config.ownHidden.filter { p -> installed.any { it.pkg == p } }.forEach { seed.put(it, "hidden") }
        var body: JSONObject? = JSONObject()
            .put("installed", JSONArray(installed.map { JSONObject().put("pkg", it.pkg).put("label", it.label) }))
            .put("seed", seed)
            .put("modeSeed", LauncherDevice.mode(context)?.id.orEmpty())
        while (true) {
            runCatching {
                val v = if (body != null) api.call("PUT", "/api/launcher/apps", body) else api.call("GET", "/api/launcher/apps")
                body = null
                val places = v.optJSONObject("places") ?: JSONObject()
                val placeOf = { pkg: String -> places.optString(pkg).ifEmpty { v.optString("newApps", "drawer") } }
                val kids = v.optJSONArray("forChildren")
                ScreenGuard.apply(v.optJSONObject("screen"), v.optString("mode") == "kids")
                config.applyMode(v.optString("mode"), (0 until (kids?.length() ?: 0)).map { kids!!.optString(it) })
                // A parent set what this display is (TV, shared display or kids' tablet): follow it.
                val set = LauncherMode.of(v.optString("mode"))
                if (v.optBoolean("modeSet") && set != null && set.display && LauncherDevice.mode(context)?.display == true) LauncherDevice.setMode(context, set)
                config.applyServer(installed.map { it.pkg }.filter { placeOf(it) == "hidden" }.toSet(),
                    installed.map { it.pkg }.filter { placeOf(it) == "home" }.toSet())
                // A parent arranged the home row on the web: follow it (until it changes again).
                if (v.optBoolean("homeSet")) v.optJSONArray("home")?.let { a ->
                    config.applyOrder((0 until a.length()).map { a.optString(it) }.filter { p -> installed.any { it.pkg == p } && placeOf(p) == "home" })
                }
            }
            delay(if (ScreenGuard.active) 60_000L else 5 * 60_000L) // a kids' tablet hears about more time sooner
        }
    }
    // Screen time (a kids' tablet): every 15 seconds count today's time and close what's over;
    // every 5 minutes tell the server, for the parents' report. Bedtime opens the routines.
    LaunchedEffect(installed) {
        var sent = 0L
        var wasBed = false
        while (true) {
            if (ScreenGuard.active) {
                val labels = installed.associate { it.pkg to it.label }
                val minutes = runCatching { ScreenGuard.check(context, labels) }.getOrDefault(emptyMap())
                if (ScreenGuard.bedtime && !wasBed && board?.optJSONObject("routines") != null) nav.view = "routines"
                wasBed = ScreenGuard.bedtime
                if (System.currentTimeMillis() - sent > 5 * 60_000L && ScreenGuard.hasUsageAccess(context)) {
                    sent = System.currentTimeMillis()
                    runCatching {
                        api.call("PUT", "/api/launcher/usage", JSONObject().put("day", java.time.LocalDate.now().toString())
                            .put("minutes", JSONObject(minutes.filterKeys { it in labels }))
                            .put("labels", JSONObject(labels.filterKeys { it in minutes })))
                    }
                }
            }
            delay(15_000L)
        }
    }
    // Tell the server which apps are on the launcher, so the console can give each a picture.
    LaunchedEffect(config.apps, config.slots, installed) {
        val chosen = (config.apps ?: emptyList()).take(config.slots).mapNotNull { p -> installed.find { it.pkg == p } }
        if (chosen.isNotEmpty()) runCatching {
            api.call("PUT", "/api/display/apps", JSONObject().put("apps", JSONArray(chosen.map { JSONObject().put("pkg", it.pkg).put("label", it.label) })))
        }
    }

    val (rise, set) = sunToday(board)
    val dark = darkness(now, rise, set)
    // The sun moves slowly, so the colors change in small steps every 15 seconds (no animation:
    // redrawing the whole board every frame would be wasted work for the TV).
    val bg = lerp(DAY_BG, NIGHT_BG, dark)
    val card = lerp(DAY_CARD, NIGHT_CARD, dark)
    // The text switches between dark and light rather than fading through gray, so it always reads.
    val ink by animateColorAsState(if (dark < .5f) DAY_TEXT else NIGHT_TEXT, tween(4000), label = "ink")
    // The accent: a deep purple on the light daytime board, a soft lavender at night.
    val accent by animateColorAsState(if (dark < .5f) Color(0xFF5B4596) else Color(0xFFB8A9E8), tween(4000), label = "accent")
    val themed = Palette.entries.find { it.id == config.colors }?.board(dark >= .5f)
    val look = if (themed != null) Look(Color(themed[0]), Color(themed[1]), Color(themed[2]), Color(themed[2]).copy(alpha = .65f), Color(themed[3]), Color(themed[4]))
        else Look(bg, card, ink, ink.copy(alpha = .65f), accent, if (dark < .5f) Color.White else Color(0xFF1E1A2E))
    val b = board
    val modules = b?.optJSONArray("modules")?.let { a -> (0 until a.length()).map { a.getString(it) }.toSet() } ?: emptySet()
    // The family's people (not displays), by id.
    val names = objs(b?.optJSONObject("members")?.optJSONArray("members"))
        .filter { it.optString("access") != "display" && it.optString("role") != "dependent" }.associate { it.optString("id") to it.optString("name") }

    Box(Modifier.fillMaxSize().background(bg)) {
        SkyCorner(now, rise, set)
        StewardIdleActs(moonUp(now, rise, set), morning(now, rise), busy = nav.view != null || nav.menuFor != null)
        Row(Modifier.fillMaxSize().padding(start = 40.dp, end = 24.dp, top = 24.dp, bottom = 24.dp)) {
            Column(Modifier.weight(1f).fillMaxHeight()) {
                // A greeting for the time of day, the family and the date, and the time.
                Row(verticalAlignment = Alignment.Bottom) {
                    Column(Modifier.weight(1f)) {
                        // A kids' tablet greets its child (or children) by name.
                        val kidNames = if (config.serverMode == "kids") config.serverKids.mapNotNull { names[it] } else emptyList()
                        Text(greeting(now) + (if (kidNames.isNotEmpty()) ", " + kidNames.joinToString(" and ") else ""), color = ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 30.sp)
                        val family = b?.optString("family").orEmpty().ifEmpty { prefs.familyName }
                        Text(listOf(family, SimpleDateFormat("EEEE, MMMM d", Locale.getDefault()).format(Date(now))).filter { it.isNotEmpty() }.joinToString(" · "),
                            color = look.soft, fontSize = 16.sp)
                    }
                    Text(time(now), color = ink, fontFamily = Serif, fontSize = 42.sp)
                }
                if (problem.isNotEmpty()) Text(problem, color = look.soft, fontSize = 16.sp)
                // Screen time: why an app closed, and a way to ask for more.
                if (ScreenGuard.stopped.isNotEmpty()) Row(Modifier.padding(top = 8.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text(ScreenGuard.stopped, color = ink, fontSize = 18.sp, modifier = Modifier.weight(1f, fill = false))
                    if (!ScreenGuard.bedtime) TvButton("Ask for more time", look) {
                        val pkg = ScreenGuard.stoppedPkg
                        scope.launch {
                            runCatching {
                                api.call("POST", "/api/launcher/ask", JSONObject().put("pkg", pkg)
                                    .put("label", runCatching { context.packageManager.getApplicationLabel(context.packageManager.getApplicationInfo(pkg, 0)).toString() }.getOrDefault("")))
                            }.onSuccess { r -> Toast.makeText(context, if (r.optBoolean("alreadyAsked")) "Already asked. A parent will answer." else "Asked. A parent will answer.", Toast.LENGTH_LONG).show() }
                                .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
                        }
                    }
                    TvButton("OK", look) { ScreenGuard.stopped = "" }
                }
                Spacer(Modifier.height(12.dp))
                // Routines, Chores and the Lists: the family's day at a glance. A kids' tablet shows
                // its child's day in larger type, with what's coming up in place of the lists.
                val kidsHome = config.serverMode == "kids"
                val density = LocalDensity.current
                CompositionLocalProvider(LocalDensity provides if (kidsHome) Density(density.density, density.fontScale * 1.2f) else density) {
                Row(Modifier.fillMaxWidth().weight(1f), horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                    if (b != null && kidsHome) {
                        val routines = b.optJSONObject("routines")
                        val chores = b.optJSONObject("chores")
                        val events = b.optJSONObject("events")
                        if (routines != null) Panel("Routines", look, 1.2f, onOpen = { nav.view = "routines" }) { RoutineLines(routines, b.optJSONArray("routinesLater"), names, look) }
                        if (chores != null) Panel("Chores", look, onOpen = { nav.view = "chores" }) { ChoreLines(chores, names, look) }
                        if (events != null) Panel("Coming up", look, onOpen = { nav.view = "calendar" }) { EventLines(events, look) }
                        val posts = objs(b.optJSONObject("bulletin")?.optJSONArray("posts"))
                        if (posts.isNotEmpty()) Panel("Bulletin Board", look) { BulletinLines(posts, look) }
                        if (routines == null && chores == null && events == null && posts.isEmpty()) Panel("Today", look, onOpen = { nav.view = "feed" }) { FeedLines(b.optJSONObject("feed"), look) }
                    } else if (b != null) {
                        val routines = b.optJSONObject("routines")
                        val chores = b.optJSONObject("chores")
                        val lists = b.optJSONObject("lists")
                        if (routines != null) Panel("Routines", look, 1.35f, onOpen = { nav.view = "routines" }) { RoutineLines(routines, b.optJSONArray("routinesLater"), names, look) }
                        if (chores != null) Panel("Chores", look, onOpen = { nav.view = "chores" }) { ChoreLines(chores, names, look) }
                        if (lists != null) Panel(Access.name("todos"), look, onOpen = { nav.view = "lists" }) { TodosLines(lists, names, look) }
                        if (routines == null && chores == null && lists == null) Panel("Today", look, onOpen = { nav.view = "feed" }) { FeedLines(b.optJSONObject("feed"), look) }
                        val posts = objs(b.optJSONObject("bulletin")?.optJSONArray("posts"))
                        if (posts.isNotEmpty()) Panel("Bulletin Board", look) { BulletinLines(posts, look) }
                    }
                }
                }
                Spacer(Modifier.height(14.dp))
                Launcher(api, config, installed, b?.optJSONArray("apps"), look, onMenu = { nav.menuFor = it })
            }
            Spacer(Modifier.width(20.dp))
            // Buttons down the right side, then the app drawer and Settings; Assistant always
            // has its own round button at the bottom right.
            Column(Modifier.fillMaxHeight().padding(vertical = 6.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                // The buttons share the height: with many switched on they get shorter, then lose their labels.
                BoxWithConstraints(Modifier.weight(1f)) {
                    val shown = SIDE_BUTTONS.filter { (id) -> id in config.side && available(id, modules, b) }
                    val n = shown.size + 2
                    val each = ((maxHeight - 8.dp * (n - 1) - 14.dp) / n).coerceIn(30.dp, 58.dp)
                    val compact = each < 52.dp
                    Column(Modifier.fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterVertically)) {
                        shown.forEach { (id, label, icon) -> SideButton(label, icon, look, each, compact) { nav.view = id } }
                        Spacer(Modifier.height(2.dp))
                        SideButton("Apps", Icons.Filled.Apps, look, each, compact) { nav.pickFor = null; nav.view = "apps" }
                        SideButton("Settings", Icons.Filled.Settings, look, each, compact) { nav.view = "settings" }
                    }
                }
                if (b?.optBoolean("steward") == true) {
                    Spacer(Modifier.height(14.dp))
                    AssistantOrb(look) { nav.view = "steward" }
                }
            }
        }

        BoardViews(nav, prefs, api, config, installed, modules, board, look) { scope.launch { load() } }

        // The screen saver, after the remote has sat unused a while (and nothing is open).
        LaunchedEffect(config.saverMinutes) {
            while (true) {
                delay(5_000)
                val idle = SystemClock.elapsedRealtime() - TvSaver.lastInput
                if (config.saverMinutes > 0 && !TvSaver.on && nav.view == null && nav.menuFor == null && idle > config.saverMinutes * 60_000L) TvSaver.on = true
            }
        }
        if (TvSaver.on) ScreenSaver(config, board, api, names)

        // Family updates: new feed entries pop up (over the screen saver, or the board, as chosen).
        // Only while FamLogic is on screen (not while another app is open over it) and the
        // board or the screen saver is showing; what happened meanwhile doesn't pop up later
        // as if it were new, and nothing older than a few minutes pops up at all.
        val feedNow = objs(board?.optJSONObject("feed")?.optJSONArray("items"))
        var seenUntil by remember { mutableLongStateOf(-1L) }
        val pops = remember { mutableStateListOf<JSONObject>() }
        val lifecycle = LocalLifecycleOwner.current.lifecycle
        val lifeState by lifecycle.currentStateFlow.collectAsState()
        val onScreen = lifeState.isAtLeast(Lifecycle.State.RESUMED)
        LaunchedEffect(board) {
            val latest = feedNow.maxOfOrNull { it.optLong("time") } ?: 0L
            val visible = lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED) && (TvSaver.on || (nav.view == null && nav.menuFor == null))
            val fresh = System.currentTimeMillis() - 5 * 60_000
            if (seenUntil >= 0 && visible) pops += feedNow.filter { it.optLong("time") > seenUntil && it.optLong("time") > fresh }.sortedBy { it.optLong("time") }
            seenUntil = maxOf(seenUntil, latest, System.currentTimeMillis() - 60_000)
        }
        val popsOn = onScreen && if (TvSaver.on) config.popSaver else config.popHome
        LaunchedEffect(popsOn) { if (!popsOn) pops.clear() }
        if (popsOn) FeedPopup(pops, look, TvSaver.on)

        // Quiet time: the whole screen, calm, until it ends.
        val quiet = board?.optJSONObject("quiet")
        if (quiet?.optBoolean("on") == true) QuietScreen(quiet) {
            scope.launch { runCatching { api.call("DELETE", "/api/display/quiet") }; load() }
        }

        // A message from a parent's phone: big, until someone presses OK.
        val msgs = board?.optJSONArray("messages") ?: JSONArray()
        val msg = (0 until msgs.length()).map { msgs.getJSONObject(it) }.firstOrNull { it.optString("id") !in dismissed }
        if (msg != null && quiet?.optBoolean("on") != true) MessageCard(prefs, msg) {
            val id = msg.optString("id")
            dismissed = dismissed + id
            scope.launch { runCatching { api.call("DELETE", "/api/display/messages/$id") } }
        }
    }
}

/** The views that open over the board (map, lists, Assistant, the app drawer, Settings, an app's menu). */
private class BoardNav {
    var view by mutableStateOf<String?>(null) // map, feed, assistant, calendar, meals, apps, settings
    var pickFor by mutableStateOf<Int?>(null) // choosing an app for this empty tile
    var menuFor by mutableStateOf<String?>(null) // an app's long-press menu
    var person by mutableStateOf<String?>(null) // the map zoomed to someone (from the feed)
}

@Composable
private fun BoardViews(nav: BoardNav, prefs: Prefs, api: Api, config: TvConfig, installed: List<TvApp>, modules: Set<String>, board: JSONObject?, look: Look, reload: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val pictures = objs(board?.optJSONArray("apps")).associate { it.optString("pkg") to it.optLong("image") }
    // An app's own picture for its tile, chosen from a file on the TV (a file manager app opens).
    var pictureFor by remember { mutableStateOf<String?>(null) }
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        val pkg = pictureFor
        pictureFor = null
        if (uri != null && pkg != null) scope.launch {
            runCatching { api.putBytes("/api/display/apps/$pkg/image", withContext(Dispatchers.IO) { shrinkPicture(context, uri) }, "image/jpeg") }
                .onSuccess { Toast.makeText(context, "Picture changed", Toast.LENGTH_SHORT).show(); reload() }
                .onFailure { Toast.makeText(context, it.message ?: "Couldn't use that picture", Toast.LENGTH_LONG).show() }
        }
    }
    fun choosePicture(pkg: String) {
        pictureFor = pkg
        try { picker.launch("image/*") } catch (_: ActivityNotFoundException) {
            Toast.makeText(context, "No file manager here: install one (such as FX File Explorer) to choose pictures", Toast.LENGTH_LONG).show()
        }
    }
    when (nav.view) {
        "map" -> MapView(prefs, api, look, nav.person) { nav.view = null; nav.person = null }
        "feed" -> FeedView(board?.optJSONObject("feed"), look, onOpen = { e ->
            when (e.optString("type")) {
                "chore_done", "reward_spent" -> nav.view = "chores"
                else -> if (e.optString("memberId").isNotEmpty() && "thereabouts" in modules) { nav.person = e.optString("memberId"); nav.view = "map" }
            }
        }) { nav.view = null }
        "chores" -> ChoresTv(api, board, look, if (config.serverMode == "kids") config.serverKids else emptyList(), reload) { nav.view = null }
        "routines" -> RoutinesTv(api, board, look, reload) { nav.view = null }
        "lists" -> ListsTv(api, board, look, reload) { nav.view = null }
        "calendar" -> CalendarView(api, look, boardNames(board)) { nav.view = null }
        "meals" -> ListView(Access.name("meals"), look, { nav.view = null }) { MealLines(board?.optJSONObject("meals") ?: JSONObject(), look) }
        "steward" -> AssistantView(prefs, api, look) { nav.view = null; reload() }
        "meetings" -> MeetingsView(api, look, objs(board?.optJSONObject("members")?.optJSONArray("members"))
            .filter { it.optString("access") != "display" && it.optString("role") != "dependent" }) { nav.view = null }
        "apps" -> AppDrawer(installed.filter { it.pkg !in config.hidden && it !in launcherApps(config, installed) }, look, nav.pickFor, onPick = { pkg -> nav.pickFor?.let { config.setApp(it, pkg) }; nav.pickFor = null; nav.view = null }, onMenu = { nav.menuFor = it }) { nav.pickFor = null; nav.view = null }
        "settings" -> if (KidsLock.locked(context)) ParentPinGate(look, "Settings") { ok -> if (ok) KidsLock.open = true else nav.view = null }
            else SettingsView(config, installed, modules, board, look) { KidsLock.open = false; nav.view = null }
    }
    if (nav.menuFor != null && KidsLock.locked(context)) ParentPinGate(look, "This app's menu") { ok -> if (ok) KidsLock.open = true else nav.menuFor = null }
    else nav.menuFor?.let { pkg ->
        installed.find { it.pkg == pkg }?.let { app ->
            AppMenu(app, config, look, hasPicture = (pictures[pkg] ?: 0L) > 0L, onPicture = { choosePicture(pkg) },
                onOwnPicture = { scope.launch { runCatching { api.call("DELETE", "/api/display/apps/$pkg/image") }; reload() } }) { nav.menuFor = null }
        } ?: run { nav.menuFor = null }
    }
    LaunchedEffect(nav.view, nav.menuFor) { if (nav.view != "settings" && nav.menuFor == null) KidsLock.open = false }
}
