package io.github.pretendgineering.famlogic.launcher

import android.provider.Settings
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material.icons.filled.Settings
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import kotlinx.coroutines.launch

// First start: what this device is for, then joining the family.

@Composable
internal fun ModePicker(onPick: (LauncherMode) -> Unit) {
    val context = LocalContext.current
    val suggested = remember { LauncherDevice.suggest(context) }
    val first = remember { FocusRequester() }
    val look = QUIET_LOOK
    Box(Modifier.fillMaxSize().background(Color(0xFF1E1B2C)), contentAlignment = Alignment.Center) {
        Column(Modifier.padding(horizontal = 32.dp).widthIn(max = 720.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Text("FamLogic Launcher", color = Color(0xFFCFC8E6), fontSize = 18.sp)
            Text("What is this device for?", color = Color.White, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 36.sp)
            Text("You can change this later in Settings. Changing it starts setup again.", color = Color(0xFFCFC8E6), fontSize = 16.sp)
            Spacer(Modifier.height(4.dp))
            LauncherMode.offered(suggested).forEachIndexed { i, m ->
                val sub = if (m == suggested) "Suggested for this device. " + m.blurb else m.blurb
                OpenRow(m.title, sub, look, modifier = if (i == 0) Modifier.focusRequester(first) else Modifier) { onPick(m) }
            }
        }
    }
    FocusWhenReady(first, "modes")
}

@Composable
internal fun TvSetup(prefs: Prefs, mode: LauncherMode, onChangeMode: () -> Unit, onDone: () -> Unit) {
    val scope = rememberCoroutineScope()
    var server by remember { mutableStateOf(prefs.serverUrl) }
    var code by remember { mutableStateOf("") }
    var error by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    Box(Modifier.fillMaxSize().background(Color(0xFF1E1B2C)), contentAlignment = Alignment.Center) {
        Column(Modifier.padding(horizontal = 32.dp).widthIn(max = 640.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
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
            })
            TvButton("Choose a different mode (${mode.title})", QUIET_LOOK, onClick = onChangeMode)
        }
    }
}
