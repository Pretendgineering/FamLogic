package io.github.pretendgineering.famlogic.launcher

import android.content.Context
import android.graphics.BitmapFactory
import android.os.SystemClock
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.MutableTransitionState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameMillis
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.offset
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale
import kotlin.random.Random
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import org.json.JSONObject

/** Whether the screen saver is up, and when the remote was last used. */
object TvSaver {
    var on by mutableStateOf(false)
    @Volatile var lastInput = SystemClock.elapsedRealtime()
    /** OK is still held from waking the assistant on the screen saver. */
    @Volatile var swallow = false
    fun touch() { lastInput = SystemClock.elapsedRealtime() }
}

internal fun saverKindName(kind: String) = when (kind) {
    "photos" -> "family photos"; "stream" -> "the photo link"; "theme" -> "a theme"; "mix" -> "a mix"; else -> "the family clock"
}

@Composable
internal fun SaverSheet(config: TvConfig, board: JSONObject?, look: Look, onTry: () -> Unit, onDismiss: () -> Unit) {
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
internal fun ScreenSaver(config: TvConfig, board: JSONObject?, api: Api, names: Map<String, String>) {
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
