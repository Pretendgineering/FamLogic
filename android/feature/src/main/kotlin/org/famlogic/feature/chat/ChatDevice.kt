package org.famlogic.feature.chat

import androidx.compose.runtime.staticCompositionLocalOf
import org.famlogic.core.chat.PickedFile

/** What this phone does for Chat that a screen cannot do alone: choosing files, the microphone and playing sound. The app supplies it. */
interface ChatDevice {
    /** Shows the system file chooser for pictures and PDFs, then calls [done] with what was chosen (nothing if cancelled). */
    fun pickFiles(done: (List<PickedFile>) -> Unit)

    fun canRecord(): Boolean

    /**
     * Asks for the microphone if needed, then records. [onTick] is called each second with the seconds so far, and the recording stops by itself
     * at five minutes. [onDone] gets the file, or null with the words to show when the microphone could not be used.
     */
    fun startRecording(onTick: (Int) -> Unit, onDone: (PickedFile?, String) -> Unit)
    fun stopRecording()

    /** Plays a voice message; [onEnd] when it finishes or is stopped. */
    fun play(bytes: ByteArray, contentType: String, onEnd: () -> Unit)
    fun stopPlaying()

    /** Hands a file to another app to open, such as a PDF. */
    fun view(name: String, contentType: String, bytes: ByteArray)
}

/** Null where the device cannot do this (the web, or a test that does not care): Chat then shows words only, as before. */
val LocalChatDevice = staticCompositionLocalOf<ChatDevice?> { null }
