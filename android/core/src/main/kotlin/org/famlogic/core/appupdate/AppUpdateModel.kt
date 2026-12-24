package org.famlogic.core.appupdate

import java.io.File
import java.security.MessageDigest

/** The app that is running, as Android describes it. [signers] are SHA-256 of its signing certificates, lower-case hex. */
data class InstalledApp(
    val packageName: String,
    val versionCode: Long,
    val versionName: String,
    val signers: Set<String>,
    /** The package name of whoever installed this app, or null when Android does not say. */
    val installer: String? = null,
)

/** One build the server says it carries. The server's answer is a hint: every field is checked again against the downloaded file. */
data class OfferedBuild(
    val packageName: String,
    val versionName: String,
    val versionCode: Long,
    val size: Long,
    val sha256: String,
    val signerSha256: String,
)

/** What the server said, in plain terms. [state] is newer, current, older or none. */
data class ServerAnswer(
    val state: String,
    val reason: String? = null,
    val release: String? = null,
    val notes: String? = null,
    val build: OfferedBuild? = null,
    val downloadPath: String? = null,
)

/** What a downloaded APK says about itself, read by Android's package manager. */
data class ApkFacts(val packageName: String, val versionCode: Long, val signers: Set<String>)

/** The server side: ask, and fetch with the signed-in session. Built for the server the person is signed in to, so nothing here takes a host. */
interface UpdateBackend {
    suspend fun check(packageName: String, installedVersionCode: Long): ServerAnswer
    /** Saves the file for [downloadPath] (a path on this same server) into [into], reporting bytes so far. */
    suspend fun download(downloadPath: String, into: File, progress: (Long) -> Unit)
}

/** Reads package id, versionCode and signing certificates from an APK file. Android implements it with the package manager. */
interface ApkInspector {
    fun inspect(file: File): ApkFacts?
}

/** How an install ended. [NeedsUserAction] means Android wants its own confirmation and has been asked to show it. */
sealed interface InstallResult {
    data object Installed : InstallResult
    data object NeedsUserAction : InstallResult
    data class Failed(val reason: String) : InstallResult
}

/** Hands a checked file to Android. Android refuses a file signed with another key whatever this app believes. */
interface ApkInstaller {
    /** [quiet] asks Android not to show a confirmation where it may skip one; Android decides. */
    suspend fun install(file: File, quiet: Boolean): InstallResult
}

/** What this device remembers about updating. Both start off. */
interface UpdateSettings {
    /** Install an offered update without being asked, when the phone is idle. Off until the person turns it on. */
    var automatic: Boolean
    /** Update here even though another app (Obtainium) installed this one. Off until the person switches over. */
    var updateHere: Boolean
}

class InMemoryUpdateSettings(override var automatic: Boolean = false, override var updateHere: Boolean = false) : UpdateSettings

/** What the Updates screen shows. */
sealed interface UpdateState {
    data object Idle : UpdateState
    data object Checking : UpdateState
    data class UpToDate(val versionName: String) : UpdateState
    /** The server has a newer build. [managedBy] names the app that looks after updates (Obtainium) when the person has not switched over; then [UpdateActions.update] does nothing. */
    data class Available(val offer: OfferedBuild, val notes: String?, val managedBy: String?) : UpdateState
    /** The server's app is older than this one, so it is the server that needs updating. Never offered. */
    data class ServerOlder(val serverVersionName: String, val installedVersionName: String) : UpdateState
    data class NothingToOffer(val message: String) : UpdateState
    data class Downloading(val offer: OfferedBuild, val bytes: Long) : UpdateState
    data object CheckingFile : UpdateState
    data class Installing(val offer: OfferedBuild) : UpdateState
    /** Android is asking the person to confirm. */
    data class AndroidAsking(val offer: OfferedBuild) : UpdateState
    data class Done(val versionName: String) : UpdateState
    /** [message] is a plain line to show; [fileRejected] is true when a file was downloaded and did not match, so nothing was changed. */
    data class Failed(val message: String, val fileRejected: Boolean = false, val offline: Boolean = false) : UpdateState
}

/** The plain lines this feature shows, in one place so web-matching copy checks can read them. */
object UpdateWords {
    const val OFFLINE = "Cannot reach the server. Check the connection and try again."
    const val NO_FILES = "This server has no app files to offer."
    const val SWITCHED_OFF = "This server is not offering app updates."
    const val NOT_THIS_APP = "This server has no build of this app."
    const val NOT_ASKED = "The server answered for a different app, so nothing was changed."
    const val NOT_SAME_KEY = "The server's build is not signed with the same key as this app, so it is not offered."
    const val BAD_LINK = "The server gave a download address that is not on this server, so nothing was changed."
    const val FILE_MISMATCH = "The file did not match what the server said, so nothing was changed."
    const val COULD_NOT_CHECK = "Could not check for updates."
    const val COULD_NOT_DOWNLOAD = "Could not download the update."
    const val COULD_NOT_INSTALL = "Could not install the update."
    fun serverOlder(server: String, installed: String) =
        "This server has version $server, which is older than this app's $installed. Update the server to get new versions here."
    fun managedBy(app: String) = "$app looks after updates for this app."
}

/** Why a downloaded file was refused. Nothing is installed after any of these. */
enum class Refusal { SIZE, HASH, PACKAGE, VERSION_NOT_NEWER, VERSION_DIFFERS, SIGNER }

object UpdateChecks {
    const val FILE_PATH = "/v1/app-update/file/"

    /** The download address must be this server's own file path for this package: never another host, never another package. */
    fun linkIsOurs(path: String?, packageName: String): Boolean =
        path != null && path == FILE_PATH + packageName

    /** Before any download: is the server's answer about this app and signed by this app's key. Returns a plain line when not. */
    fun refuseAnswer(installed: InstalledApp, build: OfferedBuild): String? = when {
        build.packageName != installed.packageName -> UpdateWords.NOT_ASKED
        installed.signers.isEmpty() || build.signerSha256.lowercase() !in installed.signers -> UpdateWords.NOT_SAME_KEY
        else -> null
    }

    /** After the download: the file must be exactly what was offered, for this app, newer, and signed with the installed app's key. */
    fun refuseFile(installed: InstalledApp, offer: OfferedBuild, file: File, hash: String, facts: ApkFacts?): Refusal? = when {
        file.length() != offer.size -> Refusal.SIZE
        !hash.equals(offer.sha256, ignoreCase = true) -> Refusal.HASH
        facts == null || facts.packageName != installed.packageName -> Refusal.PACKAGE
        facts.versionCode <= installed.versionCode -> Refusal.VERSION_NOT_NEWER
        facts.versionCode != offer.versionCode -> Refusal.VERSION_DIFFERS
        facts.signers.isEmpty() || installed.signers.isEmpty() || facts.signers != installed.signers -> Refusal.SIGNER
        else -> null
    }
}

/** Who may have installed this app, and which updaters this app steps aside for. */
object InstallSource {
    private val updaters = mapOf(
        "dev.imranr.obtainium" to "Obtainium",
        "dev.imranr.obtainium.fdroid" to "Obtainium",
    )

    /** The name of the app that looks after updates, or null when this app should do it itself. */
    fun managedBy(installer: String?): String? = installer?.let { updaters[it] }
}

fun sha256Of(file: File): String {
    val md = MessageDigest.getInstance("SHA-256")
    file.inputStream().use { input ->
        val buf = ByteArray(1 shl 16)
        while (true) {
            val n = input.read(buf)
            if (n < 0) break
            md.update(buf, 0, n)
        }
    }
    return md.digest().joinToString("") { "%02x".format(it) }
}
