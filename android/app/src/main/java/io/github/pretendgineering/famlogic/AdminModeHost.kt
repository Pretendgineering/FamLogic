package io.github.pretendgineering.famlogic

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.io.IOException

/** Once in the shell: asks for the password when Admin Mode is switched on from anywhere, and turns it off when its time is up. */
@Composable
internal fun AdminModeHost(prefs: Prefs) {
    LaunchedEffect(AdminMode.on, AdminMode.seconds) {
        if (AdminMode.on && AdminMode.seconds > 0) { delay(AdminMode.seconds * 1000L); AdminMode.on = false }
    }
    if (!AdminMode.asking) return
    val scope = rememberCoroutineScope()
    var password by remember { mutableStateOf("") }
    var error by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    AlertDialog(
        onDismissRequest = { AdminMode.asking = false },
        title = { Text("Switch on Admin Mode") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("On this phone only. It ends by itself after half an hour.", style = MaterialTheme.typography.bodyMedium)
                PasswordField(password, { password = it; error = null }, "Your password", ContentType.Password, ImeAction.Done, error, error != null)
            }
        },
        confirmButton = {
            TextButton(enabled = !busy && password.isNotEmpty(), onClick = {
                busy = true
                scope.launch {
                    try { AdminMode.enter(prefs, password) } catch (e: IOException) { error = e.message ?: "Couldn't switch it on" } finally { busy = false }
                }
            }) { Text("Switch on") }
        },
        dismissButton = { TextButton(onClick = { AdminMode.asking = false }) { Text("Cancel") } },
    )
}
