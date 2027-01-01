package io.github.pretendgineering.famlogic

import android.app.TimePickerDialog
import android.widget.Toast
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import kotlinx.coroutines.launch
import java.util.Calendar

/** Settings → Alerts: your own morning summary, and when it comes. The server writes and sends it (morning.go). */
@Composable
internal fun MorningCard(prefs: Prefs) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val api = remember { Api(prefs.serverUrl, prefs.token) }
    var now by remember { mutableStateOf<Pair<String, String>?>(null) }
    LaunchedEffect(Unit) { runCatching { api.morning() }.onSuccess { now = it } }
    val (time, today) = now ?: return // not until the server has answered
    fun set(t: String) {
        scope.launch {
            runCatching { api.setMorning(t) }.onSuccess { now = it }
                .onFailure { Toast.makeText(context, "Couldn't save: ${it.message}", Toast.LENGTH_LONG).show() }
        }
    }
    SettingsCard("Morning Summary") {
        SwitchRow(
            title = "Send me my day each morning",
            detail = "Your events, chores and to-dos due, and what's for dinner. Nothing comes on a day with nothing in it.",
            checked = time.isNotEmpty(),
            onChange = { set(if (it) "07:30" else "") },
        )
        if (time.isNotEmpty()) {
            val (h, m) = time.split(":").map { it.toInt() }
            OutlinedButton(onClick = {
                TimePickerDialog(context, { _, hh, mm -> set("%02d:%02d".format(java.util.Locale.ROOT, hh, mm)) }, h, m, Clock.is24(context)).show()
            }) { Text("Comes at " + Clock.time(Calendar.getInstance().apply { set(Calendar.HOUR_OF_DAY, h); set(Calendar.MINUTE, m) }.timeInMillis)) }
            Hint("Right now it would say:")
            Text(today.ifEmpty { "Nothing left today." }, style = MaterialTheme.typography.bodyMedium)
        }
    }
}
