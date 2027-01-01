package io.github.pretendgineering.famlogic

import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.CallEnd
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.MicOff
import androidx.compose.material.icons.filled.NotificationsActive
import androidx.compose.ui.semantics.liveRegion
import kotlinx.coroutines.isActive
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.draw.shadow
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject

/**
 * Assistant: the family's own AI helper, in the app. You say (or type) "tell Sam to
 * unload the dishwasher" or "I finished the dishwasher"; the server asks the
 * family's model, which acts as you, with your permissions. Replies are read aloud
 * when you spoke to it.
 */
object Assistant {
    /** The Assistant sheet is open (from the corner button or the Home tile). */
    var sheetOpen by mutableStateOf(false)

    /** After Assistant changes something, every screen's data catches up. */
    suspend fun refreshAll(prefs: Prefs) {
        runCatching { ChoreBoard.refresh(prefs) }
        runCatching { OddsEnds.refresh(prefs) }
        runCatching { Agenda.refresh(prefs) }
        runCatching { RoutinePlans.refresh(prefs) }
        runCatching { MealBook.refresh(prefs, MealBook.data?.week.orEmpty()) }
    }

    /** Bumped when the server's features change (Assistant switched on or off in the console). */
    var featuresSeen by androidx.compose.runtime.mutableIntStateOf(0)

    /** The server's features and which modules are on, as last heard: the whole app redraws from these. */
    var liveFeatures by androidx.compose.runtime.mutableStateOf<Set<String>>(emptySet())

    /** Keeps the server's features up to date, from any screen that hears them. */
    fun noteFeatures(prefs: Prefs, features: Set<String>) {
        if (features.isNotEmpty() && features != prefs.serverFeatures) {
            prefs.serverFeatures = features
            featuresSeen++
        }
        // A module switched on or off shows straight away, on every screen (not after a restart).
        if (features.isNotEmpty() && features != liveFeatures) liveFeatures = features
    }

    fun available(prefs: Prefs): Boolean {
        val f = prefs.serverFeatures
        // Children: when the family lets children use it, and their own switch is on (older ones start with it).
        return "steward" in f && prefs.access != "dependent" && Access.can("steward") && (!Access.isChild || "steward-kids" in f)
    }
}

data class AssistantMsg(val role: String, val text: String, val time: Long)

/** The conversation, and what Assistant's latest answer changed (which can be undone). */
data class AssistantState(val msgs: List<AssistantMsg>, val changed: List<String> = emptyList(), val canUndo: Boolean = false)

private fun parseAssistant(o: JSONObject): AssistantState {
    val arr = o.optJSONArray("messages") ?: JSONArray()
    val ch = o.optJSONArray("changed") ?: JSONArray()
    return AssistantState(
        (0 until arr.length()).map { arr.getJSONObject(it).let { m -> AssistantMsg(m.optString("role"), m.optString("text"), m.optLong("time")) } },
        (0 until ch.length()).map { ch.getString(it) }, o.optBoolean("canUndo"),
    )
}

/**
 * Steward's conversation goes on while it's open on any of the person's devices, and for five
 * minutes after the last one closes it; then the next one starts fresh (the server decides). This
 * device's name for itself in that, for as long as the app runs.
 */
object StewardClient { val id = "app-" + java.util.UUID.randomUUID().toString().take(8) }

suspend fun Api.assistant(): AssistantState = parseAssistant(call("GET", "/api/steward?client=${StewardClient.id}"))
suspend fun Api.assistantClosed() { call("POST", "/api/steward/close", JSONObject().put("client", StewardClient.id)) }
// A small model on a small home server can take a few minutes; the server waits up to five.
suspend fun Api.assistantSay(text: String, page: String = ""): AssistantState = parseAssistant(call("POST", "/api/steward", JSONObject().put("text", text).put("page", page), timeoutMs = 360_000))
suspend fun Api.assistantUndo(): AssistantState = parseAssistant(call("POST", "/api/steward/undo"))
suspend fun Api.assistantClear() { call("DELETE", "/api/steward") }

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AssistantScreen(prefs: Prefs, onBack: () -> Unit) {
    BackHandler(onBack = onBack)
    val scope = rememberCoroutineScope()
    var clear by remember { mutableStateOf(0) }
    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(Access.name("steward")) },
                navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back") } },
                actions = {
                    IconButton(onClick = { scope.launch { runCatching { Api(prefs.serverUrl, prefs.token).assistantClear() }; clear++ } }) {
                        Icon(Icons.Filled.Delete, contentDescription = "Start over")
                    }
                    CallBell(prefs)
                    ChatOrb(prefs, "", Modifier.padding(end = 12.dp))
                },
            )
        },
    ) { padding ->
        androidx.compose.runtime.key(clear) { AssistantChat(prefs, "", Modifier.padding(padding).fillMaxSize().imePadding()) }
    }
}

/**
 * The conversation with Assistant: messages, a box to type in and the talk button.
 * [page] says where it was opened from ("meals", "chores"...), so "this" makes sense to it.
 * After each answer the screens' data is refreshed, so changes show at once.
 */
@Composable
fun AssistantChat(prefs: Prefs, page: String, modifier: Modifier = Modifier) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var msgs by remember { mutableStateOf<List<AssistantMsg>>(emptyList()) }
    var changed by remember { mutableStateOf<List<String>>(emptyList()) }
    var canUndo by remember { mutableStateOf(false) }
    fun show(st: AssistantState) { msgs = st.msgs; changed = st.changed; canUndo = st.canUndo }
    var draft by remember { mutableStateOf("") }
    var thinking by remember { mutableStateOf(false) }
    val list = rememberLazyListState()
    val api = { Api(prefs.serverUrl, prefs.token) }
    LaunchedEffect(Unit) { runCatching { show(api().assistant()) } }
    // Closing Steward here starts its five minutes (it may still be open on another device).
    androidx.compose.runtime.DisposableEffect(Unit) {
        onDispose { kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.Dispatchers.IO).launch { runCatching { api().assistantClosed() } } }
    }
    LaunchedEffect(msgs.size, thinking) { if (msgs.isNotEmpty()) list.animateScrollToItem(0) }

    /** Sends what was said or typed and waits for the answer (and, if [spoken], for it to be read aloud). */
    suspend fun ask(t: String, spoken: Boolean) {
        draft = ""
        msgs = msgs + AssistantMsg("user", t, System.currentTimeMillis())
        canUndo = false
        thinking = true
        StewardEye.mood = StewardEye.Mood.Thinking
        var spokeIt = false
        try {
            show(api().assistantSay(t, page))
            if (spoken || Access.younger) msgs.lastOrNull()?.takeIf { it.role == "assistant" }?.let { spokeIt = Voice.speak(context, prefs, it.text) }
            Assistant.refreshAll(prefs)
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (e: Exception) {
            Toast.makeText(context, "Couldn't reach ${Access.name("assistant")}: ${e.message}", Toast.LENGTH_LONG).show()
        } finally {
            thinking = false
        }
        // He looks at you while he reads his answer out, then goes back to looking around.
        if (spokeIt) {
            StewardEye.mood = StewardEye.Mood.Speaking
            try {
                kotlinx.coroutines.delay(400)
                while (Voice.busy()) kotlinx.coroutines.delay(200)
            } catch (e: kotlinx.coroutines.CancellationException) { Voice.stop(); throw e }
        }
        if (StewardEye.mood != StewardEye.Mood.Listening) StewardEye.mood = StewardEye.Mood.Idle
    }

    fun say(text: String, spoken: Boolean) {
        val t = text.trim()
        if (t.isEmpty() || thinking) return
        scope.launch { ask(t, spoken) }
    }

    // A call (the bell): listen, answer aloud, listen again, until Hang up. Muted, it doesn't
    // listen; while it thinks or talks it doesn't either, so it never hears itself.
    var heardNothing by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(StewardCall.on) {
        if (!StewardCall.on) return@LaunchedEffect
        try {
            while (isActive && StewardCall.on) {
                if (StewardCall.muted || thinking) { StewardCall.state = if (StewardCall.muted) "Muted" else "Thinking…"; kotlinx.coroutines.delay(200); continue }
                StewardCall.state = "Listening"
                StewardEye.mood = StewardEye.Mood.Listening
                val heard = try { Voice.hear(context, prefs) { StewardCall.muted || !StewardCall.on } } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
                    heardNothing = e.message; StewardCall.on = false; break
                }
                if (heard.isBlank() || StewardCall.muted) continue
                StewardCall.state = "Thinking…"
                StewardEye.mood = StewardEye.Mood.Thinking
                ask(heard.trim(), spoken = true)
                kotlinx.coroutines.delay(300) // the end of his own voice isn't heard
            }
        } finally {
            StewardEye.mood = StewardEye.Mood.Idle
        }
    }
    heardNothing?.let { msg ->
        LaunchedEffect(msg) { Toast.makeText(context, "The call ended: $msg", Toast.LENGTH_LONG).show(); heardNothing = null }
    }
    // Leaving the chat ends a call.
    androidx.compose.runtime.DisposableEffect(Unit) { onDispose { StewardCall.on = false; StewardCall.muted = false } }

    Column(modifier) {
        LazyColumn(Modifier.weight(1f).fillMaxWidth(), state = list, reverseLayout = true, contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            // What the latest answer changed, with Undo (shown under it; the list is reversed).
            if (canUndo && !thinking && msgs.lastOrNull()?.role == "assistant") item {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text("Changed: " + changed.joinToString(", "), Modifier.weight(1f), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    androidx.compose.material3.TextButton(onClick = {
                        scope.launch {
                            runCatching { api().assistantUndo() }.onSuccess { show(it); Assistant.refreshAll(prefs) }
                                .onFailure { Toast.makeText(context, it.message ?: "Couldn't undo", Toast.LENGTH_SHORT).show() }
                        }
                    }) { Text("Undo") }
                }
            }
            if (thinking) item { Row(verticalAlignment = Alignment.CenterVertically) { CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp); Text("  Thinking…", color = MaterialTheme.colorScheme.onSurfaceVariant) } }
            items(msgs.reversed(), key = { it.time.toString() + it.role }) { m ->
                val mine = m.role == "user"
                Box(Modifier.fillMaxWidth(), contentAlignment = if (mine) Alignment.CenterEnd else Alignment.CenterStart) {
                    Text(
                        m.text,
                        Modifier.widthIn(max = 300.dp).clip(RoundedCornerShape(18.dp))
                            .background(if (mine) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceContainerHigh)
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                        style = if (Access.big || Access.younger) MaterialTheme.typography.titleMedium else MaterialTheme.typography.bodyLarge,
                    )
                }
            }
        }
        // The call bar slides up into place (or just appears, with animations off).
        val still = remember { android.provider.Settings.Global.getFloat(context.contentResolver, android.provider.Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f }
        androidx.compose.animation.AnimatedVisibility(
            visible = StewardCall.on,
            enter = if (still) androidx.compose.animation.EnterTransition.None else androidx.compose.animation.expandVertically(androidx.compose.animation.core.spring(dampingRatio = .9f, stiffness = 380f)) + androidx.compose.animation.fadeIn(),
            exit = if (still) androidx.compose.animation.ExitTransition.None else androidx.compose.animation.shrinkVertically() + androidx.compose.animation.fadeOut(),
        ) { Row(
            Modifier.fillMaxWidth().background(MaterialTheme.colorScheme.secondaryContainer).padding(horizontal = 12.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            val state = when {
                StewardCall.muted -> "Muted"
                StewardEye.mood == StewardEye.Mood.Speaking -> "Talking"
                thinking -> "Thinking…"
                else -> StewardCall.state
            }
            Text(state, Modifier.weight(1f).semantics { liveRegion = androidx.compose.ui.semantics.LiveRegionMode.Polite }, style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.onSecondaryContainer)
            androidx.compose.material3.OutlinedButton(onClick = { StewardCall.muted = !StewardCall.muted; if (StewardCall.muted) Voice.stop() }) {
                Icon(if (StewardCall.muted) Icons.Filled.MicOff else Icons.Filled.Mic, contentDescription = null, Modifier.size(18.dp))
                Text(if (StewardCall.muted) " Unmute" else " Mute")
            }
            androidx.compose.material3.Button(
                onClick = { StewardCall.on = false; Voice.stop() },
                colors = androidx.compose.material3.ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error, contentColor = MaterialTheme.colorScheme.onError),
            ) { Text("Hang up") }
        } }
        Row(Modifier.fillMaxWidth().padding(8.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            OutlinedTextField(draft, { draft = it.take(1000) }, Modifier.weight(1f), placeholder = { Text("Say or type…") }, maxLines = 4, shape = RoundedCornerShape(24.dp))
            if (draft.isBlank()) TalkButton(prefs, 52.dp, onText = { if (it.isNotBlank()) say(it, spoken = true) })
            else IconButton(onClick = { say(draft, spoken = false) }) { Icon(Icons.AutoMirrored.Filled.Send, contentDescription = "Send") }
        }
    }
}

/**
 * What's at the bottom of the screen, so Assistant's button keeps out of its way: a
 * screen's own button ("Add a chore") it moves over to sit beside, and things it
 * sits above (the message box in a chat, the map's pull-up sheet).
 */
object FabSpot {
    val widths = androidx.compose.runtime.mutableStateMapOf<Any, Int>() // a screen's own button, px wide
    val tops = androidx.compose.runtime.mutableStateMapOf<Any, Float>() // the top of something at the bottom, px from the screen's top
    /** The assistant's button stands up over the bottom bar's right end: a page's own button rises above it. */
    var orbOnRight by androidx.compose.runtime.mutableStateOf(false)
}

/** On a screen's own floating button (kept for pages that want to tell others its width; Assistant no longer moves for it). */
@Composable
fun Modifier.pageFab(): Modifier {
    val key = androidx.compose.runtime.remember { Any() }
    androidx.compose.runtime.DisposableEffect(key) { onDispose { FabSpot.widths.remove(key) } }
    // Every page's add button sits in the same place: the Scaffold's usual 16 dp margin, raised 4 dp
    // (where Bills' button was, nudged up a little), wherever Steward's circle stands.
    return this.padding(bottom = 4.dp).onGloballyPositioned { FabSpot.widths[key] = it.size.width }
}

/** On something along the bottom (a message box, a sheet): Assistant's button sits above it. */
@Composable
fun Modifier.liftsAssistant(): Modifier {
    val key = androidx.compose.runtime.remember { Any() }
    androidx.compose.runtime.DisposableEffect(key) { onDispose { FabSpot.tops.remove(key) } }
    return this.onGloballyPositioned { FabSpot.tops[key] = it.boundsInRoot().top }
}

/**
 * Assistant from any screen: a round button in the bottom-left corner, over
 * everything (the page scrolls by under it), always in the same place. It only steps
 * up above a chat's message box or the map's sheet. Only when Assistant is
 * switched on and set up for this person; a family doing everything by hand never
 * sees it.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun androidx.compose.foundation.layout.BoxScope.AssistantButton(prefs: Prefs, page: String) {
    Assistant.featuresSeen // read, so the button comes and goes when the server's features change
    if (!Assistant.available(prefs)) return
    if (Access.isChild) { AssistantSheet(prefs, page); return } // children have it in their side bar
    val density = androidx.compose.ui.platform.LocalDensity.current
    var boxBottom by androidx.compose.runtime.remember { androidx.compose.runtime.mutableFloatStateOf(0f) }
    var boxHeight by androidx.compose.runtime.remember { androidx.compose.runtime.mutableFloatStateOf(0f) }
    val top = FabSpot.tops.values.filter { it < boxBottom }.minOrNull()
    val lift = if (top != null && boxBottom > 0f) boxBottom - top else 0f
    // Following a sheet that's being dragged: quick, so it keeps up.
    val dy by androidx.compose.animation.core.animateDpAsState(-with(density) { lift.toDp() },
        androidx.compose.animation.core.spring(stiffness = 1400f), label = "stewardY")
    Box(Modifier.matchParentSize().onGloballyPositioned { boxBottom = it.boundsInRoot().bottom; boxHeight = it.size.height.toFloat() })
    // A sheet pulled most of the way up: the button steps aside until it comes down again.
    val away = boxHeight > 0f && lift > boxHeight * .55f
    androidx.compose.animation.AnimatedVisibility(
        visible = !away,
        // Only when there's no bar to sit in (a hidden bar, a display): in the same corner every time,
        // stepping up only for something along the bottom (a message box, a sheet).
        modifier = Modifier.align(if (prefs.assistantSide == "left") Alignment.BottomStart else Alignment.BottomEnd).padding(16.dp).offset(y = dy),
        enter = androidx.compose.animation.scaleIn() + androidx.compose.animation.fadeIn(),
        exit = androidx.compose.animation.scaleOut() + androidx.compose.animation.fadeOut(),
    ) {
    // Assistant's own look, so it's never mistaken for a page's button or a microphone:
    // a round orb in the theme's two colors with a white sparkle.
    StewardOrb(prefs, page, orbSize(), ring = false)
    }
    StewardBubble(if (prefs.assistantSide == "left") Alignment.BottomStart else Alignment.BottomEnd, 16.dp + orbSize() + 10.dp)
    AssistantSheet(prefs, page)
}

/** The floating Steward's size: big on a family display (seen from across the room), a little bigger in Easy view. */
private fun orbSize() = when {
    Access.isDisplay -> 96.dp
    Access.pictures || Access.big -> 64.dp
    else -> 56.dp
}

/** A call with Steward, started with the bell in his chat's header. */
object StewardCall {
    var on by androidx.compose.runtime.mutableStateOf(false)
    var muted by androidx.compose.runtime.mutableStateOf(false)
    var state by androidx.compose.runtime.mutableStateOf("Listening")
}

/** The bell: starts a call (asking for the microphone first), or hangs up. Hidden where nothing can listen. */
@Composable
private fun CallBell(prefs: Prefs) {
    val context = LocalContext.current
    if (Voice.listener(context, prefs.serverFeatures) == null) return
    val start = { StewardCall.muted = false; StewardCall.on = true }
    val askMic = androidx.activity.compose.rememberLauncherForActivityResult(androidx.activity.result.contract.ActivityResultContracts.RequestPermission()) { ok ->
        if (ok) start() else Toast.makeText(context, "A call needs the microphone. You can still type.", Toast.LENGTH_LONG).show()
    }
    IconButton(onClick = {
        when {
            StewardCall.on -> { StewardCall.on = false; Voice.stop() }
            androidx.core.content.ContextCompat.checkSelfPermission(context, android.Manifest.permission.RECORD_AUDIO) == android.content.pm.PackageManager.PERMISSION_GRANTED -> start()
            else -> askMic.launch(android.Manifest.permission.RECORD_AUDIO)
        }
    }) {
        Icon(if (StewardCall.on) Icons.Filled.CallEnd else FamIcons.DeskBell, contentDescription = if (StewardCall.on) "Hang up" else "Call ${Access.name("steward")}",
            tint = if (StewardCall.on) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

/** Steward's small face in the corner of his chat: it thinks, listens and looks at you as he answers. Decoration only. */
@Composable
private fun ChatOrb(prefs: Prefs, page: String, modifier: Modifier = Modifier) {
    Box(modifier.clearAndSetSemantics { }) { StewardOrb(prefs, page, 36.dp, ring = false, interactive = false) }
}

/** The bottom sheet Assistant's chat opens in. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AssistantSheet(prefs: Prefs, page: String) {
    if (Assistant.sheetOpen) {
        androidx.compose.material3.ModalBottomSheet(onDismissRequest = { Assistant.sheetOpen = false }, sheetState = androidx.compose.material3.rememberModalBottomSheetState(skipPartiallyExpanded = true)) {
            Row(Modifier.fillMaxWidth().padding(horizontal = 20.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(Access.name("steward"), style = MaterialTheme.typography.titleLarge, modifier = Modifier.weight(1f))
                CallBell(prefs)
                ChatOrb(prefs, page)
            }
            AssistantChat(prefs, page, Modifier.fillMaxWidth().height(androidx.compose.ui.platform.LocalConfiguration.current.screenHeightDp.dp * .7f).imePadding())
        }
    }
}

/**
 * "Where's my ride?": whoever said "On my way" to you, how far they are and about
 * how long until they get there (from their speed, or 40 km/h if they're stopped).
 */
@Composable
fun RideBanner(members: List<Member>, me: String, onOpen: (String) -> Unit) {
    val mine = members.find { it.id == me }?.loc ?: return
    members.filter { it.rideTo == me && it.loc != null && !it.paused }.forEach { d ->
        val loc = d.loc!!
        val dist = FloatArray(1).also { android.location.Location.distanceBetween(mine.lat, mine.lon, loc.lat, loc.lon, it) }[0].toDouble()
        val speed = maxOf(loc.speed, 11.0) // m/s; 40 km/h when stopped at lights
        val mins = maxOf(1, (dist / speed / 60).toInt())
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 6.dp).clip(RoundedCornerShape(18.dp))
                .background(MaterialTheme.colorScheme.secondaryContainer).clickable { onOpen(d.id) }.padding(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Avatar(d, 40)
            Column(Modifier.padding(start = 12.dp).weight(1f)) {
                Text("${d.name} is on the way", style = MaterialTheme.typography.titleMedium)
                Text("${Units.distance(dist)} away · about $mins min", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}
