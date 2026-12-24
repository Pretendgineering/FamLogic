package org.famlogic.app.alerts

import android.app.KeyguardManager
import android.app.NotificationManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import org.famlogic.app.SharedPrefsSettings
import org.famlogic.core.alerts.SosPage
import org.famlogic.core.alerts.SosView
import org.famlogic.core.alerts.SosWords
import org.famlogic.core.session.ApiBackend
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle
import org.famlogic.core.ui.FamTheme

/**
 * The page an SOS opens over the lock screen. It rings (the notification repeats its sound) until I answer or the
 * SOS ends, and it never shows a place: a position is only used to open directions once the phone is unlocked.
 */
class SosAlertActivity : ComponentActivity() {
    private var view by mutableStateOf(SosView())
    private var busy by mutableStateOf(false)
    private var backend: ApiBackend? = null
    private lateinit var page: SosPage
    private var notificationId = 0

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setShowWhenLocked(true)
        setTurnScreenOn(true)
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        val group = intent.getStringExtra(EXTRA_GROUP).orEmpty()
        val sos = intent.getStringExtra(EXTRA_SOS).orEmpty()
        notificationId = intent.getIntExtra(EXTRA_NOTIFICATION, 0)
        page = SosPage({ backend?.safety }, group, sos, { backend?.contacts })
        val prefs = SharedPrefsSettings(this).load()
        setContent {
            FamTheme(prefs) {
                SosScreen(
                    view = view, busy = busy, known = sos.isNotEmpty(),
                    onSeen = { answer { page.seen() } },
                    onWay = { m -> answer { page.onMyWay(m) } },
                    onDirections = ::directions,
                    onCall = ::call,
                    onOpen = { startActivity(packageManager.getLaunchIntentForPackage(packageName)); finish() },
                    onClose = ::finish,
                )
            }
        }
        if (sos.isEmpty()) {
            view = SosView(loaded = true, ringing = true)
            return
        }
        lifecycleScope.launch {
            backend = AlertSession.open(this@SosAlertActivity)
            while (isActive) {
                view = page.load().also { if (!it.failed && !it.ringing) stopRinging() }
                if (view.ended || view.missing) break
                delay(REFRESH_MS)
            }
        }
    }

    private fun answer(call: suspend () -> SosView) {
        if (busy) return
        busy = true
        lifecycleScope.launch {
            view = call()
            busy = false
            if (!view.failed && !view.ringing) stopRinging()
        }
    }

    /** Stops the repeating sound by taking the notification away. */
    private fun stopRinging() {
        if (notificationId != 0) getSystemService(NotificationManager::class.java).cancel(notificationId)
    }

    /** Opens the dialer with the number filled in. It never places the call, and it never calls emergency services. */
    private fun call() {
        val n = view.callNumber.takeIf { it.isNotEmpty() } ?: return
        val open = { runCatching { startActivity(Intent(Intent.ACTION_DIAL, Uri.fromParts("tel", n, null)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) } }
        val keyguard = getSystemService(KeyguardManager::class.java)
        if (keyguard.isKeyguardLocked) {
            keyguard.requestDismissKeyguard(this, object : KeyguardManager.KeyguardDismissCallback() {
                override fun onDismissSucceeded() { open() }
            })
        } else {
            open()
        }
    }

    private fun directions() {
        val p = view.position ?: return
        val open = {
            runCatching { startActivity(Intent(Intent.ACTION_VIEW, Uri.parse("geo:${p.lat},${p.lng}?q=${p.lat},${p.lng}")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
        }
        val keyguard = getSystemService(KeyguardManager::class.java)
        if (keyguard.isKeyguardLocked) {
            keyguard.requestDismissKeyguard(this, object : KeyguardManager.KeyguardDismissCallback() {
                override fun onDismissSucceeded() { open() }
            })
        } else {
            open()
        }
    }

    companion object {
        const val EXTRA_GROUP = "group"
        const val EXTRA_SOS = "sos"
        const val EXTRA_NOTIFICATION = "notification"
        private const val REFRESH_MS = 10_000L

        fun intent(context: Context, group: String, sosId: String?, notificationId: Int) =
            Intent(context, SosAlertActivity::class.java)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
                .putExtra(EXTRA_GROUP, group)
                .putExtra(EXTRA_SOS, sosId.orEmpty())
                .putExtra(EXTRA_NOTIFICATION, notificationId)
    }
}

@Composable
private fun SosScreen(
    view: SosView,
    busy: Boolean,
    known: Boolean,
    onSeen: () -> Unit,
    onWay: (Int) -> Unit,
    onDirections: () -> Unit,
    onCall: () -> Unit,
    onOpen: () -> Unit,
    onClose: () -> Unit,
) {
    val c = Fam.colors
    var choosing by remember { mutableStateOf(false) }
    Box(Modifier.fillMaxSize().background(c.sos)) {
        Column(
            Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(Fam.space(5)),
            verticalArrangement = Arrangement.spacedBy(Fam.space(4)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Beacon(Modifier.size(96.dp).semantics { contentDescription = "SOS" }, c.onSos)
            FamText("SOS", style = FamTextStyle.Title, color = c.onSos, weight = FontWeight.ExtraBold, textAlign = TextAlign.Center)
            FamText(view.headline, style = FamTextStyle.Card, color = c.onSos, weight = FontWeight.Bold, textAlign = TextAlign.Center)
            if (view.note.isNotBlank()) FamText(view.note, color = c.onSos, textAlign = TextAlign.Center)
            if (view.practice) FamText(SosWords.PRACTICE, color = c.onSos, textAlign = TextAlign.Center)
            if (view.answer.isNotEmpty()) FamText(view.answer, color = c.onSos, weight = FontWeight.SemiBold, textAlign = TextAlign.Center)
            if (view.message.isNotEmpty()) FamText(view.message, color = c.onSos, textAlign = TextAlign.Center)
            when {
                !known -> FamButton("Open FamLogic", onOpen, Modifier.fillMaxWidth(), kind = ButtonKind.Tonal)
                view.ended || view.missing -> FamButton("Close", onClose, Modifier.fillMaxWidth(), kind = ButtonKind.Tonal)
                choosing -> {
                    FamText("How soon can you be there?", color = c.onSos, weight = FontWeight.SemiBold)
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                        for (m in SosWords.etaChoices) {
                            FamButton("$m min", { choosing = false; onWay(m) }, Modifier.weight(1f), kind = ButtonKind.Tonal, busy = busy)
                        }
                    }
                }
                else -> {
                    FamButton(SosWords.SEEN, onSeen, Modifier.fillMaxWidth(), kind = ButtonKind.Tonal, busy = busy, enabled = view.loaded)
                    FamButton(SosWords.ON_MY_WAY, { choosing = true }, Modifier.fillMaxWidth(), kind = ButtonKind.Tonal, enabled = view.loaded && !busy)
                    if (view.canCall) FamButton(SosWords.call(view.callName.ifBlank { "them" }), onCall, Modifier.fillMaxWidth(), kind = ButtonKind.Tonal)
                    if (view.canDirections) FamButton(SosWords.DIRECTIONS, onDirections, Modifier.fillMaxWidth(), kind = ButtonKind.Tonal)
                }
            }
            FamText(SosWords.EMERGENCY, style = FamTextStyle.Hint, color = c.onSos, textAlign = TextAlign.Center)
        }
    }
}

/** FamLogic's own SOS mark: a round beacon with an exclamation mark and waves. */
@Composable
private fun Beacon(modifier: Modifier, color: androidx.compose.ui.graphics.Color) {
    Canvas(modifier) {
        val w = size.minDimension
        val stroke = Stroke(width = w * 0.06f, cap = StrokeCap.Round)
        val centre = Offset(w / 2, w / 2)
        drawCircle(color, radius = w * 0.3f, center = centre, style = stroke)
        drawLine(color, Offset(w / 2, w * 0.36f), Offset(w / 2, w * 0.54f), strokeWidth = w * 0.07f, cap = StrokeCap.Round)
        drawCircle(color, radius = w * 0.04f, center = Offset(w / 2, w * 0.64f))
        for (r in listOf(0.42f, 0.5f)) {
            val d = w * r * 2
            drawArc(color, -50f, 100f, false, Offset(w / 2 - d / 2, w / 2 - d / 2), Size(d, d), style = stroke)
            drawArc(color, 130f, 100f, false, Offset(w / 2 - d / 2, w / 2 - d / 2), Size(d, d), style = stroke)
        }
    }
}
