package org.famlogic.core.profiles

import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.PetCareEntry
import org.famlogic.core.api.models.Profile
import org.famlogic.core.api.models.ProfileDetail
import org.famlogic.core.api.models.ProfileFieldInput
import org.famlogic.core.api.models.ProfileKind
import org.famlogic.core.api.models.ProfileSection
import org.famlogic.core.session.ShellProblem

/** A card being made or changed. [profile] is null for a new one. */
data class CardEditing(val profile: Profile?, val form: CardForm, val confirmDelete: Boolean = false)

data class FieldRow(val id: String?, val label: String, val value: String)

/** A section being made ([section] null, [kind] set) or changed. */
data class SectionEditing(val kind: ProfileKind, val section: ProfileSection?, val title: String, val rows: List<FieldRow>, val confirmDelete: Boolean = false)

data class ProfilesState(
    val loading: Boolean = true,
    val list: List<Profile> = emptyList(),
    val names: Map<String, String> = emptyMap(),
    val open: ProfileDetail? = null,
    val care: List<PetCareEntry> = emptyList(),
    /** Someone logged the same thing a moment ago; waiting for the person to say log it again or cancel. */
    val recent: Pair<PetCareEntry.Kind, PetCareEntry>? = null,
    val addingSection: Boolean = false,
    val editingCard: CardEditing? = null,
    val editingSection: SectionEditing? = null,
    val busy: Boolean = false,
    val error: String = "",
    /** Pictures already fetched, by photo id; a card whose photo is not here shows its emoji or letter. */
    val photos: Map<String, ByteArray> = emptyMap(),
) {
    val people get() = list.filter { it.species.isEmpty() }
    val pets get() = list.filter { it.species.isNotEmpty() }
}

/** Profiles: a card for each person in the family, with or without an account, and for each pet. */
class ProfilesModel(
    private val backend: () -> ProfilesBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(ProfilesState())
    val state: StateFlow<ProfilesState> = _state
    var groupId: String? = null
        private set

    fun open(groupId: String) {
        if (this.groupId != groupId) _state.value = ProfilesState()
        this.groupId = groupId
        scope.launch {
            val b = backend() ?: return@launch
            runCatching { b.members(groupId) }.onSuccess { n -> _state.update { it.copy(names = n) } }
            load()
        }
    }

    fun clear() { groupId = null; _state.value = ProfilesState() }

    private suspend fun load(keepError: Boolean = false) {
        val b = backend() ?: return
        val g = groupId ?: return
        try {
            val list = b.list(g)
            val open = _state.value.open?.let { o -> runCatching { b.detail(g, o.profile.id) }.getOrNull() }
            val care = if (open != null && open.profile.species.isNotEmpty()) runCatching { b.care(g, open.profile.id) }.getOrDefault(emptyList()) else emptyList()
            _state.update { it.copy(list = list, open = open, care = care, loading = false, error = if (keepError) it.error else "") }
        } catch (e: ShellProblem) {
            fail(e, "Could not load profiles.")
        }
    }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(loading = false, busy = false, error = e.message ?: fallback) }
    }

    private fun act(block: suspend (ProfilesBackend, String) -> Unit) {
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

    fun show(p: Profile) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val d = b.detail(g, p.id)
                val care = if (p.species.isNotEmpty()) runCatching { b.care(g, p.id) }.getOrDefault(emptyList()) else emptyList()
                _state.update { it.copy(open = d, care = care, recent = null, error = "") }
            } catch (e: ShellProblem) {
                fail(e, "Could not open this profile.")
            }
        }
    }

    private val asked = mutableSetOf<String>()

    /** Fetch a card's picture once (the server keeps each photo under its own id, so it never changes). */
    fun loadPhoto(p: Profile) {
        val g = groupId ?: return
        val id = p.photo
        if (id.isEmpty() || id in _state.value.photos || !asked.add(id)) return
        scope.launch {
            val bytes = backend()?.photo(g, id)
            if (bytes == null) asked.remove(id) else _state.update { it.copy(photos = it.photos + (id to bytes)) }
        }
    }

    /** Keep a new square photo (or take it off with null) at once, apart from the rest of the card. */
    fun keepPhoto(p: Profile, jpeg: ByteArray?) {
        val g = groupId ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val saved = b.setPhoto(g, p, jpeg)
                _state.update { s ->
                    s.copy(
                        busy = false,
                        editingCard = s.editingCard?.takeIf { it.profile?.id == saved.id }?.copy(profile = saved),
                        list = s.list.map { if (it.id == saved.id) saved else it },
                        open = s.open?.takeIf { it.profile.id == saved.id }?.copy(profile = saved) ?: s.open,
                    )
                }
                load()
            } catch (e: ShellProblem) {
                fail(e, "Could not keep this photo.")
            }
        }
    }

    fun back() = _state.update { it.copy(open = null, care = emptyList(), recent = null, addingSection = false, error = "") }

    // Cards
    fun newCard() = _state.update { it.copy(editingCard = CardEditing(null, CardForm())) }
    fun newPet() = _state.update { it.copy(editingCard = CardEditing(null, CardForm(species = "Dog"))) }
    fun changeCard(p: Profile) = _state.update {
        it.copy(editingCard = CardEditing(p, CardForm(p.name, p.preferredName, p.pronouns, p.birthday, p.emoji, p.species)))
    }
    fun editCard(f: CardForm) = _state.update { s -> s.copy(editingCard = s.editingCard?.copy(form = f)) }
    fun askDeleteCard() = _state.update { s -> s.copy(editingCard = s.editingCard?.copy(confirmDelete = true)) }
    fun cancelCard() = _state.update { it.copy(editingCard = null) }

    fun saveCard() {
        val e = _state.value.editingCard ?: return
        if (e.form.name.isBlank()) return
        _state.update { it.copy(editingCard = null) }
        act { b, g ->
            val saved = if (e.profile == null) b.create(g, e.form) else b.edit(g, e.profile, e.form)
            _state.update { s -> s.copy(open = null) }
            val d = b.detail(g, saved.id)
            _state.update { s -> s.copy(open = d) }
        }
    }

    fun deleteCard() {
        val p = _state.value.editingCard?.profile ?: return
        _state.update { it.copy(editingCard = null, open = null) }
        act { b, g -> b.delete(g, p.id) }
    }

    fun memorial(p: Profile) = act { b, g -> b.memorial(g, p, !p.memorial) }

    // Sections
    fun startAddSection() = _state.update { it.copy(addingSection = true) }
    fun cancelAddSection() = _state.update { it.copy(addingSection = false) }
    fun newSection(kind: ProfileKind) {
        val info = ProfileKinds.info(kind)
        _state.update { it.copy(addingSection = false, editingSection = SectionEditing(kind, null, "", info.starters.map { s -> FieldRow(null, s, "") })) }
    }
    fun changeSection(s: ProfileSection) = _state.update {
        it.copy(editingSection = SectionEditing(s.kind, s, s.title, s.fields.map { f -> FieldRow(f.id, f.label, f.value) }))
    }
    fun editSection(e: SectionEditing) = _state.update { it.copy(editingSection = e) }
    fun cancelSection() = _state.update { it.copy(editingSection = null) }
    fun askDeleteSection() = _state.update { s -> s.copy(editingSection = s.editingSection?.copy(confirmDelete = true)) }

    fun saveSection() {
        val e = _state.value.editingSection ?: return
        val open = _state.value.open ?: return
        val rows = e.rows.filter { it.label.isNotBlank() || it.value.isNotBlank() }
        _state.update { it.copy(editingSection = null) }
        act { b, g ->
            if (e.section == null) b.addSection(g, open.profile.id, e.kind, e.title, rows.map { it.label to it.value })
            else b.editSection(g, e.section, e.title, rows.map { ProfileFieldInput(it.label.trim(), it.value.trim(), it.id) })
        }
    }

    fun deleteSection() {
        val s = _state.value.editingSection?.section ?: return
        _state.update { it.copy(editingSection = null) }
        act { b, g -> b.deleteSection(g, s.id) }
    }

    // Pet care
    fun log(kind: PetCareEntry.Kind, confirm: Boolean = false) {
        val g = groupId ?: return
        val pet = _state.value.open?.profile ?: return
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                when (val r = b.logCare(g, pet.id, kind, confirm)) {
                    is CareResult.Logged -> _state.update { it.copy(recent = null, care = listOf(r.entry) + it.care) }
                    is CareResult.Recent -> _state.update { it.copy(recent = kind to r.entry) }
                }
            } catch (e: ShellProblem) {
                fail(e, "Could not log that.")
            }
            _state.update { it.copy(busy = false) }
        }
    }
    /** Reads the care history again, after something outside the model (a vet visit) added to it. */
    fun reloadCare() {
        val g = groupId ?: return
        val pet = _state.value.open?.profile ?: return
        scope.launch {
            val b = backend() ?: return@launch
            val care = runCatching { b.care(g, pet.id) }.getOrNull() ?: return@launch
            _state.update { if (it.open?.profile?.id == pet.id) it.copy(care = care) else it }
        }
    }
    fun cancelRecent() = _state.update { it.copy(recent = null) }

    fun name(id: String) = _state.value.names[id] ?: "someone"
}
