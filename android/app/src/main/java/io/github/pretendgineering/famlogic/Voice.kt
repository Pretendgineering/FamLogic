package io.github.pretendgineering.famlogic

import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaPlayer
import android.media.MediaRecorder
import android.os.Bundle
import android.speech.RecognitionListener
import android.speech.RecognizerIntent
import android.speech.SpeechRecognizer
import android.speech.tts.TextToSpeech
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.isActive
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import java.io.File
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.Locale

/**
 * Voice: talk to send a message, and hear messages read aloud.
 *
 * Two engines for each: the phone's own (Android's speech recognition and text to
 * speech) or the family's server (Whisper and Piper, built into the server image).
 * "Automatic" uses the phone's own on the Google edition when the phone has them
 * (usually Google's, which is quick and accurate), and the server everywhere else:
 * on the FOSS edition, and on any phone without working speech services. Anyone can
 * choose in Customize → Voice.
 */
object Voice {
    enum class Engine { Phone, Server }

    private fun google() = BuildConfig.FLAVOR == "google"

    fun phoneCanListen(context: Context) = SpeechRecognizer.isRecognitionAvailable(context)

    /** Which engine turns speech into text here, or null if neither can. */
    fun listener(context: Context, features: Set<String>): Engine? {
        val phone = phoneCanListen(context)
        val server = "voice-stt" in features
        return pick(Prefs(context).voiceEngine, phone, server)
    }

    /**
     * Which engine reads aloud here, or null if neither can. Automatic prefers the
     * family's server when it has a voice: its voices are warmer than most phones',
     * and it reads each person in their chosen male or female voice.
     */
    fun speaker(context: Context, features: Set<String>): Engine? {
        val phone = tts?.ready == true
        val server = "voice-tts" in features
        return when (Prefs(context).voiceEngine) {
            "phone" -> if (phone) Engine.Phone else if (server) Engine.Server else null
            else -> if (server) Engine.Server else if (phone) Engine.Phone else null
        }
    }

    private fun pick(choice: String, phone: Boolean, server: Boolean): Engine? = when (choice) {
        "phone" -> if (phone) Engine.Phone else if (server) Engine.Server else null
        "server" -> if (server) Engine.Server else if (phone) Engine.Phone else null
        else -> when {
            google() && phone -> Engine.Phone
            server -> Engine.Server
            phone -> Engine.Phone
            else -> null
        }
    }

    // ---- reading aloud

    private class Tts(context: Context) {
        var ready = false
        val engine: TextToSpeech = TextToSpeech(context.applicationContext) { status ->
            if (status == TextToSpeech.SUCCESS) {
                val lang = engineLanguage()
                ready = lang >= TextToSpeech.LANG_AVAILABLE
            }
        }
        private fun engineLanguage(): Int {
            val want = Locale.getDefault()
            val ok = engine.isLanguageAvailable(want)
            if (ok >= TextToSpeech.LANG_AVAILABLE) engine.language = want
            return ok
        }
    }

    @Volatile private var tts: Tts? = null
    private var player: MediaPlayer? = null

    /** Starts the phone's text to speech early, so it's ready when needed. */
    fun warmUp(context: Context) {
        if (tts == null) tts = runCatching { Tts(context) }.getOrNull()
    }

    /**
     * Reads text aloud with the chosen engine, in [voice] ("female", "male" or ""
     * for the default) where the engine can. Emoji and the like are left out (see
     * [speakable]). Returns false if it couldn't (or there was nothing to say).
     */
    suspend fun speak(context: Context, prefs: Prefs, text: String, voice: String = ""): Boolean {
        warmUp(context)
        val say = speakable(text)
        if (say.isEmpty()) return false
        // Younger children hear it a little slower: unhurried, not sleepy.
        val slow = Access.younger
        return when (speaker(context, prefs.serverFeatures)) {
            Engine.Phone -> {
                tts?.engine?.setSpeechRate((if (slow) 0.8f else 0.9f) * (prefs.voiceSpeed.takeIf { it > 0f } ?: 1f))
                tts?.engine?.speak(say, TextToSpeech.QUEUE_FLUSH, null, "famlogic-${say.hashCode()}")
                true
            }
            Engine.Server -> try {
                val wav = Api(prefs.serverUrl, prefs.token).speak(say, voice, slow)
                val f = File(context.cacheDir, "say.wav").apply { writeBytes(wav) }
                withContext(Dispatchers.Main) { play { MediaPlayer().apply { setDataSource(f.path); prepare() } } }
                true
            } catch (_: Exception) {
                false
            }
            null -> false
        }
    }

    /** The server's voices: a tone, a gender and an accent, as "<accent>-<gender>-<tone>" (e.g. "gb-m-mature"). */
    val tones = listOf("calm" to "Calm", "young" to "Young", "mature" to "Mature", "warm" to "Warm")
    val genders = listOf("f" to "Female", "m" to "Male")
    val accents = listOf("us" to "American", "gb" to "British")

    /** Voices saved before the tone, gender and accent menus, as the server reads them. */
    private val aliases = mapOf(
        "female" to "us-f-warm", "male" to "us-m-warm",
        "bright-female" to "us-f-young", "bright-male" to "us-m-young",
        "mature-female" to "us-f-mature", "mature-male" to "us-m-mature",
        "butler" to "gb-m-mature",
    )

    /** A saved voice as "<accent>-<gender>-<tone>", or "" if it isn't one. */
    fun canon(id: String): String {
        val v = aliases[id] ?: id
        val parts = v.split("-")
        return if (parts.size == 3 && accents.any { it.first == parts[0] } && genders.any { it.first == parts[1] } && tones.any { it.first == parts[2] }) v else ""
    }

    /** "Calm, female, British"; null for no voice of its own. */
    fun name(id: String): String? = canon(id).takeIf { it.isNotEmpty() }?.split("-")?.let { (a, g, t) ->
        "${tones.first { it.first == t }.second}, ${genders.first { it.first == g }.second.lowercase()}, ${accents.first { it.first == a }.second}"
    }

    /** Plays the server's short recording of a voice. False if it couldn't. */
    suspend fun sample(context: Context, prefs: Prefs, voice: String, speed: Float = 0f): Boolean = try {
        val wav = Api(prefs.serverUrl, prefs.token).voiceSample(voice.ifEmpty { "us-f-warm" }, speed)
        val f = File(context.cacheDir, "sample.wav").apply { writeBytes(wav) }
        withContext(Dispatchers.Main) { play { MediaPlayer().apply { setDataSource(f.path); prepare() } } }
        true
    } catch (_: Exception) {
        false
    }

    /** "Oops, try again!" (a recording in the app, so it works even offline). */
    fun oops(context: Context) = play { MediaPlayer.create(context, R.raw.oops) }

    /** "Sent!" after a younger child's message goes, in the same friendly voice. */
    fun sent(context: Context) = play { MediaPlayer.create(context, R.raw.sent) }

    /** Whether a message has words worth reading aloud (not just emoji or a photo). */
    fun hasWords(text: String) = speakable(text).isNotEmpty()

    /**
     * A message made good to listen to (the same rules as the server's): no emoji
     * (they'd be read out by name), "hellooooo" said as "hello", "!!!" as "!",
     * links as "a link", keyboard mashes left out. "" if nothing is left.
     */
    fun speakable(text: String): String {
        var t = text.replace(Regex("""https?://\S+|www\.\S+"""), " a link ")
        t = buildString {
            var i = 0
            while (i < t.length) {
                val cp = t.codePointAt(i)
                append(if (isEmoji(cp)) " " else String(Character.toChars(cp)))
                i += Character.charCount(cp)
            }
        }
        t = t.replace(Regex("""(?i)\b(?:ha){3,}h?\b|\b(?:he){3,}\b|\blo+l\b"""), "ha ha")
        t = t.replace(Regex("""(\p{L})\1{2,}"""), "$1")
        t = t.replace(Regex("""([!?.,])[!?.,]+"""), "$1")
        t = t.split(Regex("""\s+""")).filter { w ->
            val letters = w.trim { !it.isLetterOrDigit() }
            !(letters.length > 18 || (letters.length > 6 && letters.none { it.lowercaseChar() in "aeiouy" }))
        }.joinToString(" ").trim()
        return if (t.any { it.isLetterOrDigit() }) t else ""
    }

    private fun isEmoji(cp: Int): Boolean = cp == 0x200D || cp == 0xFE0F || cp == 0xFE0E || cp == 0x20E3 ||
        cp in 0x1F000..0x1FAFF || cp in 0x2600..0x27BF || cp in 0x2300..0x23FF || cp in 0x2B00..0x2BFF ||
        cp in 0xE0020..0xE007F || Character.getType(cp) == Character.OTHER_SYMBOL.toInt()

    private fun play(make: () -> MediaPlayer?) {
        player?.release()
        player = make()?.apply {
            setOnCompletionListener { it.release(); if (player === it) player = null }
            start()
        }
    }

    /** True while something is being read aloud on this device. */
    fun busy(): Boolean = runCatching { player?.isPlaying == true }.getOrDefault(false) || tts?.engine?.isSpeaking == true

    fun stop() {
        tts?.engine?.stop()
        player?.release()
        player = null
    }

    // ---- listening

    /** One push-to-talk: start when the button goes down, finish when it comes up. */
    interface Take {
        /** The words heard ("" if nothing was understood). Throws if something went wrong. */
        suspend fun finish(): String
        fun cancel()
    }

    fun start(context: Context, prefs: Prefs): Take? = when (listener(context, prefs.serverFeatures)) {
        Engine.Phone -> PhoneTake(context)
        Engine.Server -> ServerTake(prefs).takeIf { it.started }
        null -> null
    }

    /** Android's own recognizer: it listens while held. */
    private class PhoneTake(context: Context) : Take {
        private val result = CompletableDeferred<String>()
        private val recognizer = SpeechRecognizer.createSpeechRecognizer(context).apply {
            setRecognitionListener(object : RecognitionListener {
                override fun onResults(results: Bundle) {
                    result.complete(results.getStringArrayList(SpeechRecognizer.RESULTS_RECOGNITION)?.firstOrNull().orEmpty())
                }
                override fun onError(error: Int) {
                    // No speech or nothing matched: "" (so the child hears "Oops, try again!").
                    result.complete("")
                }
                override fun onReadyForSpeech(params: Bundle?) {}
                override fun onBeginningOfSpeech() {}
                override fun onRmsChanged(rmsdB: Float) {}
                override fun onBufferReceived(buffer: ByteArray?) {}
                override fun onEndOfSpeech() {}
                override fun onPartialResults(partialResults: Bundle?) {}
                override fun onEvent(eventType: Int, params: Bundle?) {}
            })
            startListening(Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH).apply {
                putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
                putExtra(RecognizerIntent.EXTRA_LANGUAGE, Locale.getDefault().toLanguageTag())
                putExtra(RecognizerIntent.EXTRA_MAX_RESULTS, 1)
                // Children pause mid-sentence: wait a little longer before deciding they've finished.
                putExtra(RecognizerIntent.EXTRA_SPEECH_INPUT_COMPLETE_SILENCE_LENGTH_MILLIS, 2500L)
                putExtra(RecognizerIntent.EXTRA_SPEECH_INPUT_POSSIBLY_COMPLETE_SILENCE_LENGTH_MILLIS, 2500L)
            })
        }

        override suspend fun finish(): String {
            recognizer.stopListening()
            return try {
                kotlinx.coroutines.withTimeout(15_000) { result.await() }
            } finally {
                recognizer.destroy()
            }
        }

        override fun cancel() {
            recognizer.cancel()
            recognizer.destroy()
        }
    }

    /** Records 16 kHz mono audio while held, then the family's server turns it into text. */
    private class ServerTake(private val prefs: Prefs) : Take {
        private val rate = 16_000
        private val pcm = ByteArrayOutputStream()
        @Volatile private var running = true
        private var recorder: AudioRecord? = null
        private var thread: Thread? = null
        var started = false

        init {
            start()
        }

        @SuppressLint("MissingPermission") // the button asks for the microphone first
        private fun start() {
            val min = AudioRecord.getMinBufferSize(rate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT)
            if (min <= 0) return
            val r = runCatching {
                AudioRecord(MediaRecorder.AudioSource.VOICE_RECOGNITION, rate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, min * 4)
            }.getOrNull() ?: return
            if (r.state != AudioRecord.STATE_INITIALIZED) { r.release(); return }
            recorder = r
            r.startRecording()
            started = true
            thread = Thread {
                val buf = ByteArray(min)
                while (running && pcm.size() < MAX_BYTES) {
                    val n = r.read(buf, 0, buf.size)
                    if (n > 0) synchronized(pcm) { pcm.write(buf, 0, n) }
                }
            }.apply { start() }
        }

        private fun stopRecording(): ByteArray {
            running = false
            thread?.join(1_000)
            recorder?.run { runCatching { stop() }; release() }
            recorder = null
            return synchronized(pcm) { pcm.toByteArray() }
        }

        override suspend fun finish(): String {
            val audio = withContext(Dispatchers.IO) { stopRecording() }
            if (audio.size < rate * 2 / 3) return "" // under a third of a second: nothing said
            return Api(prefs.serverUrl, prefs.token).transcribe(wav(audio, rate))
        }

        override fun cancel() {
            stopRecording()
        }

        companion object {
            const val MAX_BYTES = 16_000 * 2 * 55 // 55 seconds
        }
    }

    /**
     * One turn of a call with Steward: listens until someone speaks and then pauses, and
     * returns what they said ("" for nothing, or when [stop] turns true). Nothing to hold.
     */
    suspend fun hear(context: Context, prefs: Prefs, stop: () -> Boolean): String = when (listener(context, prefs.serverFeatures)) {
        Engine.Phone -> phoneHear(context, stop)
        Engine.Server -> serverHear(prefs, stop)
        null -> throw IllegalStateException("Speech isn't available on this device")
    }

    /** Android's recognizer ends by itself when the speaker pauses. */
    private suspend fun phoneHear(context: Context, stop: () -> Boolean): String = withContext(Dispatchers.Main) {
        val result = CompletableDeferred<String>()
        val recognizer = SpeechRecognizer.createSpeechRecognizer(context)
        try {
            recognizer.setRecognitionListener(object : RecognitionListener {
                override fun onResults(results: Bundle) { result.complete(results.getStringArrayList(SpeechRecognizer.RESULTS_RECOGNITION)?.firstOrNull().orEmpty()) }
                override fun onError(error: Int) { result.complete("") }
                override fun onReadyForSpeech(params: Bundle?) {}
                override fun onBeginningOfSpeech() {}
                override fun onRmsChanged(rmsdB: Float) {}
                override fun onBufferReceived(buffer: ByteArray?) {}
                override fun onEndOfSpeech() {}
                override fun onPartialResults(partialResults: Bundle?) {}
                override fun onEvent(eventType: Int, params: Bundle?) {}
            })
            recognizer.startListening(Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH).apply {
                putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
                putExtra(RecognizerIntent.EXTRA_LANGUAGE, Locale.getDefault().toLanguageTag())
                putExtra(RecognizerIntent.EXTRA_MAX_RESULTS, 1)
            })
            while (!result.isCompleted) {
                if (stop()) { recognizer.cancel(); return@withContext "" }
                kotlinx.coroutines.delay(100)
            }
            result.await()
        } finally {
            recognizer.destroy()
        }
    }

    /** Records until a pause after speech (by loudness), then the family's server turns it into text. */
    @SuppressLint("MissingPermission") // the call asks for the microphone first
    private suspend fun serverHear(prefs: Prefs, stop: () -> Boolean): String {
        val rate = 16_000
        val audio = withContext(Dispatchers.IO) {
            val min = AudioRecord.getMinBufferSize(rate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT)
            if (min <= 0) throw IllegalStateException("Couldn't use the microphone")
            val r = AudioRecord(MediaRecorder.AudioSource.VOICE_RECOGNITION, rate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, min * 4)
            if (r.state != AudioRecord.STATE_INITIALIZED) { r.release(); throw IllegalStateException("Couldn't use the microphone") }
            try {
                r.startRecording()
                val pause = Pause(rate)
                val buf = ShortArray(rate / 10)
                while (kotlin.coroutines.coroutineContext.isActive && !stop()) {
                    val n = r.read(buf, 0, buf.size)
                    if (n > 0 && pause.add(buf, n)) break
                }
                if (stop()) null else pause.speech()
            } finally {
                runCatching { r.stop() }
                r.release()
            }
        } ?: return ""
        return Api(prefs.serverUrl, prefs.token).transcribe(wav(audio, rate))
    }

    /**
     * Finds one thing said in 16 kHz audio: it starts at the first loud moment (with a tenth of a
     * second from before it) and ends at the first [quietSecs] pause after it, or after [longestSecs].
     */
    class Pause(private val rate: Int, private val loud: Double = 0.02, private val quietSecs: Double = 0.9, private val longestSecs: Int = 30) {
        private val pcm = ByteArrayOutputStream()
        private var pre: ByteArray? = null
        private var talking = false
        private var quiet = 0
        private var heard = 0

        /** Adds [n] samples; true once what was said has ended. */
        fun add(samples: ShortArray, n: Int): Boolean {
            var sum = 0.0
            val bytes = ByteBuffer.allocate(n * 2).order(ByteOrder.LITTLE_ENDIAN)
            for (i in 0 until n) { val x = samples[i]; sum += x.toDouble() * x; bytes.putShort(x) }
            val isLoud = kotlin.math.sqrt(sum / n) / 32768.0 > loud
            if (!talking) {
                if (!isLoud) { pre = bytes.array(); return false }
                talking = true
                pre?.let { pcm.write(it) }
            }
            pcm.write(bytes.array())
            if (isLoud) { quiet = 0; heard += n } else quiet += n
            return quiet > rate * quietSecs || pcm.size() > rate * 2 * longestSecs
        }

        /** What was said, or null for nothing (under a quarter of a second of speech). */
        fun speech(): ByteArray? = if (heard < rate / 4) null else pcm.toByteArray()
    }

    /** 16-bit mono PCM → a WAV file. */
    fun wav(pcm: ByteArray, rate: Int): ByteArray {
        val h = ByteBuffer.allocate(44).order(ByteOrder.LITTLE_ENDIAN)
        h.put("RIFF".toByteArray()).putInt(36 + pcm.size).put("WAVE".toByteArray())
        h.put("fmt ".toByteArray()).putInt(16).putShort(1).putShort(1).putInt(rate).putInt(rate * 2).putShort(2).putShort(16)
        h.put("data".toByteArray()).putInt(pcm.size)
        return h.array() + pcm
    }
}
