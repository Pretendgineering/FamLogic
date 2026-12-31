package io.github.pretendgineering.famlogic

import androidx.compose.ui.window.Popup
import androidx.compose.ui.window.PopupPositionProvider
import androidx.compose.ui.window.PopupProperties
import androidx.compose.ui.unit.IntRect
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.ui.zIndex
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.material.icons.filled.Check
import androidx.compose.runtime.collectAsState
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import android.annotation.SuppressLint
import android.content.ActivityNotFoundException
import android.os.SystemClock
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.offset
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.withFrameMillis
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.animation.core.animateFloat
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.unit.IntOffset
import androidx.compose.foundation.gestures.BringIntoViewSpec
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.material.icons.filled.Groups
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.grid.itemsIndexed
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import android.view.KeyEvent
import androidx.compose.ui.composed
import androidx.compose.ui.input.key.onPreviewKeyEvent
import android.content.BroadcastReceiver
import android.content.IntentFilter
import android.media.MediaPlayer
import android.net.Uri
import android.provider.Settings
import android.widget.Toast
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.MutableTransitionState
import androidx.compose.animation.fadeIn
import androidx.compose.animation.slideInVertically
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.Accessibility
import androidx.compose.material.icons.filled.Apps
import androidx.compose.material.icons.filled.Settings
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density
import androidx.core.content.ContextCompat
import android.content.Context
import android.content.Intent
import android.graphics.BitmapFactory
import android.os.Bundle
import android.speech.RecognizerIntent
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.animateScrollBy
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.DateRange
import androidx.compose.material.icons.filled.DynamicFeed
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.NightsStay
import androidx.compose.material.icons.filled.Restaurant
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.layout
import androidx.compose.ui.unit.offset
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.core.graphics.drawable.toBitmap
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.text.font.FontStyle
import kotlin.random.Random
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.text.DateFormat
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale

/**
 * Family display on the TV: one dashboard for the family's day, read from across the
 * room. Routines, Chores and the Lists fill the screen; buttons down the right
 * open the map, the feed, the calendar, meals and Assistant (by the remote's
 * microphone); the launcher along the bottom starts the TV's apps. The look
 * follows the sun. Parents can start quiet time and send a message from their phones.
 */
class TvActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        ThemeState.load(this)
        Clock.learn(this)
        takeOpen(intent)
        if (LauncherPerson.active(this)) requestedOrientation = android.content.pm.ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
        setContent { FamLogicTheme { TvApp() } }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        takeOpen(intent)
        // My phone or My tablet: the Home button goes to the phone screens' Home.
        if (LauncherPerson.active(this)) toPersonHome(this, home = true)
    }

    override fun onResume() {
        super.onResume()
        // Back here with the phone screens closed (or after setup picked a person's mode): open them.
        if (LauncherPerson.active(this)) toPersonHome(this, home = false)
    }

    /** The remote helper (or Home) asking for the board, or for Assistant. */
    private fun takeOpen(i: Intent?) { i?.getStringExtra("open")?.let { TvNav.request(it) } }

    /**
     * Every button press: the TV isn't idle. While the screen saver is up, the first press
     * only wakes it; holding OK asks Assistant straight away.
     */
    // (Overriding Activity.dispatchKeyEvent is ordinary API; lint flags ComponentActivity's copy as restricted.)
    @SuppressLint("RestrictedApi")
    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        TvSaver.touch()
        val ok = event.keyCode == KeyEvent.KEYCODE_DPAD_CENTER || event.keyCode == KeyEvent.KEYCODE_ENTER || event.keyCode == KeyEvent.KEYCODE_NUMPAD_ENTER
        // After holding OK on the screen saver, the rest of that hold (its repeats and the
        // let-go) belongs to it: none of it reaches the board or an app behind.
        if (TvSaver.swallow) {
            if (!ok || event.action == KeyEvent.ACTION_UP) TvSaver.swallow = false
            if (ok) return true
        }
        if (TvSaver.on) {
            if (ok && event.action == KeyEvent.ACTION_DOWN && event.repeatCount >= 1) { TvSaver.on = false; TvSaver.swallow = true; TvNav.request("steward"); return true }
            if (event.action == KeyEvent.ACTION_UP) TvSaver.on = false
            return true
        }
        return super.dispatchKeyEvent(event)
    }
}

@Composable
private fun TvApp() {
    val context = LocalContext.current
    val prefs = remember { Prefs(context) }
    val config = remember { TvConfig(context) }
    var joined by remember { mutableStateOf(prefs.joined) }
    // FamLogic Launcher: first it asks what this device is for (suggesting from the device), then joins the family.
    var mode by remember { mutableStateOf(LauncherDevice.mode(context)) }
    CompositionLocalProvider(LocalTvEdges provides config.edges) {
        TvScale(config.edges) {
            val m = mode
            when {
                m == null -> ModePicker {
                    LauncherDevice.setMode(context, it); mode = it
                    if (!it.display) (context as? android.app.Activity)?.let { a ->
                        a.requestedOrientation = android.content.pm.ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
                        toPersonHome(a, home = true)
                    }
                }
                // My phone, My tablet: the phone app's screens are the home screen (they join the family themselves).
                !m.display -> Box(Modifier.fillMaxSize().background(Color(0xFF1E1B2C)))
                !joined -> TvSetup(prefs, m, onChangeMode = { mode = null; context.getSharedPreferences("launcher", Context.MODE_PRIVATE).edit().clear().apply() }) { joined = true }
                else -> TvBoard(prefs, config)
            }
        }
    }
}

/**
 * My phone or My tablet: the phone app's own screens (Home, the modules, Settings, joining the
 * family as a person) act as this device's home screen, with the app drawer on Home.
 */
private fun toPersonHome(activity: android.app.Activity, home: Boolean) {
    val i = Intent(activity, MainActivity::class.java)
        .putExtra(LauncherPerson.EXTRA_HOME, home)
        .addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT or Intent.FLAG_ACTIVITY_NO_ANIMATION)
    activity.startActivity(i)
    @Suppress("DEPRECATION") activity.overridePendingTransition(0, 0)
}

// ---- first start: what is this device for?

@Composable
private fun ModePicker(onPick: (LauncherMode) -> Unit) {
    val context = LocalContext.current
    val suggested = remember { LauncherDevice.suggest(context) }
    val tablet = remember { LauncherDevice.isTablet(context) }
    val first = remember { FocusRequester() }
    val look = QUIET_LOOK
    Box(Modifier.fillMaxSize().background(Color(0xFF1E1B2C)), contentAlignment = Alignment.Center) {
        Column(Modifier.widthIn(max = 720.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Text("FamLogic Launcher", color = Color(0xFFCFC8E6), fontSize = 18.sp)
            Text(if (tablet) "Whose tablet is this?" else "What is this device for?", color = Color.White, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 36.sp)
            Text("You can change this later in Settings. Changing it starts setup again.", color = Color(0xFFCFC8E6), fontSize = 16.sp)
            Spacer(Modifier.height(4.dp))
            LauncherMode.offered(suggested).forEachIndexed { i, m ->
                val sub = when {
                    !m.ready -> m.blurb + " Still being built."
                    m == suggested -> "Suggested for this device. " + m.blurb
                    else -> m.blurb
                }
                OpenRow(m.title, sub, look, enabled = m.ready, modifier = if (i == 0) Modifier.focusRequester(first) else Modifier) { onPick(m) }
            }
        }
    }
    FocusWhenReady(first, "modes")
}

// ---- fitting the TV: everything is drawn on a 1024 × 576 board, stretched to fill the screen

/** How far in from the screen's edges to draw (percent), for TVs that cut the edges off. */
private val LocalTvEdges = compositionLocalOf { 0 }

/**
 * Draws [content] as if the screen were 1024 × 576 dp, stretched (or shrunk) to fill it
 * whatever the TV's resolution or display-size setting, and [edges] percent in from each side.
 */
@Composable
private fun TvScale(edges: Int, content: @Composable () -> Unit) {
    BoxWithConstraints(Modifier.fillMaxSize().background(Color.Black)) {
        Box(Modifier.fillMaxSize().padding(horizontal = maxWidth * (edges / 100f), vertical = maxHeight * (edges / 100f))) {
            BoxWithConstraints(Modifier.fillMaxSize()) {
                val scale = minOf(constraints.maxWidth / 1024f, constraints.maxHeight / 576f)
                CompositionLocalProvider(LocalDensity provides Density(scale, 1f)) { content() }
            }
        }
    }
}

// ---- setup: the server's address and a display code (made in the web console: Devices → Pair a family display)

@Composable
private fun TvSetup(prefs: Prefs, mode: LauncherMode, onChangeMode: () -> Unit, onDone: () -> Unit) {
    val scope = rememberCoroutineScope()
    var server by remember { mutableStateOf(prefs.serverUrl) }
    var code by remember { mutableStateOf("") }
    var error by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    Box(Modifier.fillMaxSize().background(Color(0xFF1E1B2C)), contentAlignment = Alignment.Center) {
        Column(Modifier.widthIn(max = 640.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
            Text(if (mode == LauncherMode.Tv) "FamLogic on the TV" else "FamLogic on this display", color = Color.White, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 40.sp)
            Text("In the FamLogic web console, open Devices → Pair a family display, then type the server's address and the code it shows.", color = Color(0xFFCFC8E6), fontSize = 20.sp)
            OutlinedTextField(server, { server = it.trim() }, label = { Text("Server address") }, singleLine = true, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(code, { code = it.trim().uppercase() }, label = { Text("Display code") }, singleLine = true, modifier = Modifier.fillMaxWidth())
            if (error.isNotEmpty()) Text(error, color = Color(0xFFFF8A8A), fontSize = 18.sp)
            TvButton(if (busy) "Connecting…" else "Connect", QUIET_LOOK, enabled = !busy && server.isNotEmpty() && code.isNotEmpty(), onClick = {
                busy = true; error = ""
                scope.launch {
                    try {
                        val url = findServer(server)
                        val res = Api(url).join(code, "", "", "")
                        prefs.serverUrl = url
                        prefs.token = res.token
                        prefs.memberId = res.member.id
                        prefs.role = res.member.role
                        prefs.access = res.member.access
                        prefs.deviceMode = "display"
                        prefs.familyName = res.server.name
                        onDone()
                    } catch (e: Exception) {
                        error = e.message ?: "Couldn't connect"
                    }
                    busy = false
                }
            })
            TvButton("Choose a different mode (${mode.title})", QUIET_LOOK, onClick = onChangeMode)
        }
    }
}

// ---- how this TV is set up (kept on the TV)

private class TvConfig(context: Context) {
    private val sp = context.getSharedPreferences("tv", Context.MODE_PRIVATE)
    /** How many tiles the launcher shows (1 to 6). */
    var slots by mutableIntStateOf(sp.getInt("slots", 4).coerceIn(1, 6))
        private set
    /** The app on each tile, in order ("" for an empty tile); null until first set. */
    var apps by mutableStateOf(sp.getString("apps", null)?.split(","))
        private set
    /** The buttons down the right side. */
    var side by mutableStateOf(sp.getString("side", null)?.split(",")?.filter { it.isNotBlank() && it != "steward" } ?: DEFAULT_SIDE)
        private set
    /** How far in from the screen's edges to draw (0 to 10 percent). */
    var edges by mutableIntStateOf(sp.getInt("edges", 0).coerceIn(0, 10))
        private set

    /** The screen saver: minutes idle before it starts (0 = never), what it shows, and its theme. */
    var saverMinutes by mutableIntStateOf(sp.getInt("saverMinutes", 10))
        private set
    var saverKind by mutableStateOf(sp.getString("saverKind", "clock") ?: "clock")
        private set
    var saverTheme by mutableStateOf(sp.getString("saverTheme", "seasonal") ?: "seasonal")
        private set
    /** Family updates (the feed) popping up over the screen saver, and over the home screen. */
    var popSaver by mutableStateOf(sp.getBoolean("popSaver", true))
        private set
    var popHome by mutableStateOf(sp.getBoolean("popHome", false))
        private set

    fun setSaver(minutes: Int = saverMinutes, kind: String = saverKind, theme: String = saverTheme) {
        saverMinutes = minutes; saverKind = kind; saverTheme = theme
        sp.edit().putInt("saverMinutes", minutes).putString("saverKind", kind).putString("saverTheme", theme).apply()
    }
    fun setPops(saver: Boolean = popSaver, home: Boolean = popHome) {
        popSaver = saver; popHome = home
        sp.edit().putBoolean("popSaver", saver).putBoolean("popHome", home).apply()
    }

    /** Apps hidden from the app drawer here (shown again from Settings). */
    var ownHidden by mutableStateOf(sp.getString("hidden", "").orEmpty().split(",").filter { it.isNotBlank() }.toSet())
        private set
    /** Apps a grown-up hid for this display (web console, or with the parent PIN): kept here too, for when the server can't be reached. */
    var serverHidden by mutableStateOf(sp.getString("serverHidden", "").orEmpty().split(",").filter { it.isNotBlank() }.toSet())
        private set
    /** Hidden either way: from the drawer and the launcher row. */
    val hidden: Set<String> get() = ownHidden + serverHidden

    fun hide(pkg: String) { ownHidden = ownHidden + pkg; sp.edit().putString("hidden", ownHidden.joinToString(",")).apply() }
    fun unhide(pkg: String) { ownHidden = ownHidden - pkg; sp.edit().putString("hidden", ownHidden.joinToString(",")).apply() }

    /**
     * Applies the places a grown-up set on the server: [hiddenNow] are kept off this display;
     * an app newly put on the home row is added to the launcher (once: taking it off here sticks
     * until a grown-up sets it again).
     */
    /** What the server says this display is (tv, display or kids) and, for a kids' tablet, whose. */
    var serverMode by mutableStateOf(sp.getString("serverMode", "").orEmpty())
        private set
    var serverKids by mutableStateOf(sp.getString("serverKids", "").orEmpty().split(",").filter { it.isNotBlank() })
        private set
    fun applyMode(mode: String, kids: List<String>) {
        serverMode = mode
        serverKids = kids
        sp.edit().putString("serverMode", mode).putString("serverKids", kids.joinToString(",")).apply()
    }
    fun applyServer(hiddenNow: Set<String>, homeNow: Set<String>) {
        serverHidden = hiddenNow
        val before = sp.getString("serverHome", null)?.split(",")?.filter { it.isNotBlank() }?.toSet()
        if (before != null) (homeNow - before).filter { it !in hiddenNow && it !in (apps ?: emptyList()) }.forEach { addApp(it) }
        sp.edit().putString("serverHidden", hiddenNow.joinToString(",")).putString("serverHome", homeNow.joinToString(",")).apply()
    }
    /** The home row's order as a parent arranged it on the web: applied once each time it changes. */
    fun applyOrder(order: List<String>) {
        val key = order.joinToString(",")
        if (sp.getString("serverOrder", null) == key) return
        sp.edit().putString("serverOrder", key).apply()
        if (order.isEmpty()) return
        if (slots < order.size) changeSlots(order.size)
        save(order.take(6))
    }
    fun changeEdges(n: Int) { edges = n.coerceIn(0, 10); sp.edit().putInt("edges", edges).apply() }
    /** The board's colors: "sun" (they follow the day, the usual) or one of the app's themes. */
    var colors by mutableStateOf(sp.getString("colors", "sun").orEmpty())
        private set
    fun changeColors(id: String) { colors = id; sp.edit().putString("colors", id).apply() }
    private fun save(list: List<String>) { apps = list; sp.edit().putString("apps", list.joinToString(",")).apply() }
    private fun shown() = (apps ?: emptyList()).take(slots).toMutableList().also { while (it.size < slots) it += "" }

    /** Puts an app on the first empty tile, or a new tile; false if all 6 are taken. */
    fun addApp(pkg: String): Boolean {
        val list = shown()
        val free = list.indexOfFirst { it.isEmpty() }
        when {
            free >= 0 -> list[free] = pkg
            slots < 6 -> { changeSlots(slots + 1); list += pkg }
            else -> return false
        }
        save(list)
        return true
    }
    fun removeApp(pkg: String) = save((apps ?: emptyList()).filter { it != pkg })
    /** Moves the tile at [i] one place left (-1) or right (+1). */
    fun move(i: Int, by: Int) {
        val list = shown()
        val j = i + by
        if (i !in list.indices || j !in list.indices) return
        list[i] = list[j].also { list[j] = list[i] }
        save(list)
    }

    fun changeSlots(n: Int) { slots = n.coerceIn(1, 6); sp.edit().putInt("slots", slots).apply() }
    fun setApp(i: Int, pkg: String) {
        val list = (apps ?: emptyList()).toMutableList()
        while (list.size <= i) list += ""
        list[i] = pkg
        save(list)
    }
    fun toggleSide(id: String) {
        side = if (id in side) side - id else SIDE_BUTTONS.map { it.first }.filter { it in side || it == id }
        sp.edit().putString("side", side.joinToString(",")).apply()
    }
}

private val DEFAULT_SIDE = listOf("map", "feed", "calendar")

/** Every Quick Access Module (the buttons down the right side): id, name, icon. Names follow the
 *  family's choice of module names (Map, Calendar…) or plain ones (Map, Calendar…). */
private val SIDE_BUTTONS: List<Triple<String, String, ImageVector>>
    get() = listOf(
        Triple("map", Access.name("map"), Icons.Filled.LocationOn),
        Triple("feed", "Feed", Icons.Filled.DynamicFeed),
        Triple("calendar", Access.name("calendar"), Icons.Filled.DateRange),
        Triple("meals", Access.name("meals"), Icons.Filled.Restaurant),
        Triple("meetings", Access.name("meetings"), Icons.Filled.Groups),
    )

/** What each Quick Access Module opens, for Settings. */
private val SIDE_BLURBS = mapOf(
    "map" to "Where everyone is, on a map; choose someone to zoom to them.",
    "feed" to "Today so far: arrivals, check-ins, chores done.",
    "calendar" to "What's coming up: the list, 3 days, the week or the month.",
    "meals" to "This week's meals.",
    "meetings" to "Family meetings to click through together.",
)

// ---- the dashboard

/** How dark the board is (0 light, 1 dark) at [now], from the day's sunrise and sunset. */
private fun darkness(now: Long, sunrise: Long, sunset: Long): Float {
    val m = 60_000L
    fun ramp(from: Long, to: Long) = ((now - from).toFloat() / (to - from)).coerceIn(0f, 1f)
    return when {
        now < sunrise - 30 * m -> 1f
        now < sunrise + 90 * m -> 1f - ramp(sunrise - 30 * m, sunrise + 90 * m) // dawn: dark to light
        now < sunset - 120 * m -> 0f
        else -> ramp(sunset - 120 * m, sunset + 60 * m) // evening: light to dark
    }
}

/** Today's sunrise and sunset from the board, or 07:00 and 19:00 if the home's place isn't known. */
private fun sunToday(board: JSONObject?): Pair<Long, Long> {
    val sun = board?.optJSONObject("sun")
    if (sun != null && sun.has("sunrise")) return sun.optLong("sunrise") to sun.optLong("sunset")
    val c = Calendar.getInstance().apply { set(Calendar.MINUTE, 0); set(Calendar.SECOND, 0) }
    c.set(Calendar.HOUR_OF_DAY, 7); val rise = c.timeInMillis
    c.set(Calendar.HOUR_OF_DAY, 19)
    return rise to c.timeInMillis
}

/*
 * The sky in the bottom-left corner. A quarter sun creeps in from the corner from
 * sunrise, is furthest in when the sun is highest, and is gone at sunset. The moon
 * starts coming in soon after sunset, quickly, is furthest in around 11 at night (so
 * it's there in the evening, when people are watching), then slowly sinks until it's
 * gone at sunrise; a few stars come out with it. Each one's light spreads across the
 * board as it rises: pale yellow by day, silver by night. It moves so slowly you only
 * notice it hours apart; the sun's rays turn gently and the stars twinkle.
 */
private fun skyRise(now: Long, from: Long, to: Long): Float {
    if (to <= from || now <= from || now >= to) return 0f
    val t = (now - from).toFloat() / (to - from)
    return kotlin.math.sin(t * Math.PI).toFloat() // 0 at the edges, 1 halfway
}

/** How far in the moon is (0 to 1) at [now]: up quickly after [set], highest near 11 pm, down slowly to [rise]. */
private fun moonRise(now: Long, sunset: Long, rise: Long): Float {
    val start = sunset + 20 * 60_000L
    if (now <= start || now >= rise || rise <= start) return 0f
    // 11 pm on the evening the moon came up, unless that's too soon after sunset (summer up north).
    var peak = Calendar.getInstance().apply { timeInMillis = sunset; set(Calendar.HOUR_OF_DAY, 23); set(Calendar.MINUTE, 0); set(Calendar.SECOND, 0) }.timeInMillis
    if (peak < start + 45 * 60_000L || peak > rise - 60 * 60_000L) peak = start + (rise - start) / 3
    val half = (Math.PI / 2).toFloat()
    return if (now <= peak) kotlin.math.sin(half * (now - start).toFloat() / (peak - start))
    else kotlin.math.cos(half * (now - peak).toFloat() / (rise - peak))
}

/** Where the stars are (across the board, more towards the top), the same every night. */
private val STARS = List(46) { i ->
    val r = java.util.Random(7_919L * (i + 1))
    Triple(r.nextFloat(), r.nextFloat().let { it * it } * .8f, .6f + r.nextFloat() * 1.2f)
}

@Composable
private fun SkyCorner(now: Long, rise: Long, set: Long) {
    // The sun, from sunrise to sunset, furthest in at its highest.
    val sun = skyRise(now, rise, set)
    // The moon: this evening's (after today's sunset, until tomorrow's sunrise), or last
    // night's early in the morning.
    val day = 86_400_000L
    val moon = if (now >= set) moonRise(now, set, rise + day) else moonRise(now, set - day, rise)
    val spin = rememberInfiniteTransition(label = "sky")
    val turn by spin.animateFloat(0f, 360f, infiniteRepeatable(tween(240_000, easing = LinearEasing)), label = "turn")
    val twinkle by spin.animateFloat(0f, 1f, infiniteRepeatable(tween(7_000, easing = LinearEasing)), label = "twinkle")
    Box(Modifier.fillMaxSize()) {
        // The light, spreading from the corner as it rises.
        Canvas(Modifier.fillMaxSize()) {
            val corner = Offset(0f, size.height)
            val reach = size.maxDimension * (0.35f + 0.85f * maxOf(sun, moon))
            if (sun > 0f) {
                drawRect(Color(0xFFFFF6D6).copy(alpha = .35f * sun)) // the pale yellow day
                drawRect(Brush.radialGradient(listOf(Color.White.copy(alpha = .75f * sun), Color(0xFFFFF1B8).copy(alpha = .35f * sun), Color.Transparent), center = corner, radius = reach))
            }
            if (moon > 0f) {
                drawRect(Brush.radialGradient(listOf(Color(0xFFDCE3F7).copy(alpha = .34f * moon), Color(0xFF8A94C8).copy(alpha = .12f * moon), Color.Transparent), center = corner, radius = reach))
                // The stars, each twinkling in its own time.
                STARS.forEachIndexed { i, (x, y, s) ->
                    val phase = (twinkle + i * .137f) % 1f
                    val a = moon * (.45f + .4f * kotlin.math.sin(phase * 2 * Math.PI).toFloat().let { (it + 1f) / 2f })
                    val c = Offset(size.width * (.08f + x * .9f), size.height * y)
                    drawCircle(Color.White.copy(alpha = a * .35f), s * 3.dp.toPx(), c)
                    drawCircle(Color.White.copy(alpha = a), s * 1.1.dp.toPx(), c)
                }
            }
        }
        val r = 190.dp
        // The sun: a quarter in the corner, coming in along the diagonal; its rays turn slowly.
        if (sun > 0f) Canvas(
            Modifier.align(Alignment.BottomStart).size(r * 2).offset(x = -r - r * (1f - sun), y = r + r * (1f - sun))
                .graphicsLayer { rotationZ = turn },
        ) {
            val c = Offset(size.width / 2, size.height / 2)
            val rad = size.minDimension / 2
            for (i in 0 until 16) rotate(i * 22.5f, c) {
                drawLine(Color(0xFFFFC94D).copy(alpha = .55f), Offset(c.x, c.y - rad * .72f), Offset(c.x, c.y - rad * .98f), strokeWidth = rad * .05f, cap = StrokeCap.Round)
            }
            drawCircle(Brush.radialGradient(listOf(Color(0xFFFFF4C2), Color(0xFFFFD45E)), center = c, radius = rad * .62f), rad * .62f, c)
        }
        // The moon: a glowing quarter, with its seas showing.
        if (moon > 0f) Canvas(Modifier.align(Alignment.BottomStart).size(r * 2).offset(x = -r - r * (1f - moon), y = r + r * (1f - moon))) {
            val c = Offset(size.width / 2, size.height / 2)
            val rad = size.minDimension / 2 * .62f
            drawCircle(Brush.radialGradient(listOf(Color(0xFFEEF2FF).copy(alpha = .55f), Color(0xFFB9C4EC).copy(alpha = .18f), Color.Transparent), center = c, radius = rad * 1.6f), rad * 1.6f, c)
            drawCircle(Brush.radialGradient(listOf(Color(0xFFF7F9FF), Color(0xFFE2E7F5)), center = c, radius = rad), rad, c)
            // Its seas: faint, soft-edged smudges (not holes), a little darker than the face.
            val sea = Color(0xFFBCC4DD)
            fun mare(alpha: Float, r: Float, at: Offset) = drawCircle(Brush.radialGradient(listOf(sea.copy(alpha = alpha), sea.copy(alpha = alpha * .5f), Color.Transparent), center = at, radius = r), r, at)
            mare(.42f, rad * .26f, Offset(c.x + rad * .32f, c.y - rad * .28f))
            mare(.34f, rad * .17f, Offset(c.x + rad * .56f, c.y - rad * .6f))
            mare(.32f, rad * .2f, Offset(c.x + rad * .62f, c.y - rad * .05f))
            mare(.26f, rad * .12f, Offset(c.x + rad * .18f, c.y - rad * .68f))
        }
    }
}

private fun greeting(now: Long): String = when (Calendar.getInstance().apply { timeInMillis = now }.get(Calendar.HOUR_OF_DAY)) {
    in 5..11 -> "Good morning"
    in 12..16 -> "Good afternoon"
    in 17..21 -> "Good evening"
    else -> "Good night"
}

private val DAY_BG = Color(0xFFF7F2E8)
private val DAY_CARD = Color(0xFFFFFFFF)
private val DAY_TEXT = Color(0xFF2A2638)
private val NIGHT_BG = Color(0xFF15141F)
private val NIGHT_CARD = Color(0xFF242233)
private val NIGHT_TEXT = Color(0xFFECEAF4)

/** The board's colors right now. */
private data class Look(val bg: Color, val card: Color, val ink: Color, val soft: Color, val accent: Color, val onAccent: Color = Color.White)

/** The message card's look (cream, whatever the time of day) and quiet time's (dark). */
private val CREAM_LOOK = Look(Color(0xFFFFFBF2), Color(0xFFF1EBDD), Color(0xFF2A2638), Color(0xFF2A2638).copy(alpha = .65f), Color(0xFF5B4596))
private val QUIET_LOOK = Look(Color(0xFF0E0D16), Color(0xFF1C1A29), Color(0xFFE6E1F5), Color(0xFF9A93B5), Color(0xFFB8A9E8), Color(0xFF1E1A2E))

@Composable
private fun TvBoard(prefs: Prefs, config: TvConfig) {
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

/** On a kids' tablet or a shared display, Settings and each app's menu need the family's parent PIN; it lasts until they're closed. */
object KidsLock {
    var open by mutableStateOf(false)
    fun locked(context: Context) = !open && LauncherDevice.mode(context).let { it == LauncherMode.Kids || it == LauncherMode.Display }
}

/** Asks for the parent PIN (checked by the server). With no PIN set for the family, it says so and lets a grown-up through. */
@Composable
private fun ParentPinGate(look: Look, what: String, onDone: (Boolean) -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var pin by remember { mutableStateOf("") }
    var error by remember { mutableStateOf("") }
    var checking by remember { mutableStateOf(false) }
    TvSheet("Parent PIN", look, { onDone(false) }) { first ->
        item { Text("$what is for parents. Enter the family's parent PIN.", color = look.ink, fontSize = 18.sp) }
        item {
            OutlinedTextField(pin, { pin = it.filter(Char::isDigit).take(8); error = "" }, label = { Text("Parent PIN") }, singleLine = true,
                visualTransformation = androidx.compose.ui.text.input.PasswordVisualTransformation(),
                keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.NumberPassword),
                modifier = Modifier.padding(top = 8.dp).widthIn(max = 320.dp).focusRequester(first))
            if (error.isNotEmpty()) Text(error, color = Color(0xFFFF8A8A), fontSize = 16.sp)
        }
        item {
            Row(Modifier.padding(top = 12.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                TvButton("Cancel", look, enabled = !checking) { onDone(false) }
                TvButton(if (checking) "Checking…" else "Unlock", look, enabled = !checking && pin.length >= 4) {
                    checking = true
                    scope.launch {
                        val p = Prefs(context)
                        val ok = try { Api(p.serverUrl, p.token).checkPin(pin); true } catch (e: ApiException) {
                            if (e.status == 404) {
                                Toast.makeText(context, "The family has no parent PIN yet. An admin sets one in Settings on their phone.", Toast.LENGTH_LONG).show(); true
                            } else { error = e.message ?: "That's not the parent PIN"; false }
                        } catch (e: Exception) { error = "Couldn't reach the family server to check the PIN"; false }
                        checking = false
                        if (ok) onDone(true)
                    }
                }
            }
        }
    }
}

// ---- Meetings: family meetings, clicked through together on the TV

/** Someone who can take a job: id, name, color. */
private data class Person(val id: String, val name: String, val color: String)

@Composable
private fun MeetingsView(api: Api, look: Look, members: List<JSONObject>, onBack: () -> Unit) {
    val people = remember(members) { members.map { Person(it.optString("id"), it.optString("name"), it.optString("color")) } }
    var data by remember { mutableStateOf<MeetingsData?>(null) }
    var open by remember { mutableStateOf<Meeting?>(null) }
    var refresh by remember { mutableIntStateOf(0) }
    LaunchedEffect(refresh) { data = runCatching { api.meetings() }.getOrDefault(data) }
    open?.let { m -> MeetingTv(api, look, m, people, data?.canRun == true) { open = null; refresh++ }; return }
    val first = remember { FocusRequester() }
    val d = data
    ViewFrame(Access.name("meetings"), look, onBack, start = if (d?.meetings?.isNotEmpty() == true) first else null) {
        when {
            d == null -> Empty("Loading…", look)
            d.meetings.isEmpty() -> Empty("No meetings yet. A parent can make one in the app or the console, or ask Steward.", look)
            else -> LazyColumn(Modifier.widthIn(max = 900.dp), verticalArrangement = Arrangement.spacedBy(8.dp), contentPadding = PaddingValues(8.dp)) {
                itemsIndexed(d.meetings) { i, m ->
                    MenuRow("${m.title}   ·   ${listOfNotNull(m.date.ifEmpty { null }, "${m.slides.size} topics").joinToString(" · ")}", look,
                        if (i == 0) Modifier.focusRequester(first) else Modifier) { open = m }
                }
            }
        }
    }
}

/** One meeting, a topic at a time: what it's about, its jobs (and who has them), and its notes. */
@Composable
private fun MeetingTv(api: Api, look: Look, start: Meeting, people: List<Person>, canRun: Boolean, onBack: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var m by remember { mutableStateOf(start) }
    var at by remember { mutableIntStateOf(0) }
    var jobMenu by remember { mutableStateOf<Int?>(null) }
    var voteFor by remember { mutableStateOf<Int?>(null) } // a choice picked: whose vote is it?
    var asking by remember { mutableStateOf<String?>(null) } // "job" or "note": typing or saying one
    var starsWho by remember { mutableStateOf<Person?>(null) } // giving stars: picked who, now how many
    var starsPick by remember { mutableStateOf(false) }
    fun act(f: suspend Api.() -> Meeting) = scope.launch {
        runCatching { api.f() }.onSuccess { m = it }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
    }
    val next = remember { FocusRequester() }
    ViewFrame(m.title, look, onBack, start = next) {
        if (m.slides.isEmpty()) { Empty("This meeting has no topics yet.", look); return@ViewFrame }
        val i = at.coerceIn(0, m.slides.size - 1)
        val s = m.slides[i]
        Column(Modifier.fillMaxSize()) {
            Row(Modifier.weight(1f).fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(20.dp)) {
                // The topic, big.
                // Coming up can run long: the card takes the remote's focus and Up and Down scroll it.
                val sc = rememberScrollState()
                val scroller = if (s.kind == "coming") Modifier.onPreviewKeyEvent { e ->
                    val k = e.nativeKeyEvent
                    if (k.action != KeyEvent.ACTION_DOWN) false
                    else when (k.keyCode) {
                        KeyEvent.KEYCODE_DPAD_DOWN -> if (sc.value < sc.maxValue) { scope.launch { sc.animateScrollBy(180f) }; true } else false
                        KeyEvent.KEYCODE_DPAD_UP -> if (sc.value > 0) { scope.launch { sc.animateScrollBy(-180f) }; true } else false
                        else -> false
                    }
                }.tvFocus(look, look.card, 24.dp, grow = 1f).focusable() else Modifier
                Column(Modifier.weight(1.5f).fillMaxHeight().clip(RoundedCornerShape(24.dp)).background(look.card).then(scroller).verticalScroll(sc).padding(28.dp)) {
                    Text("${i + 1} of ${m.slides.size}", color = look.accent, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
                    Spacer(Modifier.height(6.dp))
                    Text(s.title, color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 32.sp, lineHeight = 38.sp)
                    Spacer(Modifier.height(12.dp))
                    if (s.text.isNotEmpty()) Text(s.text, color = look.ink, fontSize = 22.sp, lineHeight = 30.sp)
                    // A vote: each choice with its tally; pick a choice, then who's voting.
                    if (s.options.isNotEmpty()) {
                        Spacer(Modifier.height(14.dp))
                        Text(if (canRun) "Pick a choice, then who's voting." else "The choices", color = look.soft, fontSize = 16.sp)
                        Spacer(Modifier.height(6.dp))
                        s.options.forEachIndexed { k, o ->
                            val names = o.votes.mapNotNull { id -> people.find { it.id == id }?.name }
                            MenuRow(o.text + "   ·   " + if (names.isEmpty()) "no votes" else "${names.size}: ${names.joinToString(", ")}", look) { if (canRun) voteFor = k }
                        }
                    }
                }
                // Its jobs and notes: only on a topic or a jobs slide (Coming up, votes and
                // wins have their own content and get the whole width).
                val hasJobs = s.kind.isEmpty() || s.kind == "jobs"
                if (hasJobs) LazyColumn(Modifier.weight(1f).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(6.dp)) {
                    item { Heading("Jobs", look) }
                    if (s.jobs.isEmpty()) item { Text("None yet.", color = look.soft, fontSize = 15.sp) }
                    itemsIndexed(s.jobs) { k, j ->
                        val who = people.find { it.id == j.who }
                        MenuRow((if (j.sent) "📋  " else "") + j.text + "  —  " + (who?.name ?: "needs a volunteer"), look) { if (canRun) jobMenu = k }
                    }
                    if (canRun) item { TvButton("Add a job", look, icon = Icons.Filled.Add) { asking = "job" } }
                    // Stars for work done well: given when the meeting's changes are applied.
                    item { Heading("Stars", look) }
                    items(s.stars) { st -> Text("⭐ ${st.stars}  ${people.find { it.id == st.who }?.name ?: "?"}" + (if (st.forWhat.isNotEmpty()) "  ·  ${st.forWhat}" else "") + if (st.given) "  (given)" else "", color = look.ink, fontSize = 16.sp) }
                    if (canRun) item { TvButton("Give stars", look) { starsPick = true } }
                    if (s.kind.isEmpty()) {
                        item { Heading("Notes", look) }
                        if (s.notes.isEmpty()) item { Text("None yet.", color = look.soft, fontSize = 15.sp) }
                        items(s.notes) { n -> Text("• $n", color = look.ink, fontSize = 16.sp) }
                        if (canRun) item { TvButton("Add a note", look, icon = Icons.Filled.Add) { asking = "note" } }
                    }
                }
            }
            Spacer(Modifier.height(14.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                TvButton("‹ Back", look, enabled = i > 0) { at = i - 1 }
                TvButton("Next ›", look, Modifier.focusRequester(next), enabled = i < m.slides.size - 1) { at = i + 1 }
                Spacer(Modifier.weight(1f))
                // At the end of the deck: what it settled, and one button to apply it all (stars too:
                // the family runs meetings here, and it's all in the feed).
                if (canRun && i == m.slides.size - 1) {
                    val lines = MeetingEnd.pending(m) { id -> people.find { it.id == id }?.name ?: "?" }
                    Text(if (lines.isEmpty()) (if (m.ended.isNotEmpty()) "Everything's applied." else "Nothing to apply yet.") else lines.joinToString("   ·   "),
                        color = look.soft, fontSize = 15.sp, maxLines = 2, modifier = Modifier.weight(3f))
                    TvButton(if (m.ended.isNotEmpty()) "Apply what's left" else "Apply changes & end meeting", look) {
                        scope.launch {
                            runCatching { api.endMeeting(m.id) }.onSuccess { r ->
                                m = r.meeting
                                Toast.makeText(context, MeetingEnd.said(r), Toast.LENGTH_LONG).show()
                            }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
                        }
                    }
                }
            }
        }
        voteFor?.let { k ->
        val i = at.coerceIn(0, maxOf(0, m.slides.size - 1))
        TvMenu("Who's voting for ${m.slides.getOrNull(i)?.options?.getOrNull(k)?.text.orEmpty()}?", people.map { p -> p.name to { voteFor = null; act { meetingVote(m.id, i, k, p.id) }; Unit } }, look) { voteFor = null }
    }
    if (starsPick) TvMenu("Stars for who?", people.map { p -> p.name to { starsPick = false; starsWho = p; Unit } }, look) { starsPick = false }
    starsWho?.let { p ->
        val i = at.coerceIn(0, maxOf(0, m.slides.size - 1))
        TvMenu("How many stars for ${p.name}?", listOf(1, 2, 3, 5).map { n -> "⭐ $n" to { starsWho = null; act { meetingStars(m.id, i, p.id, n) }; Unit } }, look) { starsWho = null }
    }
    jobMenu?.let { k ->
            val opts = people.map { p -> "${p.name} will do it" to { act { setMeetingJob(m.id, i, k, p.id) }; Unit } } +
                listOf<Pair<String, () -> Unit>>("Needs a volunteer" to { act { setMeetingJob(m.id, i, k, "") } }, "Remove the job" to { act { setMeetingJob(m.id, i, k, "", remove = true) } })
            TvMenu(s.jobs.getOrNull(k)?.text ?: "Job", opts, look) { jobMenu = null }
        }
        asking?.let { what ->
            TvTextEntry(if (what == "job") "A job" else "A note", look, onDone = { text ->
                asking = null
                if (text.isNotBlank()) act { if (what == "job") addMeetingJob(m.id, i, text.trim()) else addMeetingNote(m.id, i, text.trim()) }
            })
        }
    }
}

/** Typing or saying a few words on the TV (the remote's microphone, or the TV's keyboard). */
@Composable
private fun TvTextEntry(title: String, look: Look, onDone: (String) -> Unit) {
    var text by remember { mutableStateOf("") }
    val listen = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { res ->
        res.data?.getStringArrayListExtra(RecognizerIntent.EXTRA_RESULTS)?.firstOrNull()?.let { text = it }
    }
    val speak = remember { FocusRequester() }
    Overlay({ onDone("") }) {
        Box(Modifier.fillMaxSize().background(Color(0x99000000)), contentAlignment = Alignment.Center) {
            Column(Modifier.widthIn(min = 420.dp, max = 640.dp).clip(RoundedCornerShape(28.dp)).background(look.bg).padding(24.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
                Text(title, color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 26.sp)
                OutlinedTextField(text, { text = it.take(200) }, modifier = Modifier.fillMaxWidth(), singleLine = false)
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    TvButton("Speak", look, Modifier.focusRequester(speak), icon = Icons.Filled.Mic) {
                        runCatching {
                            listen.launch(Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH).putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM))
                        }
                    }
                    TvButton("Add", look, enabled = text.isNotBlank()) { onDone(text) }
                    TvButton("Cancel", look) { onDone("") }
                }
            }
        }
    }
    FocusWhenReady(speak, title)
}

/**
 * Scroll only as far as needed to show what's selected (the TV's own default keeps the
 * selection at a fixed point, which made the app grid hop up and down moving sideways).
 */
@OptIn(ExperimentalFoundationApi::class)
private class CalmScrollSpec(private val margin: Float) : BringIntoViewSpec {
    // A clear margin above and below the selected row, so its glow and the TV's overscan
    // never cut it off at the top or bottom of the screen.
    override fun calculateScrollDistance(offset: Float, size: Float, containerSize: Float): Float {
        val m = minOf(margin, ((containerSize - size) / 2f).coerceAtLeast(0f))
        return when {
            offset >= m && offset + size <= containerSize - m -> 0f
            offset < m || size > containerSize -> offset - m
            else -> offset + size - (containerSize - m)
        }
    }
}

private val CalmScroll: BringIntoViewSpec
    @Composable get() {
        val px = with(LocalDensity.current) { 56.dp.toPx() }
        return remember(px) { CalmScrollSpec(px) }
    }

/** A picture from the TV's files, made a sensible size for a tile (at most 1280 wide, as a JPEG). */
private fun shrinkPicture(context: Context, uri: Uri): ByteArray {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    context.contentResolver.openInputStream(uri)!!.use { BitmapFactory.decodeStream(it, null, bounds) }
    var sample = 1
    while (bounds.outWidth / (sample * 2) >= 1280) sample *= 2
    val bmp = context.contentResolver.openInputStream(uri)!!.use { BitmapFactory.decodeStream(it, null, BitmapFactory.Options().apply { inSampleSize = sample }) }
        ?: throw IllegalArgumentException("That file isn't a picture")
    val scaled = if (bmp.width > 1280) android.graphics.Bitmap.createScaledBitmap(bmp, 1280, bmp.height * 1280 / bmp.width, true) else bmp
    return java.io.ByteArrayOutputStream().also { scaled.compress(android.graphics.Bitmap.CompressFormat.JPEG, 88, it) }.toByteArray()
}

/** What happened today, across the screen: choose an entry to open where it happened (the map, Chores). */
@Composable
private fun FeedView(feed: JSONObject?, look: Look, onOpen: (JSONObject) -> Unit, onBack: () -> Unit) {
    val items = objs(feed?.optJSONArray("items")).sortedByDescending { it.optLong("time") }
    val first = remember { FocusRequester() }
    ViewFrame("Today", look, onBack, start = if (items.isNotEmpty()) first else null, bleed = true) {
        if (items.isEmpty()) { Empty("A quiet day so far.", look); return@ViewFrame }
        LazyColumn(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(8.dp), contentPadding = PaddingValues(start = 8.dp, end = 8.dp, top = 8.dp, bottom = 28.dp)) {
            itemsIndexed(items) { i, e ->
                FeedRow(e, look, if (i == 0) Modifier.focusRequester(first) else Modifier) { onOpen(e) }
            }
        }
    }
}

private fun feedWhat(e: JSONObject): String = when (e.optString("type")) {
    "arrived" -> "got to ${e.optString("place", "a place")}"
    "left" -> "left ${e.optString("place", "a place")}"
    "checkin" -> "checked in" + e.optString("note").takeIf { it.isNotEmpty() }?.let { ": $it" }.orEmpty()
    "chore_done" -> "did ${e.optString("title")}"
    "reward_spent" -> "got ${e.optString("title")}"
    "trip" -> "finished a trip"
    "drive_start" -> "started driving"
    "sos" -> "sent an SOS"
    "sos_end" -> "is OK"
    "battery_low" -> "is low on battery (${e.optInt("battery")}%)"
    else -> e.optString("type").replace('_', ' ')
}

private fun feedEmoji(type: String) = when (type) {
    "arrived" -> "📍"; "left" -> "👋"; "checkin" -> "✅"; "chore_done" -> "🧹"; "reward_spent" -> "⭐"; "trip" -> "🗺️"
    "drive_start" -> "🚗"; "sos" -> "🆘"; "sos_end" -> "💚"; "battery_low" -> "🔋"; else -> "•"
}

@Composable
private fun FeedRow(e: JSONObject, look: Look, modifier: Modifier, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    val ink = if (focused) look.onAccent else look.ink
    Row(
        modifier.fillMaxWidth().tvFocus(look, look.card, 18.dp, grow = 1.015f, fill = true) { focused = it }.clickable(onClick = onClick).padding(horizontal = 20.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(feedEmoji(e.optString("type")), Modifier.width(40.dp), fontSize = 24.sp)
        Column(Modifier.weight(1f)) {
            Text("${e.optString("name")} ${feedWhat(e)}", color = ink, fontSize = 18.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(time(e.optLong("time")), color = if (focused) look.onAccent.copy(alpha = .8f) else look.soft, fontSize = 13.sp)
        }
        Text("›", color = ink, fontSize = 26.sp)
    }
}

/** Calendar on the TV: the list, or the calendar (3 days, work week, week, month). */
@Composable
private fun CalendarView(api: Api, look: Look, names: Map<String, String>, onBack: () -> Unit) {
    var mode by remember { mutableStateOf(CalMode.Week) }
    var anchor by remember { mutableLongStateOf(CalDays.day(System.currentTimeMillis())) }
    var picked by remember { mutableLongStateOf(anchor) }
    var events by remember { mutableStateOf(emptyList<CalOccurrence>()) }
    var openDay by remember { mutableStateOf<Long?>(null) }
    // Kept up to date while it's open, so new, moved and deleted events show within half a minute.
    LaunchedEffect(mode, anchor) {
        val days = CalDays.days(mode, anchor)
        var firstLoad = true
        while (true) {
            runCatching { api.events(days.first(), CalDays.addDays(days.last(), 1)).events }
                .onSuccess { events = it }.onFailure { if (firstLoad) events = emptyList() }
            firstLoad = false
            delay(30_000)
        }
    }
    val colors = CalColors(look.card, look.ink, look.soft, look.accent, look.onAccent)
    val first = remember { FocusRequester() }
    ViewFrame(Access.name("calendar"), look, onBack, start = first) {
        Column(Modifier.fillMaxSize()) {
            // The views, then the date and its arrows and Today, kept together: on a narrow
            // screen they move to a second line rather than squeezing Today to nothing.
            @OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
            androidx.compose.foundation.layout.FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                CalMode.entries.forEachIndexed { i, m ->
                    TvButton(m.label, look, if (m == mode) Modifier.focusRequester(first) else Modifier, selected = m == mode) { mode = m; anchor = CalDays.day(System.currentTimeMillis()); picked = anchor }
                }
                Spacer(Modifier.weight(1f))
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    TvButton("‹", look) { anchor = CalDays.step(mode, anchor, -1) }
                    Text(CalDays.title(mode, anchor), color = look.ink, fontSize = 17.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, softWrap = false)
                    TvButton("›", look) { anchor = CalDays.step(mode, anchor, 1) }
                    TvButton("Today", look) { anchor = CalDays.day(System.currentTimeMillis()); picked = anchor }
                }
            }
            Spacer(Modifier.height(12.dp))
            // Each day can be selected; OK opens it.
            val day: @Composable (Long) -> Modifier = { d ->
                Modifier.onFocusChanged { if (it.isFocused) picked = d }.tvFocus(look, Color.Transparent, 14.dp, grow = 1.02f).clickable(onClickLabel = "Open the day") { openDay = d }
            }
            when (mode) {
                CalMode.List -> {
                    val days = CalDays.days(CalMode.List, anchor).filter { CalDays.on(events, it).isNotEmpty() }
                    LazyColumn(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(10.dp), contentPadding = PaddingValues(6.dp)) {
                        if (days.isEmpty()) item { Empty("No events in the next month.", look) }
                        items(days) { d -> CalDayList(d, events, colors, Modifier.fillMaxWidth().then(day(d)).clip(RoundedCornerShape(14.dp)).background(look.card).padding(14.dp)) }
                    }
                }
                CalMode.Month -> Row(Modifier.fillMaxSize(), horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                    CalMonthGrid(anchor, events, colors, picked, Modifier.weight(2.2f), dayModifier = day)
                    CalDayList(picked, events, colors, Modifier.weight(1f).fillMaxHeight().clip(RoundedCornerShape(18.dp)).background(look.card).padding(14.dp))
                }
                // Day, 3 days, work week, week: a timeline, the waking hours fitted to the screen.
                else -> CalTimeline(mode, anchor, events, colors, fit = true, dayModifier = day)
            }
        }
    }
    openDay?.let { d -> CalDayTv(d, events, names, look) { openDay = null } }
}

/** Whether a side button can work here: its module is on (and Assistant is set up for the TV). */
private fun available(id: String, modules: Set<String>, board: JSONObject?) = board?.optJSONObject("access")?.optString(id) != "off" && when (id) {
    "map" -> "thereabouts" in modules
    "calendar" -> "calendar" in modules
    "meals" -> "meals" in modules
    "meetings" -> "meetings" in modules
    "steward" -> board?.optBoolean("steward") == true
    else -> true
}

@Composable
private fun RowScope.Panel(title: String, look: Look, weight: Float = 1f, onOpen: (() -> Unit)? = null, content: @Composable () -> Unit) {
    // With [onOpen], the remote can select the panel and press OK to open it full screen.
    val base = if (onOpen == null) Modifier.clip(RoundedCornerShape(28.dp)).background(look.card)
        else Modifier.tvFocus(look, look.card, 28.dp, grow = 1.015f).clickable(onClickLabel = "Open $title", onClick = onOpen)
    Column(Modifier.weight(weight).fillMaxHeight().then(base).padding(horizontal = 20.dp, vertical = 14.dp)) {
        Text(title, color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 22.sp)
        Spacer(Modifier.height(4.dp))
        FitColumn(Modifier.weight(1f), content)
    }
}

/** A column that shows only the entries that fit whole; the rest wait for more room. */
@Composable
private fun FitColumn(modifier: Modifier, content: @Composable () -> Unit) {
    Layout(content, modifier) { parts, c ->
        val placed = parts.map { it.measure(c.copy(minHeight = 0, maxHeight = Constraints.Infinity)) }
        var used = 0
        val shown = placed.takeWhile { p -> (used + p.height <= c.maxHeight).also { if (it) used += p.height } }
        layout(c.maxWidth, c.maxHeight) {
            var y = 0
            shown.forEach { it.place(0, y); y += it.height }
        }
    }
}

@Composable
private fun Line(main: String, sub: String, look: Look, mark: String = "", markColor: Color = look.ink, pic: String = "") {
    Row(Modifier.padding(vertical = 3.dp), verticalAlignment = Alignment.CenterVertically) {
        if (mark.isNotEmpty()) Text(mark, Modifier.width(24.dp), color = markColor, fontSize = 17.sp)
        // A routine step's picture, so younger children can follow it without reading.
        if (pic.isNotEmpty()) Text(pic, Modifier.width(30.dp), fontSize = 20.sp)
        Column {
            Text(main, color = look.ink, fontSize = 17.sp, lineHeight = 21.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (sub.isNotEmpty()) Text(sub, color = look.soft, fontSize = 13.sp, lineHeight = 16.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

@Composable
private fun Heading(text: String, look: Look) =
    Text(text, Modifier.padding(top = 6.dp, bottom = 1.dp), color = look.accent, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)

@Composable
private fun Empty(text: String, look: Look) = Text(text, color = look.soft, fontSize = 17.sp)

private fun time(ms: Long) = Clock.time(ms)

/** "07:30" as the TV's own clock shows times ("7:30 AM"). */
private fun clock(hhmm: String): String {
    val (h, m) = hhmm.split(":").map { it.toIntOrNull() ?: 0 }.let { it.getOrElse(0) { 0 } to it.getOrElse(1) { 0 } }
    return time(Calendar.getInstance().apply { set(Calendar.HOUR_OF_DAY, h); set(Calendar.MINUTE, m) }.timeInMillis)
}

private fun objs(a: JSONArray?) = (0 until (a?.length() ?: 0)).map { a!!.getJSONObject(it) }
private fun strs(a: JSONArray?) = (0 until (a?.length() ?: 0)).map { a!!.getString(it) }

private fun whoText(ids: List<String>, names: Map<String, String>) = ids.mapNotNull { names[it] }.joinToString(", ")

@Composable
private fun RoutineLines(r: JSONObject, later: JSONArray?, names: Map<String, String>, look: Look) {
    val now = r.optJSONObject("now") ?: JSONObject()
    val routines = objs(r.optJSONArray("routines")).associateBy { it.optString("id") }
    // Who's on each routine right now (people sharing one see the same checklist).
    val on = now.keys().asSequence().groupBy({ now.optString(it) }, { it }).filterKeys { it in routines }
    val next = objs(later)
    if (on.isEmpty() && next.isEmpty()) { Empty("No routines today.", look); return }
    if (on.isEmpty()) Empty("No routine on right now.", look)
    on.forEach { (id, who) ->
        val rt = routines.getValue(id)
        Heading(listOf(rt.optString("title"), if (who.size >= names.size) "Everyone" else whoText(who, names)).filter { it.isNotEmpty() }.joinToString(" · "), look)
        objs(rt.optJSONArray("items")).forEach { i ->
            val done = i.optBoolean("done")
            Line(i.optString("text"), whoText(listOfNotNull(i.optString("who").takeIf { it.isNotEmpty() }), names), look,
                mark = if (done) "✓" else "○", markColor = if (done) look.accent else look.soft, pic = i.optString("emoji"))
        }
    }
    // "Later today" and its first entry go together, so the heading is never left on its own.
    next.forEachIndexed { i, n ->
        Column {
            if (i == 0) Heading("Later today", look)
            Line(n.optString("title"), listOf(clock(n.optString("at")), whoText(strs(n.optJSONArray("who")), names)).filter { it.isNotEmpty() }.joinToString(" · "), look)
        }
    }
}

@Composable
private fun ChoreLines(c: JSONObject, names: Map<String, String>, look: Look) {
    val today = c.optString("today")
    val due = objs(c.optJSONArray("chores"))
        .filter { !it.optBoolean("finished") && (it.optString("due").isEmpty() || it.optString("due") <= today) }
        .sortedBy { it.optString("due") }
    if (due.isEmpty()) { Empty("All done for today.", look); return }
    due.forEach { ch ->
        val who = whoText(strs(ch.optJSONArray("who")), names).ifEmpty { "Anyone" }
        val late = ch.optString("due").let { it.isNotEmpty() && it < today }
        Line(ch.optString("title"), listOfNotNull(who, if (late) "overdue" else null, ch.optInt("stars").takeIf { it > 0 }?.let { "★ $it" }).joinToString(" · "), look,
            mark = "○", markColor = if (late) Color(0xFFE0815F) else look.soft)
    }
}

@Composable
private fun TodosLines(l: JSONObject, names: Map<String, String>, look: Look) {
    val lists = objs(l.optJSONArray("lists"))
    val todos = lists.filter { it.optString("kind") == "todos" }
        .flatMap { list -> objs(list.optJSONArray("items")).filter { !it.optBoolean("done") }.map { list.optString("title") to it } }
        .sortedBy { it.second.optString("due").ifEmpty { "9999" } }
    val others = lists.filter { it.optString("kind") != "todos" }.mapNotNull { list ->
        val left = objs(list.optJSONArray("items")).count { !it.optBoolean("done") }
        if (left > 0) list.optString("title") to left else null
    }
    if (todos.isEmpty() && others.isEmpty()) { Empty("Nothing on the docket.", look); return }
    todos.forEach { (title, i) ->
        val due = i.optString("due").takeIf { it.isNotEmpty() }?.let { d ->
            runCatching { SimpleDateFormat("EEE d MMM", Locale.getDefault()).format(SimpleDateFormat("yyyy-MM-dd", Locale.US).parse(d)!!) }.getOrDefault(d)
        }
        Line(i.optString("text"), listOfNotNull(title, names[i.optString("who")], due).joinToString(" · "), look, mark = "○", markColor = look.soft)
    }
    others.forEach { (title, left) -> Line(title, "$left left", look, mark = "≡", markColor = look.soft) }
}

// The family's newest announcements, as they were posted.
@Composable
private fun BulletinLines(posts: List<JSONObject>, look: Look) {
    posts.take(4).forEach { p -> Line(p.optString("text"), "— " + p.optString("byName"), look, mark = "📌") }
}

@Composable
private fun FeedLines(feed: JSONObject?, look: Look, all: Boolean = false) {
    val items = objs(feed?.optJSONArray("items")).sortedByDescending { it.optLong("time") }.let { if (all) it else it.take(8) }
    if (items.isEmpty()) { Empty("A quiet day so far.", look); return }
    items.forEach { e ->
        val what = when (e.optString("type")) {
            "arrived" -> "got to ${e.optString("place", "a place")}"
            "left" -> "left ${e.optString("place", "a place")}"
            "checkin" -> "checked in"
            "chore_done" -> "did ${e.optString("title")}"
            "reward_spent" -> "got ${e.optString("title")}"
            "trip" -> "finished a trip"
            "drive_start" -> "started driving"
            "sos" -> "sent an SOS"
            "sos_end" -> "is OK"
            else -> e.optString("type")
        }
        Line("${e.optString("name")} $what", time(e.optLong("time")), look)
    }
}

@Composable
private fun EventLines(ev: JSONObject, look: Look) {
    val list = objs(ev.optJSONArray("events"))
    if (list.isEmpty()) { Empty("No events.", look); return }
    val today = Calendar.getInstance().get(Calendar.DAY_OF_YEAR)
    list.forEach { e ->
        val start = e.optLong("start")
        val c = Calendar.getInstance().apply { timeInMillis = start }
        val day = when (c.get(Calendar.DAY_OF_YEAR) - today) {
            0 -> "Today"; 1 -> "Tomorrow"; else -> SimpleDateFormat("EEEE", Locale.getDefault()).format(Date(start))
        }
        Line(e.optString("title"), listOf(day, if (e.optBoolean("allDay")) "all day" else time(start), e.optString("calendar")).filter { it.isNotEmpty() }.joinToString(" · "), look)
    }
}

@Composable
private fun MealLines(m: JSONObject, look: Look) {
    val today = SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date())
    val days = objs(m.optJSONArray("days")).filter { it.optString("date") >= today }
    if (days.isEmpty()) { Empty("Nothing planned.", look); return }
    days.forEach { d ->
        val meals = d.optJSONObject("meals") ?: JSONObject()
        val day = if (d.optString("date") == today) "Today" else runCatching {
            SimpleDateFormat("EEEE", Locale.getDefault()).format(SimpleDateFormat("yyyy-MM-dd", Locale.US).parse(d.optString("date"))!!)
        }.getOrDefault(d.optString("date"))
        listOf("Breakfast", "Lunch", "Dinner").forEach { k -> meals.optString(k).takeIf { it.isNotEmpty() }?.let { Line(it, "$day · $k", look) } }
    }
}

@Composable
private fun SideButton(label: String, icon: ImageVector, look: Look, height: Dp = 58.dp, compact: Boolean = false, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    val tint = if (focused) look.onAccent else look.ink
    // The selected button is drawn above its neighbors, so its ring and grown size are never covered.
    Box(Modifier.zIndex(if (focused) 1f else 0f)) {
        Column(
            Modifier.width(68.dp).height(height).tvFocus(look, look.card, 18.dp, fill = true) { focused = it }.clickable(onClickLabel = label, onClick = onClick),
            horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center,
        ) {
            Icon(icon, if (compact) label else null, tint = tint, modifier = Modifier.size(24.dp))
            if (!compact) Text(label, color = if (focused) look.onAccent else look.soft, fontSize = 11.sp, maxLines = 1)
        }
        SideBubble(label, focused, look)
    }
}

/** A side button's name, popping out to its left (over everything) while the button is selected. */
@Composable
private fun SideBubble(label: String, shown: Boolean, look: Look) {
    val state = remember { MutableTransitionState(false) }
    // The bubble is a popup (its own window, over everything, the screen saver included), so it hides while
    // the saver is up and comes back for the selected button when the saver ends.
    state.targetState = shown && !TvSaver.on
    if (!state.currentState && !state.targetState && state.isIdle) return
    Popup(popupPositionProvider = LeftOfAnchor, properties = PopupProperties(focusable = false)) {
        AnimatedVisibility(
            state,
            enter = fadeIn(tween(160)) + scaleIn(spring(dampingRatio = .55f, stiffness = Spring.StiffnessMediumLow), initialScale = .6f, transformOrigin = TransformOrigin(1f, .5f)) +
                slideInHorizontally(spring(dampingRatio = .7f, stiffness = Spring.StiffnessMediumLow)) { it / 3 },
            exit = fadeOut(tween(140)) + scaleOut(tween(160), targetScale = .8f, transformOrigin = TransformOrigin(1f, .5f)),
        ) {
            Text(label, Modifier.padding(8.dp).shadow(10.dp, RoundedCornerShape(14.dp)).clip(RoundedCornerShape(14.dp)).background(look.accent).padding(horizontal = 14.dp, vertical = 7.dp),
                color = look.onAccent, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, maxLines = 1)
        }
    }
}

/** Places a popup just to the left of what it's attached to, centered beside it. */
private val LeftOfAnchor = object : PopupPositionProvider {
    override fun calculatePosition(anchorBounds: IntRect, windowSize: IntSize, layoutDirection: LayoutDirection, popupContentSize: IntSize) =
        IntOffset(anchorBounds.left - popupContentSize.width - anchorBounds.width / 8, anchorBounds.top + (anchorBounds.height - popupContentSize.height) / 2)
}

/** Assistant's own button, always at the bottom right: round, in the accent color. */
@Composable
private fun AssistantOrb(look: Look, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    Box(Modifier.zIndex(if (focused) 1f else 0f)) {
        Box(
            Modifier.size(64.dp).tvFocus(look, look.accent, 32.dp, grow = 1.12f, ring = look.ink) { focused = it }.clickable(onClickLabel = "Ask Steward", onClick = onClick),
            contentAlignment = Alignment.Center,
        ) {
            // Steward's own face, the same as on phones and the web: his eye follows the remote's selection.
            StewardOrb(Prefs(LocalContext.current), "display", 64.dp, ring = false, interactive = false)
        }
        StewardActs(64.dp)
        SideBubble("Steward", focused, look)
    }
}

/**
 * How the remote's selection shows: the focused thing eases up a little in size and gets an
 * accent ring and tint (or, with [fill], fills with the accent). Drawn and scaled in the draw
 * phase, so moving the selection animates smoothly without redrawing the board.
 */
private fun Modifier.tvFocus(look: Look, base: Color, radius: Dp, grow: Float = 1.06f, fill: Boolean = false, ring: Color = look.accent, onFocus: (Boolean) -> Unit = {}): Modifier = composed {
    var focused by remember { mutableStateOf(false) }
    var box by remember { mutableStateOf(androidx.compose.ui.geometry.Rect.Zero) }
    val t by animateFloatAsState(if (focused) 1f else 0f, tween(200, easing = FastOutSlowInEasing), label = "focus")
    this
        .onGloballyPositioned { box = it.boundsInRoot() }
        .onFocusChanged {
            if (focused != it.isFocused) { focused = it.isFocused; onFocus(it.isFocused) }
            // Steward glances at whatever the remote lands on.
            if (it.isFocused && !box.isEmpty) { StewardEye.touch = box.center; StewardEye.touchSeq++ }
        }
        .graphicsLayer { val k = 1f + (grow - 1f) * t; scaleX = k; scaleY = k }
        .drawWithContent {
            val r = radius.toPx()
            drawRoundRect(if (fill) lerp(base, look.accent, t) else lerp(base, look.accent, .34f * t), cornerRadius = CornerRadius(r))
            drawContent()
            if (t > 0f) {
                // A soft halo outside, then a solid ring: easy to see from across the room.
                val h = 9.dp.toPx()
                drawRoundRect(ring.copy(alpha = .28f * t), topLeft = Offset(-h / 2, -h / 2), size = Size(size.width + h, size.height + h),
                    cornerRadius = CornerRadius(r + h / 2), style = Stroke(h))
                val w = 5.dp.toPx()
                drawRoundRect(ring.copy(alpha = t), topLeft = Offset(w / 2, w / 2), size = Size(size.width - w, size.height - w),
                    cornerRadius = CornerRadius((r - w / 2).coerceAtLeast(0f)), style = Stroke(w))
            }
        }
        // What's inside (and the system's own press and focus overlay) keeps to the same rounded shape.
        .clip(RoundedCornerShape(radius))
}

/** A button for the remote: outlined, filling with the accent when selected. */
@Composable
private fun TvButton(text: String, look: Look, modifier: Modifier = Modifier, icon: ImageVector? = null, enabled: Boolean = true, selected: Boolean = false, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    val ink = when { !enabled -> look.soft.copy(alpha = .45f); focused -> look.onAccent; selected -> look.accent; else -> look.ink }
    val shape = RoundedCornerShape(24.dp)
    Row(
        modifier.tvFocus(look, look.bg, 24.dp, fill = true) { focused = it }
            .border(if (selected) 2.5.dp else 1.5.dp, when { selected -> look.accent; enabled -> look.soft.copy(alpha = .5f); else -> look.soft.copy(alpha = .2f) }, shape)
            .clickable(enabled = enabled, onClick = onClick).padding(horizontal = 20.dp, vertical = 9.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (icon != null) { Icon(icon, null, tint = if (focused) look.onAccent else look.accent, modifier = Modifier.size(20.dp)); Spacer(Modifier.width(8.dp)) }
        Text(text, color = ink, fontSize = 17.sp, maxLines = 1)
    }
}

/** A small menu over everything (an app's options, a button's job): the first choice is selected. */
@Composable
private fun TvMenu(title: String, options: List<Pair<String, () -> Unit>>, look: Look, onDismiss: () -> Unit) {
    val focus = remember { FocusRequester() }
    // The menu opens while OK is still held (that's how it was asked for): ignore OK until the
    // remote lets go and presses it again, so the held press doesn't pick the first choice.
    var armed by remember { mutableStateOf(false) }
    Overlay(onDismiss) {
        Box(Modifier.fillMaxSize().background(Color(0x99000000)).onPreviewKeyEvent { e ->
            val k = e.nativeKeyEvent
            val ok = k.keyCode == KeyEvent.KEYCODE_DPAD_CENTER || k.keyCode == KeyEvent.KEYCODE_ENTER || k.keyCode == KeyEvent.KEYCODE_NUMPAD_ENTER
            if (ok && k.action == KeyEvent.ACTION_DOWN && k.repeatCount == 0) armed = true
            ok && !armed
        }, contentAlignment = Alignment.Center) {
            // A long menu (a list of apps) uses most of the screen's height and a wider box, so it
            // isn't a small strip to scroll through.
            BoxWithConstraints(Modifier.fillMaxSize().padding(vertical = 24.dp), contentAlignment = Alignment.Center) {
            val long = options.size > 7
            val listMax = (maxHeight - 110.dp).coerceAtLeast(240.dp)
            Column(Modifier.widthIn(min = 360.dp, max = if (long) 720.dp else 520.dp).clip(RoundedCornerShape(28.dp)).background(look.bg).padding(24.dp)) {
                Text(title, color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 26.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Spacer(Modifier.height(12.dp))
                LazyColumn(Modifier.heightIn(max = listMax), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(6.dp)) {
                    itemsIndexed(options) { i, (label, act) ->
                        MenuRow(label, look, if (i == 0) Modifier.focusRequester(focus) else Modifier) { act(); onDismiss() }
                    }
                }
            }
            }
        }
    }
    FocusWhenReady(focus, title)
}

@Composable
private fun MenuRow(label: String, look: Look, modifier: Modifier = Modifier, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    Box(modifier.fillMaxWidth().tvFocus(look, look.card, 16.dp, grow = 1.03f, fill = true) { focused = it }.clickable(onClick = onClick).padding(horizontal = 18.dp, vertical = 12.dp)) {
        Text(label, color = if (focused) look.onAccent else look.ink, fontSize = 18.sp)
    }
}

// ---- views opened from the side

/** A full-screen window over the board, so the remote stays on its buttons. */
@Composable
private fun Overlay(onBack: () -> Unit, content: @Composable () -> Unit) {
    val edges = LocalTvEdges.current
    Dialog(onDismissRequest = onBack, properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false, dismissOnClickOutside = false)) {
        // The window inherits the board's scale; only the margin for the TV's edges is added here.
        Box(Modifier.fillMaxSize().edgeInset(edges)) { content() }
    }
}

/** Draws [percent] percent in from each edge (for TVs that cut the edges off). */
private fun Modifier.edgeInset(percent: Int) = layout { m, c ->
    val dx = (c.maxWidth * percent / 100f).toInt()
    val dy = (c.maxHeight * percent / 100f).toInt()
    val p = m.measure(c.offset(-2 * dx, -2 * dy))
    layout(c.maxWidth, c.maxHeight) { p.place(dx, dy) }
}

/** Focus a button once it's on screen (the first try can come before it's attached). */
@Composable
private fun FocusWhenReady(focus: FocusRequester, key: Any) {
    LaunchedEffect(key) {
        repeat(20) {
            delay(100)
            if (runCatching { focus.requestFocus() }.isSuccess) return@LaunchedEffect
        }
    }
}

@Composable
private fun ViewFrame(title: String, look: Look, onBack: () -> Unit, start: FocusRequester? = null, bleed: Boolean = false, content: @Composable () -> Unit) {
    val focus = remember { FocusRequester() }
    Overlay(onBack) {
        // With [bleed], a scrolling list runs on to the screen's bottom edge (it adds its own
        // space at the end) instead of stopping short above a strip of background.
        Column(Modifier.fillMaxSize().background(look.bg).padding(start = 48.dp, end = 48.dp, top = 28.dp, bottom = if (bleed) 0.dp else 28.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(title, Modifier.weight(1f), color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 34.sp)
                TvButton("Back", look, Modifier.focusRequester(focus), onClick = onBack)
            }
            Spacer(Modifier.height(16.dp))
            Box(Modifier.weight(1f).fillMaxWidth()) { content() }
        }
    }
    // The selection starts on the view's own content when it has some (the first app), else on Back.
    FocusWhenReady(start ?: focus, title)
}

/** A long list, moved through with the remote (each entry takes focus, so it scrolls). */
@Composable
private fun ListView(title: String, look: Look, onBack: () -> Unit, content: @Composable () -> Unit) {
    ViewFrame(title, look, onBack) {
        Box(Modifier.fillMaxHeight().widthIn(max = 900.dp).fillMaxWidth().clip(RoundedCornerShape(28.dp)).background(look.card).padding(24.dp)) {
            LazyColumn { item { Column(Modifier.focusable()) { content() } } }
        }
    }
}

@Composable
private fun MapView(prefs: Prefs, api: Api, look: Look, focusOn: String? = null, onBack: () -> Unit) {
    val res by produceState<MembersResponse?>(null) {
        while (true) { value = runCatching { api.members(0) }.getOrDefault(value); delay(30_000) }
    }
    // Who the map is zoomed to ("" = everyone), and a counter so choosing again re-centers.
    var chosen by remember { mutableStateOf(focusOn.orEmpty()) }
    var seq by remember { mutableIntStateOf(1) }
    val first = remember { FocusRequester() }
    ViewFrame("Map", look, onBack, start = first) {
        val r = res
        if (r == null) { Empty("Loading…", look); return@ViewFrame }
        val people = r.members.filter { it.access != "display" && it.role != "dependent" }
        val who = people.find { it.id == chosen }
        val loc = who?.loc
        Row(Modifier.fillMaxSize(), horizontalArrangement = Arrangement.spacedBy(18.dp)) {
            LazyColumn(Modifier.width(230.dp).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(6.dp)) {
                item {
                    PersonRow("Everyone", "${people.count { it.loc != null }} on the map", null, look, chosen.isEmpty(), if (chosen.isEmpty()) Modifier.focusRequester(first) else Modifier) { chosen = ""; seq++ }
                }
                items(people, key = { it.id }) { p ->
                    PersonRow(p.name, if (p.loc == null) "No location yet" else Seen.where(p), p, look, p.id == chosen,
                        if (p.id == chosen) Modifier.focusRequester(first) else Modifier) { chosen = p.id; seq++ }
                }
            }
            Box(Modifier.weight(1f).fillMaxHeight().clip(RoundedCornerShape(24.dp))) {
                OsmMap(
                    members = people.filter { it.loc != null && !it.paused },
                    tiles = MapStyles.resolve(prefs.mapStyle, LocalDarkTheme.current, r.server.tileUrl, r.server.tileUrlDark, r.server.tileAttribution, prefs.dimMap),
                    camera = if (loc != null) CameraCommand.Center(loc.lat, loc.lon, seq) else CameraCommand.FitAll(seq),
                    statusOf = { Seen.where(it) },
                    places = r.places,
                    modifier = Modifier.fillMaxSize(),
                    // Keep the chosen person in the middle as they move.
                    follow = who?.takeIf { it.loc != null }?.id,
                )
            }
        }
    }
}

/** A person in the map's list (or "Everyone"): choose one to zoom the map to them. */
@Composable
private fun PersonRow(name: String, sub: String, p: Member?, look: Look, chosen: Boolean, modifier: Modifier, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    Row(
        modifier.fillMaxWidth().tvFocus(look, if (chosen) look.accent.copy(alpha = .22f) else look.card, 16.dp, grow = 1.03f, fill = true) { focused = it }
            .clickable(onClick = onClick).padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(34.dp).clip(CircleShape).background(if (p != null) Color(parseColor(p.color)) else look.accent), contentAlignment = Alignment.Center) {
            if (p != null) Text(p.emoji.ifEmpty { initialOf(p.name) }, color = Color.White, fontSize = 16.sp)
            else Icon(Icons.Filled.LocationOn, null, tint = look.onAccent, modifier = Modifier.size(20.dp))
        }
        Column(Modifier.padding(start = 10.dp)) {
            Text(name, color = if (focused) look.onAccent else look.ink, fontSize = 16.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(sub, color = if (focused) look.onAccent.copy(alpha = .8f) else look.soft, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

/**
 * Assistant by voice: the remote's microphone (the TV's own speech recognizer), then
 * Assistant's answer, on screen and read aloud. It acts as the TV, with a display's permissions.
 */
@Composable
private fun AssistantView(prefs: Prefs, api: Api, look: Look, onBack: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var heard by remember { mutableStateOf("") }
    var answer by remember { mutableStateOf("") }
    var state by remember { mutableStateOf("ready") } // ready, listening, thinking, answered, nomic
    // Steward's face shows what he's doing: looking up while he listens, his eye circling while he thinks.
    LaunchedEffect(state) {
        StewardEye.mood = when (state) { "listening" -> StewardEye.Mood.Listening; "thinking" -> StewardEye.Mood.Thinking; else -> StewardEye.Mood.Idle }
    }
    DisposableEffect(Unit) { onDispose { StewardEye.mood = StewardEye.Mood.Idle } }
    fun ask(text: String) {
        if (text.isBlank()) { state = "ready"; return }
        heard = text; answer = ""; state = "thinking"
        scope.launch {
            runCatching { api.assistantSay(text, "display") }
                .onSuccess { st ->
                    answer = st.msgs.lastOrNull { it.role == "assistant" }?.text.orEmpty()
                    state = "answered"
                    launch { Voice.speak(context, prefs, answer) }
                }
                .onFailure { answer = it.message ?: "Steward couldn't answer"; state = "answered" }
        }
    }
    val listen = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { res ->
        ask(res.data?.getStringArrayListExtra(RecognizerIntent.EXTRA_RESULTS)?.firstOrNull().orEmpty())
    }
    fun start() {
        Voice.stop()
        val i = Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH)
            .putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
            .putExtra(RecognizerIntent.EXTRA_PROMPT, "Ask Steward")
        try { listen.launch(i); state = "listening" } catch (_: ActivityNotFoundException) { state = "nomic" }
    }
    LaunchedEffect(Unit) {
        runCatching { api.assistantClear() } // each question on the TV starts fresh
        start()
    }
    val focus = remember { FocusRequester() }
    ViewFrame("Steward", look, { Voice.stop(); onBack() }) {
        Row(horizontalArrangement = Arrangement.spacedBy(36.dp), verticalAlignment = Alignment.Top) {
        // Steward in full, big enough to see from the sofa.
        StewardOrb(prefs, "display", 180.dp, ring = false, interactive = false)
        Column(Modifier.widthIn(max = 1000.dp), verticalArrangement = Arrangement.spacedBy(18.dp)) {
            if (heard.isNotEmpty()) Text("“$heard”", color = look.soft, fontSize = 24.sp, fontFamily = Serif)
            when (state) {
                "listening" -> Text("Listening…", color = look.soft, fontSize = 24.sp)
                "thinking" -> Text("Thinking…", color = look.soft, fontSize = 24.sp)
                "answered" -> Text(answer, color = look.ink, fontSize = 30.sp, lineHeight = 40.sp, fontFamily = Serif)
                "nomic" -> Text("This TV has no speech recognizer for Steward to listen with.", color = look.soft, fontSize = 22.sp)
                else -> Text("Press Ask, then speak into the remote.", color = look.soft, fontSize = 22.sp)
            }
            if (state != "nomic") TvButton(if (heard.isEmpty()) "Ask" else "Ask again", look, Modifier.focusRequester(focus), icon = Icons.Filled.Mic) { start() }
        }
        }
    }
    if (state == "answered") FocusWhenReady(focus, heard)
}

// ---- settings: the screen, the launcher, the side buttons, and the remote helper

@Composable
@OptIn(ExperimentalFoundationApi::class)
private fun SettingsView(config: TvConfig, installed: List<TvApp>, modules: Set<String>, board: JSONObject?, look: Look, onBack: () -> Unit) {
    val context = LocalContext.current
    var helperOn by remember { mutableStateOf(TvRemoteService.enabled(context)) }
    LaunchedEffect(Unit) { while (true) { helperOn = TvRemoteService.enabled(context); delay(1500) } }
    var override by remember { mutableStateOf(TvRemoteSettings.override(context)) }
    var boot by remember { mutableStateOf(TvRemoteSettings.boot(context)) }
    var keys by remember { mutableStateOf(TvRemoteSettings.keys(context)) }
    var learning by remember { mutableStateOf(false) }
    var learned by remember { mutableStateOf<Int?>(null) }
    var hiddenMenu by remember { mutableStateOf<String?>(null) }
    DisposableEffect(Unit) { onDispose { TvNav.capture = null } }
    fun open(i: Intent, otherwise: String) {
        try { context.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) } catch (_: ActivityNotFoundException) { Toast.makeText(context, otherwise, Toast.LENGTH_LONG).show() }
    }
    var sheet by remember { mutableStateOf<String?>(null) } // modules, hidden, saver, buttons
    // Kept out here, so changing how the board fits the screen (which redraws everything at a
    // new size) leaves the list where it was, with Less or More still selected.
    val listState = rememberLazyListState()
    val fitLess = remember { FocusRequester() }
    val fitMore = remember { FocusRequester() }
    var fitUsed by remember { mutableStateOf<FocusRequester?>(null) }
    LaunchedEffect(config.edges) {
        val f = fitUsed ?: return@LaunchedEffect
        repeat(10) { delay(80); if (runCatching { f.requestFocus() }.isSuccess) return@LaunchedEffect }
    }
    ViewFrame("Settings", look, onBack, bleed = true) {
        CompositionLocalProvider(LocalBringIntoViewSpec provides CalmScroll) {
        LazyColumn(Modifier.widthIn(max = 860.dp).fillMaxHeight(), state = listState, verticalArrangement = Arrangement.spacedBy(4.dp), contentPadding = PaddingValues(start = 6.dp, end = 6.dp, top = 10.dp, bottom = 64.dp)) {
            item { Heading("This device", look) }
            item {
                val m = LauncherDevice.mode(context) ?: LauncherMode.Tv
                OpenRow("Mode: ${m.title}", m.blurb + " Changing it forgets everything on this device and starts setup again.", look) { sheet = "mode" }
            }
            if (LauncherDevice.mode(context) == LauncherMode.Kids) item {
                val names = config.serverKids.mapNotNull { id -> objs(board?.optJSONObject("members")?.optJSONArray("members")).find { it.optString("id") == id }?.optString("name") }
                SettingRow(if (config.serverMode == "kids" && names.isNotEmpty()) "For ${names.joinToString(" and ")}"
                    else "Who it's for: not chosen yet",
                    if (config.serverMode == "kids" && names.isNotEmpty()) "Their own chores, routines and events show here, with the family's. A parent changes who in Settings → Modules → Family display on the web."
                    else "A parent chooses which child (or children) in Settings → Modules → Family display on the web. Until then it shows the family's things only.", look) {}
            }
            if (LauncherDevice.mode(context) == LauncherMode.Kids) item {
                val usage = ScreenGuard.hasUsageAccess(context)
                SettingRow("Screen time: usage access", if (usage) "On. The launcher can count time in each app."
                    else "Off. Turn it on so screen time limits and bedtime work.", look) {
                    if (!usage) TvButton("Turn on", look) {
                        runCatching { context.startActivity(android.content.Intent(android.provider.Settings.ACTION_USAGE_ACCESS_SETTINGS).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK)) }
                    }
                }
            }
            if (LauncherDevice.mode(context) == LauncherMode.Kids) item {
                val over = ScreenGuard.canBringBack(context)
                SettingRow("Screen time: come back to the launcher", if (over) "On. When time's up, the launcher comes back to the front."
                    else "Off. Turn on \"Display over other apps\" so the launcher can close an app when time's up.", look) {
                    if (!over) TvButton("Turn on", look) {
                        runCatching { context.startActivity(android.content.Intent(android.provider.Settings.ACTION_MANAGE_OVERLAY_PERMISSION, android.net.Uri.parse("package:" + context.packageName)).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK)) }
                    }
                }
            }
            item {
                SettingRow("Android settings", if (KidsLock.open) "Wi-Fi, sound, accounts and the rest. Behind the parent PIN, like this page." else "Wi-Fi, sound, accounts and the rest.", look) {
                    TvButton("Open", look) { runCatching { context.startActivity(android.content.Intent(android.provider.Settings.ACTION_SETTINGS).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK)) } }
                }
            }
            item { Heading("The launcher", look) }
            item {
                SettingRow("Tiles on the launcher", "Up to ${config.slots} along the bottom.", look) {
                    Stepper(look, config.slots > 1, config.slots < 6, { config.changeSlots(config.slots - 1) }, { config.changeSlots(config.slots + 1) })
                }
            }
            item { OpenRow("Quick Access Modules", "The buttons down the right side: " + SIDE_BUTTONS.filter { (id) -> id in config.side && available(id, modules, board) }.joinToString(", ") { it.second }.ifEmpty { "none" } + ".", look) { sheet = "modules" } }
            if (config.hidden.isNotEmpty()) item { OpenRow("Hidden apps", "${config.hidden.size} hidden from Apps. Open them from here.", look) { sheet = "hidden" } }
            item { Heading("Screen saver", look) }
            item {
                OpenRow("Screen saver", if (config.saverMinutes == 0) "Off." else "After ${config.saverMinutes} minutes: ${saverKindName(config.saverKind)}.", look) { sheet = "saver" }
            }
            item {
                SwitchRow("Family updates over the screen saver", "What happens (arrivals, chores done) pops up in a corner for a few seconds.", config.popSaver, true, look) { config.setPops(saver = !config.popSaver) }
            }
            item {
                SwitchRow("Family updates over the home screen", "The same, while the board is showing.", config.popHome, true, look) { config.setPops(home = !config.popHome) }
            }
            item { Heading("Home and remote", look) }
            item {
                SettingRow("Remote helper", if (helperOn) "On." else "Off. In the TV's Accessibility settings, switch on FamLogic Launcher remote.", look, Icons.Filled.Accessibility) {
                    TvButton("Accessibility settings", look) { open(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS), "This TV has no Accessibility settings") }
                }
            }
            item {
                SwitchRow("Override current launcher", "Opens FamLogic instead of the TV's own home screen, and on Home. Useful if you can't change or uninstall the stock one.",
                    override, helperOn, look, Icons.Filled.Accessibility) { override = !override; TvRemoteSettings.setOverride(context, override) }
            }
            item {
                SwitchRow("Start when the TV turns on", "Opens FamLogic after the TV starts up.", boot, helperOn, look, Icons.Filled.Accessibility) {
                    boot = !boot; TvRemoteSettings.setBoot(context, boot)
                }
            }
            item {
                OpenRow("Remote buttons", if (!helperOn) "Needs the remote helper." else if (keys.isEmpty()) "Give a remote button a new job: an app, FamLogic or Steward." else keys.entries.joinToString(", ") { TvRemoteSettings.keyName(it.key) + ": " + actionName(it.value, installed).lowercase() } + ".",
                    look, Icons.Filled.Accessibility, enabled = helperOn) { sheet = "buttons" }
            }
            item {
                SettingRow("Make FamLogic the home app", "On TVs that let you choose a home app. Google TV keeps going back to its own, so switch on Override current launcher above as well.", look) {
                    TvButton("Choose", look) { open(Intent(Settings.ACTION_HOME_SETTINGS), "This TV doesn't let you choose: use Override current launcher") }
                }
            }
            item { Heading("The screen", look) }
            item {
                // The app's themes, with Hannah's last; a kids' tablet shows the children's names for them.
                val child = LauncherDevice.mode(context) == LauncherMode.Kids
                val name = Palette.entries.find { it.id == config.colors }?.label(child) ?: "Sun and moon"
                SettingRow("Colors", "$name. Sun and moon follows the time of day.", look) {
                    TvButton("Change", look) { sheet = "colors" }
                }
            }
            item {
                SettingRow("Fit to the screen", "If the TV cuts off the edges, draw further in: ${config.edges}%.", look) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        TvButton("Less", look, Modifier.focusRequester(fitLess), enabled = config.edges > 0) { fitUsed = fitLess; config.changeEdges(config.edges - 1) }
                        TvButton("More", look, Modifier.focusRequester(fitMore), enabled = config.edges < 10) { fitUsed = fitMore; config.changeEdges(config.edges + 1) }
                    }
                }
            }
        }
        }
    }
    val scope = rememberCoroutineScope()
    var forgetting by remember { mutableStateOf(false) }
    var pin by remember { mutableStateOf("") }
    var pinError by remember { mutableStateOf("") }
    when (sheet) {
        "colors" -> TvSheet("Colors", look, { sheet = null }) { first ->
            val child = LauncherDevice.mode(context) == LauncherMode.Kids
            val choices = listOf("sun" to "Sun and moon") + Palette.shown.map { it.id to it.label(child) }
            choices.forEachIndexed { i, (id, label) ->
                item(key = "c$id") {
                    MenuRow((if (config.colors == id) "✓  " else "     ") + label, look, if (i == 0) Modifier.focusRequester(first) else Modifier) { config.changeColors(id) }
                }
            }
        }
        "mode" -> TvSheet("Mode", look, { sheet = null }) { first ->
            val now = LauncherDevice.mode(context) ?: LauncherMode.Tv
            LauncherMode.offered(now).forEachIndexed { i, m ->
                item(key = m.id) {
                    val sub = when { m == now -> "This device now. " + m.blurb; !m.ready -> m.blurb + " Still being built."; else -> m.blurb }
                    OpenRow(m.title, sub, look, enabled = m.ready && m != now, modifier = if (i == 1) Modifier.focusRequester(first) else Modifier) { sheet = "mode:" + m.id }
                }
            }
        }
        "modules" -> TvSheet("Quick Access Modules", look, { sheet = null }) { first ->
            SIDE_BUTTONS.filter { (id) -> available(id, modules, board) }.forEachIndexed { i, (id, label) ->
                item(key = id) { SwitchRow(label, SIDE_BLURBS[id].orEmpty(), id in config.side, true, look, modifier = if (i == 0) Modifier.focusRequester(first) else Modifier) { config.toggleSide(id) } }
            }
        }
        "hidden" -> TvSheet("Hidden apps", look, { sheet = null }) { first ->
            val hidden = installed.filter { it.pkg in config.hidden }
            if (hidden.isEmpty()) item { Text("No hidden apps.", color = look.soft, fontSize = 16.sp) }
            hidden.forEachIndexed { i, app ->
                item(key = app.pkg) { AppRow(app, look, if (i == 0) Modifier.focusRequester(first) else Modifier) { hiddenMenu = app.pkg } }
            }
        }
        in LauncherMode.entries.map { "mode:" + it.id } -> {
            val to = LauncherMode.of(sheet!!.removePrefix("mode:"))!!
            TvSheet("Change to ${to.title}?", look, { if (!forgetting) sheet = null }) { first ->
                item {
                    Text("This device forgets everything: it leaves the family, its settings and launcher tiles are cleared, and setup starts again as ${to.title}. A parent will need to pair it again.", color = look.ink, fontSize = 18.sp)
                }
                item {
                    OutlinedTextField(pin, { pin = it.filter(Char::isDigit).take(8); pinError = "" }, label = { Text("Parent PIN") }, singleLine = true,
                        visualTransformation = androidx.compose.ui.text.input.PasswordVisualTransformation(),
                        keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.NumberPassword),
                        modifier = Modifier.padding(top = 8.dp).widthIn(max = 320.dp))
                    if (pinError.isNotEmpty()) Text(pinError, color = Color(0xFFFF8A8A), fontSize = 16.sp)
                }
                item {
                    Row(Modifier.padding(top = 12.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        TvButton("Cancel", look, Modifier.focusRequester(first), enabled = !forgetting) { sheet = null }
                        TvButton(if (forgetting) "Forgetting…" else "Forget everything and start over", look, enabled = !forgetting) {
                            forgetting = true
                            scope.launch {
                                // The parent PIN, checked by the server (if the family has one set).
                                val p = Prefs(context)
                                val ok = try { Api(p.serverUrl, p.token).checkPin(pin); true } catch (e: ApiException) {
                                    if (e.status == 404) true else { pinError = e.message ?: "That's not the parent PIN"; false }
                                } catch (e: Exception) { pinError = "Couldn't reach the family server to check the PIN"; false }
                                if (!ok) { forgetting = false; return@launch }
                                LauncherDevice.forgetEverything(context)
                                LauncherDevice.setMode(context, to)
                                (context as? android.app.Activity)?.recreate()
                            }
                        }
                    }
                }
            }
        }
        "saver" -> SaverSheet(config, board, look, onTry = { sheet = null; onBack(); TvSaver.on = true }) { sheet = null }
        "buttons" -> TvSheet("Remote buttons", look, { learning = false; TvNav.capture = null; sheet = null }) { first ->
            if (learning) {
                item {
                    Column(Modifier.fillMaxWidth().padding(vertical = 24.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
                        Text("Press the button on the remote you'd like to use", color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 26.sp)
                        Text("Any button but the arrows, OK and Back.", color = look.soft, fontSize = 16.sp)
                        TvButton("Cancel", look, Modifier.focusRequester(first)) { learning = false; TvNav.capture = null }
                    }
                }
            } else {
                item { MenuRow("Add a button", look, Modifier.focusRequester(first)) { learning = true; TvNav.capture = { code -> learning = false; learned = code } } }
                if (keys.isEmpty()) item { Text("No buttons with a new job yet.", Modifier.padding(8.dp), color = look.soft, fontSize = 15.sp) }
                keys.entries.toList().forEach { (code, action) ->
                    item(key = "k$code") {
                        SettingRow(TvRemoteSettings.keyName(code), actionName(action, installed), look) {
                            TvButton("Remove", look) { keys = keys - code; TvRemoteSettings.setKeys(context, keys) }
                        }
                    }
                }
            }
        }
    }
    hiddenMenu?.let { pkg ->
        val app = installed.find { it.pkg == pkg }
        if (app == null) hiddenMenu = null
        else TvMenu(app.label, listOf<Pair<String, () -> Unit>>(
            "Open" to { launch(context, pkg) },
            "Show in Apps again" to {
                config.unhide(pkg)
                if (pkg in config.serverHidden) Toast.makeText(context, "A grown-up hid this one for this display. They can show it again from the web console.", Toast.LENGTH_LONG).show()
            },
            "App info" to { open(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:$pkg")), "This TV has no app info screen") },
            "Uninstall" to { open(Intent(Intent.ACTION_DELETE, Uri.parse("package:$pkg")), "This TV can't uninstall from here") },
        ), look) { hiddenMenu = null }
    }
    learned?.let { code ->
        ActionPicker(TvRemoteSettings.keyName(code), installed, look, onPick = { a -> keys = keys + (code to a); TvRemoteSettings.setKeys(context, keys); learned = null }) { learned = null }
    }
}

private fun actionName(action: String, installed: List<TvApp>) = when {
    action == "home" -> "Opens FamLogic"
    action == "steward" -> "Asks Steward"
    else -> "Opens " + (installed.find { it.pkg == action.removePrefix("app:") }?.label ?: action.removePrefix("app:"))
}

@Composable
private fun SettingRow(title: String, sub: String, look: Look, icon: ImageVector? = null, action: @Composable () -> Unit) {
    Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(18.dp)).background(look.card).padding(horizontal = 18.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
        if (icon != null) Icon(icon, null, tint = look.accent, modifier = Modifier.padding(end = 12.dp).size(22.dp))
        Column(Modifier.weight(1f).padding(end = 12.dp)) {
            Text(title, color = look.ink, fontSize = 18.sp)
            if (sub.isNotEmpty()) Text(sub, color = look.soft, fontSize = 14.sp)
        }
        action()
    }
}

/** A settings row that opens a popup of its own. */
@Composable
private fun OpenRow(title: String, sub: String, look: Look, icon: ImageVector? = null, enabled: Boolean = true, modifier: Modifier = Modifier, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    Row(
        modifier.fillMaxWidth().tvFocus(look, look.card, 18.dp, grow = 1.02f, fill = true) { focused = it }.clickable(enabled = enabled, onClick = onClick).padding(horizontal = 18.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        val ink = if (focused) look.onAccent else if (enabled) look.ink else look.soft
        if (icon != null) Icon(icon, null, tint = if (focused) look.onAccent else look.accent, modifier = Modifier.padding(end = 12.dp).size(22.dp))
        Column(Modifier.weight(1f).padding(end = 12.dp)) {
            Text(title, color = ink, fontSize = 18.sp)
            if (sub.isNotEmpty()) Text(sub, color = if (focused) look.onAccent.copy(alpha = .8f) else look.soft, fontSize = 14.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        Text("›", color = ink, fontSize = 26.sp)
    }
}

/** A popup over Settings: a title and a list, with the first entry selected. */
@Composable
@OptIn(ExperimentalFoundationApi::class)
private fun TvSheet(title: String, look: Look, onDismiss: () -> Unit, content: LazyListScope.(first: FocusRequester) -> Unit) {
    val first = remember { FocusRequester() }
    Overlay(onDismiss) {
        Box(Modifier.fillMaxSize().background(Color(0xB3000000)), contentAlignment = Alignment.Center) {
            Column(Modifier.widthIn(min = 480.dp, max = 760.dp).fillMaxHeight(.86f).clip(RoundedCornerShape(28.dp)).background(look.bg).padding(24.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(title, Modifier.weight(1f), color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 28.sp)
                    TvButton("Done", look, onClick = onDismiss)
                }
                Spacer(Modifier.height(12.dp))
                CompositionLocalProvider(LocalBringIntoViewSpec provides CalmScroll) {
                    LazyColumn(Modifier.fillMaxWidth().weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(6.dp)) { content(first) }
                }
            }
        }
    }
    FocusWhenReady(first, title)
}

@Composable
private fun SwitchRow(title: String, sub: String, on: Boolean, enabled: Boolean, look: Look, icon: ImageVector? = null, modifier: Modifier = Modifier, onToggle: () -> Unit) {
    Row(
        modifier.fillMaxWidth().tvFocus(look, look.card, 18.dp, grow = 1.02f).clickable(enabled = enabled, onClick = onToggle).padding(horizontal = 18.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (icon != null) Icon(icon, null, tint = look.accent, modifier = Modifier.padding(end = 12.dp).size(22.dp))
        Column(Modifier.weight(1f).padding(end = 12.dp)) {
            Text(title, color = if (enabled) look.ink else look.soft, fontSize = 18.sp)
            if (sub.isNotEmpty()) Text(sub, color = look.soft, fontSize = 14.sp)
        }
        Switch(on, null, enabled = enabled, colors = accentSwitch())
    }
}

@Composable
private fun Stepper(look: Look, canLess: Boolean, canMore: Boolean, less: () -> Unit, more: () -> Unit) {
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        TvButton("Less", look, enabled = canLess, onClick = less)
        TvButton("More", look, enabled = canMore, onClick = more)
    }
}

/** What a remapped button does: FamLogic, Assistant, or an app. */
@Composable
private fun ActionPicker(key: String, installed: List<TvApp>, look: Look, onPick: (String) -> Unit, onDismiss: () -> Unit) {
    val options = listOf<Pair<String, () -> Unit>>("Open FamLogic" to { onPick("home") }, "Ask Steward" to { onPick("steward") }) +
        installed.map { app -> "Open ${app.label}" to { onPick("app:" + app.pkg) } }
    TvMenu(key, options, look, onDismiss)
}

// ---- the app drawer: every app on the TV

@Composable
@OptIn(ExperimentalFoundationApi::class)
private fun AppDrawer(installed: List<TvApp>, look: Look, pickFor: Int?, onPick: (String) -> Unit, onMenu: (String) -> Unit, onBack: () -> Unit) {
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
private fun AppRow(app: TvApp, look: Look, modifier: Modifier = Modifier, onClick: () -> Unit) {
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
private fun AppMenu(app: TvApp, config: TvConfig, look: Look, hasPicture: Boolean, onPicture: () -> Unit, onOwnPicture: () -> Unit, onDone: () -> Unit) {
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

// ---- quiet time and messages

@Composable
private fun QuietScreen(q: JSONObject, onEnd: () -> Unit) {
    val focus = remember { FocusRequester() }
    Overlay(onBack = {}) {
        Box(Modifier.fillMaxSize().background(Color(0xFF0E0D16)), contentAlignment = Alignment.Center) {
            Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(18.dp)) {
                Icon(Icons.Filled.NightsStay, null, tint = Color(0xFFB8A9E8), modifier = Modifier.size(120.dp))
                Text("Quiet time", color = Color(0xFFE6E1F5), fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 64.sp)
                val until = q.optLong("until")
                Text(listOfNotNull(if (until > 0) "until ${time(until)}" else null, q.optString("by").takeIf { it.isNotEmpty() }?.let { "from $it" }).joinToString(", ").replaceFirstChar { it.uppercase() },
                    color = Color(0xFF9A93B5), fontSize = 26.sp)
                Spacer(Modifier.height(20.dp))
                TvButton("End quiet time", QUIET_LOOK, Modifier.focusRequester(focus), onClick = onEnd)
            }
        }
    }
    FocusWhenReady(focus, Unit)
}

@Composable
private fun MessageCard(prefs: Prefs, m: JSONObject, onOk: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val focus = remember { FocusRequester() }
    val id = m.optString("id")
    // It rises into view with a soft ping, rather than just appearing.
    val shown = remember(id) { MutableTransitionState(false).apply { targetState = true } }
    LaunchedEffect(id) {
        runCatching { MediaPlayer.create(context, R.raw.ping)?.apply { setOnCompletionListener { it.release() }; start() } }
    }
    Overlay(onBack = { Voice.stop(); onOk() }) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            AnimatedVisibility(shown, Modifier.fillMaxSize(), enter = fadeIn(tween(400))) {
                Box(Modifier.fillMaxSize().background(Color(0x99000000)))
            }
            AnimatedVisibility(shown, enter = slideInVertically(tween(600, easing = FastOutSlowInEasing)) { it / 2 } + fadeIn(tween(450))) {
                Column(
                    Modifier.widthIn(max = 820.dp).clip(RoundedCornerShape(32.dp)).background(Color(0xFFFFFBF2)).padding(44.dp),
                    horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(20.dp),
                ) {
                    Text("From ${m.optString("from")}", color = Color(0xFF6F5AA8), fontSize = 24.sp, fontWeight = FontWeight.SemiBold)
                    Text(m.optString("text"), color = Color(0xFF2A2638), fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 46.sp, lineHeight = 54.sp)
                    Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                        TvButton("OK", CREAM_LOOK, Modifier.focusRequester(focus)) { Voice.stop(); onOk() }
                        TvButton("Read aloud", CREAM_LOOK, icon = Icons.AutoMirrored.Filled.VolumeUp) { scope.launch { Voice.speak(context, prefs, m.optString("text"), m.optString("voice")) } }
                    }
                }
            }
        }
    }
    FocusWhenReady(focus, id)
}

// ---- the launcher: the TV's apps, as big pictures

/** Apps to start with, if the TV has them: Jellyfin, Spotify and SmartTube. */
private val SUGGESTED_APPS = listOf("org.jellyfin.androidtv", "com.spotify.tv.android", "com.teamsmart.videomanager.tv", "com.liskovsoft.smarttubetv.beta", "com.liskovsoft.smarttubetv")

/** An app on the TV, with its banner (or, without one, its icon) ready to draw. */
private data class TvApp(val pkg: String, val label: String, val banner: ImageBitmap?, val icon: ImageBitmap?)

private fun installedApps(context: Context): List<TvApp> {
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

private fun launch(context: Context, pkg: String) {
    val pm = context.packageManager
    if (!ScreenGuard.mayOpen(context, pkg, runCatching { pm.getApplicationLabel(pm.getApplicationInfo(pkg, 0)).toString() }.getOrDefault("this app"))) return
    val i = pm.getLeanbackLaunchIntentForPackage(pkg) ?: pm.getLaunchIntentForPackage(pkg) ?: return
    context.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
}

@Composable
private fun Launcher(api: Api, config: TvConfig, installed: List<TvApp>, serverApps: JSONArray?, look: Look, onMenu: (String) -> Unit) {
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
                Text("Add apps here from Apps: hold OK on one and choose Add to the launcher.", color = look.soft, fontSize = 15.sp)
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
private fun launcherApps(config: TvConfig, installed: List<TvApp>): List<TvApp> =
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

/**
 * Pressing OK opens; holding OK (the remote repeats the key) opens the menu instead. Handled
 * here from the key itself, so it works the same on every remote; touch and mice still work.
 */
@OptIn(ExperimentalFoundationApi::class)
private fun Modifier.tvClickable(onClick: () -> Unit, onLongClick: () -> Unit): Modifier = composed {
    var held by remember { mutableStateOf(false) }
    onPreviewKeyEvent { e ->
        val k = e.nativeKeyEvent
        if (k.keyCode != KeyEvent.KEYCODE_DPAD_CENTER && k.keyCode != KeyEvent.KEYCODE_ENTER && k.keyCode != KeyEvent.KEYCODE_NUMPAD_ENTER) return@onPreviewKeyEvent false
        when (k.action) {
            KeyEvent.ACTION_DOWN -> {
                if (k.repeatCount == 0) held = false
                else if (!held) { held = true; onLongClick() }
                true
            }
            KeyEvent.ACTION_UP -> { if (!held) onClick(); held = false; true }
            else -> false
        }
    }.combinedClickable(onClick = onClick, onLongClick = onLongClick)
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

// ---- the screen saver, and family updates popping up

/** Whether the screen saver is up, and when the remote was last used. */
object TvSaver {
    var on by mutableStateOf(false)
    @Volatile var lastInput = SystemClock.elapsedRealtime()
    /** OK is still held from waking the assistant on the screen saver. */
    @Volatile var swallow = false
    fun touch() { lastInput = SystemClock.elapsedRealtime() }
}

private fun saverKindName(kind: String) = when (kind) {
    "photos" -> "family photos"; "stream" -> "the photo link"; "theme" -> "a theme"; "mix" -> "a mix"; else -> "the family clock"
}

@Composable
private fun SaverSheet(config: TvConfig, board: JSONObject?, look: Look, onTry: () -> Unit, onDismiss: () -> Unit) {
    val photos = board?.optJSONArray("photos")?.length() ?: 0
    val stream = board?.optBoolean("stream") == true
    TvSheet("Screen saver", look, onDismiss) { first ->
        item { Heading("Starts after", look) }
        item {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                listOf(0 to "Off", 5 to "5 min", 10 to "10 min", 15 to "15 min", 30 to "30 min").forEachIndexed { i, (m, t) ->
                    TvButton(t, look, if (i == 0) Modifier.focusRequester(first) else Modifier, selected = config.saverMinutes == m) { config.setSaver(minutes = m) }
                }
            }
        }
        item { Heading("Shows", look) }
        val kinds = listOf(
            "clock" to "Family clock: the time, drifting slowly, with what's next and who's home",
            "photos" to "Family photos: ${if (photos == 0) "none yet (add them on the console's TV page)" else "$photos in the album"}",
            "stream" to "Photo link: ${if (stream) "pictures from the link set on the console" else "none set (add one on the console's TV page)"}",
            "theme" to "A theme: a slow gradient, a starry sky, or the season",
            "mix" to "A mix: a few minutes of each",
        )
        kinds.forEach { (k, label) ->
            item(key = "k$k") { MenuRow((if (config.saverKind == k) "✓  " else "     ") + label, look) { config.setSaver(kind = k) } }
        }
        if (config.saverKind == "theme" || config.saverKind == "mix") {
            item { Heading("Theme", look) }
            item {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    listOf("gradient" to "Gradient", "stars" to "Starry sky", "seasonal" to "The season").forEach { (k, t) ->
                        TvButton(t, look, selected = config.saverTheme == k) { config.setSaver(theme = k) }
                    }
                }
            }
        }
        item { Spacer(Modifier.height(8.dp)) }
        item { TvButton("Try it now", look, onClick = onTry) }
        item { Text("Any button wakes the TV. Hold OK to ask Steward, even from the screen saver.", Modifier.padding(top = 6.dp), color = look.soft, fontSize = 14.sp) }
    }
}

/** The screen saver itself. A mix moves on every three minutes. */
@Composable
private fun ScreenSaver(config: TvConfig, board: JSONObject?, api: Api, names: Map<String, String>) {
    val photoIds = objs(board?.optJSONArray("photos")).map { it.optString("id") }
    val hasStream = board?.optBoolean("stream") == true
    var stream by remember { mutableStateOf(emptyList<String>()) }
    LaunchedEffect(hasStream) {
        if (hasStream) runCatching { api.call("GET", "/api/display/stream") }.onSuccess { stream = strs(it.optJSONArray("pictures")) }
    }
    val choices = buildList {
        add("clock")
        if (photoIds.isNotEmpty()) add("photos")
        if (stream.isNotEmpty()) add("stream")
        add("theme")
    }
    var turn by remember { mutableIntStateOf(0) }
    LaunchedEffect(config.saverKind) { if (config.saverKind == "mix") while (true) { delay(180_000); turn++ } }
    val kind = when (val k = config.saverKind) {
        "mix" -> choices[turn % choices.size]
        "photos" -> if (photoIds.isNotEmpty()) k else "clock"
        "stream" -> if (stream.isNotEmpty()) k else "clock"
        else -> k
    }
    val shown = remember { MutableTransitionState(false).apply { targetState = true } }
    AnimatedVisibility(shown, enter = fadeIn(tween(1500))) {
        Box(Modifier.fillMaxSize().background(Color.Black)) {
            when (kind) {
                "photos" -> PhotoShow(photoIds.map { "/api/display/photos/$it" }, api)
                "stream" -> PhotoShow(stream, api)
                "theme" -> ThemeSaver(config.saverTheme)
                else -> FamilyClock(board, names)
            }
            if (kind != "clock") Text(time(System.currentTimeMillis()), Modifier.align(Alignment.TopEnd).padding(36.dp), color = Color.White.copy(alpha = .8f),
                fontFamily = Serif, fontSize = 44.sp, style = androidx.compose.ui.text.TextStyle(shadow = androidx.compose.ui.graphics.Shadow(Color.Black, blurRadius = 12f)))
            // Steward stays on the screen saver: his face in the corner (not a button: holding OK still asks him,
            // and the saver's own handling of the remote is unchanged), napping and sipping like on the board.
            if (board?.optBoolean("steward") == true) {
                Box(Modifier.align(Alignment.BottomEnd).padding(end = 40.dp, bottom = 36.dp)) {
                    StewardOrb(Prefs(LocalContext.current), "display", 84.dp, ring = false, interactive = false)
                    StewardActs(84.dp)
                }
                Text("Hold OK to ask Steward", Modifier.align(Alignment.BottomCenter).padding(bottom = 18.dp), color = Color.White.copy(alpha = .45f), fontSize = 13.sp)
            }
        }
    }
}

/** The family clock: big and calm, wandering slowly round the screen so nothing burns in. */
@Composable
private fun FamilyClock(board: JSONObject?, names: Map<String, String>) {
    var now by remember { mutableLongStateOf(System.currentTimeMillis()) }
    var spot by remember { mutableStateOf(Offset(.1f, .15f)) }
    LaunchedEffect(Unit) {
        val rnd = java.util.Random()
        var tick = 0
        while (true) {
            delay(15_000); now = System.currentTimeMillis()
            if (++tick % 4 == 0) spot = Offset(rnd.nextFloat(), rnd.nextFloat())
        }
    }
    val x by animateFloatAsState(spot.x, tween(8000, easing = FastOutSlowInEasing), label = "x")
    val y by animateFloatAsState(spot.y, tween(8000, easing = FastOutSlowInEasing), label = "y")
    val ink = Color(0xFFE6E1F5).copy(alpha = .85f)
    val soft = Color(0xFF9A93B5)
    // What's next: today's (or tomorrow's) next event, and the routine on now or later today.
    val next = objs(board?.optJSONObject("events")?.optJSONArray("events")).firstOrNull { it.optLong("start") > now || it.optBoolean("allDay") }
    val routines = board?.optJSONObject("routines")
    val routineNow = routines?.optJSONObject("now")?.let { n -> n.keys().asSequence().firstOrNull()?.let { n.optString(it) } }
        ?.let { id -> objs(routines.optJSONArray("routines")).find { it.optString("id") == id }?.optString("title") }
    val later = objs(board?.optJSONArray("routinesLater")).firstOrNull()
    val people = objs(board?.optJSONObject("members")?.optJSONArray("members")).filter { it.optString("id") in names }
    BoxWithConstraints(Modifier.fillMaxSize().padding(40.dp)) {
        val w = 560.dp
        val h = 300.dp
        Column(Modifier.offset { IntOffset(((maxWidth - w).toPx() * x).toInt(), ((maxHeight - h).toPx() * y).toInt()) }.width(w)) {
            Text(time(now), color = ink, fontFamily = Serif, fontSize = 96.sp, lineHeight = 100.sp)
            Text(SimpleDateFormat("EEEE, MMMM d", Locale.getDefault()).format(Date(now)), color = soft, fontSize = 24.sp)
            Spacer(Modifier.height(14.dp))
            next?.let {
                val day = if (CalDays.day(it.optLong("start")) == CalDays.day(now)) "" else SimpleDateFormat("EEEE ", Locale.getDefault()).format(Date(it.optLong("start")))
                Text("Next: ${it.optString("title")} · $day${if (it.optBoolean("allDay")) "all day" else time(it.optLong("start"))}", color = ink, fontSize = 20.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            when {
                routineNow != null -> Text("On now: $routineNow", color = ink, fontSize = 20.sp)
                later != null -> Text("${later.optString("title")} at ${clock(later.optString("at"))}", color = ink, fontSize = 20.sp)
            }
            Spacer(Modifier.height(16.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                people.take(8).forEach { p ->
                    val home = p.optString("place").equals("home", ignoreCase = true)
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        Box(Modifier.size(40.dp).clip(CircleShape).background(Color(parseColor(p.optString("color"))).copy(alpha = if (home) .9f else .35f)), contentAlignment = Alignment.Center) {
                            Text(p.optString("emoji").ifEmpty { initialOf(p.optString("name")) }, color = Color.White, fontSize = 18.sp)
                        }
                        Text(if (home) "home" else "out", color = soft, fontSize = 12.sp)
                    }
                }
            }
        }
    }
}

/** Photos, one at a time, slowly drifting closer (a Ken Burns pan), crossfading every 15 seconds. */
@Composable
private fun PhotoShow(urls: List<String>, api: Api) {
    val context = LocalContext.current
    val order = remember(urls) { urls.shuffled() }
    var current by remember { mutableStateOf<ImageBitmap?>(null) }
    var count by remember { mutableIntStateOf(0) }
    LaunchedEffect(order) {
        var i = 0
        while (order.isNotEmpty()) {
            loadSaverPicture(context, api, order[i % order.size])?.let { current = it; count++ }
            i++
            delay(15_000)
        }
    }
    Crossfade(current to count, animationSpec = tween(2500), label = "photo") { (bmp, n) ->
        if (bmp != null) {
            val zoom = remember(n) { Animatable(1f) }
            LaunchedEffect(n) { zoom.animateTo(1.14f, tween(17_500, easing = LinearEasing)) }
            val dir = if (n % 2 == 0) 1f else -1f
            Image(bmp, null, Modifier.fillMaxSize().graphicsLayer {
                scaleX = zoom.value; scaleY = zoom.value
                translationX = dir * (zoom.value - 1f) * size.width * .3f
            }, contentScale = ContentScale.Crop)
        }
    }
}

/** A picture for the screen saver: from the server (the album) or straight from its link. */
private suspend fun loadSaverPicture(context: Context, api: Api, url: String): ImageBitmap? = withContext(Dispatchers.IO) {
    runCatching {
        val bytes = if (url.startsWith("/")) api.bytes(url) else (java.net.URL(url).openConnection() as java.net.HttpURLConnection).run {
            connectTimeout = 15_000; readTimeout = 30_000; setRequestProperty("User-Agent", "FamLogic TV")
            try { inputStream.use { it.readBytes() } } finally { disconnect() }
        }
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
        var sample = 1
        while (bounds.outWidth / (sample * 2) >= 1920) sample *= 2
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, BitmapFactory.Options().apply { inSampleSize = sample })?.asImageBitmap()
    }.getOrNull()
}

/** One of the calm themes, drawn frame by frame (only the drawing changes, nothing is laid out again). */
@Composable
private fun ThemeSaver(theme: String) {
    var t by remember { mutableFloatStateOf(0f) }
    LaunchedEffect(Unit) {
        val start = withFrameMillis { it }
        while (true) withFrameMillis { t = (it - start) / 1000f }
    }
    val month = remember { Calendar.getInstance().get(Calendar.MONTH) }
    val rnd = remember { java.util.Random(7) }
    val dots = remember { List(160) { floatArrayOf(rnd.nextFloat(), rnd.nextFloat(), .5f + rnd.nextFloat(), rnd.nextFloat() * 6.28f, .3f + rnd.nextFloat()) } }
    Canvas(Modifier.fillMaxSize()) {
        val w = size.width
        val h = size.height
        when (theme) {
            "gradient" -> {
                val a = (t * 2f) % 360f
                drawRect(Brush.linearGradient(listOf(Color.hsv((250f + 40f * kotlin.math.sin(a * .0174f)), .5f, .32f), Color.hsv((300f + 50f * kotlin.math.cos(a * .0123f)) % 360f, .45f, .18f)),
                    start = Offset(0f, 0f), end = Offset(w, h)))
            }
            "stars" -> {
                drawRect(Brush.verticalGradient(listOf(Color(0xFF0B0A1A), Color(0xFF1B1636))))
                dots.forEach { d ->
                    val x = ((d[0] + t * .002f * d[4]) % 1f) * w
                    val alpha = .25f + .75f * kotlin.math.abs(kotlin.math.sin(t * d[4] + d[3]))
                    drawCircle(Color.White.copy(alpha = alpha), radius = d[2] * 1.6f, center = Offset(x, d[1] * h))
                }
            }
            else -> {
                // The season: snow in winter, petals in spring, fireflies in summer, leaves in fall.
                val (bg, colors) = when (month) {
                    11, 0, 1 -> listOf(Color(0xFF10172A), Color(0xFF263A5C)) to listOf(Color.White)
                    2, 3, 4 -> listOf(Color(0xFF1E1830), Color(0xFF3A2948)) to listOf(Color(0xFFF7C6D9), Color(0xFFFFE3EC))
                    5, 6, 7 -> listOf(Color(0xFF07140F), Color(0xFF15281C)) to listOf(Color(0xFFD9F27A), Color(0xFFF4E36B))
                    else -> listOf(Color(0xFF1C130C), Color(0xFF3A2414)) to listOf(Color(0xFFE07A2F), Color(0xFFC0392B), Color(0xFFD4A017))
                }
                drawRect(Brush.verticalGradient(bg))
                val summer = month in 5..7
                dots.take(90).forEachIndexed { i, d ->
                    val c = colors[i % colors.size]
                    if (summer) {
                        val x = (d[0] + .05f * kotlin.math.sin(t * .3f * d[4] + d[3])) * w
                        val y = (d[1] + .05f * kotlin.math.cos(t * .25f * d[4] + d[3])) * h
                        val glow = .2f + .8f * kotlin.math.abs(kotlin.math.sin(t * .8f * d[4] + d[3]))
                        drawCircle(c.copy(alpha = glow * .25f), radius = 9f * d[2], center = Offset(x, y))
                        drawCircle(c.copy(alpha = glow), radius = 2.6f * d[2], center = Offset(x, y))
                    } else {
                        val y = (((d[1] + t * .025f * d[4]) % 1.1f) - .05f) * h
                        val x = (d[0] + .02f * kotlin.math.sin(t * .6f * d[4] + d[3])) * w
                        if (month in 2..4 || month in 8..10) {
                            rotate(t * 40f * d[4] + d[3] * 57f, Offset(x, y)) {
                                drawOval(c.copy(alpha = .85f), topLeft = Offset(x - 7f * d[2], y - 4f * d[2]), size = Size(14f * d[2], 8f * d[2]))
                            }
                        } else drawCircle(c.copy(alpha = .8f), radius = 2.5f * d[2], center = Offset(x, y))
                    }
                }
            }
        }
    }
}

/**
 * Family updates popping up: the newest feed entry flies up into a corner with a bounce,
 * stays a few seconds, then drops away.
 */
@Composable
private fun BoxScope.FeedPopup(queue: MutableList<JSONObject>, look: Look, saver: Boolean) {
    val e = queue.firstOrNull() ?: return
    val shown = remember(e) { MutableTransitionState(false).apply { targetState = true } }
    LaunchedEffect(e) {
        delay(6_000)
        shown.targetState = false
        delay(700)
        queue.remove(e)
    }
    AnimatedVisibility(shown, Modifier.align(Alignment.BottomEnd).padding(end = if (saver) 40.dp else 120.dp, bottom = if (saver) 48.dp else 30.dp),
        enter = slideInVertically(spring(dampingRatio = .5f, stiffness = Spring.StiffnessMediumLow)) { it * 2 } + fadeIn(tween(250)),
        exit = slideOutVertically(tween(450)) { it * 2 } + fadeOut(tween(400))) {
        Row(
            Modifier.widthIn(min = 300.dp, max = 440.dp).shadow(16.dp, RoundedCornerShape(22.dp)).clip(RoundedCornerShape(22.dp)).background(if (saver) Color(0xEE1C1A29) else look.card).padding(horizontal = 18.dp, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(feedEmoji(e.optString("type")), fontSize = 28.sp)
            Column(Modifier.padding(start = 14.dp)) {
                Text("${e.optString("name")} ${feedWhat(e)}", color = if (saver) Color(0xFFE6E1F5) else look.ink, fontSize = 18.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Text(time(e.optLong("time")), color = if (saver) Color(0xFF9A93B5) else look.soft, fontSize = 13.sp)
            }
        }
    }
}

// ---- Chores, Routines and Lists, full screen: tick things off from the sofa

/** The family's people (not displays, not members who don't use the app), by id. */
private fun boardNames(board: JSONObject?): Map<String, String> =
    objs(board?.optJSONObject("members")?.optJSONArray("members"))
        .filter { it.optString("access") != "display" && it.optString("role") != "dependent" }.associate { it.optString("id") to it.optString("name") }

private fun todayIso(): String = SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date())

/** A row with a round tick: ticked (in the accent) or not. */
@Composable
private fun TickRow(text: String, sub: String, done: Boolean, look: Look, modifier: Modifier = Modifier, pic: String = "", onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    val ink = if (focused) look.onAccent else look.ink
    Row(
        modifier.fillMaxWidth().tvFocus(look, look.card, 18.dp, grow = 1.015f, fill = true) { focused = it }.clickable(onClick = onClick).padding(horizontal = 18.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.size(30.dp).clip(CircleShape).background(if (done) (if (focused) look.onAccent else look.accent) else Color.Transparent)
                .border(2.dp, if (focused) look.onAccent else if (done) look.accent else look.soft, CircleShape),
            contentAlignment = Alignment.Center,
        ) { if (done) Icon(Icons.Filled.Check, null, tint = if (focused) look.accent else look.onAccent, modifier = Modifier.size(20.dp)) }
        if (pic.isNotEmpty()) Text(pic, Modifier.padding(start = 12.dp), fontSize = 22.sp)
        Column(Modifier.padding(start = 14.dp).weight(1f)) {
            Text(text, color = if (done && !focused) look.soft else ink, fontSize = 19.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (sub.isNotEmpty()) Text(sub, color = if (focused) look.onAccent.copy(alpha = .8f) else look.soft, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

/** Runs a change on the server, then refreshes the board; a short message if it didn't work. */
@Composable
private fun rememberAct(api: Api, reload: () -> Unit): (suspend Api.() -> Unit) -> Unit {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    return { f ->
        scope.launch {
            runCatching { api.f() }.onSuccess { reload() }
                .onFailure { Toast.makeText(context, it.message ?: "Couldn't save that", Toast.LENGTH_LONG).show() }
        }
    }
}

/**
 * Whether a grown-up made this part View only for this display (Settings → Family display):
 * the TV then shows it and says so when ticked, instead of trying and failing.
 */
@Composable
private fun rememberViewOnly(board: JSONObject?, part: String): () -> Boolean {
    val context = LocalContext.current
    val viewOnly = board?.optJSONObject("access")?.optString(part) == "view"
    return {
        if (viewOnly) Toast.makeText(context, "This display can show ${Access.name(part)}, not change it", Toast.LENGTH_LONG).show()
        viewOnly
    }
}

@Composable
@OptIn(ExperimentalFoundationApi::class)
/** [kids]: a kids' tablet's children (empty elsewhere); "who did it?" offers only them. */
private fun ChoresTv(api: Api, board: JSONObject?, look: Look, kids: List<String>, reload: () -> Unit, onBack: () -> Unit) {
    val names = boardNames(board)
    val c = board?.optJSONObject("chores")
    val today = c?.optString("today").orEmpty().ifEmpty { todayIso() }
    val all = objs(c?.optJSONArray("chores"))
    fun doneToday(ch: JSONObject) = objs(ch.optJSONArray("done")).firstOrNull()?.optString("date") == today
    val due = all.filter { !it.optBoolean("finished") && !doneToday(it) && (it.optString("due").isEmpty() || it.optString("due") <= today) }.sortedBy { it.optString("due") }
    val done = all.filter { doneToday(it) }
    // Ticked here straight away; the board catches up a moment later.
    var ticked by remember { mutableStateOf(setOf<String>()) }
    var unticked by remember { mutableStateOf(setOf<String>()) }
    var askWho by remember { mutableStateOf<JSONObject?>(null) }
    val act = rememberAct(api, reload)
    val viewOnly = rememberViewOnly(board, "chores")
    fun tick(ch: JSONObject, by: String) {
        if (viewOnly()) return
        val id = ch.optString("id")
        ticked = ticked + id; unticked = unticked - id
        act { call("POST", "/api/chores/$id/done", JSONObject().put("by", by)) }
    }
    val first = remember { FocusRequester() }
    ViewFrame(Access.name("chores"), look, onBack, start = if (due.isNotEmpty() || done.isNotEmpty()) first else null, bleed = true) {
        if (due.isEmpty() && done.isEmpty()) { Empty("All done for today.", look); return@ViewFrame }
        CompositionLocalProvider(LocalBringIntoViewSpec provides CalmScroll) {
            LazyColumn(Modifier.widthIn(max = 900.dp).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(start = 6.dp, end = 6.dp, top = 6.dp, bottom = 28.dp)) {
                if (due.isNotEmpty()) item { Heading("To do", look) }
                itemsIndexed(due, key = { _, ch -> "d" + ch.optString("id") }) { i, ch ->
                    val id = ch.optString("id")
                    val who = strs(ch.optJSONArray("who"))
                    val late = ch.optString("due").let { it.isNotEmpty() && it < today }
                    val sub = listOfNotNull(whoText(who, names).ifEmpty { "Anyone" }, if (late) "overdue" else null, ch.optInt("stars").takeIf { it > 0 }?.let { "★ $it" }).joinToString(" · ")
                    TickRow(ch.optString("title"), sub, id in ticked, look, if (i == 0) Modifier.focusRequester(first) else Modifier) {
                        if (id in ticked) return@TickRow
                        // One person's chore is theirs; a shared one (or anyone's) asks who did it.
                        val can = if (kids.isEmpty()) who else who.filter { it in kids }.ifEmpty { kids }
                        if (can.size == 1) tick(ch, can[0]) else askWho = ch
                    }
                }
                if (done.isNotEmpty()) item { Heading("Done today", look) }
                itemsIndexed(done, key = { _, ch -> "t" + ch.optString("id") }) { i, ch ->
                    val id = ch.optString("id")
                    val by = objs(ch.optJSONArray("done")).firstOrNull()?.optString("by").orEmpty()
                    TickRow(ch.optString("title"), names[by]?.let { "Done by $it" } ?: "Done", id !in unticked, look,
                        if (i == 0 && due.isEmpty()) Modifier.focusRequester(first) else Modifier) {
                        if (id in unticked || viewOnly()) return@TickRow
                        unticked = unticked + id
                        act { call("POST", "/api/chores/$id/undo", JSONObject().put("date", today)) }
                    }
                }
            }
        }
    }
    askWho?.let { ch ->
        val tagged = strs(ch.optJSONArray("who")).filter { it in names }
        val who = if (kids.isEmpty()) tagged.ifEmpty { names.keys.toList() } else tagged.filter { it in kids }.ifEmpty { kids.filter { it in names } }
        TvMenu("Who did ${ch.optString("title")}?", who.map { id -> (names[id] ?: id) to { tick(ch, id) } }, look) { askWho = null }
    }
}

@Composable
@OptIn(ExperimentalFoundationApi::class)
private fun RoutinesTv(api: Api, board: JSONObject?, look: Look, reload: () -> Unit, onBack: () -> Unit) {
    val names = boardNames(board)
    val r = board?.optJSONObject("routines")
    val now = r?.optJSONObject("now") ?: JSONObject()
    val onNow = now.keys().asSequence().groupBy({ now.optString(it) }, { it })
    // The ones on right now first, then every other routine (open one to tick its steps).
    val routines = objs(r?.optJSONArray("routines")).sortedBy { if (it.optString("id") in onNow) 0 else 1 }
    var open by remember { mutableStateOf(setOf<String>()) }
    var flipped by remember { mutableStateOf(mapOf<String, Boolean>()) } // "routine/item" -> done, until the board catches up
    LaunchedEffect(board) { flipped = emptyMap() }
    val act = rememberAct(api, reload)
    val viewOnly = rememberViewOnly(board, "routines")
    val first = remember { FocusRequester() }
    ViewFrame(Access.name("routines"), look, onBack, start = if (routines.isNotEmpty()) first else null, bleed = true) {
        if (routines.isEmpty()) { Empty("No routines yet. Make them in the app or the console.", look); return@ViewFrame }
        CompositionLocalProvider(LocalBringIntoViewSpec provides CalmScroll) {
            LazyColumn(Modifier.widthIn(max = 900.dp).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(start = 6.dp, end = 6.dp, top = 6.dp, bottom = 28.dp)) {
                routines.forEachIndexed { i, rt ->
                    val id = rt.optString("id")
                    val who = onNow[id].orEmpty()
                    val expanded = id in onNow || id in open
                    item(key = "r$id") {
                        val sub = when {
                            who.isNotEmpty() -> "On now · " + if (who.size >= names.size) "Everyone" else whoText(who, names)
                            expanded -> "Press OK to fold away"
                            else -> "Press OK to open"
                        }
                        OpenRow(rt.optString("title"), sub, look, modifier = if (i == 0) Modifier.focusRequester(first) else Modifier) {
                            if (id !in onNow) open = if (id in open) open - id else open + id
                        }
                    }
                    if (expanded) objs(rt.optJSONArray("items")).forEach { it ->
                        val key = "$id/${it.optString("id")}"
                        val done = flipped[key] ?: it.optBoolean("done")
                        item(key = key) {
                            TickRow(it.optString("text"), whoText(listOfNotNull(it.optString("who").takeIf { w -> w.isNotEmpty() }), names), done, look, Modifier.padding(start = 28.dp), pic = it.optString("emoji")) {
                                if (viewOnly()) return@TickRow
                                flipped = flipped + (key to !done)
                                act { call("POST", "/api/routines/$id/items/${it.optString("id")}", JSONObject().put("done", !done)) }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
@OptIn(ExperimentalFoundationApi::class)
private fun ListsTv(api: Api, board: JSONObject?, look: Look, reload: () -> Unit, onBack: () -> Unit) {
    val names = boardNames(board)
    val lists = objs(board?.optJSONObject("lists")?.optJSONArray("lists")).filter { objs(it.optJSONArray("items")).isNotEmpty() }
    var open by remember { mutableStateOf<Set<String>?>(null) }
    val shown = open ?: lists.take(2).map { it.optString("id") }.toSet() // the first two start open
    var flipped by remember { mutableStateOf(mapOf<String, Boolean>()) }
    LaunchedEffect(board) { flipped = emptyMap() }
    val act = rememberAct(api, reload)
    val viewOnly = rememberViewOnly(board, "todos")
    val first = remember { FocusRequester() }
    ViewFrame(Access.name("todos"), look, onBack, start = if (lists.isNotEmpty()) first else null, bleed = true) {
        if (lists.isEmpty()) { Empty("Nothing on the checklists.", look); return@ViewFrame }
        CompositionLocalProvider(LocalBringIntoViewSpec provides CalmScroll) {
            LazyColumn(Modifier.widthIn(max = 900.dp).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(start = 6.dp, end = 6.dp, top = 6.dp, bottom = 28.dp)) {
                lists.forEachIndexed { i, l ->
                    val id = l.optString("id")
                    val items = objs(l.optJSONArray("items")).sortedBy { if (flipped["$id/${it.optString("id")}"] ?: it.optBoolean("done")) 1 else 0 }
                    val left = items.count { !(flipped["$id/${it.optString("id")}"] ?: it.optBoolean("done")) }
                    item(key = "l$id") {
                        OpenRow(l.optString("title"), if (left == 0) "All done" else "$left left", look, modifier = if (i == 0) Modifier.focusRequester(first) else Modifier) {
                            open = if (id in shown) shown - id else shown + id
                        }
                    }
                    if (id in shown) items.forEach { it ->
                        val key = "$id/${it.optString("id")}"
                        val done = flipped[key] ?: it.optBoolean("done")
                        val due = it.optString("due").takeIf { d -> d.isNotEmpty() }?.let { d ->
                            runCatching { SimpleDateFormat("EEE d MMM", Locale.getDefault()).format(SimpleDateFormat("yyyy-MM-dd", Locale.US).parse(d)!!) }.getOrDefault(d)
                        }
                        item(key = key) {
                            TickRow(it.optString("text"), listOfNotNull(names[it.optString("who")], due).joinToString(" · "), done, look, Modifier.padding(start = 28.dp)) {
                                if (viewOnly()) return@TickRow
                                flipped = flipped + (key to !done)
                                act { call("POST", "/api/lists/$id/items/${it.optString("id")}", JSONObject().put("done", !done)) }
                            }
                        }
                    }
                }
            }
        }
    }
}

// ---- the calendar: a day, then an event

/** One day's events, each one opening its details. */
@Composable
@OptIn(ExperimentalFoundationApi::class)
private fun CalDayTv(day: Long, events: List<CalOccurrence>, names: Map<String, String>, look: Look, onBack: () -> Unit) {
    val list = CalDays.on(events, day)
    var open by remember { mutableStateOf<CalOccurrence?>(null) }
    val first = remember { FocusRequester() }
    ViewFrame(DateFormat.getDateInstance(DateFormat.FULL).format(Date(day)), look, onBack, start = if (list.isNotEmpty()) first else null, bleed = true) {
        if (list.isEmpty()) { Empty("No events this day.", look); return@ViewFrame }
        CompositionLocalProvider(LocalBringIntoViewSpec provides CalmScroll) {
            LazyColumn(Modifier.widthIn(max = 900.dp).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(8.dp), contentPadding = PaddingValues(start = 6.dp, end = 6.dp, top = 6.dp, bottom = 28.dp)) {
                itemsIndexed(list) { i, o ->
                    var focused by remember { mutableStateOf(false) }
                    val c = calColor(o, look.accent)
                    Row(
                        (if (i == 0) Modifier.focusRequester(first) else Modifier).fillMaxWidth().tvFocus(look, look.card, 18.dp, grow = 1.015f, fill = true) { focused = it }
                            .clickable { open = o }.height(IntrinsicSize.Min),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Box(Modifier.width(8.dp).fillMaxHeight().background(c))
                        Column(Modifier.padding(horizontal = 18.dp, vertical = 12.dp).weight(1f)) {
                            Text(eventWhen(o), color = if (focused) look.onAccent.copy(alpha = .85f) else look.soft, fontSize = 14.sp)
                            Text(o.title, color = if (focused) look.onAccent else look.ink, fontSize = 20.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            val more = listOf(o.where, whoText(o.who, names), o.calendar).filter { it.isNotEmpty() }.joinToString(" · ")
                            if (more.isNotEmpty()) Text(more, color = if (focused) look.onAccent.copy(alpha = .85f) else look.soft, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                        Text("›", Modifier.padding(end = 18.dp), color = if (focused) look.onAccent else look.ink, fontSize = 26.sp)
                    }
                }
            }
        }
    }
    open?.let { o -> EventTv(o, names, look) { open = null } }
}

private fun eventWhen(o: CalOccurrence): String = when {
    o.allDay -> "All day"
    o.end > o.start -> Clock.time(o.start) + " – " + Clock.time(o.end)
    else -> Clock.time(o.start)
}

/** An event in full: when, where, who and its notes. */
@Composable
private fun EventTv(o: CalOccurrence, names: Map<String, String>, look: Look, onBack: () -> Unit) {
    TvSheet(o.title, look, onBack) { first ->
        item {
            Column(Modifier.focusRequester(first).focusable().fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                val c = calColor(o, look.accent)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(Modifier.size(14.dp).clip(CircleShape).background(c))
                    Text(DateFormat.getDateInstance(DateFormat.FULL).format(Date(o.start)) + " · " + eventWhen(o), Modifier.padding(start = 10.dp), color = look.ink, fontSize = 19.sp)
                }
                if (o.where.isNotEmpty()) SheetFact("Where", o.where, look)
                if (o.who.isNotEmpty()) SheetFact("Who", whoText(o.who, names).ifEmpty { "—" }, look)
                if (o.calendar.isNotEmpty()) SheetFact("Calendar", o.calendar, look)
                if (o.recurring) SheetFact("Repeats", "Yes", look)
                if (o.notes.isNotEmpty()) SheetFact("Notes", o.notes, look)
            }
        }
    }
}

@Composable
private fun SheetFact(label: String, text: String, look: Look) {
    Column {
        Text(label, color = look.accent, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
        Text(text, color = look.ink, fontSize = 18.sp, lineHeight = 24.sp)
    }
}


/** Whether the moon is up in the board's sky corner (this evening's, or last night's before sunrise). */
private fun moonUp(now: Long, rise: Long, set: Long): Boolean {
    val day = 86_400_000L
    return (if (now >= set) moonRise(now, set, rise + day) else moonRise(now, set - day, rise)) > 0f
}

/** The morning: from sunrise until mid-morning (10:30), or 6:30 to 10:30 without a sunrise to go by. */
private fun morning(now: Long, rise: Long): Boolean {
    val c = java.util.Calendar.getInstance().apply { timeInMillis = now }
    val minutes = c.get(java.util.Calendar.HOUR_OF_DAY) * 60 + c.get(java.util.Calendar.MINUTE)
    val start = if (rise > 0) java.util.Calendar.getInstance().apply { timeInMillis = rise }.let { it.get(java.util.Calendar.HOUR_OF_DAY) * 60 + it.get(java.util.Calendar.MINUTE) } else 390
    return minutes in start until 630
}

private const val SIP_MS = 6_000L

/**
 * Now and then, while nobody is using the TV: a nap while the moon is up (until someone presses a
 * button or a short while passes, then a startled wake), or a sip from a mug in the morning. Rare,
 * small and only drawn: they take no focus and no button presses, and stop when Steward is asked.
 */
@Composable
private fun StewardIdleActs(night: Boolean, morning: Boolean, busy: Boolean) {
    val isBusy by rememberUpdatedState(busy)
    DisposableEffect(Unit) { onDispose { StewardEye.act = StewardEye.Act.None } }
    LaunchedEffect(night, morning) {
        StewardEye.act = StewardEye.Act.None
        if (!night && !morning) return@LaunchedEffect
        while (true) {
            delay(if (night) 120_000L + Random.nextLong(180_000) else 300_000L + Random.nextLong(420_000))
            val quiet = SystemClock.elapsedRealtime() - TvSaver.lastInput > 45_000
            if (!quiet || isBusy || StewardEye.mood != StewardEye.Mood.Idle) continue
            if (night) {
                StewardEye.act = StewardEye.Act.Asleep
                val pressed = TvSaver.lastInput
                val until = SystemClock.elapsedRealtime() + 25_000 + Random.nextLong(20_000)
                while (SystemClock.elapsedRealtime() < until && TvSaver.lastInput == pressed && StewardEye.mood == StewardEye.Mood.Idle) delay(150)
                StewardEye.act = StewardEye.Act.Startled
                delay(1_100)
            } else {
                StewardEye.act = StewardEye.Act.Sipping
                delay(SIP_MS)
            }
            StewardEye.act = StewardEye.Act.None
        }
    }
}

/** What goes with an idle act, drawn around an orb of [size]: little floating Zs, or the steaming mug. */
@Composable
private fun StewardActs(size: Dp) {
    when (StewardEye.act) {
        StewardEye.Act.Asleep -> {
            val zs = rememberInfiniteTransition(label = "zzz")
            val t by zs.animateFloat(0f, 1f, infiniteRepeatable(tween(3_600, easing = LinearEasing)), label = "z")
            Box(Modifier.size(size)) {
                repeat(3) { i ->
                    val p = (t + i / 3f) % 1f
                    Text("z", Modifier.align(Alignment.TopEnd).offset(x = size * (.05f + .25f * p), y = -size * (.05f + .5f * p))
                        .graphicsLayer { alpha = if (p < .15f) p / .15f else 1f - (p - .15f) / .85f },
                        color = Color.White.copy(alpha = .8f), fontFamily = Serif, fontStyle = FontStyle.Italic, fontSize = (size.value * (.16f + .1f * p)).sp)
                }
            }
        }
        StewardEye.Act.Sipping -> {
            val p = remember { Animatable(0f) }
            LaunchedEffect(Unit) { p.animateTo(1f, tween(SIP_MS.toInt(), easing = LinearEasing)) }
            val steam = rememberInfiniteTransition(label = "steam")
            val w by steam.animateFloat(0f, 1f, infiniteRepeatable(tween(1_400, easing = LinearEasing)), label = "w")
            Canvas(Modifier.size(size)) { mug(p.value, w) }
        }
        else -> {}
    }
}

/**
 * The mug, at [t] of the way through the sip: it comes up from below at his right, tips toward
 * his eye for the sip, levels, then slides in behind him (shrinking and fading) and is gone.
 */
private fun androidx.compose.ui.graphics.drawscope.DrawScope.mug(t: Float, wave: Float) {
    val s = size.minDimension
    fun ease(x: Float) = x.coerceIn(0f, 1f).let { it * it * (3 - 2 * it) }
    val up = ease(t / .2f)
    val tip = when { t < .3f -> 0f; t < .45f -> ease((t - .3f) / .15f); t < .62f -> 1f; else -> 1f - ease((t - .62f) / .1f) }
    val away = ease((t - .74f) / .26f)
    val x = s * (.92f - .5f * away)
    val y = s * (1.25f - .55f * up + .1f * away)
    val k = 1f - .6f * away
    val alpha = (1f - away).coerceIn(0f, 1f) * up
    if (alpha <= .01f) return
    val w = s * .3f * k; val h = s * .3f * k
    rotate(-28f * tip, Offset(x, y)) {
        val body = Color(0xFFF3E6D3).copy(alpha = alpha)
        drawRoundRect(body, Offset(x - w / 2, y - h / 2), androidx.compose.ui.geometry.Size(w, h), androidx.compose.ui.geometry.CornerRadius(w * .18f))
        drawRoundRect(Color(0xFFB0563A).copy(alpha = alpha), Offset(x - w / 2, y - h * .12f), androidx.compose.ui.geometry.Size(w, h * .16f))
        drawArc(body, -90f, 180f, false, Offset(x + w * .3f, y - h * .25f), androidx.compose.ui.geometry.Size(w * .45f, h * .5f), style = androidx.compose.ui.graphics.drawscope.Stroke(w * .1f))
        // Steam: two soft wisps, rising and swaying, fading out before it goes behind him.
        val steamAlpha = alpha * (1f - away) * .7f
        for (i in 0..1) {
            val path = androidx.compose.ui.graphics.Path()
            val bx = x - w * .15f + i * w * .3f
            val top = y - h / 2
            path.moveTo(bx, top)
            for (j in 1..6) {
                val yy = top - j * h * .12f
                path.lineTo(bx + kotlin.math.sin((j + wave * 6f + i * 2f) * 1.1f) * w * .08f, yy)
            }
            drawPath(path, Color.White.copy(alpha = steamAlpha * (.6f + .4f * kotlin.math.sin(wave * 6.283f + i))), style = androidx.compose.ui.graphics.drawscope.Stroke(w * .06f, cap = androidx.compose.ui.graphics.StrokeCap.Round))
        }
    }
}
