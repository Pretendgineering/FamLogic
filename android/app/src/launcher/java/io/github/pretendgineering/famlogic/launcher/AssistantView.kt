package io.github.pretendgineering.famlogic.launcher

import android.content.ActivityNotFoundException
import android.content.Intent
import android.speech.RecognizerIntent
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import kotlinx.coroutines.launch

/**
 * Assistant by voice: the remote's microphone (the TV's own speech recognizer), then
 * Assistant's answer, on screen and read aloud. It acts as the TV, with a display's permissions.
 */
@Composable
internal fun AssistantView(prefs: Prefs, api: Api, look: Look, onBack: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var heard by remember { mutableStateOf("") }
    var answer by remember { mutableStateOf("") }
    var state by remember { mutableStateOf("ready") } // ready, listening, thinking, answered, nomic
    // Steward's face shows what he's doing: looking up while he listens, his eye circling while he thinks.
    LaunchedEffect(state) {
        StewardEye.mood = when (state) { "listening" -> StewardEye.Mood.Listening; "thinking" -> StewardEye.Mood.Thinking; else -> StewardEye.Mood.Idle }
    }
    DisposableEffect(Unit) { onDispose { StewardEye.mood = StewardEye.Mood.Idle } }
    fun ask(text: String) {
        if (text.isBlank()) { state = "ready"; return }
        heard = text; answer = ""; state = "thinking"
        scope.launch {
            runCatching { api.assistantSay(text, "display") }
                .onSuccess { st ->
                    answer = st.msgs.lastOrNull { it.role == "assistant" }?.text.orEmpty()
                    state = "answered"
                    launch { Voice.speak(context, prefs, answer) }
                }
                .onFailure { answer = it.message ?: "Steward couldn't answer"; state = "answered" }
        }
    }
    val listen = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { res ->
        ask(res.data?.getStringArrayListExtra(RecognizerIntent.EXTRA_RESULTS)?.firstOrNull().orEmpty())
    }
    fun start() {
        Voice.stop()
        val i = Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH)
            .putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
            .putExtra(RecognizerIntent.EXTRA_PROMPT, "Ask Steward")
        try { listen.launch(i); state = "listening" } catch (_: ActivityNotFoundException) { state = "nomic" }
    }
    LaunchedEffect(Unit) {
        runCatching { api.assistantClear() } // each question on the TV starts fresh
        start()
    }
    val focus = remember { FocusRequester() }
    ViewFrame("Steward", look, { Voice.stop(); onBack() }) {
        Row(horizontalArrangement = Arrangement.spacedBy(36.dp), verticalAlignment = Alignment.Top) {
        // Steward in full, big enough to see from the sofa.
        StewardOrb(prefs, "display", 180.dp, ring = false, interactive = false)
        Column(Modifier.widthIn(max = 1000.dp), verticalArrangement = Arrangement.spacedBy(18.dp)) {
            if (heard.isNotEmpty()) Text("“$heard”", color = look.soft, fontSize = 24.sp, fontFamily = Serif)
            when (state) {
                "listening" -> Text("Listening…", color = look.soft, fontSize = 24.sp)
                "thinking" -> Text("Thinking…", color = look.soft, fontSize = 24.sp)
                "answered" -> Text(answer, color = look.ink, fontSize = 30.sp, lineHeight = 40.sp, fontFamily = Serif)
                "nomic" -> Text("This TV has no speech recognizer for Steward to listen with.", color = look.soft, fontSize = 22.sp)
                else -> Text("Press Ask, then speak into the remote.", color = look.soft, fontSize = 22.sp)
            }
            if (state != "nomic") TvButton(if (heard.isEmpty()) "Ask" else "Ask again", look, Modifier.focusRequester(focus), icon = Icons.Filled.Mic) { start() }
        }
        }
    }
    if (state == "answered") FocusWhenReady(focus, heard)
}
