package org.famlogic.launcher

import android.app.Application
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Bundle
import android.telecom.TelecomManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import java.time.Instant
import kotlinx.coroutines.delay
import org.famlogic.core.carmode.ApiCarBackend
import org.famlogic.core.carmode.CarFunction
import org.famlogic.core.carmode.CarHomeModel
import org.famlogic.core.launcher.ApiLauncherBackend
import org.famlogic.core.maintenance.ApiMaintenanceBackend
import org.famlogic.core.map.ApiJourneysBackend
import org.famlogic.core.tasks.ApiTasksBackend
import org.famlogic.core.launcher.AppInfo
import org.famlogic.core.launcher.Drawer
import org.famlogic.core.launcher.DrawerPrefs
import org.famlogic.core.launcher.LauncherModel
import org.famlogic.core.session.ApiBackend
import org.famlogic.core.session.Screen
import org.famlogic.core.session.ShellModel
import org.famlogic.core.store.KeystoreSessionStore
import org.famlogic.core.ui.ButtonKind
import org.famlogic.feature.launcher.LauncherTiles
import org.famlogic.feature.launcher.LocalLauncherTiles
import org.famlogic.feature.launcher.LocalAppIcons
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.core.graphics.drawable.toBitmap
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamTheme
import org.famlogic.feature.launcher.AppDrawer
import org.famlogic.feature.launcher.CalmPage
import org.famlogic.feature.launcher.CarHome
import org.famlogic.feature.launcher.ChooseDevice
import org.famlogic.feature.launcher.FinishHandOver
import org.famlogic.feature.launcher.HomeAppStep
import org.famlogic.core.launcher.HandOver
import org.famlogic.feature.launcher.LocalThisDevice
import org.famlogic.feature.launcher.SetUpDevice
import org.famlogic.feature.launcher.ThisDevice
import org.famlogic.core.launcher.DeviceKind
import org.famlogic.core.launcher.DeviceSetup
import org.famlogic.core.launcher.SetupStep
import org.famlogic.core.ui.UiMode
import org.famlogic.feature.shell.ShellRoot

/** The apps on this device that have a launcher icon, with the system dialer known by one stable name. */
private class InstalledApps(private val context: Context) {
    private val dialer: String? = runCatching { (context.getSystemService(Context.TELECOM_SERVICE) as TelecomManager).defaultDialerPackage }.getOrNull()

    fun list(): List<AppInfo> {
        val pm = context.packageManager
        val intent = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER)
        return pm.queryIntentActivities(intent, PackageManager.MATCH_ALL)
            .map { it.activityInfo.packageName to it.loadLabel(pm).toString() }
            .filter { it.first != context.packageName }
            .distinctBy { it.first }
            .map { (pkg, label) -> AppInfo(if (pkg == dialer) "dialer" else pkg, label) }
    }

    /** The app's own launcher icon as a picture, or null when it cannot be drawn. Cached, since a list asks again on every scroll. */
    private val pictures = HashMap<String, ImageBitmap?>()
    fun icon(id: String): ImageBitmap? = pictures.getOrPut(id) {
        runCatching {
            val pm = context.packageManager
            pm.getApplicationIcon(if (id == "dialer") dialer ?: id else id).toBitmap(96, 96).asImageBitmap()
        }.getOrNull()
    }

    fun intentFor(id: String): Intent? = context.packageManager.getLaunchIntentForPackage(if (id == "dialer") dialer ?: id else id)
}

/** Holds the behaviour across rotation, the same way the app does. */
class LauncherViewModel(app: Application) : AndroidViewModel(app) {
    val settings = org.famlogic.launcher.SharedPrefsSettings(app)
    val shell: ShellModel = run {
        val sessions = KeystoreSessionStore(app)
        ShellModel(settings, { url -> ApiBackend(url, sessions, deviceName = android.os.Build.MODEL ?: "Android device") }, viewModelScope)
    }
    val launcher = LauncherModel(
        backend = { settings.serverUrl?.let { ApiLauncherBackend(it) } },
        store = PrefsLauncherStore(app),
        scope = viewModelScope,
        onSignedOut = { shell.start() },
    )
    val car = CarHomeModel(backend = { settings.serverUrl?.let { ApiCarBackend(it) } }, scope = viewModelScope, maintenance = { settings.serverUrl?.let { ApiMaintenanceBackend(it) } },
        journeys = { settings.serverUrl?.let { ApiJourneysBackend(it) } },
        names = { g -> settings.serverUrl?.let { url -> ApiTasksBackend(url).members(g).associate { it.membershipId to it.displayName } }.orEmpty() })
    val drawerStore = PrefsDrawerStore(app)

    init { shell.start() }

    override fun onCleared() = shell.home.flushNow()
}

class LauncherActivity : ComponentActivity() {
    private val vm: LauncherViewModel by viewModels()
    private lateinit var installed: InstalledApps
    private var launched: Pair<String, Instant>? = null
    private lateinit var dayWatch: DayWatch
    private val homeTick = androidx.compose.runtime.mutableIntStateOf(0)
    private val homeRole = registerForActivityResult(androidx.activity.result.contract.ActivityResultContracts.StartActivityForResult()) { homeTick.intValue++ }

    /** Whether FamLogic is the Home app right now: what Android would open for the Home button. */
    private fun isHomeApp(): Boolean {
        val i = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME)
        return packageManager.resolveActivity(i, android.content.pm.PackageManager.MATCH_DEFAULT_ONLY)?.activityInfo?.packageName == packageName
    }

    /** Asks Android to make this the Home app (it confirms with the person), or opens its Home setting where it cannot. */
    private fun chooseHomeApp() {
        val rm = if (android.os.Build.VERSION.SDK_INT >= 29) getSystemService(android.app.role.RoleManager::class.java) else null
        val ask = if (rm != null && rm.isRoleAvailable(android.app.role.RoleManager.ROLE_HOME) && !rm.isRoleHeld(android.app.role.RoleManager.ROLE_HOME)) rm.createRequestRoleIntent(android.app.role.RoleManager.ROLE_HOME) else null
        val intent = ask ?: Intent(android.provider.Settings.ACTION_HOME_SETTINGS)
        runCatching { homeRole.launch(intent) }.onFailure { runCatching { homeRole.launch(Intent(android.provider.Settings.ACTION_SETTINGS)) } }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        installed = InstalledApps(this)
        dayWatch = DayWatch(this, vm.launcher) { installed.list() }
        setContent { LauncherRoot() }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        // Pressing Home again returns to the home screen, not to whatever was open on top of it.
        if (intent.hasCategory(Intent.CATEGORY_HOME)) vm.launcher.tick()
    }

    override fun onResume() {
        super.onResume()
        // Count the time spent in the app just left. This is an estimate from when it was opened here; exact
        // foreground time needs Android's usage access, which is a later, optional step (see the slice notes).
        launched?.let { (app, since) ->
            val minutes = ((Instant.now().epochSecond - since.epochSecond) / 60).toInt()
            vm.launcher.used(app, minutes)
        }
        launched = null
        vm.launcher.refresh(installed.list())
        dayWatch.start()
    }

    override fun onPause() {
        super.onPause()
        dayWatch.stop()
    }

    override fun onStop() {
        super.onStop()
        vm.shell.home.flushNow()
    }

    /** Every way of opening an app ends here, after the same gate has said yes. */
    private fun open(app: AppInfo) {
        if (!vm.launcher.gate(app.id).allowed) return
        val intent = installed.intentFor(app.id) ?: return
        vm.drawerStore.save(Drawer.opened(vm.drawerStore.load(), app.id))
        launched = app.id to Instant.now()
        startActivity(intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }

    /** The car screen's controls. Each one still goes through the same gate as every other way of opening an app. */
    private fun openCar(f: CarFunction) {
        if (!vm.car.state.value.car.gate(f).allowed) return
        when (f) {
            CarFunction.Calls -> open(AppInfo("dialer", "Phone"))
            CarFunction.Navigation -> runCatching {
                startActivity(Intent(Intent.ACTION_VIEW, android.net.Uri.parse("geo:0,0?q=")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            }
            else -> Unit
        }
    }

    @Composable
    private fun LauncherRoot() {
        val shell by vm.shell.state.collectAsState()
        val l by vm.launcher.state.collectAsState()
        var apps by remember { mutableStateOf(false) }
        var prefs by remember { mutableStateOf(vm.drawerStore.load()) }
        var skipped by remember { mutableStateOf(false) }
        var famlogic by remember { mutableStateOf(false) }
        val kindStore = remember { PrefsDeviceKindStore(this@LauncherActivity) }
        var kind by remember { mutableStateOf(kindStore.kind()) }
        var homeAsked by remember { mutableStateOf(kindStore.homeAsked()) }
        val isHome = homeTick.intValue >= 0 && isHomeApp()
        // A grown-up adding a child's tablet from the tablet is signed out afterwards. The step is kept on disk, and
        // finding it half done at start-up counts as needing the sign-out, so closing the app cannot leave the child signed in.
        var hand by remember { mutableStateOf(DeviceSetup.signOutPhase(kindStore.handOver()).also { if (it != kindStore.handOver()) kindStore.setHandOver(it) }) }
        var handBusy by remember { mutableStateOf(false) }
        var handError by remember { mutableStateOf("") }
        val car by vm.car.state.collectAsState()
        val snap = l.snapshot
        // A car screen asks the server who may drive and what stays open; a head unit restart always starts as driving.
        LaunchedEffect(snap?.groupId, snap?.deviceId) {
            vm.car.reconnected()
            if (snap != null) vm.car.load(snap.groupId, snap.deviceId)
        }
        LaunchedEffect(Unit) { while (true) { delay(5_000); vm.car.tick() } }
        val main = shell.screen as? Screen.Main
        // Time moves rules: bedtime, a block ending, an allowance running out. Re-work them each minute from what is held.
        LaunchedEffect(Unit) {
            var n = 0
            while (true) {
                delay(60_000)
                vm.launcher.tick()
                if (++n % 5 == 0) vm.launcher.refresh(installed.list())
            }
        }
        fun finishHandOver() {
            handBusy = true; handError = ""
            vm.shell.signOutEverywhere { err ->
                handBusy = false
                if (err == null) { kindStore.setHandOver(HandOver.None); hand = HandOver.None } else handError = err
            }
        }
        LaunchedEffect(hand, main != null, shell.screen) {
            if (hand == HandOver.SignOut && main != null && !handBusy) finishHandOver()
            // Already signed out some other way: nothing is left to end.
            if (hand == HandOver.SignOut && shell.screen == Screen.SignIn) { kindStore.setHandOver(HandOver.None); hand = HandOver.None }
        }
        val step = DeviceSetup.next(kind, l.chosen || skipped, homeAsked, isHome)
        val thisDevice = ThisDevice(
            kind = kind, isHomeApp = isHome,
            onChangeKind = {
                // A new answer starts the device over: its chosen child device and the rules held for it are dropped.
                vm.launcher.reset(); skipped = false
                kindStore.clear(); kind = null; homeAsked = false
            },
            onHomeSettings = { runCatching { startActivity(Intent(android.provider.Settings.ACTION_HOME_SETTINGS)) }.onFailure { chooseHomeApp() } },
        )
        val tiles = LauncherTiles(vm.launcher, { prefs }, ::open, { apps = true })
        FamTheme(vm.settings.load()) {
            Box(Modifier.fillMaxSize().safeDrawingPadding()) {
                when {
                    main != null && hand == HandOver.SignOut -> FinishHandOver(handBusy, handError, onRetry = { finishHandOver() },
                        onHere = { vm.shell.signOut(); kindStore.setHandOver(HandOver.None); hand = HandOver.None })
                    apps && !l.global.bedtime -> {
                        BackHandler { apps = false }
                        CompositionLocalProvider(LocalAppIcons provides installed::icon) {
                            AppDrawer(vm.launcher, prefs, ::open, { prefs = it; vm.drawerStore.save(it) })
                        }
                    }
                    car.active && !famlogic -> CarHome(vm.car, accountName = main?.me?.username ?: "this account", onOpen = ::openCar, onFamLogic = { famlogic = true })
                    l.global.bedtime || l.global.windDown -> CalmPage(if (l.global.bedtime) "It is bedtime." else "Bedtime is soon.") { apps = false }
                    // The device question comes first, before the server address and sign-in. Picking a child's device and
                    // the Home app need a signed-in group, so those two wait for it.
                    step == SetupStep.Kind || step == SetupStep.SharedScreen ||
                        (main != null && shell.activeGroupId != null && step != SetupStep.Done) -> when (step) {
                        SetupStep.Kind -> SetUpDevice(onChoose = { k ->
                            kindStore.setKind(k); kind = k
                            if (k == DeviceKind.Easy) vm.settings.save(vm.settings.load().copy(mode = UiMode.Easy))
                        })
                        SetupStep.ChooseChildDevice -> ChooseDevice(vm.launcher, shell.activeGroupId!!, installed.list(),
                            onSkip = { skipped = true; kindStore.setKind(DeviceKind.Personal); kind = DeviceKind.Personal },
                            onBack = { kindStore.clear(); kind = null; homeAsked = false },
                            canSkip = shell.groups.firstOrNull { it.groupId == shell.activeGroupId }?.isGroupAdmin == true,
                            defaultName = android.os.Build.MODEL ?: "Tablet",
                            onBeforeAdd = { kindStore.setHandOver(HandOver.Adding) },
                            onAdded = { kindStore.setHandOver(HandOver.SignOut); hand = HandOver.SignOut },
                            onAddFailed = { kindStore.setHandOver(HandOver.None) })
                        // The screen page needs the server's address. Until it is known the usual first page asks for it.
                        SetupStep.SharedScreen ->
                            if (vm.settings.serverUrl.isNullOrEmpty()) ShellRoot(vm.shell)
                            else ScreenHost(vm.settings.serverUrl!!, onChangeDevice = { kindStore.clear(); kind = null; homeAsked = false })
                        else -> HomeAppStep(onChoose = { kindStore.setHomeAsked(); homeAsked = true; chooseHomeApp() },
                            onLater = { kindStore.setHomeAsked(); homeAsked = true }, step = if (kind == DeviceKind.Kids) 4 else 3, of = if (kind == DeviceKind.Kids) 4 else 3)
                    }
                    else -> CompositionLocalProvider(LocalLauncherTiles provides tiles, LocalThisDevice provides thisDevice) { ShellRoot(vm.shell) }
                }
                if (main != null && !apps && !(car.active && !famlogic)) {
                    FamButton("Apps", { apps = true }, Modifier.align(Alignment.BottomEnd).padding(end = 16.dp, bottom = 88.dp), kind = ButtonKind.Primary)
                }
            }
        }
    }
}
