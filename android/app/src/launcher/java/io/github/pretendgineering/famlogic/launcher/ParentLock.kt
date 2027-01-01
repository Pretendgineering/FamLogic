package io.github.pretendgineering.famlogic.launcher

import android.content.Context
import android.provider.Settings
import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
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
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import kotlinx.coroutines.launch

// The parent PIN, which guards Settings and app menus on shared devices.

/** On a kids' tablet or a shared display, Settings and each app's menu need the family's parent PIN; it lasts until they're closed. */
object KidsLock {
    var open by mutableStateOf(false)
    fun locked(context: Context) = !open && LauncherDevice.mode(context).let { it == LauncherMode.Kids || it == LauncherMode.Display }
}

/** Asks for the parent PIN (checked by the server). With no PIN set for the family, it says so and lets a grown-up through. */
@Composable
internal fun ParentPinGate(look: Look, what: String, onDone: (Boolean) -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var pin by remember { mutableStateOf("") }
    var error by remember { mutableStateOf("") }
    var checking by remember { mutableStateOf(false) }
    TvSheet("Parent PIN", look, { onDone(false) }) { first ->
        item { Text("$what is for parents. Enter the family's parent PIN.", color = look.ink, fontSize = 18.sp) }
        item {
            OutlinedTextField(pin, { pin = it.filter(Char::isDigit).take(8); error = "" }, label = { Text("Parent PIN") }, singleLine = true, colors = fieldColors(look),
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
