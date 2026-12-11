package io.github.pretendgineering.famlogic

import android.content.ContentProvider
import android.content.ContentValues
import android.database.Cursor
import android.database.MatrixCursor
import android.net.Uri

/**
 * Answers the FamLogic app on the same phone (only apps signed with the same key may ask):
 * when the Launcher is someone's phone or tablet and has joined, one row with its server and
 * member, so the app can see it's the same person and leave sharing and alerts to the Launcher.
 * Nothing else is shared; no row otherwise.
 */
class LauncherStateProvider : ContentProvider() {
    override fun onCreate() = true

    override fun query(uri: Uri, projection: Array<out String>?, selection: String?, selectionArgs: Array<out String>?, sortOrder: String?): Cursor {
        val out = MatrixCursor(arrayOf("server", "member"))
        val ctx = context ?: return out
        val prefs = Prefs(ctx)
        if (LauncherPerson.active(ctx) && prefs.joined) out.addRow(arrayOf(prefs.serverUrl, prefs.memberId))
        return out
    }

    override fun getType(uri: Uri): String? = null
    override fun insert(uri: Uri, values: ContentValues?): Uri? = null
    override fun delete(uri: Uri, selection: String?, selectionArgs: Array<out String>?) = 0
    override fun update(uri: Uri, values: ContentValues?, selection: String?, selectionArgs: Array<out String>?) = 0
}
