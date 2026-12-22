package org.famlogic.launcher

import android.content.Context
import com.squareup.moshi.FromJson
import com.squareup.moshi.Moshi
import com.squareup.moshi.ToJson
import com.squareup.moshi.kotlin.reflect.KotlinJsonAdapterFactory
import java.time.Instant
import org.famlogic.core.launcher.DrawerPrefs
import org.famlogic.core.launcher.LauncherStore
import org.famlogic.core.launcher.Snapshot

internal object InstantAdapter {
    @ToJson fun to(i: Instant): String = i.toString()
    @FromJson fun from(s: String): Instant = Instant.parse(s)
}

internal val launcherMoshi: Moshi = Moshi.Builder().add(InstantAdapter).addLast(KotlinJsonAdapterFactory()).build()

/** The last rules the server sent, and which device this is, kept in private preferences so rules hold offline. */
class PrefsLauncherStore(context: Context) : LauncherStore {
    private val p = context.getSharedPreferences("famlogic.launcher", Context.MODE_PRIVATE)
    private val snap = launcherMoshi.adapter(Snapshot::class.java)

    override fun load(): Snapshot? = p.getString("snapshot", null)?.let { runCatching { snap.fromJson(it) }.getOrNull() }
    override fun save(s: Snapshot) { p.edit().putString("snapshot", snap.toJson(s)).apply() }
    override fun chosen(): Pair<String, String>? {
        val g = p.getString("groupId", null) ?: return null
        val d = p.getString("deviceId", null) ?: return null
        return g to d
    }
    override fun choose(groupId: String, deviceId: String) { p.edit().putString("groupId", groupId).putString("deviceId", deviceId).apply() }
    override fun clear() { p.edit().clear().apply() }
}

/** The person's own arrangement of apps (hiding, renaming, favourites, folders). Personal, so it lives only here. */
class PrefsDrawerStore(context: Context) {
    private val p = context.getSharedPreferences("famlogic.drawer", Context.MODE_PRIVATE)
    private val adapter = launcherMoshi.adapter(DrawerPrefs::class.java)

    fun load(): DrawerPrefs = p.getString("prefs", null)?.let { runCatching { adapter.fromJson(it) }.getOrNull() } ?: DrawerPrefs()
    fun save(prefs: DrawerPrefs) { p.edit().putString("prefs", adapter.toJson(prefs)).apply() }
}
