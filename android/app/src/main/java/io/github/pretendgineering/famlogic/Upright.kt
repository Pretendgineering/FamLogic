package io.github.pretendgineering.famlogic

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.content.pm.ActivityInfo
import android.database.ContentObserver
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import android.view.OrientationEventListener
import android.view.Surface
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.Constraints

/**
 * Home stays put on the glass when the phone is turned: tiles, bars and buttons keep the
 * places they have upright, and what's on them (icons, words, the map) turns to read
 * upright instead. So nothing moves under your thumb, and Home never squeezes into a
 * different sideways layout.
 */
object Upright {
    /** How far the device is turned from its natural way up, in quarter turns of 90 (0, 90, 270). */
    var turn by mutableIntStateOf(0)

    /** The angle to draw contents at, so they read upright (the opposite way to the device's turn). */
    val angle: Float get() = -turn.toFloat()
    val sideways: Boolean get() = turn == 90 || turn == 270

    /** Snaps a sensor reading to a quarter turn, keeping the current one in the gaps between (no flicker at 45°). */
    /** How far from a quarter turn still counts as turned to it. */
    const val TURN_TOLERANCE = 20

    fun snap(degrees: Int, current: Int): Int {
        if (degrees == OrientationEventListener.ORIENTATION_UNKNOWN) return current
        val nearest = ((degrees + 45) / 90 % 4) * 90
        val off = minOf(Math.floorMod(degrees - nearest, 360), Math.floorMod(nearest - degrees, 360))
        return when {
            // Only a deliberate turn counts: within 20° of sideways (or of upright, coming back).
            off > TURN_TOLERANCE -> current // between two: stay
            nearest == 180 -> current // upside down: the phone's own setting doesn't turn for it either
            else -> nearest
        }
    }
}

/** While on screen, keeps the app in the device's natural orientation and follows how the device is held. */
@Composable
fun KeepPutOnGlass() {
    val context = LocalContext.current
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    DisposableEffect(context, lifecycle) {
        val activity = context.findActivity()
        val before = activity?.requestedOrientation ?: ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
        // Surface rotation and OrientationEventListener angles run in opposite directions.
        @Suppress("DEPRECATION")
        val rotation = activity?.windowManager?.defaultDisplay?.rotation ?: Surface.ROTATION_0
        val initial = when (rotation) {
            Surface.ROTATION_90 -> 270
            Surface.ROTATION_180 -> 180
            Surface.ROTATION_270 -> 90
            else -> 0
        }
        val handler = Handler(Looper.getMainLooper())
        fun autoRotate() = Settings.System.getInt(context.contentResolver, Settings.System.ACCELEROMETER_ROTATION, 0) == 1
        val controller = RotationController(initial, autoRotate())
        Upright.turn = initial
        activity?.requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_NOSENSOR
        val settle = Runnable {
            if (!autoRotate()) controller.setEnabled(false)
            Upright.turn = controller.settle()
        }
        val listener = object : OrientationEventListener(context) {
            override fun onOrientationChanged(orientation: Int) {
                if (controller.observe(orientation)) {
                    handler.removeCallbacks(settle)
                    handler.postDelayed(settle, 350L)
                }
            }
        }
        val observer = object : ContentObserver(handler) {
            override fun onChange(selfChange: Boolean) {
                handler.removeCallbacks(settle)
                val candidate = controller.setEnabled(autoRotate())
                if (candidate && lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) handler.postDelayed(settle, 350L)
            }
        }
        context.contentResolver.registerContentObserver(Settings.System.getUriFor(Settings.System.ACCELEROMETER_ROTATION), false, observer)
        val lifecycleObserver = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_RESUME -> {
                    if (controller.setEnabled(autoRotate())) handler.postDelayed(settle, 350L)
                    if (listener.canDetectOrientation()) listener.enable()
                }
                Lifecycle.Event.ON_PAUSE -> {
                    listener.disable()
                    handler.removeCallbacks(settle)
                    controller.cancel()
                }
                else -> Unit
            }
        }
        lifecycle.addObserver(lifecycleObserver)
        onDispose {
            lifecycle.removeObserver(lifecycleObserver)
            context.contentResolver.unregisterContentObserver(observer)
            listener.disable()
            handler.removeCallbacks(settle)
            controller.cancel()
            Upright.turn = 0
            activity?.requestedOrientation = before
        }
    }
}

/**
 * Draws this content turned to read upright, in the same space: when the phone is
 * sideways, the content is laid out in the space's turned size (its width is the space's
 * height), then turned. Taps land where they look (Compose turns them too).
 */
fun Modifier.upright(turn: Int): Modifier =
    if (turn == 0) this
    else this.layout { measurable, constraints ->
        val sideways = turn == 90 || turn == 270
        val inner = if (sideways) Constraints(constraints.minHeight, constraints.maxHeight, constraints.minWidth, constraints.maxWidth) else constraints
        val p = measurable.measure(inner)
        val w = if (sideways) p.height else p.width
        val h = if (sideways) p.width else p.height
        layout(w, h) {
            p.placeWithLayer((w - p.width) / 2, (h - p.height) / 2) { rotationZ = -turn.toFloat() }
        }
    }

private fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findActivity()
    else -> null
}
