package org.famlogic.core.appupdate

import java.io.File
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** A refusal the person can read. [signedOut] is true when the session has ended. */
class UpdateFailure(message: String, val signedOut: Boolean = false) : Exception(message)

/** The actions the Updates screen has. */
interface UpdateActions {
    val state: StateFlow<UpdateState>
    /** Asks the server whether it carries a newer build of this app. */
    suspend fun check()
    /** Downloads, checks and installs the offered build. Does nothing unless a build is on offer and no other app looks after updates here. */
    suspend fun update()
}

/**
 * Keeps this app up to date from the server the person is signed in to. The server's answer is only a hint: before Android is asked
 * to install anything the file is checked against the answer and against the installed app (package id, a higher version, the same
 * signing key), and Android itself refuses an update signed with another key. A file that fails any check is deleted and nothing changes.
 */
class AppUpdater(
    private val installed: InstalledApp,
    private val backend: UpdateBackend,
    private val inspector: ApkInspector,
    private val installer: ApkInstaller,
    private val settings: UpdateSettings,
    private val workDir: File,
    private val hash: (File) -> String = ::sha256Of,
) : UpdateActions {
    private val mutable = MutableStateFlow<UpdateState>(UpdateState.Idle)
    override val state: StateFlow<UpdateState> = mutable
    private var pendingPath: String? = null

    override suspend fun check() {
        val before = mutable.value
        if (before is UpdateState.Downloading || before is UpdateState.Installing || before is UpdateState.CheckingFile) return
        mutable.value = UpdateState.Checking
        pendingPath = null
        clearOldFiles()
        val answer = try {
            backend.check(installed.packageName, installed.versionCode)
        } catch (e: CancellationException) {
            throw e
        } catch (e: IOException) {
            mutable.value = UpdateState.Failed(UpdateWords.OFFLINE, offline = true)
            return
        } catch (e: UpdateFailure) {
            mutable.value = UpdateState.Failed(e.message ?: UpdateWords.COULD_NOT_CHECK)
            return
        } catch (e: Exception) {
            mutable.value = UpdateState.Failed(UpdateWords.COULD_NOT_CHECK)
            return
        }
        mutable.value = decide(answer)
    }

    private fun decide(a: ServerAnswer): UpdateState = when (a.state) {
        "current" -> UpdateState.UpToDate(installed.versionName)
        "older" -> UpdateState.ServerOlder(a.build?.versionName.orEmpty(), installed.versionName)
        "none" -> UpdateState.NothingToOffer(
            when (a.reason) {
                "no_files" -> UpdateWords.NO_FILES
                "switched_off" -> UpdateWords.SWITCHED_OFF
                "unknown_package" -> UpdateWords.NOT_THIS_APP
                else -> UpdateWords.COULD_NOT_CHECK
            },
        )
        "newer" -> offer(a)
        else -> UpdateState.NothingToOffer(UpdateWords.COULD_NOT_CHECK)
    }

    private fun offer(a: ServerAnswer): UpdateState {
        val build = a.build ?: return UpdateState.NothingToOffer(UpdateWords.COULD_NOT_CHECK)
        UpdateChecks.refuseAnswer(installed, build)?.let { return UpdateState.NothingToOffer(it) }
        // A build that is not higher than this one is never offered, whatever the server calls it.
        if (build.versionCode <= installed.versionCode) return UpdateState.UpToDate(installed.versionName)
        if (!UpdateChecks.linkIsOurs(a.downloadPath, installed.packageName)) return UpdateState.NothingToOffer(UpdateWords.BAD_LINK)
        pendingPath = a.downloadPath
        val managedBy = if (settings.updateHere) null else InstallSource.managedBy(installed.installer)
        return UpdateState.Available(build, a.notes?.takeIf { it.isNotBlank() }, managedBy)
    }

    override suspend fun update() {
        val available = mutable.value as? UpdateState.Available ?: return
        if (available.managedBy != null) return
        val path = pendingPath ?: return
        val offer = available.offer
        workDir.mkdirs()
        val file = File(workDir, "famlogic-update-${offer.versionCode}.apk")
        file.delete()
        mutable.value = UpdateState.Downloading(offer, 0)
        try {
            backend.download(path, file) { mutable.value = UpdateState.Downloading(offer, it) }
        } catch (e: CancellationException) {
            file.delete()
            throw e
        } catch (e: IOException) {
            file.delete()
            mutable.value = UpdateState.Failed(UpdateWords.OFFLINE, offline = true)
            return
        } catch (e: UpdateFailure) {
            file.delete()
            mutable.value = UpdateState.Failed(e.message ?: UpdateWords.COULD_NOT_DOWNLOAD)
            return
        } catch (e: Exception) {
            file.delete()
            mutable.value = UpdateState.Failed(UpdateWords.COULD_NOT_DOWNLOAD)
            return
        }
        mutable.value = UpdateState.CheckingFile
        val refusal = try {
            UpdateChecks.refuseFile(installed, offer, file, hash(file), inspector.inspect(file))
        } catch (e: CancellationException) {
            file.delete()
            throw e
        } catch (e: Exception) {
            Refusal.PACKAGE
        }
        if (refusal != null) {
            file.delete()
            mutable.value = UpdateState.Failed(UpdateWords.FILE_MISMATCH, fileRejected = true)
            return
        }
        mutable.value = UpdateState.Installing(offer)
        val result = try {
            installer.install(file, quiet = true)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            InstallResult.Failed(e.message.orEmpty())
        }
        when (result) {
            InstallResult.Installed -> {
                file.delete()
                mutable.value = UpdateState.Done(offer.versionName)
            }
            InstallResult.NeedsUserAction -> mutable.value = UpdateState.AndroidAsking(offer)
            is InstallResult.Failed -> {
                file.delete()
                mutable.value = UpdateState.Failed(UpdateWords.COULD_NOT_INSTALL)
            }
        }
    }

    /**
     * For a background job that runs when the phone is idle and charging. Installs an offered update only when the person turned
     * automatic updates on and no other app looks after this one. Android decides whether it can stay quiet.
     */
    suspend fun runAutomatic(phoneIdleAndCharging: Boolean) {
        if (!settings.automatic || !phoneIdleAndCharging) return
        check()
        val s = mutable.value
        if (s is UpdateState.Available && s.managedBy == null) update()
    }

    private fun clearOldFiles() {
        workDir.listFiles { f -> f.name.startsWith("famlogic-update-") && f.name.endsWith(".apk") }?.forEach { it.delete() }
    }
}
