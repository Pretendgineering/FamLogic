package io.github.pretendgineering.famlogic

import android.app.UiModeManager
import android.content.Context
import android.content.SharedPreferences
import android.content.pm.PackageManager
import android.content.res.Configuration
import java.io.File

/** What this device is, and which mode the Launcher runs in (kept on the device). */
object LauncherDevice {
    private const val FILE = "launcher"

    /** Where the mode is kept, for a screen that follows it as it changes. */
    fun settings(context: Context): SharedPreferences = context.getSharedPreferences(FILE, Context.MODE_PRIVATE)

    fun turns(context: Context) = LauncherMode.turns(mode(context), isTv(context))

    fun isTv(context: Context): Boolean {
        val ui = context.getSystemService(Context.UI_MODE_SERVICE) as? UiModeManager
        return ui?.currentModeType == Configuration.UI_MODE_TYPE_TELEVISION ||
            context.packageManager.hasSystemFeature(PackageManager.FEATURE_LEANBACK)
    }

    fun hasTouch(context: Context) = context.packageManager.hasSystemFeature(PackageManager.FEATURE_TOUCHSCREEN)

    fun smallestWidthDp(context: Context) = context.resources.configuration.smallestScreenWidthDp

    fun suggest(context: Context) = LauncherMode.suggest(isTv(context), hasTouch(context), smallestWidthDp(context))

    /**
     * The chosen mode, or null before first-time setup. A TV that was set up before the
     * Launcher had modes is a TV: it keeps working without going through setup again.
     */
    fun mode(context: Context): LauncherMode? {
        val sp = settings(context)
        LauncherMode.of(sp.getString("mode", null))?.let { return it }
        if (Prefs(context).joined) {
            sp.edit().putString("mode", LauncherMode.Tv.id).apply()
            return LauncherMode.Tv
        }
        return null
    }

    fun setMode(context: Context, mode: LauncherMode) {
        settings(context).edit().putString("mode", mode.id).apply()
    }

    /** Back to the question of what this device is for (before it has joined a family). */
    fun clearMode(context: Context) { settings(context).edit().clear().apply() }

    /**
     * Changing mode: forget everything kept on this device (sign-in, settings, the launcher's
     * tiles, cached pictures), so setup starts afresh. A device signed in as itself is only its
     * listing, so it leaves the family too. One signed in as a person never does, whatever its mode
     * (a child's code works on a kids' tablet): leaving would delete their whole account.
     */
    suspend fun forgetEverything(context: Context) {
        val prefs = Prefs(context)
        if (prefs.joined && prefs.access == "display") runCatching { Api(prefs.serverUrl, prefs.token).leave() }
        val dir = File(context.applicationInfo.dataDir, "shared_prefs")
        dir.listFiles()?.forEach { f ->
            val name = f.name.removeSuffix(".xml")
            // Empties the copy Android keeps in memory too (a file written back afterwards is just empty).
            context.getSharedPreferences(name, Context.MODE_PRIVATE).edit().clear().apply()
            context.deleteSharedPreferences(name)
        }
        context.cacheDir.deleteRecursively()
        context.filesDir.listFiles()?.forEach { it.deleteRecursively() }
        // The FamLogic app on this phone (if any) takes sharing and alerts back.
        LauncherPerson.tellApp(context)
    }
}
