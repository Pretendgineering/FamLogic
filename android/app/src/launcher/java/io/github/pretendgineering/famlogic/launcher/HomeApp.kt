package io.github.pretendgineering.famlogic.launcher

import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.provider.Settings
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect

// Android's Home app: what opens when Home is pressed.

internal object HomeApp {
    /** Whether Home opens the Launcher on this device. */
    fun isOurs(context: Context): Boolean {
        val home = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME)
        return context.packageManager.resolveActivity(home, PackageManager.MATCH_DEFAULT_ONLY)?.activityInfo?.packageName == context.packageName
    }

    /** Opens Android's own list of Home apps, which is also where it's changed back. False if this device hasn't one. */
    fun choose(context: Context): Boolean =
        runCatching { context.startActivity(Intent(Settings.ACTION_HOME_SETTINGS).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }.isSuccess
}

/** [HomeApp.isOurs], looked up again each time the Launcher comes back to the front (from Android's settings, say). */
@Composable
internal fun homeIsOurs(): Boolean {
    val context = LocalContext.current
    var ours by remember { mutableStateOf(HomeApp.isOurs(context)) }
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) { ours = HomeApp.isOurs(context) }
    return ours
}
