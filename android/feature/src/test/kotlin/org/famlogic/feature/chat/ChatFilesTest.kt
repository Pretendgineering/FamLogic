package org.famlogic.feature.chat

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.ChatAttachment
import org.famlogic.core.chat.ChatFiles
import org.famlogic.core.chat.ChatModel
import org.famlogic.core.chat.PickedFile
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** A phone that records and plays nothing real: the test decides what the chooser and microphone give back. */
private class FakeDevice : ChatDevice {
    var chosen = listOf<PickedFile>()
    var micAllowed = true
    var tick: ((Int) -> Unit)? = null
    var finish: ((PickedFile?, String) -> Unit)? = null
    val played = mutableListOf<String>()
    var ended: (() -> Unit)? = null
    val viewed = mutableListOf<String>()
    override fun pickFiles(done: (List<PickedFile>) -> Unit) = done(chosen)
    override fun canRecord() = true
    override fun startRecording(onTick: (Int) -> Unit, onDone: (PickedFile?, String) -> Unit) {
        if (!micAllowed) onDone(null, "FamLogic needs the microphone to record. Allow it in the phone's settings for this app.")
        else { tick = onTick; finish = onDone }
    }
    override fun stopRecording() { finish?.invoke(PickedFile("Voice message.m4a", "audio/mp4", ByteArray(2048)), ""); finish = null }
    override fun play(bytes: ByteArray, contentType: String, onEnd: () -> Unit) { played += "$contentType ${bytes.size}"; ended = onEnd }
    override fun stopPlaying() { ended?.invoke(); ended = null }
    override fun view(name: String, contentType: String, bytes: ByteArray) { viewed += name }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h6000dp-xxhdpi")
class ChatFilesTest {
    @get:Rule val rule = createComposeRule()

    private fun show(b: FakeChat, d: FakeDevice?, admin: Boolean = false): ChatModel {
        val m = ChatModel({ b }, CoroutineScope(Dispatchers.Unconfined), clock = { Instant.parse("2026-12-23T10:10:00Z") })
        m.open("g1", "m1", admin, false)
        rule.setContent { FamTheme(UiPrefs()) { CompositionLocalProvider(LocalChatDevice provides d) { Column(Modifier.padding(16.dp)) { ChatCard(m) } } } }
        rule.waitForIdle()
        m.state.value.conversations.firstOrNull()?.let { m.openConversation(it.id) }
        rule.waitForIdle()
        return m
    }

    private fun more() { rule.onNodeWithContentDescription("More options").performClick(); rule.waitForIdle() }

    private fun file(n: String, t: String) = PickedFile(n, t, ByteArray(1500))

    @Test fun chosenFilesAreSentWithTheWordsAndOnlyPicturesPdfsAndVoiceAreKept() {
        val b = FakeChat(); val d = FakeDevice()
        d.chosen = listOf(file("dinner.jpg", "image/jpeg"), file("menu.pdf", "application/pdf"), file("run.exe", "application/octet-stream"))
        val m = show(b, d)
        more()
        rule.onNodeWithText(ChatFiles.EXPLAINER).assertExists()
        rule.onNodeWithText("Add pictures or PDFs").performClick(); rule.waitForIdle()
        assertEquals(listOf("dinner.jpg", "menu.pdf"), m.state.value.files.map { it.name })
        rule.onNodeWithText(ChatFiles.ONLY_THESE).assertExists()
        rule.onNodeWithText("Remove menu.pdf").performClick(); rule.waitForIdle()
        rule.onNodeWithText("Send").performClick(); rule.waitForIdle()
        assertEquals("files c1 [] [dinner.jpg]", b.log.last())
        assertTrue(m.state.value.files.isEmpty())
    }

    @Test fun nomoreThanFiveFilesAMessage() {
        val m = show(FakeChat(), FakeDevice())
        m.addFiles((1..8).map { file("p$it.png", "image/png") })
        assertEquals(5, m.state.value.files.size)
    }

    @Test fun aVoiceMessageIsRecordedHeardAgainAndSentOnItsOwn() {
        val b = FakeChat(); val d = FakeDevice()
        val m = show(b, d)
        more()
        rule.onNodeWithText(ChatFiles.VOICE).assertExists()
        rule.onNodeWithText("Record a voice message").performClick(); rule.waitForIdle()
        assertEquals(1, m.state.value.recording)
        d.tick?.invoke(7); rule.waitForIdle()
        rule.onNodeWithText("Recording 0:07").assertExists()
        rule.onNodeWithText("Stop").performClick(); rule.waitForIdle()
        assertEquals(0, m.state.value.recording)
        assertTrue(m.state.value.files.single().isVoice)
        rule.onNodeWithText("Listen to your recording").performClick(); rule.waitForIdle()
        assertEquals(listOf("audio/mp4 2048"), d.played)
        rule.onNodeWithText("Stop playing").performClick(); rule.waitForIdle()
        rule.onNodeWithText("Send").performClick(); rule.waitForIdle()
        assertEquals("files c1 [] [Voice message.m4a]", b.log.last())
    }

    @Test fun aRecordingCanBeDiscardedAndAMissingMicrophoneIsSaidInWords() {
        val d = FakeDevice()
        val m = show(FakeChat(), d)
        m.setVoice(file("v.m4a", "audio/mp4")); rule.waitForIdle()
        rule.onNodeWithText("Discard recording").performClick(); rule.waitForIdle()
        assertTrue(m.state.value.files.isEmpty())
        d.micAllowed = false
        more(); rule.onNodeWithText("Record a voice message").performClick(); rule.waitForIdle()
        rule.onNodeWithText("FamLogic needs the microphone to record. Allow it in the phone's settings for this app.").assertExists()
        assertEquals(0, m.state.value.recording)
    }

    @Test fun filesOnAMessageAreOnlyReadWhenOpenedAndAVoiceMessageIsPlayed() {
        val b = FakeChat(); val d = FakeDevice()
        b.messages = listOf(
            b.messages.first().copy(attachments = listOf(ChatAttachment("f1", "menu.pdf", "application/pdf", 1500), ChatAttachment("f2", "Voice message.m4a", "audio/mp4", 2048))),
        )
        b.attachments = mapOf("f1" to ByteArray(1500), "f2" to ByteArray(2048))
        show(b, d)
        assertFalse(b.log.any { it.startsWith("open") })
        rule.onNodeWithText("Open menu.pdf (1 KB)").performClick(); rule.waitForIdle()
        assertEquals(listOf("menu.pdf"), d.viewed)
        rule.onNodeWithText("Play voice message from Birch Cedar (2 KB)").performClick(); rule.waitForIdle()
        assertEquals(listOf("audio/mp4 2048"), d.played)
    }

    @Test fun aFileThatCannotBeOpenedSaysSo() {
        val b = FakeChat()
        b.messages = listOf(b.messages.first().copy(attachments = listOf(ChatAttachment("f1", "menu.pdf", "application/pdf", 1500))))
        show(b, FakeDevice())
        rule.onNodeWithText("Open menu.pdf (1 KB)").performClick(); rule.waitForIdle()
        rule.onNodeWithText("Could not open the file.").assertExists()
    }

    @Test fun withoutAPhoneForItTheScreenOnlyShowsWords() {
        show(FakeChat(), null)
        more()
        assertTrue(runCatching { rule.onNodeWithText("Add pictures or PDFs").assertExists() }.isFailure)
    }

    @Test fun aGroupAdminChoosesWhichKindsOfFileEachPersonMaySend() {
        val b = FakeChat()
        val m = show(b, FakeDevice(), admin = true)
        m.showPage(org.famlogic.core.chat.ChatPage.Settings); rule.waitForIdle()
        rule.onNodeWithText(ChatFiles.KINDS).assertExists()
        rule.onNodeWithContentDescription("Voice messages for Birch Cedar").performClick(); rule.waitForIdle()
        assertEquals("kinds m2 true true false", b.log.last())
    }
}
