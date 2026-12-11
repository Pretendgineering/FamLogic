package io.github.pretendgineering.famlogic

import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.material.icons.filled.Check
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.key
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.DragHandle
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.zIndex
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.material.icons.filled.AccountCircle
import androidx.compose.material.icons.filled.DateRange
import androidx.compose.material.icons.filled.Face
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Phone
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Place
import androidx.compose.material.icons.filled.Share
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalAutofillManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.contentType
import androidx.compose.ui.semantics.semantics
import kotlin.math.roundToInt
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch
import java.io.IOException

/** The pages of Settings. */
private enum class SettingsPage(val title: String, val icon: ImageVector) {
    Look("Look and Feel", Icons.Filled.Edit),
    You("You", Icons.Filled.AccountCircle),
    Family("Family", Icons.Filled.Face),
    Sharing("Location Sharing", Icons.Filled.Share),
    Alerts("Alerts & Safety", Icons.Filled.Notifications),
    Places("Groups & Fences", Icons.Filled.Place),
    Pebble("Watch & Ring", Icons.Filled.Star),
    About("About", Icons.Filled.Info),
}

/** What children see in Settings: making the app their own, and their sign-in. */
// Children never see About (versions, "Leave this server"); a parent gets there through the secret way in.
private val CHILD_PAGES = setOf(SettingsPage.You, SettingsPage.Look)

/**
 * Settings: a short menu of pages (Sharing, Groups, Fences, Alerts, Trail,
 * Account, Phone setup, About), each grouping its options into cards.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(
    prefs: Prefs,
    perms: PermissionState,
    features: Set<String>?,
    sharing: Boolean,
    onSharingChange: (Boolean) -> Unit,
    shareLowBattery: Boolean?,
    onShareLowBatteryChange: (Boolean) -> Unit,
    username: String,
    hasPassword: Boolean?,
    circles: List<CircleInfo>,
    onCircleSharingChange: (CircleInfo, Boolean) -> Unit,
    onCirclesChanged: () -> Unit,
    places: List<Place>,
    onEditPlace: (PlaceEdit) -> Unit,
    shareArrivals: Boolean?,
    onShareArrivalsChange: (Boolean) -> Unit,
    trailHours: Int?,
    onTrailHoursChange: (Int) -> Unit,
    serverVersion: String,
    onPasswordSaved: (String) -> Unit,
    onBack: () -> Unit,
    onLeave: () -> Unit,
    members: List<Member> = emptyList(),
    myId: String = "",
    onProfileChanged: () -> Unit = {},
    onMapStyleChange: (String) -> Unit = {},
    onDimMapChange: (Boolean) -> Unit = {},
    tripDays: Int? = null,
    onTripDaysChange: (Int) -> Unit = {},
    /** A child's own settings: only You, and Look and Feel. */
    limited: Boolean = false,
    /** Opens the home screen in arranging mode, with the drawer of tiles. */
    onOpenHomeEditor: () -> Unit = {},
) {
    var pageName by rememberSaveable { mutableStateOf<String?>(null) }
    val page = pageName?.let { SettingsPage.valueOf(it) }
    fun supports(f: String) = features == null || f in features
    if (page != null) BackHandler { pageName = null }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(page?.title ?: "Settings") },
                navigationIcon = {
                    IconButton(onClick = { if (page != null) pageName = null else onBack() }) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back")
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.surface),
            )
        },
    ) { padding ->
        FitScrollColumn(page, Modifier.padding(padding).fillMaxSize().padding(horizontal = 16.dp, vertical = 4.dp)) {
            when (page) {
                null -> {
                    val pages = SettingsPage.entries.filter {
                        when (it) {
                            SettingsPage.Places -> supports("circles") || supports("places")
                            SettingsPage.Family -> prefs.access == "admin"
                            else -> true
                        } && (!limited || it in CHILD_PAGES)
                    }
                    SettingsCard {
                        pages.forEachIndexed { i, p ->
                            if (i > 0) HorizontalDivider(Modifier.padding(start = 56.dp), color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = .6f))
                            MenuRow(p.icon, p.title, menuSummary(p, prefs, sharing, circles, places, trailHours, username, hasPassword, perms, tripDays)) {
                                pageName = p.name
                            }
                        }
                    }
                }
                SettingsPage.Sharing -> {
                    SharingPage(prefs, sharing, onSharingChange)
                    if (supports("trails")) TrailPage(prefs, trailHours, onTrailHoursChange, tripDays, onTripDaysChange, supports("trips"))
                    MapStyleCards(prefs, onMapStyleChange, onDimMapChange)
                }
                SettingsPage.You -> {
                    IconCard(prefs, members.find { it.id == myId }, supports("emoji"), onProfileChanged)
                    if (prefs.access == "admin") AdminModeCard()
                    // The voice your messages are read in is an admin's choice; Steward's voice is yours.
                    if (supports("voice-tts")) ReadingVoiceCard(prefs, members.find { it.id == myId }?.voice.orEmpty(), prefs.access == "admin", onProfileChanged)
                    if (supports("voice-tts") && prefs.access != "dependent") StewardVoiceCard(prefs, members.find { it.id == myId }?.stewardVoice.orEmpty(), onProfileChanged)
                    AccountPage(prefs, username, hasPassword, onPasswordSaved)
                    AccessSummaryCard(prefs)
                }
                SettingsPage.Family -> FamilyAdminPage(prefs, myId, onProfileChanged)
                SettingsPage.Look -> {
                    LookCards(prefs)
                    if (!Access.isDisplay && !Access.isChild && features != null) NavBarCard(prefs, features)
                    if (!limited && !Access.isChild) HomeScreenCard(onOpenHomeEditor)
                    if (LauncherPerson.active(LocalContext.current)) LauncherModeCard()
                    VoiceCard(prefs)
                    HobbitCard(prefs) // Hobbit Door's secret: tucked away at the very bottom
                }
                SettingsPage.Alerts -> AlertsPage(prefs, features, shareLowBattery, onShareLowBatteryChange, members.filter { it.id != myId })
                SettingsPage.Places -> {
                    if (supports("circles")) GroupsPage(prefs, sharing, circles, onCircleSharingChange, onCirclesChanged)
                    if (supports("places")) FencesPage(prefs, circles, places, onEditPlace, shareArrivals, onShareArrivalsChange, onCirclesChanged)
                    if (supports("reminders") && features != null) RemindersCard(prefs, places)
                }
                SettingsPage.Pebble -> PebblePage(prefs, supports("index01"))
                SettingsPage.About -> {
                    AboutPage(prefs, perms, serverVersion, onLeave)
                    if (!limited) AdvancedCard()
                }
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}

private fun menuSummary(
    p: SettingsPage,
    prefs: Prefs,
    sharing: Boolean,
    circles: List<CircleInfo>,
    places: List<Place>,
    trailHours: Int?,
    username: String,
    hasPassword: Boolean?,
    perms: PermissionState,
    tripDays: Int?,
): String = when (p) {
    SettingsPage.Sharing -> listOfNotNull(
        if (sharing) "On, every ${plural(prefs.intervalMinutes, "minute")}" else "Paused",
        trailHours?.takeIf { it > 0 }?.let { "trail $it h" },
        tripDays?.takeIf { it > 0 }?.let { "trips ${if (it == 1) "1 day" else "$it days"}" },
    ).joinToString(", ")
    SettingsPage.Places -> (circles.map { it.name } + places.map { it.name }).joinToString(", ").ifEmpty { "Who sees whom, and alerts when people arrive or leave" }
    SettingsPage.Alerts -> prefs.mutedPeople.size.let { if (it == 0) "SOS, check-ins, driving, low battery" else "$it ${if (it == 1) "person" else "people"} muted" }
    SettingsPage.Look -> "Colors, names, home screen, voice"
    SettingsPage.Pebble -> "Pebble watch app, timeline, Index 01 ring"
    SettingsPage.Family -> if (AdminMode.on) "Invite people, change their access" else "People and invites, in Admin Mode"
    SettingsPage.You -> when (hasPassword) {
        false -> "Your icon · no password yet: set one"
        else -> if (username.isNotEmpty()) "Your name and icon · signed in as $username" else "Your name, icon and sign-in"
    }
    SettingsPage.About -> if (perms.background && perms.batteryUnrestricted && perms.notifications) {
        "Version ${BuildConfig.VERSION_NAME} · all set"
    } else {
        "Phone setup needs attention"
    }
}

/** Hobbit Door's secret, only offered while it's the colors, at the bottom of Look and Feel. */
@Composable
private fun HobbitCard(prefs: Prefs) {
    if (ThemeState.palette != Palette.Forest) return
    SettingsCard("Round Door") {
        Row(Modifier.fillMaxWidth().clickable { prefs.hobbitMeals = !MealNames.hobbit; MealNames.hobbit = prefs.hobbitMeals }.padding(vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text("Hobbit mealtimes", style = MaterialTheme.typography.titleMedium)
                Hint("Second breakfast, elevenses, afternoon tea and supper, in place of the usual meal names.")
            }
            Switch(MealNames.hobbit, { prefs.hobbitMeals = it; MealNames.hobbit = it }, colors = accentSwitch())
        }
    }
}

/** Which speech engine this device uses for talking and reading aloud. */
@Composable
private fun VoiceCard(prefs: Prefs) {
    val context = LocalContext.current
    val haptics = LocalHapticFeedback.current
    var choice by remember { mutableStateOf(prefs.voiceEngine) }
    LaunchedEffect(Unit) { Voice.warmUp(context) }
    val features = prefs.serverFeatures
    fun name(e: Voice.Engine?) = when (e) {
        Voice.Engine.Phone -> "this phone's own speech"
        Voice.Engine.Server -> "your family's server"
        null -> "nothing (no speech service here, and the server has no voice)"
    }
    SettingsCard("Speech on This Device") {
        Hint("Where your talking is turned into words, and where things are read aloud, on this device. It doesn't change anyone's voice.")
        // Each choice falls back to the other when its first choice can't do it (Voice.kt).
        listOf(
            "auto" to ("Automatic" to (if (BuildConfig.FLAVOR == "google") "Listening: this phone's own speech when it has it (usually quickest), otherwise your family's server. "
                else "Listening: your family's server, otherwise this phone's own speech. ") +
                "Reading aloud: your family's server when it has a voice, otherwise this phone."),
            "phone" to ("This phone first" to "Android's own speech, often Google's, which may send what you say to Google. If this phone can't, your family's server is used."),
            "server" to ("Family server first" to "Speech runs on your family's server, so what you say stays with your family. If the server can't, this phone's own speech is used."),
        ).forEach { (id, label) ->
            Row(
                Modifier.fillMaxWidth().selectable(selected = choice == id) {
                    if (choice != id) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick)
                    choice = id
                    prefs.voiceEngine = id
                }.padding(vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                RadioButton(selected = choice == id, onClick = null)
                Column(Modifier.padding(start = 12.dp)) {
                    Text(label.first, style = MaterialTheme.typography.titleMedium)
                    Hint(label.second)
                }
            }
        }
        key(choice) {
            Hint("Now: listening with ${name(Voice.listener(context, features))}, and reading aloud with ${name(Voice.speaker(context, features))}.")
        }
    }
}

/**
 * FamLogic Launcher as someone's phone or tablet: which mode this device is in, and changing
 * it, which forgets everything on the device and starts setup again.
 */
@Composable
private fun LauncherModeCard() {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val mode = LauncherPerson.mode(context)
    var ask by remember { mutableStateOf(false) }
    SettingsCard("This Device") {
        Text("FamLogic Launcher, as ${mode?.title?.replaceFirstChar { it.lowercase() } ?: "a person's device"}: your home screen, with your apps in Apps on Home.",
            style = MaterialTheme.typography.bodyMedium)
        OutlinedButton(onClick = { ask = true }, modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp)) { Text("Change mode") }
        // With the FamLogic app here too, the Launcher shares location and gets the alerts.
        if (remember { LauncherPerson.appInstalled(context) }) {
            Text("The FamLogic app is also on this device. The Launcher shares your location and gets your alerts, so you can remove the app.",
                style = MaterialTheme.typography.bodyMedium, modifier = Modifier.padding(top = 8.dp))
            OutlinedButton(onClick = { LauncherPerson.uninstall(context, LauncherPerson.APP_PACKAGE) }, modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp)) { Text("Remove the FamLogic app") }
        }
    }
    if (ask) AlertDialog(
        onDismissRequest = { ask = false },
        title = { Text("Change this device's mode?") },
        text = { Text("This device leaves the family and forgets everything on it: your sign-in, settings and hidden apps. Then setup starts again, so you can choose TV, Display, Kids' tablet, My tablet or My phone.") },
        confirmButton = {
            TextButton(onClick = {
                ask = false
                scope.launch {
                    LauncherDevice.forgetEverything(context)
                    // Back to the Launcher's own start, which asks what this device is for.
                    val home = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME).setPackage(context.packageName)
                        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK)
                    runCatching { context.startActivity(home) }
                    (context as? android.app.Activity)?.finishAffinity()
                }
            }) { Text("Forget everything and change") }
        },
        dismissButton = { TextButton(onClick = { ask = false }) { Text("Cancel") } },
    )
}

/**
 * Look and Feel → Home Screen: arrange it (tiles you don't want go back in the
 * drawer), and how many tiles across. Which modules the family has is chosen in
 * the web console.
 */
@Composable
private fun HomeScreenCard(onOpenHomeEditor: () -> Unit) {
    val context = LocalContext.current
    SettingsCard("Home Screen") {
        OutlinedButton(onClick = onOpenHomeEditor, modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp)) { Text("Arrange home screen") }
        Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            Text("Tiles across", Modifier.weight(1f), style = MaterialTheme.typography.bodyLarge)
            listOf(2, 3, 4, 5).forEach { n ->
                val label = n.toString()
                FilterChip(
                    selected = HomeLayout.columns(0) == n,
                    onClick = { Prefs(context).homeColumns = n; HomeLayout.columns = n },
                    label = { Text(label) },
                    modifier = Modifier.padding(start = 6.dp),
                )
            }
        }
        Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            Text("Layout", Modifier.weight(1f), style = MaterialTheme.typography.bodyLarge)
            listOf(true to "Pages", false to "Free scrolling").forEach { (pages, label) ->
                FilterChip(
                    selected = HomeLayout.pages == pages,
                    onClick = { Prefs(context).homeMode = if (pages) "pages" else "scroll"; HomeLayout.pages = pages },
                    label = { Text(label) },
                    modifier = Modifier.padding(start = 6.dp),
                )
            }
        }
        Hint("Pages: Home moves a screen at a time as you scroll up or down. Free scrolling: one long board.")
        Hint("With 4 or 5 across, narrow tiles show just their icon, as shortcuts. Don't need something? Put its tile back in the drawer while arranging.")
    }
}

/**
 * Look → Bottom Bar: which sections sit on the bar along the bottom (as many as you like besides Home),
 * in what order, and whether it stays on the home screen. Like the web console's sidebar.
 */
@Composable
private fun NavBarCard(prefs: Prefs, features: Set<String>) {
    val available = visibleTabs(features, prefs).filter { it != Tab.Home }
    if (available.isEmpty()) return
    val context = LocalContext.current
    // The chosen ones in their order, then the rest.
    var chosen by remember { mutableStateOf(barTabs(features, prefs).filter { it != Tab.Home }) }
    var onHome by remember { mutableStateOf(prefs.navOnHome) }
    var order by remember { mutableStateOf(chosen + available.filter { it !in chosen }) }
    fun save(newOrder: List<Tab>, newChosen: Set<Tab>) {
        order = newOrder
        chosen = newOrder.filter { it in newChosen }
        prefs.navTabs = chosen.joinToString(",") { it.name }.ifEmpty { "-" } // "-": none chosen, not "the usual"
    }
    SettingsCard("Bottom Bar") {
        Hint("Choose what sits along the bottom, and drag ☰ to put them in order (or tap it for Move up and Move down). Home is always first. When they don't all fit, the bar scrolls sideways.")
        // Dragging: the row under the finger follows it, and swaps with a neighbor once it's
        // halfway over it. The order is saved when it's let go.
        var dragging by remember { mutableStateOf<Tab?>(null) }
        var dragDy by remember { androidx.compose.runtime.mutableFloatStateOf(0f) }
        val rowPx = remember { androidx.compose.runtime.mutableFloatStateOf(1f) }
        fun move(t: Tab, by: Int): Boolean {
            val i = order.indexOf(t)
            val j = i + by
            if (i < 0 || j !in order.indices) return false
            order = order.toMutableList().also { java.util.Collections.swap(it, i, j) }
            return true
        }
        order.forEachIndexed { i, t -> androidx.compose.runtime.key(t) {
            val lifted = dragging == t
            var menu by remember { mutableStateOf(false) }
            Row(
                Modifier.fillMaxWidth()
                    .onGloballyPositioned { rowPx.floatValue = it.size.height.toFloat().coerceAtLeast(1f) }
                    .zIndex(if (lifted) 1f else 0f)
                    .graphicsLayer { translationY = if (lifted) dragDy else 0f; shadowElevation = if (lifted) 8f else 0f }
                    .background(if (lifted) MaterialTheme.colorScheme.surfaceVariant else androidx.compose.ui.graphics.Color.Transparent),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box {
                    Icon(
                        Icons.Filled.DragHandle,
                        contentDescription = "Reorder ${tabLook(t).third}",
                        modifier = Modifier.size(48.dp).padding(12.dp)
                            .semantics {
                                customActions = listOfNotNull(
                                    if (i > 0) CustomAccessibilityAction("Move up") { move(t, -1).also { if (it) save(order, chosen.toSet()) } } else null,
                                    if (i < order.lastIndex) CustomAccessibilityAction("Move down") { move(t, 1).also { if (it) save(order, chosen.toSet()) } } else null,
                                )
                            }
                            .clickable(onClickLabel = "Move ${tabLook(t).third}") { menu = true }
                            .pointerInput(t) {
                                detectVerticalDragGestures(
                                    onDragStart = { dragging = t; dragDy = 0f },
                                    onDragEnd = { dragging = null; dragDy = 0f; save(order, chosen.toSet()) },
                                    onDragCancel = { dragging = null; dragDy = 0f; save(order, chosen.toSet()) },
                                ) { change, dy ->
                                    change.consume()
                                    dragDy += dy
                                    val h = rowPx.floatValue
                                    if (dragDy > h / 2 && move(t, 1)) dragDy -= h
                                    else if (dragDy < -h / 2 && move(t, -1)) dragDy += h
                                }
                            },
                    )
                    androidx.compose.material3.DropdownMenu(menu, { menu = false }) {
                        androidx.compose.material3.DropdownMenuItem(text = { Text("Move up") }, enabled = i > 0, onClick = { menu = false; if (move(t, -1)) save(order, chosen.toSet()) })
                        androidx.compose.material3.DropdownMenuItem(text = { Text("Move down") }, enabled = i < order.lastIndex, onClick = { menu = false; if (move(t, 1)) save(order, chosen.toSet()) })
                        androidx.compose.material3.DropdownMenuItem(text = { Text("Move to the start") }, enabled = i > 0, onClick = { menu = false; save(listOf(t) + order.filter { it != t }, chosen.toSet()) })
                    }
                }
                TabIcon(t, t in chosen, 24.dp)
                Text(tabLook(t).third, Modifier.weight(1f).padding(start = 12.dp), style = MaterialTheme.typography.bodyLarge)
                Switch(checked = t in chosen, colors = accentSwitch(), onCheckedChange = { on ->
                    save(order, if (on) chosen.toSet() + t else chosen.toSet() - t)
                })
            }
        } }
        SwitchRow(title = "Show the bar on Home", detail = "Off: the home screen (your tiles) has no bar along the bottom. Every other section still has it.", checked = onHome, onChange = { onHome = it; prefs.navOnHome = it })
        val left = prefs.assistantSide == "left"
        // One button that says what it will do: the Steward button sits in one bottom corner or the other.
        // The change shows straight away.
        OutlinedButton(
            onClick = { prefs.assistantSide = if (left) "right" else "left" },
            modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp),
        ) { Text(if (left) "Move ${Access.name("steward")} to the right" else "Move ${Access.name("steward")} to the left") }
        if (Assistant.available(prefs) && !Access.isChild) {
            var inChat by remember { mutableStateOf(prefs.stewardInChat) }
            SwitchRow(title = "${Access.name("steward")} at the top of Chat", detail = "Off: Chat shows only your family's chats. ${Access.name("steward")} is still in the corner.",
                checked = inChat, onChange = { inChat = it; prefs.stewardInChat = it })
        }
    }
}

/**
 * A voice as three menus: tone (first choice [none], no voice of its own), gender and accent.
 * [pick] saves the new voice and returns false if it couldn't, which puts the menus back.
 */
@Composable
private fun VoiceMenus(label: String, current: String, none: String, pick: suspend (String) -> Boolean) {
    val scope = rememberCoroutineScope()
    var voice by remember(current) { mutableStateOf(Voice.canon(current)) }
    val (a, g, t) = (voice.ifEmpty { "us-f-" }).split("-")
    fun choose(next: String) {
        if (next == voice) return
        val before = voice
        voice = next
        scope.launch { if (!pick(next)) voice = before }
    }
    OptionPicker("$label: tone", listOf("") + Voice.tones.map { it.first }, t, { choose(if (it.isEmpty()) "" else "$a-$g-$it") }) { id -> Voice.tones.firstOrNull { it.first == id }?.second ?: none }
    if (voice.isNotEmpty()) {
        Spacer(Modifier.height(6.dp))
        OptionPicker("$label: gender", Voice.genders.map { it.first }, g, { choose("$a-$it-$t") }) { id -> Voice.genders.first { it.first == id }.second }
        Spacer(Modifier.height(6.dp))
        OptionPicker("$label: accent", Voice.accents.map { it.first }, a, { choose("$it-$g-$t") }) { id -> Voice.accents.first { it.first == id }.second }
    }
}

/**
 * You → Your Messages' Voice: the voice your messages are read aloud in, for everyone. Admins
 * choose it (in the console's Family page for anyone, or here for themselves); others just see it.
 */
@Composable
private fun ReadingVoiceCard(prefs: Prefs, current: String, canChoose: Boolean, onChanged: () -> Unit) {
    val context = LocalContext.current
    SettingsCard("Your Messages' Voice") {
        if (!canChoose) {
            Hint("Your messages are read aloud in: ${Voice.name(current) ?: "each device's usual voice"}. An admin chooses this.")
            return@SettingsCard
        }
        Hint("How your messages sound to everyone when they're read aloud.")
        VoiceMenus("Your messages' voice", current, "No preference") { id ->
            runCatching { Api(prefs.serverUrl, prefs.token).setVoice(id) }
                .onSuccess { onChanged(); if (id.isNotEmpty()) Voice.speak(context, prefs, "Hi! This is how your messages will sound.", id) }
                .onFailure { android.widget.Toast.makeText(context, "Couldn't save: ${it.message}", android.widget.Toast.LENGTH_SHORT).show() }
                .isSuccess
        }
    }
}

/**
 * Steward's voice and reading speed: how Steward, and anything read aloud to you without a voice
 * of its own, sounds to you. Hear it plays a short recording at the chosen speed.
 */
@Composable
private fun StewardVoiceCard(prefs: Prefs, current: String, onChanged: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var chosen by remember(current) { mutableStateOf(current) }
    var speed by remember { mutableStateOf(prefs.voiceSpeed.takeIf { it > 0f } ?: 1f) }
    SettingsCard("Steward's Voice") {
        Hint("How ${Access.name("steward")} sounds to you. Only you hear this.")
        VoiceMenus("${Access.name("steward")}'s voice", current, "Usual") { id ->
            runCatching { Api(prefs.serverUrl, prefs.token).setStewardVoice(id) }
                .onSuccess { chosen = id; onChanged() }
                .onFailure { android.widget.Toast.makeText(context, "Couldn't save: ${it.message}", android.widget.Toast.LENGTH_SHORT).show() }
                .isSuccess
        }
        Spacer(Modifier.height(12.dp))
        Text("Speed: ${(speed * 100).roundToInt()}%", style = MaterialTheme.typography.titleSmall)
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text("Slower", style = MaterialTheme.typography.bodySmall)
            androidx.compose.material3.Slider(
                value = speed, onValueChange = { speed = (it * 20).roundToInt() / 20f },
                onValueChangeFinished = { prefs.voiceSpeed = if (speed == 1f) 0f else speed },
                valueRange = 0.6f..1.4f, steps = 15,
                modifier = Modifier.weight(1f).padding(horizontal = 8.dp).semantics { contentDescription = "Reading speed" },
            )
            Text("Faster", style = MaterialTheme.typography.bodySmall)
        }
        TextButton(onClick = { scope.launch { if (!Voice.sample(context, prefs, Voice.canon(chosen), speed)) Voice.oops(context) } }) {
            androidx.compose.material3.Icon(Icons.AutoMirrored.Filled.VolumeUp, contentDescription = null)
            Text("Hear it", Modifier.padding(start = 6.dp))
        }
    }
}

/** A theme's look in a dot: its background, with its main and second colors as a split inside. */
@Composable
private fun ThemeSwatch(p: Palette, size: Int = 28) {
    val (bg, accent, second) = p.swatches
    androidx.compose.foundation.Canvas(Modifier.size(size.dp)) {
        val r = this.size.minDimension / 2
        drawCircle(androidx.compose.ui.graphics.Color(bg), r)
        drawArc(androidx.compose.ui.graphics.Color(accent), 90f, 180f, true, topLeft = androidx.compose.ui.geometry.Offset(r * .25f, r * .25f), size = androidx.compose.ui.geometry.Size(r * 1.5f, r * 1.5f))
        drawArc(androidx.compose.ui.graphics.Color(second), 270f, 180f, true, topLeft = androidx.compose.ui.geometry.Offset(r * .25f, r * .25f), size = androidx.compose.ui.geometry.Size(r * 1.5f, r * 1.5f))
        drawCircle(androidx.compose.ui.graphics.Color(0x33000000), r, style = androidx.compose.ui.graphics.drawscope.Stroke(1.dp.toPx()))
    }
}

/** About → This device: shown only on a device paired as a family display (set by pairing, not a switch). */
@Composable
private fun AdvancedCard() {
    if (!Access.isDisplay) return
    SettingsCard("This device") {
        Hint("Paired as a family display: full-screen tiles, the screen stays on while charging and it doesn't share a location. " +
            "To use it as a person's phone, choose Leave this server below and join again with a person's code.")
        if (!Access.pinSet) {
            Hint("No parent PIN is set yet, so anyone can open settings here. An admin sets one in the web console (Access & Control → Parent PIN).")
        }
    }
}

private fun plural(n: Int, word: String) = if (n == 1) "$n $word" else "$n ${word}s"

/** Where FamLogic's source code is (the AGPL asks that users can get it). */
const val SOURCE_URL = "https://github.com/Pretendgineering/FamLogic"

// ---------------------------------------------------------------- pages

@Composable
private fun SharingPage(prefs: Prefs, sharing: Boolean, onSharingChange: (Boolean) -> Unit) {
    val context = LocalContext.current
    val haptics = LocalHapticFeedback.current
    var interval by remember { mutableIntStateOf(prefs.intervalMinutes) }
    var wifi by remember { mutableStateOf(prefs.wifiPositioning) }
    var confirmWifi by remember { mutableStateOf(false) }

    SettingsCard {
        SwitchRow(
            title = "Share my location",
            detail = if (sharing) "Your groups can see where you are" else "Paused. Everyone sees \"sharing paused\"",
            checked = sharing,
            onChange = onSharingChange,
        )
    }
    SettingsCard("Update Every") {
        Hint("More often is more up to date but uses more battery.")
        Prefs.INTERVAL_CHOICES.forEach { minutes ->
            Row(
                Modifier.fillMaxWidth().selectable(selected = interval == minutes) {
                    if (interval != minutes) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick)
                    interval = minutes
                    prefs.intervalMinutes = minutes
                    LocationService.start(context) // restarts with the new interval
                }.padding(vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                RadioButton(selected = interval == minutes, onClick = null)
                Text(plural(minutes, "minute"), Modifier.padding(start = 12.dp))
            }
        }
    }
    SettingsCard("Battery") {
        var saver by remember { mutableStateOf(prefs.batterySaver) }
        SwitchRow(
            title = "Update less often when my battery is low",
            detail = "Below ${LocationService.SAVER_LEVEL}% and not charging, updates slow to every ${LocationService.SAVER_INTERVAL_MIN} minutes so your phone lasts longer. Others see \"saving battery\". An SOS always updates every 15 seconds.",
            checked = saver,
            onChange = {
                saver = it
                prefs.batterySaver = it
                LocationService.start(context)
            },
        )
    }
    if (Flavor.GOOGLE) GoogleCard(prefs)
    SettingsCard("Wi-Fi Positioning") {
        SwitchRow(
            title = "Find my location from Wi-Fi",
            detail = "For tablets and phones without GPS or a SIM. When the phone can't find its own location, " +
                "the nearby Wi-Fi networks are looked up with beaconDB, a free community service.",
            checked = wifi,
            onChange = { on ->
                if (on) confirmWifi = true else {
                    wifi = false
                    prefs.wifiPositioning = false
                    LocationService.start(context)
                }
            },
        )
    }
    if (confirmWifi) {
        AlertDialog(
            onDismissRequest = { confirmWifi = false },
            title = { Text("Use beaconDB?") },
            text = {
                Text(
                    "When this phone can't find its location itself, FamLogic will send the hardware addresses " +
                        "(BSSIDs) and signal strengths of nearby Wi-Fi networks to api.beacondb.net, which answers with " +
                        "a rough location. Your name and account are never sent. Networks whose name ends in _nomap are skipped.",
                )
            },
            confirmButton = {
                TextButton(onClick = {
                    confirmWifi = false
                    wifi = true
                    prefs.wifiPositioning = true
                    LocationService.start(context)
                }) { Text("Turn on") }
            },
            dismissButton = { TextButton(onClick = { confirmWifi = false }) { Text("Cancel") } },
        )
    }
}

@Composable
private fun GroupsPage(
    prefs: Prefs,
    sharing: Boolean,
    circles: List<CircleInfo>,
    onCircleSharingChange: (CircleInfo, Boolean) -> Unit,
    onCirclesChanged: () -> Unit,
) {
    var joining by remember { mutableStateOf(false) }
    SettingsCard("Your Groups") {
        Hint(
            if (circles.size > 1) {
                "You see people who share a group with you. Choose which groups see where you are."
            } else {
                "You see people who share a group with you. Ask whoever runs your server for an invite to join another group."
            },
        )
        circles.forEach { c ->
            SwitchRow(
                title = c.name,
                detail = if (c.sharing && sharing) "Sees where you are" else "Sees you as \"sharing paused\"",
                checked = c.sharing,
                enabled = sharing && circles.size > 1,
                onChange = { on -> onCircleSharingChange(c, on) },
            )
        }
        if (!sharing) Hint("Sharing is paused for everyone (Settings › Sharing).")
        FilledTonalButton(onClick = { joining = true }, modifier = Modifier.padding(top = 8.dp)) { Text("Join another group…") }
    }
    if (joining) {
        JoinCircleDialog(prefs, initialCode = "", onDone = { joined ->
            joining = false
            if (joined) onCirclesChanged()
        })
    }
}

@Composable
private fun FencesPage(
    prefs: Prefs,
    circles: List<CircleInfo>,
    places: List<Place>,
    onEditPlace: (PlaceEdit) -> Unit,
    shareArrivals: Boolean?,
    onShareArrivalsChange: (Boolean) -> Unit,
    onPlacesChanged: () -> Unit = {},
) {
    var notifyArrivals by remember { mutableStateOf(prefs.notifyArrivals) }
    var notifyDepartures by remember { mutableStateOf(prefs.notifyDepartures) }
    var mutedPlaces by remember { mutableStateOf(prefs.mutedPlaces) }
    val groupName = circles.associate { it.id to it.name }

    SettingsCard("Your Fences") {
        Hint("A fence is an area like Home, Work or Grandma's. Everyone in its group is told when someone arrives or leaves. Tap one to change it; switch one off to stop its alerts on this phone.")
        if (places.isEmpty()) {
            Text("No fences yet.", style = MaterialTheme.typography.bodyMedium, modifier = Modifier.padding(vertical = 8.dp))
        }
        val anyGroup = places.any { it.category.isNotEmpty() }
        var lastGroup: String? = null
        places.sortedWith(compareBy({ it.category.isEmpty() }, { it.category }, { it.name })).forEach { p ->
            if (anyGroup && p.category != lastGroup) {
                lastGroup = p.category
                Text(p.category.ifEmpty { "Other places" }, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.primary, modifier = Modifier.padding(top = 10.dp))
            }
            Row(
                Modifier.fillMaxWidth().clickable { onEditPlace(PlaceEdit.Edit(p)) }.padding(vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Surface(shape = CircleShape, color = MaterialTheme.colorScheme.secondaryContainer, modifier = Modifier.size(36.dp)) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(Icons.Filled.Place, contentDescription = null, tint = MaterialTheme.colorScheme.onSecondaryContainer)
                    }
                }
                Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
                    Text(p.name, style = MaterialTheme.typography.bodyLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    val size = if (p.radius < 1000) "${p.radius.toInt()} m" else "${p.radius / 1000} km"
                    val group = if (circles.size > 1) groupName[p.circleId]?.let { " · $it" } ?: "" else ""
                    Hint(size + group + (p.schedule?.let { " · " + scheduleSummary(it) } ?: ""))
                }
                Switch(
                    colors = accentSwitch(),
                    checked = p.id !in mutedPlaces,
                    onCheckedChange = { on ->
                        mutedPlaces = if (on) mutedPlaces - p.id else mutedPlaces + p.id
                        prefs.mutedPlaces = mutedPlaces
                    },
                )
            }
        }
        FilledTonalButton(onClick = { onEditPlace(PlaceEdit.Add()) }, modifier = Modifier.padding(top = 8.dp)) { Text("Add a fence…") }
        Hint("You can also long-press the map to add one at that spot.")
        if (prefs.role == "parent" || prefs.role == "grandparent") {
            var looking by remember { mutableStateOf(false) }
            OutlinedButton(onClick = { looking = true }, modifier = Modifier.padding(top = 4.dp)) { Text("Suggest Fences…") }
            if (looking) NearbyDialog(prefs, places, onAddOwn = { name -> looking = false; onEditPlace(PlaceEdit.Add(name = name)) }) { looking = false; onPlacesChanged() }
        }
    }
    if (circles.size > 1) {
        var mutedGroups by remember { mutableStateOf(prefs.mutedGroups) }
        SettingsCard("Fence Alerts by Group") {
            Hint("Switch a group off to stop alerts about all of its fences on this phone.")
            circles.forEach { c ->
                SwitchRow(
                    title = c.name,
                    detail = "",
                    checked = c.id !in mutedGroups,
                    onChange = { on ->
                        mutedGroups = if (on) mutedGroups - c.id else mutedGroups + c.id
                        prefs.mutedGroups = mutedGroups
                    },
                )
            }
        }
    }
    SettingsCard("Fence Alerts") {
        SwitchRow(
            title = "Tell others when I arrive or leave",
            detail = "Only for fences in groups you share your location with.",
            checked = shareArrivals ?: true,
            enabled = shareArrivals != null,
            onChange = onShareArrivalsChange,
        )
        SwitchRow(
            title = "Notify me when someone arrives",
            detail = "",
            checked = notifyArrivals,
            onChange = { notifyArrivals = it; prefs.notifyArrivals = it },
        )
        SwitchRow(
            title = "Notify me when someone leaves",
            detail = "",
            checked = notifyDepartures,
            onChange = { notifyDepartures = it; prefs.notifyDepartures = it },
        )
    }
}

@Composable
private fun AlertsPage(
    prefs: Prefs,
    features: Set<String>?,
    shareLowBattery: Boolean?,
    onShareLowBatteryChange: (Boolean) -> Unit,
    others: List<Member>,
) {
    val context = LocalContext.current
    var notifyLowBattery by remember { mutableStateOf(prefs.notifyLowBattery) }
    var lowBatteryThreshold by remember { mutableIntStateOf(prefs.lowBatteryThreshold) }
    var instantAlerts by remember { mutableStateOf(prefs.instantAlerts) }
    var showSos by remember { mutableStateOf(prefs.showSosButton) }
    var notifySos by remember { mutableStateOf(prefs.notifySos) }
    var confirmSosOff by remember { mutableStateOf(false) }
    var showCheckIn by remember { mutableStateOf(prefs.showCheckInButton) }
    var notifyCheckIn by remember { mutableStateOf(prefs.notifyCheckIn) }
    fun supports(f: String) = features == null || f in features
    var mutedPeople by remember { mutableStateOf(prefs.mutedPeople) }
    var notifySilent by remember { mutableStateOf(prefs.notifySilent) }

    if (others.isNotEmpty()) {
        SettingsCard("Who You Get Alerts About") {
            Hint("Switch someone off to stop their arrivals, departures, check-ins and battery alerts on this phone. Their SOS always gets through.")
            others.forEach { m ->
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    MiniAvatar(m)
                    Box(Modifier.weight(1f).padding(start = 12.dp)) {
                        SwitchRow(
                            title = m.name,
                            detail = if (m.id in mutedPeople) "Muted (except SOS)" else "",
                            checked = m.id !in mutedPeople,
                            onChange = { on ->
                                mutedPeople = if (on) mutedPeople - m.id else mutedPeople + m.id
                                prefs.mutedPeople = mutedPeople
                            },
                        )
                    }
                }
            }
        }
    }
    if (supports("driving")) {
        var notifyDriving by remember { mutableStateOf(prefs.notifyDriving) }
        SettingsCard("Driving") {
            SwitchRow(
                title = "Tell me when someone starts driving",
                detail = "Driving is worked out from speed (over about 25 km/h / 15 mph). A short stop doesn't count as a new drive.",
                checked = notifyDriving,
                onChange = { notifyDriving = it; prefs.notifyDriving = it },
            )
        }
    }
    if (supports("silence")) {
        SettingsCard("Quiet Phones") {
            SwitchRow(
                title = "Tell me when someone's phone goes quiet",
                detail = "If a phone that shares its location hasn't been in touch for several hours (switched off, flat battery, or the app was stopped).",
                checked = notifySilent,
                onChange = { notifySilent = it; prefs.notifySilent = it },
            )
        }
    }

    if (supports("sos")) {
        SettingsCard("SOS") {
            SwitchRow(
                title = "Show the SOS bar",
                detail = "Hold it for 3 seconds to alert everyone. Your location is then shared every 15 seconds until you say you're OK.",
                checked = showSos,
                onChange = { showSos = it; prefs.showSosButton = it },
            )
            SwitchRow(
                title = "Notify me when someone sends an SOS",
                detail = "Rings like an alarm until you look.",
                checked = notifySos,
                onChange = { on -> if (on) { notifySos = true; prefs.notifySos = true } else confirmSosOff = true },
            )
            if (notifySos) {
                OutlinedButton(onClick = {
                    Alerts.ensureChannels(context)
                    context.startActivity(
                        Intent(Settings.ACTION_CHANNEL_NOTIFICATION_SETTINGS)
                            .putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
                            .putExtra(Settings.EXTRA_CHANNEL_ID, Alerts.CHANNEL_SOS),
                    )
                }) { Text("Let SOS ring in Do Not Disturb…") }
                Hint("Opens Android's settings for SOS alerts. Turn on \"Override Do Not Disturb\" so an SOS always gets through.")
            }
        }
    }
    if (supports("checkin")) {
        SettingsCard("Check-Ins") {
            SwitchRow(
                title = "Show the Check in button",
                detail = "Send \"I'm here\" with your location and an optional note.",
                checked = showCheckIn,
                onChange = { showCheckIn = it; prefs.showCheckInButton = it },
            )
            SwitchRow(
                title = "Notify me when someone checks in",
                detail = "",
                checked = notifyCheckIn,
                onChange = { notifyCheckIn = it; prefs.notifyCheckIn = it },
            )
        }
    }
    SettingsCard("Low Battery") {
        SwitchRow(
            title = "Tell others when my battery is low",
            detail = "They get a notification when your battery drops to 15% or 10%, unless you're charging.",
            checked = shareLowBattery ?: true,
            enabled = shareLowBattery != null, // wait until we know the server's setting
            onChange = onShareLowBatteryChange,
        )
        SwitchRow(
            title = "Notify me when someone's battery is low",
            detail = "",
            checked = notifyLowBattery,
            onChange = { notifyLowBattery = it; prefs.notifyLowBattery = it },
        )
        if (notifyLowBattery) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("Notify me at", style = MaterialTheme.typography.bodyMedium)
                Prefs.LOW_BATTERY_CHOICES.forEach { level ->
                    Row(
                        Modifier.selectable(selected = lowBatteryThreshold == level) {
                            lowBatteryThreshold = level
                            prefs.lowBatteryThreshold = level
                        }.padding(start = 12.dp, top = 6.dp, bottom = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        RadioButton(selected = lowBatteryThreshold == level, onClick = null)
                        Text("$level%", Modifier.padding(start = 4.dp))
                    }
                }
            }
        }
    }
    if (supports("instant-alerts")) {
        SettingsCard("Speed") {
            SwitchRow(
                title = "Get alerts within seconds",
                detail = "Keeps a connection open to your server so SOS and other alerts arrive right away, even while your own " +
                    "sharing is paused. Uses a little more battery. When off, alerts can take up to one update interval.",
                checked = instantAlerts,
                onChange = {
                    instantAlerts = it
                    prefs.instantAlerts = it
                    LocationService.start(context)
                },
            )
        }
    }

    if (confirmSosOff) {
        AlertDialog(
            onDismissRequest = { confirmSosOff = false },
            title = { Text("Turn off SOS alerts?") },
            text = { Text("If someone sends an SOS, this phone won't notify you. You'll only see it when you open the app.") },
            confirmButton = {
                TextButton(onClick = { confirmSosOff = false; notifySos = false; prefs.notifySos = false }) { Text("Turn off") }
            },
            dismissButton = { TextButton(onClick = { confirmSosOff = false }) { Text("Keep them on") } },
        )
    }
}

@Composable
private fun TrailPage(
    prefs: Prefs,
    trailHours: Int?,
    onTrailHoursChange: (Int) -> Unit,
    tripDays: Int?,
    onTripDaysChange: (Int) -> Unit,
    canTrips: Boolean,
) {
    val haptics = LocalHapticFeedback.current
    var showTrails by remember { mutableStateOf(prefs.showTrails) }
    SettingsCard("Keep My Trail") {
        Hint(
            "Where you've been recently, drawn as a line when someone taps you. Only people who can see your " +
                "location see it. Turning it off deletes it.",
        )
        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.horizontalScroll(rememberScrollState()).padding(top = 6.dp)) {
            listOf(0 to "Off", 6 to "6 hours", 12 to "12 hours", 24 to "24 hours").forEach { (h, label) ->
                FilterChip(
                    selected = trailHours == h,
                    enabled = trailHours != null,
                    onClick = {
                        if (trailHours != h) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick)
                        onTrailHoursChange(h)
                    },
                    label = { Text(label) },
                )
            }
        }
    }
    SettingsCard {
        SwitchRow(
            title = "Show a person's trail when I tap them",
            detail = "",
            checked = showTrails,
            onChange = { showTrails = it; prefs.showTrails = it },
        )
    }
    if (canTrips) {
        var notifyTrips by remember { mutableStateOf(prefs.notifyTrips) }
        SettingsCard("Keep My Trips") {
            Hint(
                "Your journeys between stops, like \"Home → School, 12 min, 4.2 km\", each with its route. " +
                    "The same people who can see your location can look through them. Turning it off deletes them.",
            )
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.horizontalScroll(rememberScrollState()).padding(top = 6.dp)) {
                listOf(0 to "Off", 1 to "1 day", 3 to "3 days", 7 to "7 days").forEach { (d, label) ->
                    FilterChip(
                        selected = tripDays == d,
                        enabled = tripDays != null,
                        onClick = {
                            if (tripDays != d) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick)
                            onTripDaysChange(d)
                        },
                        label = { Text(label) },
                    )
                }
            }
        }
        SettingsCard {
            SwitchRow(
                title = "Notify me when someone finishes a trip",
                detail = "E.g. \"Sam finished Home → School\". Off by default; fence alerts often say enough.",
                checked = notifyTrips,
                onChange = { notifyTrips = it; prefs.notifyTrips = it },
            )
        }
    }
}

@Composable
private fun LookCards(prefs: Prefs) {
    val haptics = LocalHapticFeedback.current
    if (Access.role == "grandparent") {
        val context = LocalContext.current
        val scope = rememberCoroutineScope()
        SettingsCard("Easier to Use") {
            SwitchRow(
                title = "Bigger buttons and text",
                detail = "Larger targets and words across the app.",
                checked = Access.big,
                onChange = { on -> Access.big = on; scope.launch { runCatching { Api(prefs.serverUrl, prefs.token).setAssist(big = on) } } },
            )
            SwitchRow(
                title = "Picture icons",
                detail = "Pictures instead of the usual symbols: a tiny map, an envelope with a pencil, and more.",
                checked = Access.pictures,
                onChange = { on -> Access.pictures = on; scope.launch { runCatching { Api(prefs.serverUrl, prefs.token).setAssist(pictures = on) } } },
            )
            if (Access.pictures) PictureGallery()
        }
    }

    SettingsCard("Colors") {
        // The current theme; tap to pull open the whole collection (each with its little story),
        // like a shade, and pick one to watch the app recolour.
        var open by remember { mutableStateOf(false) }
        val turn by androidx.compose.animation.core.animateFloatAsState(if (open) 180f else 0f, label = "caret")
        Row(
            Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp))
                .background(MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (open) .55f else .3f))
                .clickable { open = !open }.padding(horizontal = 12.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            ThemeSwatch(ThemeState.palette, 36)
            Column(Modifier.weight(1f).padding(start = 12.dp)) {
                Text(ThemeState.palette.label(Access.isChild), style = MaterialTheme.typography.titleMedium)
                Hint(if (open) "Pick one: the whole app changes at once." else ThemeState.palette.blurb(Access.isChild))
            }
            Icon(Icons.Filled.KeyboardArrowDown, contentDescription = if (open) "Close" else "See all the colors", modifier = Modifier.graphicsLayer { rotationZ = turn })
        }
        androidx.compose.animation.AnimatedVisibility(
            visible = open,
            enter = androidx.compose.animation.expandVertically(androidx.compose.animation.core.spring(dampingRatio = .85f, stiffness = 320f)) + androidx.compose.animation.fadeIn(),
            exit = androidx.compose.animation.shrinkVertically(androidx.compose.animation.core.tween(220)) + androidx.compose.animation.fadeOut(),
        ) {
            Column(Modifier.padding(top = 6.dp)) {
                Palette.entries.forEach { p ->
                    val on = ThemeState.palette == p
                    Row(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp))
                            .background(if (on) MaterialTheme.colorScheme.secondaryContainer else androidx.compose.ui.graphics.Color.Transparent)
                            .clickable {
                                if (!on) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick)
                                prefs.appTheme = p.id
                                ThemeState.palette = p // the whole app recolours straight away
                            }
                            .padding(horizontal = 10.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        ThemeSwatch(p, 30)
                        Column(Modifier.weight(1f).padding(start = 12.dp)) {
                            Text(p.label(Access.isChild), style = MaterialTheme.typography.titleMedium, fontWeight = if (on) FontWeight.Bold else FontWeight.Normal)
                            Hint(p.blurb(Access.isChild))
                        }
                        if (on) Icon(Icons.Filled.Check, contentDescription = "In use", tint = MaterialTheme.colorScheme.primary)
                    }
                }
            }
        }
        Hint("Only changes this device.")
    }
    SettingsCard("Light or Dark") {
        listOf("system" to "Same as this phone", "light" to "Light", "dark" to "Dark").forEach { (id, label) ->
            Row(
                Modifier.fillMaxWidth().selectable(selected = ThemeState.mode == id) {
                    if (ThemeState.mode != id) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick)
                    prefs.darkMode = id
                    ThemeState.mode = id
                }.padding(vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                RadioButton(selected = ThemeState.mode == id, onClick = null)
                Text(label, Modifier.padding(start = 12.dp))
            }
        }
    }
}

/** Location Sharing → the map's look (this phone only). */
@Composable
private fun MapStyleCards(prefs: Prefs, onChange: (String) -> Unit, onDimChange: (Boolean) -> Unit) {
    var dim by remember { mutableStateOf(prefs.dimMap) }
    val haptics = LocalHapticFeedback.current
    var style by remember { mutableStateOf(prefs.mapStyle) }
    SettingsCard("Map Style") {
        Hint("Only changes this phone. All are free maps from OpenStreetMap data.")
        MapStyles.all.forEach { s ->
            Row(
                Modifier.fillMaxWidth().selectable(selected = style == s.id) {
                    if (style != s.id) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick)
                    style = s.id
                    prefs.mapStyle = s.id
                    onChange(s.id) // the map switches right away, not when Settings closes
                }.padding(vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                RadioButton(selected = style == s.id, onClick = null)
                Column(Modifier.padding(start = 12.dp)) {
                    Text(s.title, style = MaterialTheme.typography.bodyLarge)
                    Hint(s.description)
                }
            }
        }
    }
    SettingsCard {
        SwitchRow(
            title = "Soften the map in dark mode",
            detail = "Takes the glare off the bright map at night.",
            checked = dim,
            onChange = { dim = it; prefs.dimMap = it; onDimChange(it) },
        )
    }
}

@Composable
private fun AccountPage(
    prefs: Prefs,
    username: String,
    hasPassword: Boolean?,
    onPasswordSaved: (String) -> Unit,
) {
    val scope = rememberCoroutineScope()
    var name by remember { mutableStateOf("") }
    var nameMsg by remember { mutableStateOf<String?>(null) }
    val haptics = LocalHapticFeedback.current
    if (Access.canSignIn) SettingsCard("Sign-In") { AccountSection(prefs, username, hasPassword, onPasswordSaved) }
    SettingsCard("Your Name") {
        Hint("What others see on the map.")
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(
                value = name,
                onValueChange = { name = it.take(40); nameMsg = null },
                placeholder = { Text("New name") },
                singleLine = true,
                modifier = Modifier.weight(1f),
            )
            Button(enabled = name.isNotBlank(), onClick = {
                scope.launch {
                    nameMsg = try {
                        Api(prefs.serverUrl, prefs.token).setName(name.trim())
                        haptics.performHapticFeedback(HapticFeedbackType.Confirm)
                        name = ""
                        "Saved"
                    } catch (e: IOException) {
                        e.message ?: "Couldn't save"
                    }
                }
            }) { Text("Save") }
        }
        nameMsg?.let { Text(it, style = MaterialTheme.typography.bodySmall) }
    }
    // Your number, for the Call buttons on others' alerts (SOS, pick-ups, low battery).
    if (!Access.younger) SettingsCard("Your Phone Number") {
        var phone by remember { mutableStateOf(Directory.phones[prefs.memberId].orEmpty()) }
        var phoneMsg by remember { mutableStateOf<String?>(null) }
        Hint("Your family's Call buttons use it. Only your family can see it.")
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(
                value = phone, onValueChange = { phone = it.take(24); phoneMsg = null },
                placeholder = { Text("+44 7700 900123") }, singleLine = true, modifier = Modifier.weight(1f),
                keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.Phone),
            )
            Button(onClick = {
                scope.launch {
                    phoneMsg = try {
                        Api(prefs.serverUrl, prefs.token).setPhone(phone.trim())
                        haptics.performHapticFeedback(HapticFeedbackType.Confirm)
                        if (phone.isBlank()) "Removed" else "Saved"
                    } catch (e: IOException) {
                        e.message ?: "Couldn't save"
                    }
                }
            }) { Text("Save") }
        }
        phoneMsg?.let { Text(it, style = MaterialTheme.typography.bodySmall) }
    }
    if (!Access.isChild && !Access.isDisplay) OwnAgentCard(prefs)
}

/**
 * Your own AI agent: a key for an agent of yours (Hermes, OpenClaw, Claude Desktop, any MCP client)
 * that acts as you, with your permissions and your own things. Shown when the family has AI & API
 * access on (the server answers; otherwise the card stays away).
 */
@Composable
private fun OwnAgentCard(prefs: Prefs) {
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val clipboard = androidx.compose.ui.platform.LocalClipboardManager.current
    var data by remember { mutableStateOf<org.json.JSONObject?>(null) }
    var made by remember { mutableStateOf<String?>(null) }
    var name by remember { mutableStateOf("") }
    val api = { Api(prefs.serverUrl, prefs.token) }
    suspend fun load() { data = runCatching { api().call("GET", "/api/me/keys") }.getOrNull() }
    LaunchedEffect(Unit) { load() }
    val d = data ?: return
    val keys = d.optJSONArray("keys") ?: org.json.JSONArray()
    SettingsCard("Your Own AI Agent") {
        Hint("An agent of yours (Hermes, OpenClaw, Claude Desktop, any MCP client) can look after your things as you: what you can see and change, your own checklists and calendar, nobody else's. Give it this address and a key.")
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(d.optString("mcpURL"), Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
            TextButton(onClick = { clipboard.setText(androidx.compose.ui.text.AnnotatedString(d.optString("mcpURL"))) }) { Text("Copy") }
        }
        for (i in 0 until keys.length()) {
            val k = keys.getJSONObject(i)
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(k.optString("name"), style = MaterialTheme.typography.bodyLarge)
                    Text(k.optString("prefix") + "… · " + (if (k.optInt("uses") > 0) "used ${k.optInt("uses")} times" else "not used yet"),
                        style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                TextButton(onClick = {
                    scope.launch {
                        runCatching { api().call("DELETE", "/api/me/keys/${k.optString("id")}") }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
                        load()
                    }
                }) { Text("Revoke", color = MaterialTheme.colorScheme.error) }
            }
        }
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(name, { name = it.take(40) }, placeholder = { Text("e.g. Hermes on my laptop") }, singleLine = true, modifier = Modifier.weight(1f))
            Button(enabled = name.isNotBlank(), onClick = {
                scope.launch {
                    // Everything it could need except where people are, the whole vault and the budget
                    // (those can be added from the console).
                    val all = d.optJSONArray("scopes") ?: org.json.JSONArray()
                    val scopes = org.json.JSONArray((0 until all.length()).map { all.getJSONObject(it).optString("id") }.filter { it !in setOf("location", "notes", "budget") })
                    runCatching { api().call("POST", "/api/me/keys", org.json.JSONObject().put("name", name.trim()).put("scopes", scopes).put("days", 365)) }
                        .onSuccess { made = it.optString("key"); name = "" }
                        .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
                    load()
                }
            }) { Text("Make a key") }
        }
        made?.let { key ->
            Text("Copy this key now: it won't be shown again. It expires in a year.", style = MaterialTheme.typography.bodySmall)
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(key, Modifier.weight(1f), style = MaterialTheme.typography.bodySmall, fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace)
                TextButton(onClick = { clipboard.setText(androidx.compose.ui.text.AnnotatedString(key)) }) { Text("Copy") }
            }
        }
    }
}

/** Your icon (an emoji and a color), at the top of Customize. */
@Composable
private fun IconCard(prefs: Prefs, me: Member?, canEmoji: Boolean, onProfileChanged: () -> Unit) {
    val scope = rememberCoroutineScope()
    var emojiMsg by remember { mutableStateOf<String?>(null) }
    val haptics = LocalHapticFeedback.current
    var picking by remember { mutableStateOf(false) }
    fun saveIcon(emoji: String, color: String) {
        scope.launch {
            emojiMsg = try {
                Api(prefs.serverUrl, prefs.token).setIcon(emoji, color)
                haptics.performHapticFeedback(HapticFeedbackType.Confirm)
                onProfileChanged()
                "Saved"
            } catch (e: IOException) {
                e.message ?: "Couldn't save"
            }
        }
    }

    if (canEmoji && me != null) {
        SettingsCard("Your Icon") {
            Row(
                Modifier.fillMaxWidth().clickable { picking = true }.padding(vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Avatar(me, 56)
                Column(Modifier.weight(1f).padding(horizontal = 16.dp)) {
                    Text("Change your icon", style = MaterialTheme.typography.bodyLarge)
                    Hint("Pick a color and an emoji for your map pin.")
                }
                Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            // A picture instead of the emoji or initial (a parent sets one for younger children).
            if (!Access.younger) {
                val context = androidx.compose.ui.platform.LocalContext.current
                var cropping by remember { mutableStateOf<android.net.Uri?>(null) }
                val pick = androidx.activity.compose.rememberLauncherForActivityResult(androidx.activity.result.contract.ActivityResultContracts.PickVisualMedia()) { uri ->
                    if (uri != null) cropping = uri
                }
                cropping?.let { uri ->
                    PhotoCropDialog(uri, onCancel = { cropping = null }, onDone = { jpeg ->
                        cropping = null
                        scope.launch {
                        emojiMsg = try {
                            Api(prefs.serverUrl, prefs.token).setPhoto(jpeg)
                            haptics.performHapticFeedback(HapticFeedbackType.Confirm)
                            onProfileChanged()
                            "Saved"
                        } catch (e: Exception) {
                            e.message ?: "Couldn't save"
                        }
                        }
                    })
                }
                Row(Modifier.fillMaxWidth().padding(top = 4.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    androidx.compose.material3.OutlinedButton(onClick = {
                        pick.launch(androidx.activity.result.PickVisualMediaRequest(androidx.activity.result.contract.ActivityResultContracts.PickVisualMedia.ImageOnly))
                    }) { Text(if (me.photo.isEmpty()) "Use a photo" else "Change photo") }
                    if (me.photo.isNotEmpty()) androidx.compose.material3.TextButton(onClick = {
                        scope.launch {
                            emojiMsg = try { Api(prefs.serverUrl, prefs.token).removePhoto(); onProfileChanged(); "Saved" } catch (e: Exception) { e.message ?: "Couldn't save" }
                        }
                    }) { Text("Remove photo") }
                }
            }
            emojiMsg?.let { Text(it, style = MaterialTheme.typography.bodySmall) }
        }
        if (picking) {
            IconPickerDialog(me.name, me.emoji, me.color, onSave = { e, c -> picking = false; saveIcon(e, c) }, onDismiss = { picking = false })
        }
    }
}

/** A small colored circle with someone's emoji or initial. */
@Composable
internal fun MiniAvatar(m: Member, size: Int = 36) = Avatar(m, size)

/** "Mon–Fri 07:00–17:00" */
fun scheduleSummary(sc: FenceSchedule): String {
    val names = listOf("Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat")
    val days = when (sc.days) {
        setOf(1, 2, 3, 4, 5) -> "Mon–Fri"
        setOf(0, 6) -> "Weekends"
        (0..6).toSet() -> "Every day"
        else -> listOf(1, 2, 3, 4, 5, 6, 0).filter { it in sc.days }.joinToString(" ") { names[it] }
    }
    return if (sc.from == sc.to) "$days, all day" else "$days ${sc.from}–${sc.to}"
}

@Composable
private fun PhoneChecks(perms: PermissionState) {
    val context = LocalContext.current
    if (perms.background && perms.batteryUnrestricted && perms.notifications) {
        Text("✓  All set: FamLogic can keep sharing in the background.", style = MaterialTheme.typography.bodyMedium)
        return
    }
    Hint("Android can stop apps in the background. Fix anything marked ✗.")
    run {
        CheckRow("Location access \"Allow all the time\"", perms.background) {
            context.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:${context.packageName}")))
        }
        CheckRow("Not restricted by battery saver", perms.batteryUnrestricted) { requestBatteryExemption(context) }
        CheckRow("Notifications allowed (for alerts)", perms.notifications) {
            context.startActivity(
                Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName),
            )
        }
    }
}

@Composable
private fun AboutPage(prefs: Prefs, perms: PermissionState, serverVersion: String, onLeave: () -> Unit) {
    var confirmLeave by remember { mutableStateOf(false) }
    var reporting by remember { mutableStateOf(false) }
    SettingsCard("Phone Setup") { PhoneChecks(perms) }
    SettingsCard("Server") {
        Text(prefs.serverUrl, style = MaterialTheme.typography.bodyMedium)
        if (serverVersion.isNotEmpty()) Hint("Server version $serverVersion")
        OutlinedButton(onClick = { confirmLeave = true }, modifier = Modifier.padding(top = 8.dp)) {
            Text("Leave this server", color = MaterialTheme.colorScheme.error)
        }
    }
    SettingsCard("FamLogic") {
        Text("Version ${BuildConfig.VERSION_NAME}", style = MaterialTheme.typography.bodyMedium)
        Hint("Free software under the GNU AGPLv3. Map data © OpenStreetMap contributors.")
        val context = LocalContext.current
        TextButton(onClick = {
            runCatching { context.startActivity(android.content.Intent(android.content.Intent.ACTION_VIEW, android.net.Uri.parse(SOURCE_URL))) }
        }) { Text("Source code") }
        TextButton(onClick = { reporting = true }) { Text("Report a problem or send an idea") }
    }
    if (reporting) ReportDialog(prefs) { reporting = false }
    if (confirmLeave) {
        AlertDialog(
            onDismissRequest = { confirmLeave = false },
            title = { Text("Leave this server?") },
            text = { Text("Your location will be removed from the server and you'll need a new invite to come back.") },
            confirmButton = { TextButton(onClick = { confirmLeave = false; onLeave() }) { Text("Leave") } },
            dismissButton = { TextButton(onClick = { confirmLeave = false }) { Text("Cancel") } },
        )
    }
}

// ---------------------------------------------------------------- building blocks

/**
 * One group of settings: a heading and its rows, edge to edge, with a thin line
 * under it. (No cards: settings read as one continuous page.)
 */
@Composable
internal fun SettingsCard(title: String? = null, content: @Composable ColumnScope.() -> Unit) {
    // A rounded card with a little depth (Material You), with space under it.
    ElevatedCard(
        Modifier.fillMaxWidth().padding(bottom = squeezed(12.dp)),
        shape = RoundedCornerShape(24.dp),
        colors = androidx.compose.material3.CardDefaults.elevatedCardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
        elevation = androidx.compose.material3.CardDefaults.elevatedCardElevation(defaultElevation = 2.dp),
    ) {
        Column(Modifier.padding(horizontal = 16.dp, vertical = squeezed(12.dp))) {
            if (title != null) {
                Text(
                    title,
                    style = MaterialTheme.typography.titleSmall,
                    color = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.padding(bottom = 4.dp),
                )
            }
            content()
        }
    }
}

@Composable
private fun MenuRow(icon: ImageVector, title: String, summary: String, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp)).clickable(onClick = onClick).padding(vertical = squeezed(12.dp)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Surface(shape = CircleShape, color = MaterialTheme.colorScheme.primaryContainer, modifier = Modifier.size(40.dp)) {
            Box(contentAlignment = Alignment.Center) {
                Icon(icon, contentDescription = null, tint = MaterialTheme.colorScheme.onPrimaryContainer)
            }
        }
        Column(Modifier.weight(1f).padding(horizontal = 16.dp)) {
            Text(title, style = MaterialTheme.typography.titleMedium)
            Text(
                summary,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
internal fun Hint(text: String) {
    Text(text, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
}

/**
 * Username and password, used to sign back in on a new phone or after reinstalling.
 * People who joined before accounts existed set them up here.
 */
@Composable
private fun AccountSection(prefs: Prefs, username: String, hasPassword: Boolean?, onSaved: (String) -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val autofill = LocalAutofillManager.current
    val haptics = LocalHapticFeedback.current
    var open by remember { mutableStateOf(false) }
    var newUsername by remember { mutableStateOf("") }
    var current by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    var confirm by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    if (!prefs.canUsePassword) {
        Text("You're signed in with a code from your parent, so there's no password. If you get a new phone, ask them for a new code.")
        return
    }
    when (hasPassword) {
        null -> Text("Loading…", style = MaterialTheme.typography.bodySmall)
        true -> Text("Signed in as $username. Use this username and your password to sign in on a new phone.")
        false -> Text(
            "You don't have a password yet. Set one so you can sign back in on a new phone or after reinstalling.",
            color = MaterialTheme.colorScheme.error,
        )
    }
    if (hasPassword == null) return
    if (!open) {
        FilledTonalButton(onClick = { open = true; error = null }, modifier = Modifier.padding(top = 8.dp)) {
            Text(if (hasPassword) "Change password" else "Set username and password")
        }
        return
    }
    if (!hasPassword) {
        OutlinedTextField(
            value = newUsername,
            onValueChange = { v -> newUsername = v.lowercase().filter { it.isLetterOrDigit() || it in "._-" }.take(32); error = null },
            label = { Text("Username") },
            supportingText = { Text("Letters, numbers, dots, dashes or underscores") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth().semantics { contentType = ContentType.NewUsername },
        )
    } else {
        PasswordField(current, { current = it; error = null }, "Current password", ContentType.Password)
    }
    // "Don't match" only after tapping Save, not while typing.
    var mismatch by remember { mutableStateOf(false) }
    val problem = if (mismatch) "The passwords don't match" else null
    NewPasswordFields(password, { password = it; error = null; mismatch = false }, confirm, { confirm = it; error = null; mismatch = false }, problem, label = "New password")
    error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        Button(
            enabled = !busy && password.length >= MIN_PASSWORD_LENGTH && confirm.isNotEmpty() &&
                (hasPassword && current.isNotEmpty() || !hasPassword && newUsername.length >= 3),
            onClick = {
                if (confirm != password) {
                    mismatch = true
                    return@Button
                }
                busy = true
                error = null
                scope.launch {
                    try {
                        val u = Api(prefs.serverUrl, prefs.token).setPassword(current, password, newUsername)
                        autofill?.commit() // lets a password manager offer to save it
                        onSaved(u)
                        open = false
                        current = ""; password = ""; confirm = ""
                        haptics.performHapticFeedback(HapticFeedbackType.Confirm)
                        Toast.makeText(context, "Password saved", Toast.LENGTH_SHORT).show()
                    } catch (e: IOException) {
                        error = e.message ?: "Couldn't save"
                    } finally {
                        busy = false
                    }
                }
            },
        ) { Text("Save") }
        TextButton(onClick = { open = false; error = null }) { Text("Cancel") }
    }
}

@Composable
internal fun SwitchRow(title: String, detail: String, checked: Boolean, enabled: Boolean = true, onChange: (Boolean) -> Unit) {
    val haptics = LocalHapticFeedback.current
    Row(
        Modifier.fillMaxWidth().padding(vertical = squeezed(6.dp)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f).padding(end = 12.dp)) {
            Text(title, style = MaterialTheme.typography.bodyLarge)
            if (detail.isNotEmpty()) {
                Text(detail, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        Switch(checked = checked, enabled = enabled, colors = accentSwitch(), onCheckedChange = { on ->
            haptics.performHapticFeedback(if (on) HapticFeedbackType.ToggleOn else HapticFeedbackType.ToggleOff)
            onChange(on)
        })
    }
}

@Composable
private fun CheckRow(label: String, ok: Boolean, onFix: () -> Unit) {
    Row(Modifier.fillMaxWidth().padding(vertical = 2.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(
            (if (ok) "✓  " else "✗  ") + label,
            Modifier.weight(1f),
            color = if (ok) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.error,
        )
        if (!ok) TextButton(onClick = onFix) { Text("Fix") }
    }
}

/** An admin's switch for Admin Mode (also in To-Do, and the banner turns it off from anywhere). */
@Composable
private fun AccessSummaryCard(prefs: Prefs) {
    var lines by remember { mutableStateOf<List<String>?>(null) }
    LaunchedEffect(prefs.token) {
        lines = runCatching {
            val a = Api(prefs.serverUrl, prefs.token).call("GET", "/api/me/access").optJSONArray("summary")
            (0 until (a?.length() ?: 0)).map { a!!.getString(it) }
        }.getOrNull()
    }
    val l = lines ?: return // an older server, or offline: nothing to show
    if (l.isEmpty()) return
    SettingsCard {
        Column(Modifier.fillMaxWidth().padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("What you can see and do", style = MaterialTheme.typography.titleMedium)
            l.forEach { Text("• $it", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
        }
    }
}

@Composable
private fun AdminModeCard() {
    SettingsCard {
        Row(Modifier.fillMaxWidth().padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text("Admin Mode", style = MaterialTheme.typography.titleMedium)
                Text(
                    "On: you manage children's things (not teens' own checklists) and can remove what others added. " +
                        "Other grown-ups' own things stay private. Turns off when the app closes.",
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Switch(checked = AdminMode.on, onCheckedChange = { AdminMode.on = it })
        }
    }
}
