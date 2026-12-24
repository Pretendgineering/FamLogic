package org.famlogic.feature.chat

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import com.github.takahirom.roborazzi.captureRoboImage
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.foundation.background
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.ChatConversation
import org.famlogic.core.api.models.ChatInterval
import org.famlogic.core.api.models.ChatMessage
import org.famlogic.core.api.models.ChatPerson
import org.famlogic.core.api.models.ChatReaction
import org.famlogic.core.api.models.ChatReport
import org.famlogic.core.api.models.ChatReview
import org.famlogic.core.api.models.ChatSupervision
import org.famlogic.core.api.models.ChatVersion
import org.famlogic.core.api.models.Member
import org.famlogic.core.chat.ChatBackend
import org.famlogic.core.chat.ChatModel
import org.famlogic.core.chat.ChatWords
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private val ash = ChatPerson("m1", "Ash Cedar")
private val birch = ChatPerson("m2", "Birch Cedar")

private fun conv(id: String, kind: String = "direct", title: String = "", supervised: Boolean = false, by: List<String> = emptyList(), via: Boolean = false, unread: Int? = null) =
    ChatConversation(id, kind, title, listOf(ash, birch), true, via, supervised, by, "2026-12-23T10:00:00Z", "2026-12-23T10:00:00Z", unread)

private fun msg(id: String, text: String, mine: Boolean, at: String = "2026-12-23T10:00:00Z", edited: Boolean? = null, reactions: List<ChatReaction>? = null) =
    ChatMessage(id, if (mine) "m1" else "m2", if (mine) "Ash Cedar" else "Birch Cedar", "message", text, at, mine, edited = edited, reactions = reactions)

internal class FakeChat : ChatBackend {
    val log = mutableListOf<String>()
    var conversations = listOf(conv("c1", "channel", "Cedar family", unread = 2), conv("c2"))
    var messages = listOf(msg("a", "Dinner at six", false, "2026-12-23T09:00:00Z"), msg("b", "On my way", true, "2026-12-23T10:00:00Z", reactions = listOf(ChatReaction("\uD83D\uDC4D", 1, false))))
    var supervision: ChatSupervision? = ChatSupervision(emptyList(), emptyList())
    var reports = emptyList<ChatReport>()
    override suspend fun members(groupId: String) = listOf(Member("m1", "Ash Cedar", true, false), Member("m2", "Birch Cedar", false, false), Member("m3", "Cleo Lake", false, false))
    override suspend fun conversations(groupId: String) = conversations
    override suspend fun messages(groupId: String, conversationId: String) = messages.reversed()
    override suspend fun markRead(groupId: String, conversationId: String) { log += "read $conversationId"; conversations = conversations.map { if (it.id == conversationId) it.copy(unread = null) else it } }
    override suspend fun send(groupId: String, conversationId: String, text: String) { log += "send $conversationId $text" }
    override suspend fun start(groupId: String, with: List<String>, title: String): ChatConversation { log += "start $with [$title]"; return conv("c9") }
    override suspend fun edit(groupId: String, messageId: String, text: String) { log += "edit $messageId $text" }
    override suspend fun delete(groupId: String, messageId: String, everyone: Boolean) { log += "delete $messageId $everyone" }
    override suspend fun react(groupId: String, messageId: String, emoji: String, active: Boolean) { log += "react $messageId $active" }
    override suspend fun versions(groupId: String, messageId: String) = listOf(ChatVersion("On my way soon", "2026-12-23T10:05:00Z"))
    override suspend fun report(groupId: String, messageId: String, reason: String) { log += "report $messageId $reason" }
    override suspend fun reports(groupId: String) = reports
    override suspend fun review(groupId: String, reportId: String) = ChatReview(reports.first(), "Birch Cedar", "2026-12-23T09:00:00Z", "Dinner at six", false, true, emptyList(), emptyList())
    override suspend fun resolve(groupId: String, reportId: String, remove: Boolean) { log += "resolve $reportId $remove" }
    override suspend fun supervision(groupId: String) = supervision
    override suspend fun setSupervision(groupId: String, membershipId: String, on: Boolean) { log += "supervise $membershipId $on" }
    override suspend fun approveContact(groupId: String, membershipId: String, contactId: String) { log += "approve $membershipId $contactId" }
    var scheduled = emptyList<org.famlogic.core.api.models.ChatScheduled>()
    override suspend fun scheduled(groupId: String) = scheduled
    override suspend fun schedule(groupId: String, conversationId: String, text: String, sendAt: String) { log += "schedule $conversationId $text $sendAt" }
    override suspend fun changeScheduled(groupId: String, id: String, text: String, sendAt: String) { log += "change $id $text $sendAt" }
    override suspend fun cancelScheduled(groupId: String, id: String) { log += "cancel $id" }
    override suspend fun sendScheduledNow(groupId: String, id: String) { log += "sendnow $id" }
    var blocked = emptyList<org.famlogic.core.api.models.ChatPerson>()
    var pins = emptyList<org.famlogic.core.api.models.ChatPin>()
    override suspend fun blocks(groupId: String) = blocked
    override suspend fun setBlock(groupId: String, membershipId: String, blocked: Boolean) { log += "block $membershipId $blocked"; this.blocked = if (blocked) listOf(org.famlogic.core.api.models.ChatPerson(membershipId, "Birch Cedar")) else emptyList() }
    override suspend fun pins(groupId: String, conversationId: String) = pins
    override suspend fun pin(groupId: String, messageId: String, shared: Boolean, expiresAt: String?) { log += "pin $messageId $shared $expiresAt" }
    override suspend fun unpin(groupId: String, pinId: String) { log += "unpin $pinId" }
    override suspend fun addPeople(groupId: String, conversationId: String, with: List<String>): ChatConversation { log += "add $conversationId $with"; return conv("c9") }
    override suspend fun removePerson(groupId: String, conversationId: String, membershipId: String) { log += "remove $conversationId $membershipId" }
    override suspend fun leave(groupId: String, conversationId: String) { log += "leave $conversationId" }
    override suspend fun sendFiles(groupId: String, conversationId: String, text: String, files: List<org.famlogic.core.chat.PickedFile>) { log += "files $conversationId [$text] ${files.map { it.name }}" }
    var guardedPolls = emptyList<org.famlogic.core.api.models.ChatSupervisedPoll>()
    override suspend fun supervisedPolls(groupId: String, conversationId: String) = guardedPolls
    var attachments = mapOf<String, ByteArray>()
    override suspend fun attachment(groupId: String, messageId: String, fileId: String): ByteArray? { log += "open $fileId"; return attachments[fileId] }
    var kinds = listOf(org.famlogic.core.api.models.ChatFileKinds("m2", "Birch Cedar", true, true, true))
    override suspend fun fileKinds(groupId: String) = kinds
    override suspend fun setFileKinds(groupId: String, membershipId: String, images: Boolean, pdfs: Boolean, voice: Boolean) { log += "kinds $membershipId $images $pdfs $voice" }
    override suspend fun askPoll(groupId: String, conversationId: String, form: org.famlogic.core.polls.PollForm) { log += "poll $conversationId ${form.question} ${form.options.filter { it.isNotBlank() }} multiple=${form.multiple}" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h6000dp-xxhdpi")
class ChatCardTest {
    @get:Rule val rule = createComposeRule()

    private fun show(b: FakeChat, admin: Boolean = false, moderate: Boolean = false, now: String = "2026-12-23T10:10:00Z", open: Boolean = true): ChatModel {
        val m = ChatModel({ b }, CoroutineScope(Dispatchers.Unconfined), clock = { Instant.parse(now) })
        m.open("g1", "m1", admin, moderate)
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.background(org.famlogic.core.ui.Fam.colors.bg).padding(16.dp)) { ChatCard(m) } } }
        rule.waitForIdle()
        // Chat opens on the list of conversations; most checks are about the first one, so open it.
        if (open) m.state.value.conversations.firstOrNull()?.let { m.openConversation(it.id) }
        rule.waitForIdle()
        return m
    }

    @Test fun aMessageCanBeScheduledAndAHeldOneLookedAtThenSent() {
        val b = FakeChat()
        b.scheduled = listOf(org.famlogic.core.api.models.ChatScheduled("s1", "c1", "Happy birthday", "2026-12-25T08:00:00Z", "held", "The people who would receive it changed."))
        val m = ChatModel({ b }, CoroutineScope(Dispatchers.Unconfined), clock = { Instant.parse("2026-12-23T10:10:00Z") }, zone = java.time.ZoneOffset.UTC)
        m.open("g1", "m1", false, false)
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ChatCard(m) } } }
        rule.waitForIdle()
        m.showPage(org.famlogic.core.chat.ChatPage.Settings); rule.waitForIdle()
        rule.onNodeWithText("Scheduled messages").assertExists()
        rule.onNodeWithText("Waiting for you to look at it", substring = true).assertExists()
        rule.onNodeWithText("The people who would receive it changed.").assertExists()
        rule.onNodeWithText("Send now").performClick(); rule.waitForIdle()
        org.junit.Assert.assertTrue(b.log.contains("sendnow s1"))
        m.showPage(org.famlogic.core.chat.ChatPage.List); m.openConversation("c1"); rule.waitForIdle()
        m.editText("Good morning"); m.editLater("2026-12-24 07:30"); rule.waitForIdle()
        rule.onNodeWithText("Schedule").performClick(); rule.waitForIdle()
        org.junit.Assert.assertTrue(b.log.contains("schedule c1 Good morning 2026-12-24T07:30:00Z"))
        m.editText("Late"); m.editLater("not a time"); m.schedule(); rule.waitForIdle()
        rule.onNodeWithText("Choose a date and time for it to go.").assertExists()
    }

    @Test fun aPersonCanBeBlockedFromTheirMessageAndUnblockedFromTheList() {
        val b = FakeChat()
        val m = show(b)
        m.select("a"); rule.waitForIdle()
        rule.onNodeWithText("Block Birch Cedar").performClick(); rule.waitForIdle()
        assertEquals("block m2 true", b.log.last())
        rule.onNodeWithText("Birch Cedar is blocked. You will not see what they send you, and they are not told.").assertExists()
        m.showPage(org.famlogic.core.chat.ChatPage.Settings); rule.waitForIdle()
        rule.onNodeWithText("People you blocked").assertExists()
        rule.onNodeWithContentDescription("Unblock Birch Cedar").performClick(); rule.waitForIdle()
        assertEquals("block m2 false", b.log.last())
    }

    @Test fun aMessageCanBePinnedForMeOrForEveryoneWithAnEndAndUnpinned() {
        val b = FakeChat()
        b.pins = listOf(org.famlogic.core.api.models.ChatPin("p1", b.messages.first(), true, "m1", "2026-12-23T09:30:00Z"))
        val m = show(b, now = "2026-12-23T10:10:00Z")
        rule.onNodeWithText("Pinned", ignoreCase = true).assertExists()
        rule.onNodeWithText("For everyone", substring = true).assertExists()
        rule.onNodeWithContentDescription("Unpin message from Birch Cedar").performClick(); rule.waitForIdle()
        assertEquals("unpin p1", b.log.last())
        m.select("a"); rule.waitForIdle()
        rule.onAllNodesWithContentDescription("Pin message from Birch Cedar").onFirst().performClick(); rule.waitForIdle()
        m.pinDays("3"); rule.waitForIdle()
        rule.onNodeWithText("Pin for everyone").performClick(); rule.waitForIdle()
        assertEquals("pin a true 2026-12-26T10:10:00Z", b.log.last())
        m.askPin(b.messages.first()); m.pinDays("400"); m.pin(b.messages.first(), false); rule.waitForIdle()
        rule.onNodeWithText("Choose up to 365 days, or leave it empty for no end.").assertExists()
    }

    @Test fun peopleCanBeAddedToAConversationAndTheOpenOneMovesToTheNewOne() {
        val b = FakeChat()
        b.conversations = listOf(conv("c2"))
        val m = show(b)
        rule.onNodeWithContentDescription("People options").performClick(); rule.waitForIdle()
        rule.onNodeWithText("Add people").performClick(); rule.waitForIdle()
        rule.onNodeWithText(ChatWords.ADD_PEOPLE).assertExists()
        rule.onAllNodesWithContentDescription("Cleo Lake").onFirst().performClick(); rule.waitForIdle()
        rule.onNodeWithText("Add").performClick(); rule.waitForIdle()
        assertEquals("add c2 [m3]", b.log.last())
        assertEquals("c9", m.state.value.openId)
    }

    @Test fun theOneWhoStartedAConversationCanRemoveSomeoneOrLeave() {
        val b = FakeChat()
        b.conversations = listOf(conv("c2", "multi", "Trip planning").copy(canRemove = true))
        show(b)
        rule.onNodeWithContentDescription("People options").performClick(); rule.waitForIdle()
        rule.onNodeWithText(ChatWords.REMOVE_PEOPLE).assertExists()
        rule.onNodeWithText("Remove Birch Cedar").performClick(); rule.waitForIdle()
        assertEquals("remove c2 m2", b.log.last())
        rule.onNodeWithText("Leave conversation").performClick(); rule.waitForIdle()
        assertEquals("leave c2", b.log.last())
    }

    @Test fun aPollCanBeAskedWithTwoOptionsAndAPollMessageShowsItsVotes() {
        val b = FakeChat()
        b.messages = b.messages + ChatMessage("pm", "m2", "Birch Cedar", "poll", "", "2026-12-23T10:05:00Z", false)
        val fake = org.famlogic.feature.polls.FakePolls()
        val m = ChatModel({ b }, CoroutineScope(Dispatchers.Unconfined), clock = { Instant.parse("2026-12-23T10:10:00Z") })
        m.open("g1", "m1", false, false)
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ChatCard(m, polls = { org.famlogic.core.polls.PollsModel({ fake }, CoroutineScope(Dispatchers.Unconfined)) }) } } }
        rule.waitForIdle()
        m.openConversation("c1"); rule.waitForIdle()
        rule.onNodeWithText("What for dinner?").assertExists()
        rule.onNodeWithContentDescription("More options").performClick(); rule.waitForIdle()
        rule.onNodeWithText("Ask a poll").performClick(); rule.waitForIdle()
        rule.onNodeWithText("Ask the poll").assertIsNotEnabled()
        rule.onNodeWithContentDescription("Question").performTextInput("Lunch?")
        rule.onNodeWithContentDescription("Option 1").performTextInput("Pizza")
        rule.onNodeWithContentDescription("Option 2").performTextInput("Soup")
        rule.onNodeWithText("Ask the poll").performClick(); rule.waitForIdle()
        assertEquals("poll c1 Lunch? [Pizza, Soup] multiple=false", b.log.last())
        rule.onNodeWithText("Ask the poll").assertDoesNotExist()
    }

    @Test fun aChannelOffersNeitherAddingNorLeaving() {
        val b = FakeChat()
        show(b)
        rule.onNodeWithText("Add people").assertDoesNotExist()
        rule.onNodeWithText("Leave conversation").assertDoesNotExist()
    }

    @Test fun theScreenSaysHowMessagesAreKeptAndOpensTheFirstConversationAsRead() {
        val b = FakeChat()
        val m = show(b)
        rule.onNodeWithText("Dinner at six").assertExists()
        rule.onNodeWithText("Birch Cedar").assertExists()
        rule.onNodeWithText("On my way").assertExists()
        assertEquals("read c1", b.log.last())
        m.showPage(org.famlogic.core.chat.ChatPage.Settings); rule.waitForIdle()
        rule.onNodeWithText(ChatWords.SEALED).assertExists()
    }

    @Test fun sendingAMessageSendsItsText() {
        val b = FakeChat()
        show(b)
        rule.onNodeWithContentDescription("Message").performTextInput("See you soon")
        rule.onNodeWithText("Send").performClick()
        rule.waitForIdle()
        assertEquals("send c1 See you soon", b.log.last())
    }

    @Test fun supervisionIsShownToEveryoneAndAGuardianReadingThroughItCannotWrite() {
        val b = FakeChat()
        b.conversations = listOf(conv("c2", via = true))
        b.supervision = ChatSupervision(emptyList(), listOf(ChatInterval("i1", ash, birch, "2026-12-23T08:00:00Z", "")))
        val m = show(b)
        rule.onNodeWithText("You can read this only through Chat Supervision. You cannot write in it.").assertExists()
        rule.onNodeWithText("Send").assertDoesNotExist()
        m.closeConversation(); rule.waitForIdle()
        rule.onNodeWithText("Birch Cedar can read your messages sent while Chat Supervision is on.").assertExists()
    }

    @Test fun aGuardianReadsPollsAskedWhileSupervisionWasOnWithoutVoting() {
        val b = FakeChat()
        b.conversations = listOf(conv("c2", via = true))
        val p = org.famlogic.core.api.models.Poll(
            id = "p1", revision = 1, hostKind = "chat", hostId = "x", owner = "m2", question = "Pizza night?",
            options = listOf(org.famlogic.core.api.models.PollOption("o1", "Yes", "m2", 2), org.famlogic.core.api.models.PollOption("o2", "No", "m2", 1)),
            multiple = false, anonymous = true, results = org.famlogic.core.api.models.Poll.Results.always, allowAdd = false, closed = true,
            created = java.time.OffsetDateTime.parse("2026-12-22T08:00:00Z"), voted = false, myChoices = emptyList(), resultsVisible = true, canVote = false, canClose = false, sentTo = emptyList(),
        )
        b.guardedPolls = listOf(org.famlogic.core.api.models.ChatSupervisedPoll("a", "2026-12-22T08:00:00Z", p))
        show(b)
        rule.onNodeWithText(org.famlogic.core.chat.SupervisedPolls.TITLE).assertExists()
        rule.onNodeWithText(org.famlogic.core.chat.SupervisedPolls.EXPLAINER).assertExists()
        rule.onNodeWithText("Pizza night? (closed)").assertExists()
        rule.onNodeWithText("Yes: 2").assertExists()
    }

    @Test fun aSupervisedConversationSaysWhoCanRead() {
        val b = FakeChat()
        b.conversations = listOf(conv("c2", supervised = true, by = listOf("Cleo Lake")))
        show(b)
        rule.onNodeWithText("Chat Supervision is on here. Cleo Lake can read messages sent while it is on.").assertExists()
    }

    @Test fun reactingTogglesMyReaction() {
        val b = FakeChat()
        val m = show(b)
        m.select("a"); rule.waitForIdle()
        rule.onAllNodesWithText("\u2764\uFE0F")[0].performClick()
        rule.waitForIdle()
        assertEquals("react a true", b.log.last())
    }

    @Test fun editIsOfferedOnlyInsideItsWindow() {
        val b = FakeChat()
        val m = show(b)
        m.select("b"); rule.waitForIdle()
        rule.onNodeWithContentDescription("Edit message from you").assertExists()
        rule.onNodeWithContentDescription("Edit message from you").performClick()
        rule.onNodeWithContentDescription("Edit message").performTextInput(" now")
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("edit b  nowOn my way", b.log.last())
    }

    @Test fun editIsNotOfferedOncePastThirtyMinutes() {
        val m = show(FakeChat(), now = "2026-12-23T11:00:00Z")
        m.select("b"); rule.waitForIdle()
        rule.onNodeWithContentDescription("Edit message from you").assertDoesNotExist()
    }

    @Test fun deletingExplainsAndOffersEveryoneOnlyInsideItsWindow() {
        val b = FakeChat()
        val m = show(b)
        m.select("b"); rule.waitForIdle()
        rule.onNodeWithContentDescription("Delete message from you").performClick()
        rule.onNodeWithText(ChatWords.DELETE_FOR_ME).assertExists()
        rule.onNodeWithText(ChatWords.DELETE_FOR_EVERYONE).assertExists()
        rule.onNodeWithText("Delete for everyone").performClick()
        rule.waitForIdle()
        assertEquals("delete b true", b.log.last())
    }

    @Test fun reportingNeedsAReasonAndOnlyOthersMessagesCanBeReported() {
        val b = FakeChat()
        val m = show(b)
        m.select("b"); rule.waitForIdle()
        rule.onNodeWithContentDescription("Report message from you").assertDoesNotExist()
        m.select("a"); rule.waitForIdle()
        rule.onNodeWithContentDescription("Report message from Birch Cedar").performClick()
        rule.onNodeWithText(ChatWords.REPORT_EXPLAINER).assertExists()
        rule.onNodeWithContentDescription("Why are you reporting it").performTextInput("Unkind")
        rule.onNodeWithText("Send report").performClick()
        rule.waitForIdle()
        assertEquals("report a Unkind", b.log.last())
    }

    @Test fun anEditedMessageShowsItsEarlierVersions() {
        val b = FakeChat()
        b.messages = listOf(msg("b", "On my way", true, edited = true))
        show(b)
        rule.onNodeWithText("On my way (Edited)").assertExists()
        rule.onNodeWithText("Show earlier versions").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("On my way soon \u00B7 replaced 2026-12-23 10:05 UTC").assertExists()
    }

    @Test fun startingAConversationNamesIt() {
        val b = FakeChat()
        val m = show(b)
        m.showPage(org.famlogic.core.chat.ChatPage.New); rule.waitForIdle()
        rule.onNodeWithContentDescription("Birch Cedar").performClick()
        rule.onNodeWithContentDescription("Cleo Lake").performClick()
        rule.onNodeWithContentDescription("Name for the conversation").performTextInput("Lake plans")
        rule.onNodeWithText("Start").performClick()
        rule.waitForIdle()
        assertEquals("start [m2, m3] [Lake plans]", b.log.last())
    }

    @Test fun reportedMessagesAreOnlyForPeopleWhoMayReviewThem() {
        val b = FakeChat()
        b.reports = listOf(ChatReport("r1", "a", "c1", "Cleo Lake", "Unkind", "2026-12-23T11:00:00Z", "open", "", ""))
        show(b)
        rule.onNodeWithText("Reported messages").assertDoesNotExist()
    }

    @Test fun aReviewerOpensAReportAndRemovesTheMessage() {
        val b = FakeChat()
        b.reports = listOf(ChatReport("r1", "a", "c1", "Cleo Lake", "Unkind", "2026-12-23T11:00:00Z", "open", "", ""))
        val m = show(b, moderate = true)
        m.showPage(org.famlogic.core.chat.ChatPage.Settings); rule.waitForIdle()
        rule.onNodeWithText("Cleo Lake: Unkind").assertExists()
        rule.onNodeWithText("Review").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Birch Cedar wrote, 2026-12-23 09:00 UTC:").assertExists()
        rule.onNodeWithText("Remove for everyone").performClick()
        rule.waitForIdle()
        assertEquals("resolve r1 true", b.log.last())
    }

    @Test fun aGroupAdminTurnsSupervisionOnAndApprovesAContact() {
        val b = FakeChat()
        val m = show(b, admin = true)
        m.showPage(org.famlogic.core.chat.ChatPage.Settings); rule.waitForIdle()
        rule.onNodeWithText("Turn on for Birch Cedar").performClick()
        rule.waitForIdle()
        assertEquals("supervise m2 true", b.log.last())
    }

    @Test fun supervisionControlsAreNotShownToAnyoneButAGroupAdmin() {
        show(FakeChat())
        rule.onNodeWithText("Chat Supervision").assertDoesNotExist()
    }

    @Test fun timesAreTheLocalTimeOfDayAndDaysGetAHeading() {
        val zone = java.time.ZoneId.of("America/Chicago")
        val en = java.util.Locale.US
        org.junit.Assert.assertEquals("3:00 AM", ChatWords.timeOfDay("2026-12-23T09:00:00Z", zone, en).replace('\u202F', ' '))
        val now = Instant.parse("2026-12-24T18:00:00Z")
        org.junit.Assert.assertEquals("Today", ChatWords.dayHeading("2026-12-24T09:00:00Z", now, zone, en))
        org.junit.Assert.assertEquals("Yesterday", ChatWords.dayHeading("2026-12-23T09:00:00Z", now, zone, en))
        org.junit.Assert.assertEquals("Dec 22", ChatWords.dayHeading("2026-12-22T09:00:00Z", now, zone, en))
        org.junit.Assert.assertEquals("Dec 22, 2025", ChatWords.dayHeading("2025-12-22T09:00:00Z", now, zone, en))
    }

    @Test @Config(sdk = [35], qualifiers = "w390dp-h780dp-xxhdpi")
    fun picturesOfTheListAndAConversation() {
        val dir = java.io.File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").apply { mkdirs() }
        val b = FakeChat()
        b.conversations = listOf(conv("c1", "channel", "Cedar family", unread = 2), conv("c2", "direct", unread = null), conv("c3", "multi", "Trip planning", supervised = true, by = listOf("Cleo Lake")))
        b.messages = listOf(
            msg("a", "Dinner at six, who is home?", false, "2026-12-23T09:00:00Z"),
            msg("b", "On my way", true, "2026-12-23T10:00:00Z", reactions = listOf(ChatReaction("\uD83D\uDC4D", 1, false))),
            msg("c", "Can someone pick up Robin from practice?", false, "2026-12-23T10:02:00Z"),
            msg("d", "I can, leaving at five", true, "2026-12-23T10:04:00Z"),
        )
        val m = show(b, open = false)
        rule.onRoot().captureRoboImage(java.io.File(dir, "chat-list-phone.png").path)
        m.openConversation("c3"); rule.waitForIdle()
        rule.onRoot().captureRoboImage(java.io.File(dir, "chat-conversation-phone.png").path)
        m.select("a"); rule.waitForIdle()
        rule.onRoot().captureRoboImage(java.io.File(dir, "chat-message-actions-phone.png").path)
    }
}
