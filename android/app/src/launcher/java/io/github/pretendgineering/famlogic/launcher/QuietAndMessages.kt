package io.github.pretendgineering.famlogic.launcher

import android.media.MediaPlayer
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.MutableTransitionState
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.slideInVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.NightsStay
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import kotlinx.coroutines.launch
import org.json.JSONObject

// Quiet time, and messages sent to this screen.

@Composable
internal fun QuietScreen(q: JSONObject, onEnd: () -> Unit) {
    val focus = remember { FocusRequester() }
    Overlay(onBack = {}) {
        Box(Modifier.fillMaxSize().background(Color(0xFF0E0D16)), contentAlignment = Alignment.Center) {
            Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(18.dp)) {
                Icon(Icons.Filled.NightsStay, null, tint = Color(0xFFB8A9E8), modifier = Modifier.size(120.dp))
                Text("Quiet time", color = Color(0xFFE6E1F5), fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 64.sp)
                val until = q.optLong("until")
                Text(listOfNotNull(if (until > 0) "until ${time(until)}" else null, q.optString("by").takeIf { it.isNotEmpty() }?.let { "from $it" }).joinToString(", ").replaceFirstChar { it.uppercase() },
                    color = Color(0xFF9A93B5), fontSize = 26.sp)
                Spacer(Modifier.height(20.dp))
                TvButton("End quiet time", QUIET_LOOK, Modifier.focusRequester(focus), onClick = onEnd)
            }
        }
    }
    FocusWhenReady(focus, Unit)
}

@Composable
internal fun MessageCard(prefs: Prefs, m: JSONObject, onOk: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val focus = remember { FocusRequester() }
    val id = m.optString("id")
    // It rises into view with a soft ping, rather than just appearing.
    val shown = remember(id) { MutableTransitionState(false).apply { targetState = true } }
    LaunchedEffect(id) {
        runCatching { MediaPlayer.create(context, R.raw.ping)?.apply { setOnCompletionListener { it.release() }; start() } }
    }
    Overlay(onBack = { Voice.stop(); onOk() }) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            AnimatedVisibility(shown, Modifier.fillMaxSize(), enter = fadeIn(tween(400))) {
                Box(Modifier.fillMaxSize().background(Color(0x99000000)))
            }
            AnimatedVisibility(shown, enter = slideInVertically(tween(600, easing = FastOutSlowInEasing)) { it / 2 } + fadeIn(tween(450))) {
                Column(
                    Modifier.widthIn(max = 820.dp).clip(RoundedCornerShape(32.dp)).background(Color(0xFFFFFBF2)).padding(44.dp),
                    horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(20.dp),
                ) {
                    Text("From ${m.optString("from")}", color = Color(0xFF6F5AA8), fontSize = 24.sp, fontWeight = FontWeight.SemiBold)
                    Text(m.optString("text"), color = Color(0xFF2A2638), fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 46.sp, lineHeight = 54.sp)
                    Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                        TvButton("OK", CREAM_LOOK, Modifier.focusRequester(focus)) { Voice.stop(); onOk() }
                        TvButton("Read aloud", CREAM_LOOK, icon = Icons.AutoMirrored.Filled.VolumeUp) { scope.launch { Voice.speak(context, prefs, m.optString("text"), m.optString("voice")) } }
                    }
                }
            }
        }
    }
    FocusWhenReady(focus, id)
}
