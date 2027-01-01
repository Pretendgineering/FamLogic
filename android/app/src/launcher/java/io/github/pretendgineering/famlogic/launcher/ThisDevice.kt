package io.github.pretendgineering.famlogic.launcher

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import kotlinx.coroutines.launch
import org.json.JSONObject

// "This device", at the top of Settings: what it's for, whether it's the Home app, and changing either.

/** Where on the web a parent says whose a kids' tablet is, and what it may use. */
internal const val WHERE_KIDS = "Settings → Modules → Family display on the web"

@Composable
internal fun ThisDevice(config: TvConfig, board: JSONObject?, look: Look, onChangeMode: () -> Unit) {
    val context = LocalContext.current
    val mode = LauncherDevice.mode(context) ?: LauncherMode.Tv
    val home = homeIsOurs()
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Heading("This device", look)
        SettingRow(mode.title, mode.blurb, look) { TvButton("Change", look, onClick = onChangeMode) }
        SettingRow("Home app", if (home) "FamLogic. Pressing Home comes back here." else "Another app. Pressing Home leaves FamLogic.", look) {
            TvButton(if (home) "Change" else "Use FamLogic", look) {
                if (!HomeApp.choose(context)) Toast.makeText(context, "This device doesn't let you choose. Use \"$OVERRIDE\", further down.", Toast.LENGTH_LONG).show()
            }
        }
        if (mode == LauncherMode.Kids) KidsTabletRows(config, board, look)
        SettingRow("Android settings", if (KidsLock.open) "Wi-Fi, sound, accounts and the rest. Behind the parent PIN, like this page." else "Wi-Fi, sound, accounts and the rest.", look) {
            TvButton("Open", look) { openSettings(context, Intent(Settings.ACTION_SETTINGS)) }
        }
    }
}

/** A kids' tablet: whose it is, and what Android must allow for screen time to work. */
@Composable
private fun KidsTabletRows(config: TvConfig, board: JSONObject?, look: Look) {
    val context = LocalContext.current
    val members = objs(board?.optJSONObject("members")?.optJSONArray("members"))
    val names = if (config.serverMode != LauncherMode.Kids.id) emptyList()
        else config.serverKids.mapNotNull { id -> members.find { it.optString("id") == id }?.optString("name") }
    if (names.isNotEmpty()) SettingRow("For ${names.joinToString(" and ")}", "Their own chores, routines and events show here, with the family's. A parent changes who in $WHERE_KIDS.", look) {}
    else SettingRow("Who it's for: not chosen yet", "A parent chooses which child (or children) in $WHERE_KIDS. Until then it shows the family's things only.", look) {}
    val usage = ScreenGuard.hasUsageAccess(context)
    SettingRow("Screen time: usage access", if (usage) "On. The launcher can count time in each app." else "Off. Turn it on so screen time limits and bedtime work.", look) {
        if (!usage) TvButton("Turn on", look) { openSettings(context, Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS)) }
    }
    val over = ScreenGuard.canBringBack(context)
    SettingRow("Screen time: come back to the launcher", if (over) "On. When time's up, the launcher comes back to the front."
        else "Off. Turn on \"Display over other apps\" so the launcher can close an app when time's up.", look) {
        if (!over) TvButton("Turn on", look) { openSettings(context, Intent(Settings.ACTION_MANAGE_OVERLAY_PERMISSION, Uri.parse("package:" + context.packageName))) }
    }
}

private fun openSettings(context: Context, i: Intent) { runCatching { context.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) } }

/** Changing what the device is for: choose, then confirm (it says what's lost, and asks for the parent PIN). */
@Composable
internal fun ChangeMode(look: Look, onDismiss: () -> Unit) {
    val context = LocalContext.current
    val now = LauncherDevice.mode(context) ?: LauncherMode.Tv
    var to by remember { mutableStateOf<LauncherMode?>(null) }
    val chosen = to
    if (chosen != null) ConfirmMode(chosen, look) { to = null }
    else TvSheet("What is this device for?", look, onDismiss) { first ->
        LauncherMode.offered(now).forEachIndexed { i, m ->
            item(key = m.id) {
                OpenRow(m.title, if (m == now) "This device now. " + m.blurb else m.blurb, look, enabled = m != now,
                    modifier = if (i == 1) Modifier.focusRequester(first) else Modifier) { to = m }
            }
        }
    }
}

@Composable
private fun ConfirmMode(to: LauncherMode, look: Look, onDismiss: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var forgetting by remember { mutableStateOf(false) }
    var pin by remember { mutableStateOf("") }
    var error by remember { mutableStateOf("") }
    fun change() {
        forgetting = true
        scope.launch {
            // The parent PIN, checked by the server (if the family has one set).
            val p = Prefs(context)
            val ok = try { Api(p.serverUrl, p.token).checkPin(pin); true } catch (e: ApiException) {
                if (e.status == 404) true else { error = e.message ?: "That's not the parent PIN"; false }
            } catch (e: Exception) { error = "Couldn't reach the family server to check the PIN"; false }
            if (!ok) { forgetting = false; return@launch }
            LauncherDevice.forgetEverything(context)
            LauncherDevice.setMode(context, to)
            (context as? Activity)?.recreate()
        }
    }
    TvSheet("Change to ${to.title}?", look, { if (!forgetting) onDismiss() }) { first: FocusRequester ->
        item {
            Text("This device forgets everything: it leaves the family, its settings and launcher tiles are cleared, and setup starts again as ${to.title}. A parent will need to pair it again.", color = look.ink, fontSize = 18.sp)
        }
        item {
            OutlinedTextField(pin, { pin = it.filter(Char::isDigit).take(8); error = "" }, label = { Text("Parent PIN") }, singleLine = true, colors = fieldColors(look),
                visualTransformation = PasswordVisualTransformation(), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword),
                modifier = Modifier.padding(top = 8.dp).widthIn(max = 320.dp))
            if (error.isNotEmpty()) Text(error, color = Color(0xFFFF8A8A), fontSize = 16.sp)
        }
        item {
            Row(Modifier.padding(top = 12.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                TvButton("Cancel", look, Modifier.focusRequester(first), enabled = !forgetting, onClick = onDismiss)
                TvButton(if (forgetting) "Forgetting…" else "Forget everything and start over", look, enabled = !forgetting, onClick = ::change)
            }
        }
    }
}
