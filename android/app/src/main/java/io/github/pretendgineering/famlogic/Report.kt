package io.github.pretendgineering.famlogic

import android.os.Build
import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.FilterChip
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import org.json.JSONObject

/**
 * Report a problem or send an idea. It goes to the address built into the family's
 * server; only the words, this app's version and the phone's model are sent (no
 * names, places or family details).
 */
@Composable
fun ReportDialog(prefs: Prefs, onDone: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var idea by remember { mutableStateOf(false) }
    var text by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    AlertDialog(
        onDismissRequest = { if (!busy) onDone() },
        title = { Text("Report a problem or send an idea") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                androidx.compose.foundation.layout.Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterChip(!idea, { idea = false }, label = { Text("Something's wrong") })
                    FilterChip(idea, { idea = true }, label = { Text("An idea") })
                }
                OutlinedTextField(text, { text = it.take(4000) }, label = { Text("Tell us") }, minLines = 4, modifier = Modifier.fillMaxWidth())
                Text("Sent with this app's version and your phone's model. No names, places or family details.", style = androidx.compose.material3.MaterialTheme.typography.bodySmall)
            }
        },
        confirmButton = {
            TextButton(enabled = text.isNotBlank() && !busy, onClick = {
                busy = true
                scope.launch {
                    runCatching {
                        Api(prefs.serverUrl, prefs.token).call("POST", "/api/report", JSONObject().put("kind", if (idea) "feature" else "bug").put("text", text.trim())
                            .put("app", BuildConfig.VERSION_NAME).put("device", "${Build.MANUFACTURER} ${Build.MODEL}").put("android", Build.VERSION.RELEASE))
                    }.onSuccess {
                        Toast.makeText(context, if (it.optBoolean("emailed")) "Sent. Thank you" else "Saved on your server. Thank you", Toast.LENGTH_LONG).show()
                        onDone()
                    }.onFailure { Toast.makeText(context, it.message ?: "Couldn't send it", Toast.LENGTH_LONG).show(); busy = false }
                }
            }) { Text("Send") }
        },
        dismissButton = { TextButton(enabled = !busy, onClick = onDone) { Text("Cancel") } },
    )
}
