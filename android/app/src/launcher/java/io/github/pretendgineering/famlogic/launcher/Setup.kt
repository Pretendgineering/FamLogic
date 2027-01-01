package io.github.pretendgineering.famlogic.launcher

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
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
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import kotlinx.coroutines.launch

// First start: what this device is for, joining the family, then the Home app.

private val SOFT = Color(0xFFCFC8E6)

/** One page of setup: FamLogic's mark, a title, and what to do. It scrolls if it doesn't fit. */
@Composable
private fun SetupPage(title: String, content: @Composable () -> Unit) {
    Box(Modifier.fillMaxSize().background(QUIET_LOOK.bg), contentAlignment = Alignment.Center) {
        Column(Modifier.verticalScroll(rememberScrollState()).padding(horizontal = 32.dp, vertical = 24.dp).widthIn(max = 720.dp).fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                // The icon's picture has a wide margin (Android crops it): drawn larger than its place, so the house fills it.
                Box(Modifier.padding(end = 10.dp).size(52.dp), contentAlignment = Alignment.Center) { Image(painterResource(R.drawable.ic_launcher_foreground), null, Modifier.requiredSize(92.dp)) }
                Text("FamLogic Launcher", color = SOFT, fontSize = 18.sp)
            }
            Text(title, color = Color.White, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 36.sp)
            content()
        }
    }
}

@Composable
internal fun ModePicker(onPick: (LauncherMode) -> Unit) {
    val context = LocalContext.current
    val suggested = remember { LauncherDevice.suggest(context) }
    val first = remember { FocusRequester() }
    SetupPage("What is this device for?") {
        Text("You can change this later in Settings. Changing it starts setup again.", color = SOFT, fontSize = 16.sp)
        LauncherMode.offered(suggested).forEachIndexed { i, m ->
            val sub = if (m == suggested) "Suggested for this device. " + m.blurb else m.blurb
            OpenRow(m.title, sub, QUIET_LOOK, modifier = if (i == 0) Modifier.focusRequester(first) else Modifier) { onPick(m) }
        }
    }
    FocusWhenReady(first, "modes")
}

@Composable
internal fun JoinFamily(prefs: Prefs, mode: LauncherMode, onChangeMode: () -> Unit, onDone: () -> Unit) {
    val scope = rememberCoroutineScope()
    var server by remember { mutableStateOf(prefs.serverUrl) }
    var code by remember { mutableStateOf("") }
    var error by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    fun connect() {
        if (busy || server.isEmpty() || code.isEmpty()) return
        busy = true; error = ""
        scope.launch {
            try {
                val url = findServer(server)
                val res = Api(url).join(code, "", "", "")
                // A person's code signs in as them. This is a shared device, so it isn't kept.
                if (res.member.access != "display") throw IllegalStateException("That code is for a person. Use a display code here, or the FamLogic app for a person.")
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
    }
    SetupPage("Set up this ${mode.noun}") {
        Text("In the FamLogic web console, open Devices → Pair a family display, then type the server's address and the code it shows.", color = SOFT, fontSize = 20.sp)
        OutlinedTextField(server, { server = it.trim() }, label = { Text("Server address") }, singleLine = true, modifier = Modifier.fillMaxWidth(), colors = fieldColors(QUIET_LOOK),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Next))
        OutlinedTextField(code, { code = it.trim().uppercase() }, label = { Text("Display code") }, singleLine = true, modifier = Modifier.fillMaxWidth(), colors = fieldColors(QUIET_LOOK),
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Characters, autoCorrectEnabled = false, imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = { defaultKeyboardAction(ImeAction.Done); connect() }))
        if (error.isNotEmpty()) Text(error, color = Color(0xFFFF8A8A), fontSize = 18.sp)
        TvButton(if (busy) "Connecting…" else "Connect", QUIET_LOOK, enabled = !busy && server.isNotEmpty() && code.isNotEmpty(), onClick = ::connect)
        TvButton("Not a ${mode.noun}? Choose again", QUIET_LOOK, enabled = !busy, onClick = onChangeMode)
    }
}

/** The last page, once it has joined: making it the Home app, and (a kids' tablet) what a parent does next. */
@Composable
internal fun FinishSetup(mode: LauncherMode, onDone: () -> Unit) {
    val context = LocalContext.current
    val ours = homeIsOurs()
    var noList by remember { mutableStateOf(false) }
    val first = remember { FocusRequester() }
    SetupPage("This ${mode.noun} has joined the family") {
        if (mode == LauncherMode.Kids) Text("Next, a parent says whose tablet it is, and which apps it may use: $WHERE_KIDS. Until then it shows the family's things only, and every app.", color = SOFT, fontSize = 18.sp)
        Text(when {
            ours -> "FamLogic is this ${mode.noun}'s Home app, so pressing Home comes back here."
            noList -> "This ${mode.noun} doesn't let you choose a Home app. In Settings here, \"$OVERRIDE\" does the same job."
            else -> "Make FamLogic the Home app, so pressing Home comes back here. You can change it back at any time in Android's settings."
        }, color = SOFT, fontSize = 18.sp)
        if (ours || noList) TvButton("Done", QUIET_LOOK, Modifier.focusRequester(first), onClick = onDone)
        else {
            TvButton("Choose the Home app", QUIET_LOOK, Modifier.focusRequester(first)) { if (!HomeApp.choose(context)) noList = true }
            TvButton("Not now", QUIET_LOOK, onClick = onDone)
        }
    }
    FocusWhenReady(first, ours || noList)
}
