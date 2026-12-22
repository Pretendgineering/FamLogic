package org.famlogic.core.profiles

import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.CareCard
import org.famlogic.core.api.models.CareCardPick
import org.famlogic.core.api.models.ProfileKind
import org.famlogic.core.api.models.ProfileSection
import org.famlogic.core.session.ShellProblem

/** Care Cards: a link to only the details chosen, for a sitter or relative. Same starting points and wording as the web (web/src/lib/care.ts). */
object CareLabels {
    data class Template(val id: String, val label: String, val kinds: Set<ProfileKind>, val days: Int)

    /** Health is only ticked for people who look after the person; the person still chooses each detail. */
    val templates = listOf(
        Template("babysitter", "Babysitter", setOf(ProfileKind.health, ProfileKind.routines, ProfileKind.family, ProfileKind.likes), 2),
        Template("relative", "Relative looking after them", setOf(ProfileKind.health, ProfileKind.routines, ProfileKind.family, ProfileKind.likes, ProfileKind.school), 7),
        Template("teacher", "Teacher or school", setOf(ProfileKind.health, ProfileKind.family, ProfileKind.school), 30),
        Template("other", "Someone else", emptySet(), 2),
    )

    val expiryChoices = listOf(1 to "1 day", 2 to "2 days", 7 to "1 week", 30 to "30 days", 90 to "90 days")

    /** One line saying where a card stands. */
    fun status(c: CareCard, now: OffsetDateTime): String {
        if (c.revokedAt.isNotEmpty()) return "Stopped"
        if (!c.live) return "Expired"
        val left = maxOf(0L, Math.ceil(java.time.Duration.between(now, c.expiresAt).toMinutes() / 60.0).toLong())
        return if (left < 48) "Works for $left more ${if (left == 1L) "hour" else "hours"}" else "Works for ${Math.ceil(left / 24.0).toLong()} more days"
    }

    fun opened(c: CareCard) = "opened ${c.opened} ${if (c.opened == 1) "time" else "times"}"
}

data class CareDraft(
    val recipient: String = "",
    val template: String = "babysitter",
    val days: Int = 2,
    val allowPrint: Boolean = false,
    val ticked: Set<String> = emptySet(),
)

data class CareCardsState(
    val cards: List<CareCard> = emptyList(),
    val making: CareDraft? = null,
    val made: MadeCareCard? = null,
    val looking: CareLook? = null,
    val busy: Boolean = false,
    val error: String = "",
)

class CareCardsModel(
    private val backend: () -> ProfilesBackend?,
    private val scope: CoroutineScope,
    val now: () -> OffsetDateTime = { OffsetDateTime.now() },
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow(CareCardsState())
    val state: StateFlow<CareCardsState> = _state
    private var groupId: String? = null
    private var profileId: String? = null
    private var sections: List<ProfileSection> = emptyList()

    /** Gift ideas are never offered: a Care Card cannot include them. */
    fun offered(): List<ProfileSection> = sections.filter { it.kind != ProfileKind.gifts }

    fun open(groupId: String, profileId: String, sections: List<ProfileSection>) {
        if (this.profileId != profileId) _state.value = CareCardsState()
        this.groupId = groupId
        this.profileId = profileId
        this.sections = sections
        scope.launch { load() }
    }

    fun clear() { groupId = null; profileId = null; sections = emptyList(); _state.value = CareCardsState() }

    private suspend fun load() {
        val b = backend() ?: return
        val g = groupId ?: return
        val p = profileId ?: return
        try {
            val cards = b.careCards(g, p)
            _state.update { it.copy(cards = cards) }
        } catch (e: ShellProblem) {
            fail(e, "Could not load care cards.")
        }
    }

    private fun fail(e: ShellProblem, fallback: String) {
        if (e.signedOut) onSignedOut()
        _state.update { it.copy(busy = false, error = e.message ?: fallback) }
    }

    fun startMaking() = pick("babysitter", CareDraft())
    fun pickTemplate(id: String) = pick(id, _state.value.making ?: CareDraft())

    private fun pick(id: String, d: CareDraft) {
        val t = CareLabels.templates.first { it.id == id }
        val ticked = offered().filter { it.kind in t.kinds }.flatMap { s -> s.fields.map { it.id } }.toSet()
        _state.update { it.copy(making = d.copy(template = id, days = t.days, ticked = ticked), error = "") }
    }

    fun edit(d: CareDraft) = _state.update { it.copy(making = d.copy(recipient = d.recipient.take(80))) }
    fun toggle(fieldId: String) {
        val d = _state.value.making ?: return
        _state.update { it.copy(making = d.copy(ticked = if (fieldId in d.ticked) d.ticked - fieldId else d.ticked + fieldId)) }
    }
    fun cancelMaking() = _state.update { it.copy(making = null, error = "") }

    fun make() {
        val d = _state.value.making ?: return
        val g = groupId ?: return
        val p = profileId ?: return
        if (d.recipient.isBlank()) { _state.update { it.copy(error = "Say who this card is for.") }; return }
        if (d.ticked.isEmpty()) { _state.update { it.copy(error = "Tick at least one detail to include.") }; return }
        val picks = offered().map { s -> CareCardPick(s.id, s.fields.filter { it.id in d.ticked }.map { it.id }) }.filter { it.fields.isNotEmpty() }
        _state.update { it.copy(busy = true, error = "") }
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val made = b.makeCareCard(g, p, d.recipient.trim(), d.template, picks, d.days, d.allowPrint)
                _state.update { it.copy(making = null, made = made, busy = false) }
                load()
            } catch (e: ShellProblem) {
                fail(e, "Could not make this card.")
            }
        }
    }

    fun done() = _state.update { it.copy(made = null) }

    fun look(c: CareCard) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                _state.update { it.copy(looking = b.lookAtCareCard(g, c), error = "") }
            } catch (e: ShellProblem) {
                fail(e, "Could not open the preview.")
            }
        }
    }

    fun closeLook() = _state.update { it.copy(looking = null) }

    fun stop(c: CareCard) {
        val g = groupId ?: return
        scope.launch {
            val b = backend() ?: return@launch
            try {
                b.stopCareCard(g, c.id)
                _state.update { it.copy(looking = null) }
                load()
            } catch (e: ShellProblem) {
                fail(e, "Could not stop this card.")
            }
        }
    }
}
