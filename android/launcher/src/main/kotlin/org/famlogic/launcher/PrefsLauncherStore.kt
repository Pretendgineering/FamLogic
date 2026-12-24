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

/** What this device is, kept in private preferences so the question is asked once. */
class PrefsDeviceKindStore(context: Context) : org.famlogic.core.launcher.DeviceKindStore {
    private val p = context.getSharedPreferences("famlogic.device", Context.MODE_PRIVATE)
    override fun kind() = org.famlogic.core.launcher.DeviceKind.from(p.getString("kind", null))
    override fun setKind(k: org.famlogic.core.launcher.DeviceKind) { p.edit().putString("kind", k.id).apply() }
    override fun homeAsked() = p.getBoolean("homeAsked", false)
    override fun setHomeAsked() { p.edit().putBoolean("homeAsked", true).apply() }
    override fun handOver() = runCatching { org.famlogic.core.launcher.HandOver.valueOf(p.getString("handOver", null) ?: "None") }.getOrDefault(org.famlogic.core.launcher.HandOver.None)
    // commit(), not apply(): the mark must be on disk before the next step, even if the app is closed at once.
    override fun setHandOver(h: org.famlogic.core.launcher.HandOver) { p.edit().putString("handOver", h.name).commit() }
    override fun clear() { p.edit().clear().apply() }
}
