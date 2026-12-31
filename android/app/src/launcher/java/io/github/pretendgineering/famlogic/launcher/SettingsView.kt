package io.github.pretendgineering.famlogic.launcher

import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import android.widget.Toast
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Accessibility
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Apps
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject

@Composable
@OptIn(ExperimentalFoundationApi::class)
internal fun SettingsView(config: TvConfig, installed: List<TvApp>, modules: Set<String>, board: JSONObject?, look: Look, onBack: () -> Unit) {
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

/** What a remapped button does: FamLogic, Assistant, or an app. */
@Composable
private fun ActionPicker(key: String, installed: List<TvApp>, look: Look, onPick: (String) -> Unit, onDismiss: () -> Unit) {
    val options = listOf<Pair<String, () -> Unit>>("Open FamLogic" to { onPick("home") }, "Ask Steward" to { onPick("steward") }) +
        installed.map { app -> "Open ${app.label}" to { onPick("app:" + app.pkg) } }
    TvMenu(key, options, look, onDismiss)
}
