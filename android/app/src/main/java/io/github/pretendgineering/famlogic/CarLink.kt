package io.github.pretendgineering.famlogic

import android.content.Context
import android.net.Uri

/**
 * Whether the phone is connected to a car through Android Auto. It's only one more
 * hint that driving may have started (it makes [DriveDetector] quicker to believe a
 * moving phone); it never makes anyone "driving" by itself, since a passenger's phone
 * can be connected too. Asks Android Auto's own connection provider, with no library.
 */
object CarLink {
    private val uri = Uri.parse("content://androidx.car.app.connection")
    private var checkedAt = 0L
    private var last = false

    /** Cheap to call often: the answer is remembered for 20 seconds. */
    fun projecting(context: Context): Boolean {
        val now = System.currentTimeMillis()
        if (now - checkedAt < 20_000) return last
        checkedAt = now
        last = runCatching {
            context.contentResolver.query(uri, arrayOf("CarConnectionState"), null, null, null)?.use { c ->
                val col = c.getColumnIndex("CarConnectionState")
                c.moveToNext() && col >= 0 && c.getInt(col) == 2 // 2 = projecting to a car (1 = a car's own system)
            } ?: false
        }.getOrDefault(false)
        return last
    }
}
