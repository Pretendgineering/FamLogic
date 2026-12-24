package org.famlogic.core.appupdate

import android.app.PendingIntent
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageInstaller
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.content.pm.Signature
import android.os.Build
import java.io.File
import java.security.MessageDigest
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlin.coroutines.resume

/*
 * The Android side of updating: what the package manager says about this app and about a downloaded file,
 * and the hand-off to Android's package installer. None of this decides anything; the checks are in
 * UpdateChecks and Android itself refuses an update signed with another key. These classes cannot run in a
 * JVM unit test, so they stay thin; the quiet update is on the real phone checklist.
 */

private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }

@Suppress("DEPRECATION")
private fun signers(info: PackageInfo): Set<String> {
    val sigs: Array<Signature>? = if (Build.VERSION.SDK_INT >= 28) info.signingInfo?.apkContentsSigners else info.signatures
    return sigs?.map { sha256(it.toByteArray()) }?.toSet().orEmpty()
}

@Suppress("DEPRECATION")
private fun signingFlag(): Int = if (Build.VERSION.SDK_INT >= 28) PackageManager.GET_SIGNING_CERTIFICATES else PackageManager.GET_SIGNATURES

/** The running app, as the package manager describes it. */
@Suppress("DEPRECATION")
fun installedApp(context: Context): InstalledApp {
    val pm = context.packageManager
    val pkg = context.packageName
    val info = if (Build.VERSION.SDK_INT >= 33) pm.getPackageInfo(pkg, PackageManager.PackageInfoFlags.of(signingFlag().toLong())) else pm.getPackageInfo(pkg, signingFlag())
    val installer = if (Build.VERSION.SDK_INT >= 30) runCatching { pm.getInstallSourceInfo(pkg).installingPackageName }.getOrNull() else pm.getInstallerPackageName(pkg)
    val code = if (Build.VERSION.SDK_INT >= 28) info.longVersionCode else info.versionCode.toLong()
    return InstalledApp(pkg, code, info.versionName.orEmpty(), signers(info), installer)
}

/** Reads package id, version and signing certificates from a downloaded APK. */
class PackageManagerApkInspector(private val context: Context) : ApkInspector {
    @Suppress("DEPRECATION")
    override fun inspect(file: File): ApkFacts? {
        val pm = context.packageManager
        val info = (if (Build.VERSION.SDK_INT >= 33) pm.getPackageArchiveInfo(file.path, PackageManager.PackageInfoFlags.of(signingFlag().toLong())) else pm.getPackageArchiveInfo(file.path, signingFlag())) ?: return null
        val code = if (Build.VERSION.SDK_INT >= 28) info.longVersionCode else info.versionCode.toLong()
        return ApkFacts(info.packageName, code, signers(info))
    }
}

/**
 * Hands a checked file to Android's package installer. With [quiet] it asks Android not to confirm where Android may skip
 * that (an update by the app that installed it, on Android 12 and later); Android decides, and when it wants the person's
 * confirmation it is shown and [InstallResult.NeedsUserAction] comes back. When this app updates itself the process ends
 * as the update lands, so a successful self-update normally never reports back.
 */
class PackageInstallerApkInstaller(private val context: Context) : ApkInstaller {
    private val action = context.packageName + ".UPDATE_STATUS"

    override suspend fun install(file: File, quiet: Boolean): InstallResult = suspendCancellableCoroutine { cont ->
        val installer = context.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
        params.setAppPackageName(context.packageName)
        if (quiet && Build.VERSION.SDK_INT >= 31) params.setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
        val id = try {
            installer.createSession(params)
        } catch (e: Exception) {
            cont.resume(InstallResult.Failed(e.message.orEmpty()))
            return@suspendCancellableCoroutine
        }
        val receiver = object : BroadcastReceiver() {
            @Suppress("DEPRECATION")
            override fun onReceive(c: Context, intent: Intent) {
                val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
                if (status == PackageInstaller.STATUS_PENDING_USER_ACTION) {
                    val confirm = if (Build.VERSION.SDK_INT >= 33) intent.getParcelableExtra(Intent.EXTRA_INTENT, Intent::class.java) else intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT)
                    val shown = confirm != null && runCatching { c.startActivity(confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }.isSuccess
                    runCatching { context.unregisterReceiver(this) }
                    if (cont.isActive) cont.resume(if (shown) InstallResult.NeedsUserAction else InstallResult.Failed("Android could not show its confirmation."))
                    return
                }
                runCatching { context.unregisterReceiver(this) }
                if (cont.isActive) cont.resume(if (status == PackageInstaller.STATUS_SUCCESS) InstallResult.Installed else InstallResult.Failed(intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE).orEmpty()))
            }
        }
        val filter = IntentFilter(action)
        if (Build.VERSION.SDK_INT >= 33) context.registerReceiver(receiver, filter, Context.RECEIVER_NOT_EXPORTED) else context.registerReceiver(receiver, filter)
        cont.invokeOnCancellation { runCatching { context.unregisterReceiver(receiver) }; runCatching { installer.abandonSession(id) } }
        try {
            installer.openSession(id).use { session ->
                file.inputStream().use { input -> session.openWrite("update.apk", 0, file.length()).use { out -> input.copyTo(out); session.fsync(out) } }
                val pending = PendingIntent.getBroadcast(context, id, Intent(action).setPackage(context.packageName), PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE)
                session.commit(pending.intentSender)
            }
        } catch (e: Exception) {
            runCatching { context.unregisterReceiver(receiver) }
            runCatching { installer.abandonSession(id) }
            if (cont.isActive) cont.resume(InstallResult.Failed(e.message.orEmpty()))
        }
    }
}

/**
 * Runs [AppUpdater.runAutomatic] when the phone is idle and charging, once a day at most, for a person who turned automatic
 * updates on. The app sets [updaterFor] once at start (it builds the updater for the signed-in server, or returns null when
 * nobody is signed in) and calls [schedule] when the switch is turned on and [cancel] when it is turned off.
 */
object UpdateJobs {
    private const val JOB_ID = 7301
    @Volatile var updaterFor: ((Context) -> AppUpdater?)? = null

    fun schedule(context: Context, service: Class<out JobService>) {
        val info = JobInfo.Builder(JOB_ID, ComponentName(context, service))
            .setRequiresCharging(true)
            .setRequiresDeviceIdle(true)
            .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
            .setPeriodic(24L * 60 * 60 * 1000)
            .setPersisted(true)
            .build()
        (context.getSystemService(Context.JOB_SCHEDULER_SERVICE) as JobScheduler).schedule(info)
    }

    fun cancel(context: Context) {
        (context.getSystemService(Context.JOB_SCHEDULER_SERVICE) as JobScheduler).cancel(JOB_ID)
    }
}

/** The job itself. Declared in the manifest of each app that updates itself, with the BIND_JOB_SERVICE permission. */
class AutoUpdateJobService : JobService() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private var running: Job? = null

    override fun onStartJob(params: JobParameters): Boolean {
        val updater = UpdateJobs.updaterFor?.invoke(applicationContext) ?: return false
        running = scope.launch {
            try {
                updater.runAutomatic(phoneIdleAndCharging = true)
            } catch (e: CancellationException) {
                throw e
            } finally {
                jobFinished(params, false)
            }
        }
        return true
    }

    override fun onStopJob(params: JobParameters): Boolean {
        running?.cancel()
        return true
    }
}
