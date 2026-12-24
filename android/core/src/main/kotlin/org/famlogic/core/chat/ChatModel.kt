package org.famlogic.core.chat

import java.io.IOException
import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.ChatApi
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.ChatContactSet
import org.famlogic.core.api.models.ChatConversation
import org.famlogic.core.api.models.ChatAddPeople
import org.famlogic.core.api.models.ChatBlockSet
import org.famlogic.core.api.models.ChatEdit
import org.famlogic.core.api.models.ChatPerson
import org.famlogic.core.api.models.ChatPin
import org.famlogic.core.api.models.ChatPinNew
import org.famlogic.core.api.models.ChatMessage
import org.famlogic.core.api.models.ChatReact
import org.famlogic.core.api.models.ChatReport
import org.famlogic.core.api.models.ChatReportRequest
import org.famlogic.core.api.models.ChatResolve
import org.famlogic.core.api.models.ChatReview
import org.famlogic.core.api.models.ChatScheduleNew
import org.famlogic.core.api.models.ChatScheduled
import org.famlogic.core.api.models.ChatSend
import org.famlogic.core.api.models.ChatStart
import org.famlogic.core.api.models.ChatSupervision
import org.famlogic.core.api.models.ChatSupervisionSet
import org.famlogic.core.api.models.ChatVersion
import org.famlogic.core.api.models.Member
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem

/** A file chosen or recorded on this phone, held only until it is sent. */
class PickedFile(val name: String, val contentType: String, val bytes: ByteArray) {
    val isVoice: Boolean get() = contentType.startsWith("audio/")
    val size: Int get() = bytes.size
}

/** What the Chat screen needs from the server. The server decides who may read, write, react, report and review. */
interface ChatBackend {
    suspend fun members(groupId: String): List<Member> = emptyList()
    suspend fun conversations(groupId: String): List<ChatConversation> = emptyList()
    /** Newest first, as the server sends them. */
    suspend fun messages(groupId: String, conversationId: String): List<ChatMessage> = emptyList()
    suspend fun markRead(groupId: String, conversationId: String) {}
    suspend fun send(groupId: String, conversationId: String, text: String) { throw ShellProblem("This cannot be done yet.") }
    suspend fun start(groupId: String, with: List<String>, title: String): ChatConversation = throw ShellProblem("This cannot be done yet.")
    suspend fun edit(groupId: String, messageId: String, text: String) { throw ShellProblem("This cannot be done yet.") }
    suspend fun delete(groupId: String, messageId: String, everyone: Boolean) { throw ShellProblem("This cannot be done yet.") }
    suspend fun react(groupId: String, messageId: String, emoji: String, active: Boolean) { throw ShellProblem("This cannot be done yet.") }
    suspend fun versions(groupId: String, messageId: String): List<ChatVersion> = emptyList()
    suspend fun report(groupId: String, messageId: String, reason: String) { throw ShellProblem("This cannot be done yet.") }
    suspend fun reports(groupId: String): List<ChatReport> = emptyList()
    suspend fun review(groupId: String, reportId: String): ChatReview = throw ShellProblem("This cannot be done yet.")
    suspend fun resolve(groupId: String, reportId: String, remove: Boolean) { throw ShellProblem("This cannot be done yet.") }
    suspend fun supervision(groupId: String): ChatSupervision? = null
    suspend fun setSupervision(groupId: String, membershipId: String, on: Boolean) { throw ShellProblem("This cannot be done yet.") }
    suspend fun approveContact(groupId: String, membershipId: String, contactId: String) { throw ShellProblem("This cannot be done yet.") }
    suspend fun scheduled(groupId: String): List<ChatScheduled> = emptyList()
    suspend fun schedule(groupId: String, conversationId: String, text: String, sendAt: String) { throw ShellProblem("This cannot be done yet.") }
    suspend fun changeScheduled(groupId: String, id: String, text: String, sendAt: String) { throw ShellProblem("This cannot be done yet.") }
    suspend fun cancelScheduled(groupId: String, id: String) { throw ShellProblem("This cannot be done yet.") }
    suspend fun sendScheduledNow(groupId: String, id: String) { throw ShellProblem("This cannot be done yet.") }
    /** Only my own list; nobody is told they were blocked. */
    suspend fun blocks(groupId: String): List<ChatPerson> = emptyList()
    suspend fun setBlock(groupId: String, membershipId: String, blocked: Boolean) { throw ShellProblem("This cannot be done yet.") }
    suspend fun pins(groupId: String, conversationId: String): List<ChatPin> = emptyList()
    suspend fun pin(groupId: String, messageId: String, shared: Boolean, expiresAt: String?) { throw ShellProblem("This cannot be done yet.") }
    suspend fun unpin(groupId: String, pinId: String) { throw ShellProblem("This cannot be done yet.") }
    /** Adding to a one-to-one chat starts a separate group conversation; the one it returns is the one to open. */
    suspend fun addPeople(groupId: String, conversationId: String, with: List<String>): ChatConversation = throw ShellProblem("This cannot be done yet.")
    suspend fun removePerson(groupId: String, conversationId: String, membershipId: String) { throw ShellProblem("This cannot be done yet.") }
    suspend fun leave(groupId: String, conversationId: String) { throw ShellProblem("This cannot be done yet.") }
    suspend fun askPoll(groupId: String, conversationId: String, form: org.famlogic.core.polls.PollForm) { throw ShellProblem("This cannot be done yet.") }
    /** Uploads each file first, then sends them with the words. The server cleans pictures of location and camera details. */
    suspend fun sendFiles(groupId: String, conversationId: String, text: String, files: List<PickedFile>) { throw ShellProblem("This cannot be done yet.") }
    /** The bytes of a file on a message, read with the person's sign-in; null when it cannot be opened. */
    suspend fun attachment(groupId: String, messageId: String, fileId: String): ByteArray? = null
    /** Polls in a conversation a guardian reads through supervision. */
    suspend fun supervisedPolls(groupId: String, conversationId: String): List<org.famlogic.core.api.models.ChatSupervisedPoll> = emptyList()
    /** Which kinds of file each member may send (Group Admins). */
    suspend fun fileKinds(groupId: String): List<org.famlogic.core.api.models.ChatFileKinds> = emptyList()
    suspend fun setFileKinds(groupId: String, membershipId: String, images: Boolean, pdfs: Boolean, voice: Boolean) { throw ShellProblem("This cannot be done yet.") }
}

object NoChatBackend : ChatBackend

class ApiChatBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : ChatBackend {
    private val api = ChatApi(baseUrl, client)
    private val groups = GroupsApi(baseUrl, client)
    private val files = org.famlogic.core.api.apis.FilesApi(baseUrl, client)

    override suspend fun members(groupId: String) = guarded { groups.listMembers(groupId).members }
    override suspend fun conversations(groupId: String) = guarded { api.listChatConversations(groupId).conversations }
    override suspend fun messages(groupId: String, conversationId: String) = guarded { api.listChatMessages(groupId, conversationId).messages }
    override suspend fun markRead(groupId: String, conversationId: String) { guarded { api.markChatRead(groupId, conversationId) } }
    override suspend fun send(groupId: String, conversationId: String, text: String) { guarded { api.sendChatMessage(groupId, conversationId, ChatSend(text)) } }
    override suspend fun start(groupId: String, with: List<String>, title: String) = guarded { api.startChatConversation(groupId, ChatStart(with = with, title = title.takeIf { it.isNotEmpty() })) }
    override suspend fun edit(groupId: String, messageId: String, text: String) { guarded { api.editChatMessage(groupId, messageId, ChatEdit(text)) } }
    override suspend fun delete(groupId: String, messageId: String, everyone: Boolean) {
        guarded { api.deleteChatMessage(groupId, messageId, if (everyone) ChatApi.ScopeDeleteChatMessage.everyone else ChatApi.ScopeDeleteChatMessage.me) }
    }
    override suspend fun react(groupId: String, messageId: String, emoji: String, active: Boolean) { guarded { api.reactToChatMessage(groupId, messageId, ChatReact(emoji, active)) } }
    override suspend fun versions(groupId: String, messageId: String) = guarded { api.chatMessageVersions(groupId, messageId).versions }
    override suspend fun report(groupId: String, messageId: String, reason: String) { guarded { api.reportChatMessage(groupId, messageId, ChatReportRequest(reason)) } }
    override suspend fun reports(groupId: String) = guarded { api.chatReports(groupId).reports }
    override suspend fun review(groupId: String, reportId: String) = guarded { api.reviewChatReport(groupId, reportId) }
    override suspend fun resolve(groupId: String, reportId: String, remove: Boolean) { guarded { api.resolveChatReport(groupId, reportId, ChatResolve(remove)) } }
    override suspend fun supervision(groupId: String) = guarded { api.getChatSupervision(groupId) }
    override suspend fun setSupervision(groupId: String, membershipId: String, on: Boolean) { guarded { api.setChatSupervision(groupId, membershipId, ChatSupervisionSet(on)) } }
    override suspend fun approveContact(groupId: String, membershipId: String, contactId: String) { guarded { api.setChatContact(groupId, ChatContactSet(membershipId = membershipId, contactId = contactId, approved = true)) } }
    override suspend fun scheduled(groupId: String) = guarded { api.listChatScheduled(groupId).scheduled }
    override suspend fun schedule(groupId: String, conversationId: String, text: String, sendAt: String) { guarded { api.scheduleChatMessage(groupId, ChatScheduleNew(text = text, sendAt = sendAt, conversationId = conversationId)) } }
    override suspend fun changeScheduled(groupId: String, id: String, text: String, sendAt: String) { guarded { api.editChatScheduled(groupId, id, ChatScheduleNew(text = text, sendAt = sendAt)) } }
    override suspend fun cancelScheduled(groupId: String, id: String) { guarded { api.cancelChatScheduled(groupId, id) } }
    override suspend fun sendScheduledNow(groupId: String, id: String) { guarded { api.sendHeldChatScheduled(groupId, id) } }
    override suspend fun blocks(groupId: String) = guarded { api.listChatBlocks(groupId).blocked }
    override suspend fun setBlock(groupId: String, membershipId: String, blocked: Boolean) { guarded { api.setChatBlock(groupId, membershipId, ChatBlockSet(blocked)) } }
    override suspend fun pins(groupId: String, conversationId: String) = guarded { api.listChatPins(groupId, conversationId).pins }
    override suspend fun pin(groupId: String, messageId: String, shared: Boolean, expiresAt: String?) { guarded { api.pinChatMessage(groupId, ChatPinNew(messageId = messageId, shared = shared, expiresAt = expiresAt)) } }
    override suspend fun unpin(groupId: String, pinId: String) { guarded { api.unpinChatMessage(groupId, pinId) } }
    override suspend fun addPeople(groupId: String, conversationId: String, with: List<String>) = guarded { api.addChatPeople(groupId, conversationId, ChatAddPeople(with)) }
    override suspend fun removePerson(groupId: String, conversationId: String, membershipId: String) { guarded { api.removeChatPerson(groupId, conversationId, membershipId) } }
    override suspend fun leave(groupId: String, conversationId: String) { guarded { api.leaveChatConversation(groupId, conversationId) } }
    override suspend fun sendFiles(groupId: String, conversationId: String, text: String, files: List<PickedFile>) {
        guarded {
            val ids = files.map { f ->
                val tmp = java.io.File.createTempFile("chat", ".bin")
                try { tmp.writeBytes(f.bytes); this.files.uploadBlob(groupId, "chat", tmp, f.name).id } finally { tmp.delete() }
            }
            api.sendChatMessage(groupId, conversationId, ChatSend(text, ids.ifEmpty { null }))
        }
    }
    override suspend fun attachment(groupId: String, messageId: String, fileId: String): ByteArray? = try {
        guarded {
            val f = api.getChatAttachment(groupId, messageId, fileId)
            try { f.readBytes() } finally { f.delete() }
        }
    } catch (e: ShellProblem) { if (e.offline || e.signedOut) throw e else null }
    override suspend fun supervisedPolls(groupId: String, conversationId: String) = guarded { api.listSupervisedChatPolls(groupId, conversationId).polls }
    override suspend fun fileKinds(groupId: String) = guarded { api.listChatFileKinds(groupId).members }
    override suspend fun setFileKinds(groupId: String, membershipId: String, images: Boolean, pdfs: Boolean, voice: Boolean) {
        guarded { api.setChatFileKinds(groupId, membershipId, org.famlogic.core.api.models.ChatFileKindsSet(images, pdfs, voice)) }
    }
    override suspend fun askPoll(groupId: String, conversationId: String, form: org.famlogic.core.polls.PollForm) {
        guarded {
            api.askChatPoll(groupId, conversationId, org.famlogic.core.api.models.ChatPollNew(
                question = form.question.trim(), options = form.options.map { it.trim() }.filter { it.isNotEmpty() }, changeId = org.famlogic.core.tasks.newChangeId(),
                multiple = form.multiple, anonymous = form.anonymous, allowAdd = form.allowAdd,
                results = org.famlogic.core.api.models.ChatPollNew.Results.entries.first { it.value == form.results.value },
                closes = form.closes.takeIf { it.isNotBlank() }?.let { org.famlogic.core.tasks.TaskTime.toServer(it) }?.takeIf { it.isNotEmpty() }?.let { java.time.OffsetDateTime.parse(it) },
            ))
        }
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    }
}

/** The message being edited, deleted or reported (only one thing at a time is open). */
sealed interface ChatAction {
    data class Edit(val messageId: String, val text: String) : ChatAction
    data class Delete(val messageId: String) : ChatAction
    data class Report(val messageId: String, val reason: String = "") : ChatAction
    /** [days] is how long it stays pinned, as typed; empty means no end. */
    data class Pin(val messageId: String, val days: String = "") : ChatAction
}

data class ChatScheduleEdit(val id: String, val text: String, val when_: String)

/** Which Chat page is showing: the list of conversations (or the open one), starting a conversation, or Chat's settings. */
enum class ChatPage { List, New, Settings }

data class ChatState(
    val loaded: Boolean = false,
    val page: ChatPage = ChatPage.List,
    /** The message whose actions (react, edit, delete, pin, report) are showing; empty when none. */
    val selected: String = "",
    val members: List<Member> = emptyList(),
    val conversations: List<ChatConversation> = emptyList(),
    val openId: String = "",
    /** Oldest first, for reading top to bottom. */
    val messages: List<ChatMessage> = emptyList(),
    val text: String = "",
    val withIds: Set<String> = emptySet(),
    val title: String = "",
    val supervision: ChatSupervision? = null,
    val contactWho: String = "",
    val contactWith: String = "",
    val busy: String = "",
    val action: ChatAction? = null,
    val versions: Map<String, List<ChatVersion>> = emptyMap(),
    val canModerate: Boolean = false,
    val reports: List<ChatReport> = emptyList(),
    val review: ChatReview? = null,
    val later: String = "",
    val scheduled: List<ChatScheduled> = emptyList(),
    /** The scheduled message being changed. */
    val changing: ChatScheduleEdit? = null,
    /** Files chosen or recorded for the next message; held on this phone only until it is sent. */
    val files: List<PickedFile> = emptyList(),
    /** Seconds of a voice message being recorded; 0 when not recording. */
    val recording: Int = 0,
    /** Files read from messages in this conversation, by file id; never kept past leaving the screen. */
    val opened: Map<String, ByteArray> = emptyMap(),
    /** Polls a guardian may read in a conversation read through supervision; read only, never anonymous voters. */
    val supervisedPolls: List<org.famlogic.core.api.models.ChatSupervisedPoll> = emptyList(),
    /** Which kinds of file each member may send, for Group Admins. */
    val fileKinds: List<org.famlogic.core.api.models.ChatFileKinds> = emptyList(),
    /** The poll being asked in the open conversation, or null. */
    val poll: org.famlogic.core.polls.PollForm? = null,
    /** Adding people to the open conversation: whether the chooser is open and who is ticked. */
    val adding: Boolean = false,
    val addIds: Set<String> = emptySet(),
    /** People I have blocked, from my own list. */
    val blocked: List<ChatPerson> = emptyList(),
    /** Pins in the open conversation: mine and the ones for everyone. */
    val pins: List<ChatPin> = emptyList(),
    val note: String = "",
    val error: String = "",
) {
    val current: ChatConversation? get() = conversations.firstOrNull { it.id == openId }
}

/**
 * Chat: the group channel, direct conversations and private ones. Supervision is shown to everyone in a conversation, and a guardian who
 * reads through supervision cannot write. Messages are sealed on the server but not end-to-end encrypted, and the screen says so.
 * Behaviour only; the screen shows [state] and calls these.
 */
class ChatModel(
    private val backend: () -> ChatBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    private val clock: () -> Instant = Instant::now,
    private val zone: java.time.ZoneId = java.time.ZoneId.systemDefault(),
) {
    private val _state = MutableStateFlow(ChatState())
    val state: StateFlow<ChatState> = _state
    private var groupId: String? = null
    private var me = ""
    private var isAdmin = false
    private var moderator = false

    val myId: String get() = me
    val group: String get() = groupId.orEmpty()
    val now: Instant get() = clock()

    /** [mayModerate] is the person's Chat rule for reviewing reports; the server still decides. */
    fun open(groupId: String, membershipId: String, isGroupAdmin: Boolean, mayModerate: Boolean) {
        if (this.groupId != groupId) _state.value = ChatState()
        this.groupId = groupId; me = membershipId; isAdmin = isGroupAdmin; moderator = mayModerate
        reload()
    }

    fun clear() { groupId = null; _state.value = ChatState() }

    fun reload() { scope.launch { load() } }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = "", loaded = true, error = e.message ?: fallback) }
    }

    private suspend fun load() {
        val g = groupId ?: return
        val b = backend() ?: return
        try {
            val members = b.members(g)
            val conversations = b.conversations(g)
            val sup = b.supervision(g)
            val scheduled = runCatching { b.scheduled(g) }.getOrDefault(emptyList())
            val blocked = runCatching { b.blocks(g) }.getOrDefault(emptyList())
            val kinds = if (isAdmin) runCatching { b.fileKinds(g) }.getOrDefault(emptyList()) else emptyList()
            val reports = if (moderator) runCatching { b.reports(g) }.getOrDefault(emptyList()) else emptyList()
            _state.update { s ->
                s.copy(
                    loaded = true, members = members, conversations = conversations, supervision = sup, scheduled = scheduled, blocked = blocked, fileKinds = kinds, canModerate = moderator, reports = reports,
                )
            }
            loadMessages()
        } catch (e: ShellProblem) {
            fail(e, "Could not load chat.")
        }
    }

    private suspend fun loadMessages() {
        val g = groupId ?: return
        val b = backend() ?: return
        val id = _state.value.openId
        if (id.isEmpty()) return
        try {
            val list = b.messages(g, id).reversed()
            val pins = runCatching { b.pins(g, id) }.getOrDefault(emptyList())
            val here = _state.value.conversations.firstOrNull { it.id == id }
            val read = if (here?.viaSupervision == true) runCatching { b.supervisedPolls(g, id) }.getOrDefault(emptyList()) else emptyList()
            _state.update { it.copy(messages = list, pins = pins, supervisedPolls = read, error = "") }
            if (here != null && !here.viaSupervision && (here.unread ?: 0) > 0) {
                b.markRead(g, id)
                _state.update { s -> s.copy(conversations = s.conversations.map { if (it.id == id) it.copy(unread = 0) else it }) }
            }
        } catch (e: ShellProblem) {
            fail(e, "Could not load messages.")
        }
    }

    /** Runs one change, then reloads. [done] is the line shown afterwards. */
    private fun act(key: String, done: String, fallback: String, block: suspend (ChatBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = key, error = "", note = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                block(b, g)
                _state.update { it.copy(busy = "", note = done) }
                load()
            } catch (e: ShellProblem) {
                fail(e, fallback)
            }
        }
    }

    fun showPage(p: ChatPage) = _state.update { it.copy(page = p, error = "", note = "") }
    fun closeConversation() = _state.update { it.copy(openId = "", messages = emptyList(), pins = emptyList(), action = null, poll = null, selected = "", adding = false, note = "") }
    fun select(id: String) = _state.update { it.copy(selected = if (it.selected == id) "" else id) }

    fun openConversation(id: String) {
        _state.update { it.copy(page = ChatPage.List, selected = "", openId = id, messages = emptyList(), action = null, poll = null, adding = false, addIds = emptySet(), opened = emptyMap(), note = "") }
        scope.launch { loadMessages() }
    }

    fun editText(v: String) = _state.update { it.copy(text = v.take(4000)) }
    fun send() {
        val s = _state.value
        val t = s.text.trim()
        if ((t.isEmpty() && s.files.isEmpty()) || s.openId.isEmpty()) return
        act("send", "", "Could not send this message.") { b, g ->
            if (s.files.isEmpty()) b.send(g, s.openId, t) else b.sendFiles(g, s.openId, t, s.files)
            _state.update { it.copy(text = "", files = emptyList()) }
        }
    }

    // Pictures, PDFs and voice messages

    /** Adds chosen files, up to five a message. Only pictures, PDFs and voice messages can be sent; the server also checks. */
    fun addFiles(picked: List<PickedFile>) {
        val ok = picked.filter { ChatFiles.allowed(it.contentType) }
        val skipped = picked.size - ok.size
        _state.update { st ->
            val all = (st.files.filter { !it.isVoice } + ok).take(ChatFiles.LIMIT)
            st.copy(files = all, error = if (skipped > 0) ChatFiles.ONLY_THESE else "")
        }
    }
    fun removeFile(i: Int) = _state.update { it.copy(files = it.files.filterIndexed { j, _ -> j != i }) }
    /** A recorded voice message goes on its own, so it replaces anything chosen. */
    fun setVoice(f: PickedFile) = _state.update { it.copy(files = listOf(f), recording = 0, error = "") }
    fun discardVoice() = _state.update { it.copy(files = it.files.filter { f -> !f.isVoice }) }
    fun recordingSeconds(n: Int) = _state.update { it.copy(recording = n) }
    fun recordingProblem(text: String) = _state.update { it.copy(recording = 0, error = text) }

    /** Reads one file of a message now, with the person's sign-in. */
    fun open(m: ChatMessage, at: org.famlogic.core.api.models.ChatAttachment, then: (ByteArray) -> Unit = {}) {
        val g = groupId ?: return
        _state.update { it.copy(busy = "f${at.id}", error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val bytes = b.attachment(g, m.id, at.id)
                if (bytes == null) _state.update { it.copy(busy = "", error = "Could not open the file.") }
                else { _state.update { it.copy(busy = "", opened = it.opened + (at.id to bytes)) }; then(bytes) }
            } catch (e: ShellProblem) { fail(e, "Could not open the file.") }
        }
    }

    fun setFileKinds(k: org.famlogic.core.api.models.ChatFileKinds, images: Boolean = k.images, pdfs: Boolean = k.pdfs, voice: Boolean = k.voice != false) =
        act("fk${k.membershipId}", "Saved.", "Could not save this.") { b, g -> b.setFileKinds(g, k.membershipId, images, pdfs, voice) }

    // Send later

    fun editLater(v: String) = _state.update { it.copy(later = v) }

    /** A typed local date and time as the RFC 3339 time the server wants; null when it is not a time. */
    fun toInstant(v: String): String? =
        org.famlogic.core.calendar.WallTime.parse(v, false)?.atZone(zone)?.toInstant()?.toString()

    fun schedule() {
        val s = _state.value
        val t = s.text.trim()
        if (t.isEmpty() || s.openId.isEmpty()) return
        val at = toInstant(s.later)
        if (at == null) { _state.update { it.copy(error = "Choose a date and time for it to go.") }; return }
        act("schedule", "Scheduled. You can change or cancel it under Scheduled messages.", "Could not schedule this message.") { b, g ->
            b.schedule(g, s.openId, t, at); _state.update { it.copy(text = "", later = "") }
        }
    }

    fun startChange(x: ChatScheduled) {
        val local = runCatching { Instant.parse(x.sendAt).atZone(zone).toLocalDateTime() }.getOrNull()
        _state.update { it.copy(changing = ChatScheduleEdit(x.id, x.text, local?.let { t -> org.famlogic.core.calendar.WallTime.format(t, false) } ?: "")) }
    }
    fun changingText(v: String) = _state.update { st -> st.changing?.let { st.copy(changing = it.copy(text = v.take(4000))) } ?: st }
    fun changingWhen(v: String) = _state.update { st -> st.changing?.let { st.copy(changing = it.copy(when_ = v)) } ?: st }
    fun stopChange() = _state.update { it.copy(changing = null) }
    fun saveChange() {
        val c = _state.value.changing ?: return
        val at = toInstant(c.when_)
        if (c.text.isBlank() || at == null) { _state.update { it.copy(error = "Write a message and choose a date and time for it to go.") }; return }
        act("es${c.id}", "Saved.", "Could not save this message.") { b, g -> b.changeScheduled(g, c.id, c.text.trim(), at); _state.update { it.copy(changing = null) } }
    }
    fun cancelScheduled(x: ChatScheduled) = act("cs${x.id}", "Cancelled. Nothing was sent.", "Could not cancel this message.") { b, g -> b.cancelScheduled(g, x.id) }
    fun sendScheduledNow(x: ChatScheduled) = act("sh${x.id}", "Sent.", "Could not send this message.") { b, g -> b.sendScheduledNow(g, x.id) }

    // Asking a poll

    fun startPoll() = _state.update { it.copy(poll = org.famlogic.core.polls.PollForm()) }
    fun editPoll(f: org.famlogic.core.polls.PollForm) = _state.update { it.copy(poll = f) }
    fun cancelPoll() = _state.update { it.copy(poll = null) }
    fun askPoll() {
        val s = _state.value
        val f = s.poll ?: return
        if (!f.canSave || s.openId.isEmpty()) return
        act("poll", "Poll asked. Only the people in this conversation now can see it.", "Could not ask this poll.") { b, g -> b.askPoll(g, s.openId, f); _state.update { it.copy(poll = null) } }
    }

    // People in the open conversation

    fun toggleAdding() = _state.update { it.copy(adding = !it.adding, addIds = emptySet()) }
    fun toggleAdd(id: String, on: Boolean) = _state.update { it.copy(addIds = if (on) it.addIds + id else it.addIds - id) }
    fun addPeople() {
        val s = _state.value
        if (s.addIds.isEmpty() || s.openId.isEmpty()) return
        act("add", "Added. A notice tells everyone who joined.", "Could not add these people.") { b, g ->
            val c = b.addPeople(g, s.openId, s.addIds.toList())
            _state.update { it.copy(openId = c.id, adding = false, addIds = emptySet()) }
        }
    }
    fun removePerson(p: org.famlogic.core.api.models.ChatPerson) {
        val id = _state.value.openId
        act("rm${p.membershipId}", "${p.name} was removed. A notice tells everyone.", "Could not remove ${p.name}.") { b, g -> b.removePerson(g, id, p.membershipId) }
    }
    fun leave() {
        val id = _state.value.openId
        act("leave", "You left the conversation.", "Could not leave this conversation.") { b, g -> b.leave(g, id); _state.update { it.copy(openId = "", messages = emptyList(), pins = emptyList()) } }
    }

    fun toggleWith(id: String, on: Boolean) = _state.update { it.copy(withIds = if (on) it.withIds + id else it.withIds - id) }
    fun editTitle(v: String) = _state.update { it.copy(title = v.take(60)) }
    fun start() {
        val s = _state.value
        if (s.withIds.isEmpty()) return
        act("start", "Started.", "Could not start this conversation.") { b, g ->
            val c = b.start(g, s.withIds.toList(), if (s.withIds.size > 1) s.title.trim() else "")
            _state.update { it.copy(page = ChatPage.List, openId = c.id, withIds = emptySet(), title = "") }
        }
    }

    // Edit, delete, report

    fun startEdit(m: ChatMessage) = _state.update { it.copy(action = ChatAction.Edit(m.id, m.text)) }
    fun editing(v: String) = _state.update { st -> (st.action as? ChatAction.Edit)?.let { st.copy(action = it.copy(text = v.take(4000))) } ?: st }
    fun saveEdit() {
        val a = _state.value.action as? ChatAction.Edit ?: return
        act("e${a.messageId}", "Edited.", "Could not edit this message.") { b, g -> b.edit(g, a.messageId, a.text); _state.update { it.copy(action = null, versions = it.versions - a.messageId) } }
    }

    fun askDelete(m: ChatMessage) = _state.update { it.copy(action = ChatAction.Delete(m.id)) }
    fun delete(m: ChatMessage, everyone: Boolean) =
        act("d${m.id}", if (everyone) "Deleted for everyone." else "Hidden from your view.", "Could not delete this message.") { b, g -> b.delete(g, m.id, everyone); _state.update { it.copy(action = null) } }

    fun askReport(m: ChatMessage) = _state.update { it.copy(action = ChatAction.Report(m.id)) }
    fun reason(v: String) = _state.update { st -> (st.action as? ChatAction.Report)?.let { st.copy(action = it.copy(reason = v.take(500))) } ?: st }
    fun sendReport() {
        val a = _state.value.action as? ChatAction.Report ?: return
        act("p${a.messageId}", "Reported. Only people allowed to review reports will see it.", "Could not send this report.") { b, g -> b.report(g, a.messageId, a.reason); _state.update { it.copy(action = null) } }
    }
    // Blocking and pinning

    fun block(m: ChatMessage) = act("b${m.senderId}", "${m.sender} is blocked. You will not see what they send you, and they are not told.", "Could not block ${m.sender}.") { b, g -> b.setBlock(g, m.senderId, true) }
    fun unblock(p: ChatPerson) = act("ub${p.membershipId}", "${p.name} is unblocked.", "Could not unblock ${p.name}.") { b, g -> b.setBlock(g, p.membershipId, false) }

    fun askPin(m: ChatMessage) = _state.update { it.copy(action = ChatAction.Pin(m.id)) }
    fun pinDays(v: String) = _state.update { st -> (st.action as? ChatAction.Pin)?.let { st.copy(action = it.copy(days = v.filter(Char::isDigit).take(3))) } ?: st }

    /** Pins for me or for everyone; a number of days sets an end, no more than a year ahead. */
    fun pin(m: ChatMessage, shared: Boolean) {
        val days = (_state.value.action as? ChatAction.Pin)?.days?.toIntOrNull()?.takeIf { it > 0 }
        if (days != null && days > 365) { _state.update { it.copy(error = "Choose up to 365 days, or leave it empty for no end.") }; return }
        val end = days?.let { clock().plusSeconds(it * 86400L).toString() }
        act("pin${m.id}$shared", if (shared) "Pinned for everyone in this conversation." else "Pinned for you.", "Could not pin this message.") { b, g -> b.pin(g, m.id, shared, end); _state.update { it.copy(action = null) } }
    }
    fun unpin(p: ChatPin) = act("u${p.id}", "Unpinned.", "Could not unpin this message.") { b, g -> b.unpin(g, p.id) }

    fun cancelAction() = _state.update { it.copy(action = null) }

    fun react(m: ChatMessage, emoji: String) {
        val on = !(m.reactions.orEmpty()).any { it.emoji == emoji && it.mine }
        act("r${m.id}", "", "Could not react to this message.") { b, g -> b.react(g, m.id, emoji, on) }
    }

    fun showVersions(m: ChatMessage) = act("v${m.id}", "", "Could not load earlier versions.") { b, g ->
        val v = b.versions(g, m.id)
        _state.update { it.copy(versions = it.versions + (m.id to v)) }
    }

    // Reports (people allowed to review them)

    fun openReview(r: ChatReport) = act("o${r.id}", "", "Could not open this report.") { b, g -> val rv = b.review(g, r.id); _state.update { it.copy(review = rv) } }
    fun resolve(r: ChatReport, remove: Boolean) =
        act("x${r.id}", if (remove) "Removed for everyone." else "Report dismissed.", "Could not close this report.") { b, g -> b.resolve(g, r.id, remove); _state.update { it.copy(review = null) } }
    fun closeReview() = _state.update { it.copy(review = null) }

    // Supervision and approved contacts (Group Admin)

    fun supervisedNow(membershipId: String) = _state.value.supervision?.mine.orEmpty().any { it.supervised.membershipId == membershipId && it.endAt.isEmpty() }
    fun setSupervision(membershipId: String, on: Boolean) =
        act("s$membershipId", if (on) "Supervision is on." else "Supervision is off.", "Could not change supervision.") { b, g -> b.setSupervision(g, membershipId, on) }
    fun pickChild(id: String) = _state.update { it.copy(contactWho = id) }
    fun pickContact(id: String) = _state.update { it.copy(contactWith = id) }
    fun approveContact() {
        val s = _state.value
        if (s.contactWho.isEmpty() || s.contactWith.isEmpty()) return
        act("ok", "Approved.", "Could not approve this contact.") { b, g -> b.approveContact(g, s.contactWho, s.contactWith) }
    }

    val admin: Boolean get() = isAdmin
}
