package org.famlogic.app.chat

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.media.MediaPlayer
import android.media.MediaRecorder
import android.os.Handler
import android.os.Looper
import androidx.core.content.ContextCompat
import androidx.core.content.FileProvider
import java.io.File
import org.famlogic.core.chat.ChatFiles
import org.famlogic.core.chat.PickedFile
import org.famlogic.feature.chat.ChatDevice

/**
 * What Chat needs from this phone: the file chooser, the microphone and the speaker. The activity supplies the two things only it can do,
 * showing the chooser and asking for the microphone. Recordings and opened files live in the app's private cache and are deleted when done.
 */
class AppChatDevice(
    private val context: Context,
    private val chooseFiles: (done: (List<android.net.Uri>) -> Unit) -> Unit,
    private val askMicrophone: (done: (Boolean) -> Unit) -> Unit,
) : ChatDevice {
    private val main = Handler(Looper.getMainLooper())
    private var recorder: MediaRecorder? = null
    private var recording: File? = null
    private var ticks: Runnable? = null
    private var onDone: ((PickedFile?, String) -> Unit)? = null
    private var player: MediaPlayer? = null
    private var playFile: File? = null

    override fun pickFiles(done: (List<PickedFile>) -> Unit) {
        chooseFiles { uris ->
            done(uris.mapNotNull { read(it) })
        }
    }

    private fun read(uri: android.net.Uri): PickedFile? {
        val type = context.contentResolver.getType(uri) ?: return null
        val bytes = runCatching { context.contentResolver.openInputStream(uri)?.use { it.readBytes() } }.getOrNull() ?: return null
        var name = "file"
        context.contentResolver.query(uri, arrayOf(android.provider.OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
            if (c.moveToFirst() && !c.isNull(0)) name = c.getString(0)
        }
        return PickedFile(name, type, bytes)
    }

    override fun canRecord() = context.packageManager.hasSystemFeature(PackageManager.FEATURE_MICROPHONE)

    override fun startRecording(onTick: (Int) -> Unit, onDone: (PickedFile?, String) -> Unit) {
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED) begin(onTick, onDone)
        else askMicrophone { ok -> if (ok) begin(onTick, onDone) else onDone(null, "FamLogic needs the microphone to record. Allow it in the phone's settings for this app.") }
    }

    private fun begin(onTick: (Int) -> Unit, done: (PickedFile?, String) -> Unit) {
        stopRecording()
        val file = File.createTempFile("voice", ".m4a", context.cacheDir)
        val r = if (android.os.Build.VERSION.SDK_INT >= 31) MediaRecorder(context) else @Suppress("DEPRECATION") MediaRecorder()
        try {
            r.setAudioSource(MediaRecorder.AudioSource.MIC)
            r.setOutputFormat(MediaRecorder.OutputFormat.MPEG_4)
            r.setAudioEncoder(MediaRecorder.AudioEncoder.AAC)
            r.setAudioEncodingBitRate(64_000)
            r.setAudioSamplingRate(44_100)
            r.setOutputFile(file.absolutePath)
            r.prepare()
            r.start()
        } catch (e: Exception) {
            runCatching { r.release() }
            file.delete()
            done(null, "Could not record. Another app may be using the microphone.")
            return
        }
        recorder = r; recording = file; onDone = done
        var seconds = 1
        val tick = object : Runnable {
            override fun run() {
                seconds += 1
                if (seconds > ChatFiles.MAX_VOICE_SECONDS) { stopRecording(); return }
                onTick(seconds)
                main.postDelayed(this, 1000)
            }
        }
        ticks = tick
        main.postDelayed(tick, 1000)
    }

    override fun stopRecording() {
        ticks?.let { main.removeCallbacks(it) }
        ticks = null
        val r = recorder ?: return
        val f = recording
        val done = onDone
        recorder = null; recording = null; onDone = null
        val ok = runCatching { r.stop() }.isSuccess
        runCatching { r.release() }
        if (f == null) return
        val bytes = if (ok) runCatching { f.readBytes() }.getOrNull() else null
        f.delete()
        if (bytes == null || bytes.isEmpty()) done?.invoke(null, "Nothing was recorded. Hold on a little longer before pressing Stop.")
        else done?.invoke(PickedFile("Voice message.m4a", "audio/mp4", bytes), "")
    }

    override fun play(bytes: ByteArray, contentType: String, onEnd: () -> Unit) {
        stopPlaying()
        val f = File.createTempFile("play", ".m4a", context.cacheDir)
        f.writeBytes(bytes)
        playFile = f
        val p = MediaPlayer()
        try {
            p.setDataSource(f.absolutePath)
            p.setOnCompletionListener { stopPlaying(); onEnd() }
            p.setOnErrorListener { _, _, _ -> stopPlaying(); onEnd(); true }
            p.prepare()
            p.start()
            player = p
        } catch (e: Exception) {
            runCatching { p.release() }
            f.delete(); playFile = null
            onEnd()
        }
    }

    override fun stopPlaying() {
        player?.let { runCatching { it.stop() }; runCatching { it.release() } }
        player = null
        playFile?.delete(); playFile = null
    }

    override fun view(name: String, contentType: String, bytes: ByteArray) {
        val dir = File(context.cacheDir, "opened").apply { mkdirs() }
        dir.listFiles()?.forEach { it.delete() }
        val f = File(dir, name.replace(Regex("[^A-Za-z0-9._ -]"), "_").ifBlank { "file" })
        f.writeBytes(bytes)
        val uri = FileProvider.getUriForFile(context, "${context.packageName}.files", f)
        val open = Intent(Intent.ACTION_VIEW).setDataAndType(uri, contentType).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
        runCatching { context.startActivity(open) }
    }
}
