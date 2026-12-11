package io.github.pretendgineering.famlogic

import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import androidx.compose.runtime.LaunchedEffect
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.displayCutout
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue

class MainActivity : ComponentActivity() {

    private lateinit var prefs: Prefs

    // Which screen is showing. Kept here so a deep link can switch to setup.
    private var joined by mutableStateOf(false)
    private var invite by mutableStateOf<Pair<String, String>?>(null) // server, code from an invite link
    private var focusMember by mutableStateOf<String?>(null) // from tapping an alert about someone
    private var joinCircleCode by mutableStateOf<String?>(null) // an invite link opened while signed in
    // What the server does, and which modules are on: shared with every screen that hears from the server.
    private var features: Set<String>
        get() = Assistant.liveFeatures
        set(v) { Assistant.liveFeatures = v }
    private var tab by mutableStateOf(Tab.Home)
    private var settingsRequest by mutableStateOf<String?>(null) // the home screen asked for settings: "full" or "limited"
    private var settingsFrom by mutableStateOf<Tab?>(null) // where Settings was opened from, to go back to
    private var openChat by mutableStateOf<String?>(null) // from tapping a chat notification

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        prefs = Prefs(this)
        Clock.learn(this)
        ThemeState.load(this)
        Access.load(this)
        joined = prefs.joined
        features = prefs.serverFeatures
        handleIntent(intent)
        // FamLogic Launcher as someone's phone or tablet: this is the home screen, so Back at the
        // top goes to Home and stops there (the screens' own Back comes first).
        onBackPressedDispatcher.addCallback(this, homeBack)
        homeBack.isEnabled = LauncherPerson.active(this)
        // Whatever screen is open, the app keeps up with the family's switches and this person's
        // account (modules on or off, their own app choices), so nothing waits for a restart.
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                while (true) {
                    if (prefs.joined) runCatching { Api(prefs.serverUrl, prefs.token).members(since = Long.MAX_VALUE / 2) }.getOrNull()?.let { res ->
                        res.members.find { it.id == prefs.memberId }?.let { prefs.role = it.role; prefs.access = it.access }
                        Access.update(this@MainActivity, res)
                        Assistant.noteFeatures(prefs, res.features)
                    }
                    delay(30_000)
                }
            }
        }

        setContent {
            FamLogicTheme {
                // The system bars follow the app's light/dark choice, not the phone's, so a light app on
                // a dark phone doesn't get dark blocks (or the wrong clock color) at the top.
                val dark = LocalDarkTheme.current
                androidx.compose.runtime.LaunchedEffect(dark) {
                    val clear = android.graphics.Color.TRANSPARENT
                    val style = if (dark) androidx.activity.SystemBarStyle.dark(clear) else androidx.activity.SystemBarStyle.light(clear, clear)
                    enableEdgeToEdge(statusBarStyle = style, navigationBarStyle = style)
                }
                // The app starts below the status bar (and any camera cutout): nothing is drawn under the clock.
                androidx.compose.foundation.layout.Box(
                    androidx.compose.ui.Modifier.fillMaxSize()
                        .background(androidx.compose.material3.MaterialTheme.colorScheme.surface)
                        .windowInsetsPadding(WindowInsets.statusBars.union(WindowInsets.displayCutout.only(WindowInsetsSides.Top))),
                ) {
                if (joined) {
                    DisplayModeEffects(window)
                    HomeShell(
                        prefs = prefs,
                        features = features,
                        tab = tab,
                        onTab = { tab = toTasks(it) },
                    ) { current ->
                        // Settings → Arrange home screen: back to Home, where the editor opens.
                        LaunchedEffect(HomeEditor.requested) { if (HomeEditor.requested) tab = Tab.Home }
                        when (current) {
                            Tab.Home -> HomePager(prefs, onOpen = { e ->
                                // A feed item opens where it happened: Chores for chores and
                                // rewards, the map (on that person) for everything else.
                                if (e.type == "chore_done" || e.type == "reward_spent") {
                                    if (Tab.Chores in taskParts(features, prefs)) tab = toTasks(Tab.Chores)
                                } else if (Tab.Map in visibleTabs(features, prefs)) {
                                    focusMember = e.memberId
                                    tab = Tab.Map
                                }
                            }) {
                                HomeScreen(
                                prefs = prefs,
                                features = features,
                                onOpen = { tab = toTasks(it) },
                                onOpenSettings = { full -> settingsRequest = if (full) "full" else "limited"; settingsFrom = Tab.Home; tab = Tab.Map },
                                onOpenChat = { id -> openChat = id; tab = Tab.Chat },
                            )
                            }
                            Tab.Tasks -> TasksScreen(prefs, taskParts(features, prefs))
                            Tab.Chores -> ChoreBoardScreen(prefs)
                            Tab.Lists -> ListsScreen(prefs)
                            Tab.Calendar -> CalendarScreen(prefs)
                            Tab.Routines -> RoutinesScreen(prefs)
                            Tab.Meals -> MealsScreen(prefs)
                            Tab.Budget -> BillsScreen(prefs) { tab = Tab.Home }
                            Tab.Maintenance -> MaintenanceScreen(prefs) { tab = Tab.Home }
                            Tab.Tools -> ToolsScreen(prefs, features) { tab = Tab.Home }
                            Tab.Profiles -> ProfilesScreen(prefs) { tab = Tab.Home }
                            Tab.Meetings -> MeetingRoomScreen(prefs) { tab = Tab.Home }
                            Tab.Chat -> ChatScreen(prefs, openRequest = openChat, onOpenHandled = { openChat = null })
                            Tab.Map -> MapScreen(
                                prefs = prefs,
                                onLeft = { joined = false },
                                focusMember = focusMember,
                                onFocusHandled = { focusMember = null },
                                joinCircleCode = joinCircleCode,
                                onJoinCircleHandled = { joinCircleCode = null },
                                onFeatures = { features = it },
                                openSettings = settingsRequest,
                                onSettingsHandled = { settingsRequest = null },
                                // Settings opened from Home goes back there (and anyone without the map, too).
                                onSettingsClosed = {
                                    if (settingsFrom != null || Tab.Map !in visibleTabs(features, prefs)) tab = settingsFrom ?: Tab.Home
                                    settingsFrom = null
                                },
                                onOpenChat = { id -> openChat = id; tab = Tab.Chat },
                            )
                        }
                    }
                } else {
                    SetupScreen(
                        prefs = prefs,
                        initialServer = invite?.first ?: prefs.serverUrl,
                        initialCode = invite?.second ?: "",
                        onJoined = {
                            invite = null
                            joined = true
                        },
                    )
                }
                }
            }
        }
    }

    private val homeBack = object : androidx.activity.OnBackPressedCallback(false) {
        override fun handleOnBackPressed() {
            settingsRequest = null
            tab = Tab.Home
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleIntent(intent)
    }

    override fun onResume() {
        super.onResume()
        // The service may have found out we were removed while the app was closed.
        joined = prefs.joined
        homeBack.isEnabled = LauncherPerson.active(this)
        // The Launcher as this person's phone: the FamLogic app here leaves sharing and alerts to it.
        if (LauncherPerson.active(this) && prefs.joined) LauncherPerson.tellApp(this)
    }

    /**
     * A family display: full screen (no status or navigation bars) and, while it's
     * charging, the screen stays on.
     */
    @Composable
    private fun DisplayModeEffects(window: android.view.Window) {
        val display = Access.isDisplay
        val context = androidx.compose.ui.platform.LocalContext.current
        androidx.compose.runtime.DisposableEffect(display) {
            val controller = androidx.core.view.WindowCompat.getInsetsController(window, window.decorView)
            if (display) {
                controller.systemBarsBehavior = androidx.core.view.WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
                controller.hide(androidx.core.view.WindowInsetsCompat.Type.systemBars())
            } else {
                controller.show(androidx.core.view.WindowInsetsCompat.Type.systemBars())
            }
            fun keepOn(plugged: Boolean) {
                if (display && plugged) window.addFlags(android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                else window.clearFlags(android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
            }
            val receiver = object : android.content.BroadcastReceiver() {
                override fun onReceive(c: android.content.Context, i: Intent) {
                    keepOn(i.getIntExtra(android.os.BatteryManager.EXTRA_PLUGGED, 0) != 0)
                }
            }
            val sticky = androidx.core.content.ContextCompat.registerReceiver(
                context, receiver, android.content.IntentFilter(Intent.ACTION_BATTERY_CHANGED),
                androidx.core.content.ContextCompat.RECEIVER_NOT_EXPORTED,
            )
            keepOn((sticky?.getIntExtra(android.os.BatteryManager.EXTRA_PLUGGED, 0) ?: 0) != 0)
            onDispose {
                context.unregisterReceiver(receiver)
                window.clearFlags(android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
            }
        }
    }

    private fun handleIntent(intent: Intent?) {
        // The Home button, with the Launcher as someone's phone or tablet: back to Home.
        if (intent?.getBooleanExtra(LauncherPerson.EXTRA_HOME, false) == true) {
            LauncherPerson.drawerOpen = false
            settingsRequest = null
            settingsFrom = null
            tab = Tab.Home
        }
        intent?.getStringExtra(Alerts.EXTRA_FOCUS_MEMBER)?.let { focusMember = it; tab = if (Access.can("map")) Tab.Map else Tab.Home }
        if (intent?.getBooleanExtra(Alerts.EXTRA_OPEN_UPKEEP, false) == true) tab = toTasks(Tab.Chores)
        intent?.getStringExtra(ChatNotify.EXTRA_OPEN_CHAT)?.let { openChat = it; tab = Tab.Chat }
        when (intent?.getStringExtra(Alerts.EXTRA_OPEN_SCREEN)) {
            "pantry" -> { MealBook.openTab = 2; tab = Tab.Meals }
            "fillup" -> { VehicleLog.fillNow = true; VehicleLog.open = true; tab = Tab.Home }
            "board" -> { Board.board = "family"; Board.open = true; tab = Tab.Home }
        }
        val data: Uri = intent?.data ?: return
        if (data.scheme != "famlogic" || data.host != "join") return
        val server = data.getQueryParameter("server").orEmpty()
        val code = data.getQueryParameter("code").orEmpty()
        if (server.isEmpty() && code.isEmpty()) return
        // Not signed in: the join screen. Signed in on the same server: offer to join
        // that invite's circle as yourself. A different server: we can't mix them.
        when {
            !prefs.joined -> invite = server to code
            normalizeServerUrl(server).trimEnd('/') == prefs.serverUrl.trimEnd('/') || server.isEmpty() -> joinCircleCode = code
            else -> android.widget.Toast.makeText(
                this, "That invite is for a different server. Leave this one in Settings first to join it.",
                android.widget.Toast.LENGTH_LONG,
            ).show()
        }
    }
}
