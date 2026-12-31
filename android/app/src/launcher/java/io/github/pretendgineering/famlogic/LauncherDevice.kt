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

    fun suggest(context: Context) = LauncherMode.suggest(isTv(context))

    /**
     * The chosen mode, or null before first-time setup. A TV that was set up before the
     * Launcher had modes is a TV: it keeps working without going through setup again.
     */
    fun mode(context: Context): LauncherMode? {
        val sp = settings(context)
        sp.getString("mode", null)?.let { return LauncherMode.of(it) }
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
     * Called as the Launcher starts. A device set up as something this version doesn't have (one
     * person's own tablet or phone) starts setup again. The person's account isn't touched.
     */
    fun start(context: Context) {
        val stored = settings(context).getString("mode", null)
        if (stored != null && LauncherMode.of(stored) == null) forgetHere(context)
    }

    /**
     * Changing mode: tell the server to remove this device, then forget everything kept on it,
     * so setup starts afresh. Only a device signed in as itself leaves the family: for a person
     * (one set up before setup insisted on a display code), leaving would delete their account.
     */
    suspend fun forgetEverything(context: Context) {
        val prefs = Prefs(context)
        if (prefs.joined && prefs.access == "display") runCatching { Api(prefs.serverUrl, prefs.token).leave() }
        forgetHere(context)
    }

    /** Forgets the sign-in, settings, the launcher's tiles and cached pictures, on this device only. */
    private fun forgetHere(context: Context) {
        val dir = File(context.applicationInfo.dataDir, "shared_prefs")
        dir.listFiles()?.forEach { f ->
            val name = f.name.removeSuffix(".xml")
            // Empties the copy Android keeps in memory too (a file written back afterwards is just empty).
            context.getSharedPreferences(name, Context.MODE_PRIVATE).edit().clear().apply()
            context.deleteSharedPreferences(name)
        }
        context.cacheDir.deleteRecursively()
        context.filesDir.listFiles()?.forEach { it.deleteRecursively() }
    }
}
