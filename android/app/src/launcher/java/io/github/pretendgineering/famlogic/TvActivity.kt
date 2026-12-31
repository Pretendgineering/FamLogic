package io.github.pretendgineering.famlogic

import android.annotation.SuppressLint
import android.content.Intent
import android.os.Bundle
import android.view.KeyEvent
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import io.github.pretendgineering.famlogic.launcher.LauncherApp
import io.github.pretendgineering.famlogic.launcher.TvSaver

/**
 * Family display on the TV: one dashboard for the family's day, read from across the
 * room. Routines, Chores and the Lists fill the screen; buttons down the right
 * open the map, the feed, the calendar, meals and Assistant (by the remote's
 * microphone); the launcher along the bottom starts the TV's apps. The look
 * follows the sun. Parents can start quiet time and send a message from their phones.
 */
class TvActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        ThemeState.load(this)
        Clock.learn(this)
        takeOpen(intent)
        if (LauncherPerson.active(this)) requestedOrientation = android.content.pm.ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
        setContent { FamLogicTheme { LauncherApp() } }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        takeOpen(intent)
        // My phone or My tablet: the Home button goes to the phone screens' Home.
        if (LauncherPerson.active(this)) toPersonHome(this, home = true)
    }

    override fun onResume() {
        super.onResume()
        // Back here with the phone screens closed (or after setup picked a person's mode): open them.
        if (LauncherPerson.active(this)) toPersonHome(this, home = false)
    }

    /** The remote helper (or Home) asking for the board, or for Assistant. */
    private fun takeOpen(i: Intent?) { i?.getStringExtra("open")?.let { TvNav.request(it) } }

    /**
     * Every button press: the TV isn't idle. While the screen saver is up, the first press
     * only wakes it; holding OK asks Assistant straight away.
     */
    // (Overriding Activity.dispatchKeyEvent is ordinary API; lint flags ComponentActivity's copy as restricted.)
    @SuppressLint("RestrictedApi")
    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        TvSaver.touch()
        val ok = event.keyCode == KeyEvent.KEYCODE_DPAD_CENTER || event.keyCode == KeyEvent.KEYCODE_ENTER || event.keyCode == KeyEvent.KEYCODE_NUMPAD_ENTER
        // After holding OK on the screen saver, the rest of that hold (its repeats and the
        // let-go) belongs to it: none of it reaches the board or an app behind.
        if (TvSaver.swallow) {
            if (!ok || event.action == KeyEvent.ACTION_UP) TvSaver.swallow = false
            if (ok) return true
        }
        if (TvSaver.on) {
            if (ok && event.action == KeyEvent.ACTION_DOWN && event.repeatCount >= 1) { TvSaver.on = false; TvSaver.swallow = true; TvNav.request("steward"); return true }
            if (event.action == KeyEvent.ACTION_UP) TvSaver.on = false
            return true
        }
        return super.dispatchKeyEvent(event)
    }
}

/**
 * My phone or My tablet: the phone app's own screens (Home, the modules, Settings, joining the
 * family as a person) act as this device's home screen, with the app drawer on Home.
 */
internal fun toPersonHome(activity: android.app.Activity, home: Boolean) {
    val i = Intent(activity, MainActivity::class.java)
        .putExtra(LauncherPerson.EXTRA_HOME, home)
        .addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT or Intent.FLAG_ACTIVITY_NO_ANIMATION)
    activity.startActivity(i)
    @Suppress("DEPRECATION") activity.overridePendingTransition(0, 0)
}
