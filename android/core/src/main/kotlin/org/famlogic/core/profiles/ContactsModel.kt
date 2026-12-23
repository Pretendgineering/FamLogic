package org.famlogic.core.profiles

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.Contact
import org.famlogic.core.api.models.ContactImportItem
import org.famlogic.core.api.models.Profile
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

data class ContactEditing(val contact: Contact?, val form: ContactForm, val mine: Boolean, val similar: List<Contact> = emptyList(), val confirmDelete: Boolean = false, val changeId: String = newChangeId())

data class ImportDraft(val vcard: String = "", val items: List<ContactImportItem> = emptyList(), val picks: Set<Int> = emptySet(), val shared: Boolean = false, val addDuplicates: Boolean = false, val done: String = "", val changeId: String = newChangeId())

data class ContactsState(
    val loading: Boolean = true,
    val list: List<Contact> = emptyList(),
    val cards: List<Profile> = emptyList(),
    val query: String = "",
    val open: Contact? = null,
    val editing: ContactEditing? = null,
    val importing: ImportDraft? = null,
    /** A vCard ready to be saved to a file, with the file name. */
    val export: Pair<String, String>? = null,
    val busy: Boolean = false,
    val error: String = "",
    /** Pictures already fetched, by photo id. */
    val photos: Map<String, ByteArray> = emptyMap(),
) {
    val shown get() = list.filter { c -> query.isBlank() || listOf(c.name, c.organization, c.relationship).any { it.contains(query.trim(), ignoreCase = true) } }
}

/** Contacts: the vet, the plumber, the neighbour. Personal unless shared. Same behaviour as the web (web/src/profiles/Contacts.svelte). */
class ContactsModel(
    private val backend: () -> ContactsBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(ContactsState())
    val state: StateFlow<ContactsState> = _state
    private var groupId: String? = null
    private var me: String = ""

    fun open(groupId: String, membershipId: String) {
        if (this.groupId != groupId) _state.value = ContactsState()
        this.groupId = groupId
        me = membershipId
        scope.launch {
            val b = backend() ?: return@launch
            _state.update { it.copy(cards = runCatching { b.cards(groupId) }.getOrDefault(emptyList())) }
            load()
        }
    }

    fun clear() { groupId = null; _state.value = ContactsState() }

    /** A contact asked for by id (a search result): opens it once the list is known; nothing happens when it is not there. */
    fun reveal(contactId: String) { wanted = contactId; showWanted() }
    private var wanted: String? = null
    private fun showWanted() {
        val id = wanted ?: return
        val c = _state.value.list.firstOrNull { it.id == id } ?: return
        wanted = null
        show(c)
    }

    private suspend fun load(keepError: Boolean = false) {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val list = b.list(g)
            val still = _state.value.open?.let { o -> list.firstOrNull { it.id == o.id } }
            // The list leaves out the reader's notes, so an open contact is read again on its own.
            val full = still?.let { runCatching { b.get(g, it.id) }.getOrDefault(it) }
            _state.update { s -> s.copy(list = list, open = full, loading = false, error = if (keepError) s.error else "") }
            showWanted()
        } catch (e: ShellProblem) {
            fail(e, "Could not load contacts.")
        }
    }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(loading = false, busy = false, error = e.message ?: fallback) }
    }

    private fun act(block: suspend (ContactsBackend, String) -> Unit) {
        val g = groupId ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            var failed = false
            try {
                block(b, g)
            } catch (e: ShellProblem) {
                failed = true
                fail(e, "Could not do that.")
            }
            _state.update { it.copy(busy = false) }
            load(keepError = failed)
        }
    }

    private val asked = mutableSetOf<String>()

    /** Fetch a contact's picture once (each photo is kept under its own id, so it never changes). */
    fun loadPhoto(c: Contact) {
        val g = groupId ?: return
        val id = c.photo.orEmpty()
        if (id.isEmpty() || id in _state.value.photos || !asked.add(id)) return
        scope.launch {
            val bytes = backend()?.photo(g, id)
            if (bytes == null) asked.remove(id) else _state.update { it.copy(photos = it.photos + (id to bytes)) }
        }
    }

    /** Keep a new square photo (or take it off with null) at once, apart from the rest of the contact. */
    fun keepPhoto(c: Contact, jpeg: ByteArray?) {
        val g = groupId ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val saved = b.setPhoto(g, c, jpeg)
                _state.update { s ->
                    s.copy(
                        busy = false,
                        editing = s.editing?.takeIf { it.contact?.id == saved.id }?.copy(contact = saved),
                        list = s.list.map { if (it.id == saved.id) saved else it },
                        open = s.open?.takeIf { it.id == saved.id }?.let { saved.copy(notes = it.notes) } ?: s.open,
                    )
                }
            } catch (e: ShellProblem) {
                fail(e, "Could not keep this photo.")
            }
        }
    }

    fun query(text: String) = _state.update { it.copy(query = text.take(100)) }
    fun show(c: Contact?) {
        _state.update { it.copy(open = c) }
        val g = groupId ?: return
        if (c == null || !c.hasNotes) return
        scope.launch {
            val full = runCatching { backend()?.get(g, c.id) }.getOrNull() ?: return@launch
            _state.update { s -> if (s.open?.id == c.id) s.copy(open = full) else s }
        }
    }

    fun startNew() = _state.update { it.copy(editing = ContactEditing(null, ContactForm(), mine = true)) }
    fun change(c: Contact) {
        val mine = c.owner == me
        val form = ContactForm(c.name, c.organization, c.relationship, c.emergency, c.shared, if (mine) c.notes else "", c.links.toSet(),
            c.details.map { DetailRow(it.kind, it.label.orEmpty(), it.value) }.ifEmpty { listOf(DetailRow()) })
        _state.update { it.copy(editing = ContactEditing(c, form, mine)) }
    }
    fun edit(f: ContactForm) = _state.update { s -> s.copy(editing = s.editing?.copy(form = f)) }
    fun toggleLink(id: String) = _state.value.editing?.let { e -> edit(e.form.copy(links = if (id in e.form.links) e.form.links - id else e.form.links + id)) }
    fun cancelEdit() = _state.update { it.copy(editing = null, error = "") }
    fun askDelete(on: Boolean) = _state.update { s -> s.copy(editing = s.editing?.copy(confirmDelete = on)) }
    fun goBack() = _state.update { s -> s.copy(editing = s.editing?.copy(similar = emptyList())) }

    fun save(confirm: Boolean = false) {
        val e = _state.value.editing ?: return
        val g = groupId ?: return
        if (e.form.name.isBlank()) { _state.update { it.copy(error = "Give them a name.") }; return }
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                when (val r = b.save(g, e.contact, e.mine, e.form, e.changeId, confirm)) {
                    is ContactSaved.Saved -> { _state.update { it.copy(editing = null, open = r.contact, busy = false) }; load() }
                    is ContactSaved.Similar -> _state.update { s -> s.copy(busy = false, editing = s.editing?.copy(similar = r.similar)) }
                }
            } catch (p: ShellProblem) {
                fail(p, "Could not save this contact.")
            }
        }
    }

    fun delete() {
        val c = _state.value.editing?.contact ?: return
        _state.update { it.copy(editing = null, open = null) }
        act { b, g -> b.delete(g, c.id) }
    }

    fun share(c: Contact) = act { b, g -> b.setShared(g, c, !c.shared) }

    fun export(c: Contact, notes: Boolean) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val text = b.vcard(g, c.id, notes)
                _state.update { it.copy(export = (c.name.replace(Regex("[^\\w -]+"), "").ifBlank { "contact" } + ".vcf") to text) }
            } catch (e: ShellProblem) {
                fail(e, "Could not export this contact.")
            }
        }
    }
    fun exported() = _state.update { it.copy(export = null) }

    fun startImport() = _state.update { it.copy(importing = ImportDraft()) }
    fun cancelImport() = _state.update { it.copy(importing = null, error = "") }
    fun importOptions(d: ImportDraft) = _state.update { it.copy(importing = d) }
    fun togglePick(i: Int) = _state.value.importing?.let { d -> importOptions(d.copy(picks = if (i in d.picks) d.picks - i else d.picks + i)) }

    /** The text of a chosen .vcf file: show what is in it, with look-alikes left unticked. */
    fun fileChosen(text: String) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val items = b.previewImport(g, text)
                val d = _state.value.importing ?: ImportDraft()
                _state.update { it.copy(importing = d.copy(vcard = text, items = items, done = "", picks = items.mapIndexedNotNull { i, x -> i.takeIf { x.similar.isEmpty() } }.toSet()), error = if (items.isEmpty()) "No contacts were found in that file." else "") }
            } catch (e: ShellProblem) {
                fail(e, "Could not read that file.")
            }
        }
    }
    fun fileProblem() = _state.update { it.copy(error = "Could not read that file.") }

    fun runImport() {
        val d = _state.value.importing ?: return
        val g = groupId ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val r = b.import(g, d.vcard, d.picks.sorted(), d.shared, d.addDuplicates, d.changeId)
                val left = if (r.skipped.isNotEmpty()) "; left out ${r.skipped.joinToString(", ")} because they look like contacts you can already see" else ""
                val done = "Added ${r.added.size}$left."
                _state.update { it.copy(importing = ImportDraft(done = done), busy = false) }
                load()
            } catch (e: ShellProblem) {
                fail(e, "Could not add these contacts.")
            }
        }
    }
}
