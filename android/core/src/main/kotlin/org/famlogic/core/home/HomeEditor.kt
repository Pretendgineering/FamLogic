package org.famlogic.core.home

import java.time.LocalDate
import java.time.LocalDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.session.ShellBackend
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.session.Starter
import org.famlogic.core.session.StarterOffer
import org.famlogic.core.session.StarterTile
import org.famlogic.core.ui.UiMode

/** A short message to show above Home. */
data class Notice(val error: Boolean, val text: String)

/** The Home of the group in view. */
sealed interface HomeState {
    data object Loading : HomeState
    data class Failed(val message: String) : HomeState

    /**
     * [saved] is false while this is only the starting Home, not one the person saved.
     * [preview] is the layout drawn while a tile is being dragged; [announce] is spoken to screen readers.
     */
    data class Ready(
        val grid: HomeGrid,
        val managed: Boolean,
        val saved: Boolean,
        val arranging: Boolean = false,
        val undo: List<HomeGrid> = emptyList(),
        val preview: HomeGrid? = null,
        val starters: StarterOffer? = null,
        val starterChoice: String? = null,
        val notice: Notice? = null,
        val announce: String = "",
        /** A page the person's rules offer (Suggest). Nothing moves until they accept. */
        val suggestion: Int? = null,
        /** A page to scroll to now (the rules chose it, or the person accepted a suggestion); the screen clears it once it has gone there. */
        val goTo: Int? = null,
    ) : HomeState {
        val choosing: Boolean get() = starters != null
        val chosenStarter: Starter? get() = starters?.templates?.firstOrNull { it.id == starterChoice }

        /** What to draw: a drag in progress, else the starter being previewed, else the layout. */
        val shown: HomeGrid
            get() = preview ?: chosenStarter?.let { HomeEditor.placeStarter(grid.columns, grid.pageRows, it.tiles) } ?: grid
    }
}

/**
 * Everything a person can do to their Home: choose a starter, arrange (move, remove, add, compact, undo) and have it
 * saved. The same behaviour as the web client: changes save a moment after they stop, a layout changed elsewhere is
 * reloaded, and a change made offline stays on screen until the connection returns.
 */
class HomeEditor(
    private val backend: () -> ShellBackend?,
    private val scope: CoroutineScope,
    private val saveDelayMs: Long = 500,
    private val onSignedOut: () -> Unit = {},
) {
    private val _state = MutableStateFlow<HomeState>(HomeState.Loading)
    val state: StateFlow<HomeState> = _state

    private var key: Triple<String, Surface, UiMode>? = null
    private var version = 0L
    private var dirty = false
    private var saveJob: Job? = null
    private var loadJob: Job? = null

    /** The kinds of day (id and name) a page rule can name; empty until asked for, or when they cannot be read. */
    private val _kinds = MutableStateFlow<List<Pair<String, String>>>(emptyList())
    val kinds: StateFlow<List<Pair<String, String>>> = _kinds

    private fun ready() = _state.value as? HomeState.Ready
    private fun edit(f: (HomeState.Ready) -> HomeState.Ready) = _state.update { if (it is HomeState.Ready) f(it) else it }

    /** Forget the Home shown (another group, or signed out). Anything unsaved is sent first. */
    fun reset() {
        flushNow()
        loadJob?.cancel()
        key = null
        _state.value = HomeState.Loading
    }

    fun load(groupId: String, surface: Surface, mode: UiMode) {
        val k = Triple(groupId, surface, mode)
        if (k == key && _state.value is HomeState.Ready) return
        flushNow()
        key = k
        _state.value = HomeState.Loading
        loadJob?.cancel()
        loadJob = scope.launch { fetch(k, notice = null) }
    }

    private suspend fun fetch(k: Triple<String, Surface, UiMode>, notice: Notice?) {
        val b = backend() ?: return
        val (groupId, surface, mode) = k
        val next = try {
            val saved = b.home(groupId, surface, mode)
            if (saved != null) {
                version = saved.version
                HomeState.Ready(saved.grid, saved.managed, saved = true, notice = notice)
            } else {
                version = 0
                val offer = b.starters(groupId)?.takeIf { it.templates.isNotEmpty() }
                HomeState.Ready(
                    HomeGrid.starting(surface), managed = false, saved = false, notice = notice,
                    starters = offer, starterChoice = offer?.suggested,
                )
            }
        } catch (e: ShellProblem) {
            if (e.signedOut) { onSignedOut(); return }
            HomeState.Failed(e.message ?: "Could not load your Home.")
        }
        if (key == k) _state.value = next
    }

    // ---- starters ----------------------------------------------------------

    fun chooseStarter(id: String) = edit { it.copy(starterChoice = id) }

    fun useStarter() {
        val r = ready() ?: return
        val chosen = r.chosenStarter ?: return
        val grid = placeStarter(r.grid.columns, r.grid.pageRows, chosen.tiles)
        _state.value = r.copy(grid = grid, saved = true, starters = null, starterChoice = null, undo = emptyList(), announce = "${chosen.label} layout chosen.")
        scheduleSave()
    }

    fun notNow() = edit { it.copy(starters = null, starterChoice = null) }

    // ---- arranging ---------------------------------------------------------

    fun arrange(on: Boolean) {
        if (!on) flushNow()
        edit { if (it.managed) it else it.copy(arranging = on, preview = null) }
    }

    /** Show where a dragged tile would land, without changing anything yet. Null clears it. */
    fun previewMove(id: String, col: Int, row: Int) = edit { r ->
        r.copy(preview = if (r.arranging) HomeGridEngine.move(r.grid, id, col, row).layout else null)
    }

    fun cancelDrag() = edit { it.copy(preview = null) }

    /** Drop: keep where the preview put it. */
    fun drop(id: String, col: Int, row: Int) {
        val r = ready() ?: return
        val res = HomeGridEngine.move(r.grid, id, col, row)
        if (res.mode == MoveMode.Unchanged || res.mode == MoveMode.Refused) { cancelDrag(); return }
        commit(res.layout, describeMove(id, res.layout))
    }

    /** One cell in a direction, for the keyboard (Alt and arrows) and for screen reader actions. */
    fun nudge(id: String, dCol: Int, dRow: Int) {
        val r = ready() ?: return
        if (!r.arranging) return
        val item = r.grid.items.firstOrNull { it.id == id } ?: return
        val res = HomeGridEngine.move(r.grid, id, item.col + dCol, item.row + dRow)
        if (res.mode == MoveMode.Unchanged) return
        commit(res.layout, describeMove(id, res.layout))
    }

    fun remove(id: String) {
        val r = ready() ?: return
        val label = labelOf(r.grid.items.firstOrNull { it.id == id }?.tile ?: return)
        commit(HomeGridEngine.remove(r.grid, id).layout, "$label removed.")
    }

    /** Set one of a tile's own settings; a null value goes back to the catalog's default. Other keys (including ones this client has no screen for) are kept. */
    fun setSetting(id: String, key: String, value: Any?) {
        val r = ready() ?: return
        val item = r.grid.items.firstOrNull { it.id == id } ?: return
        val next = if (value == null) item.settings - key else item.settings + (key to value)
        if (next == item.settings) return
        commit(r.grid.copy(items = r.grid.items.map { if (it.id == id) it.copy(settings = next) else it }), "${labelOf(item.tile)} changed.")
    }

    fun compact() {
        val r = ready() ?: return
        val res = HomeGridEngine.compact(r.grid)
        if (res.mode == MoveMode.Unchanged) { edit { it.copy(announce = "Already packed.") }; return }
        commit(res.layout, "Tiles packed upward.")
    }

    fun undo() {
        val r = ready() ?: return
        val prev = r.undo.lastOrNull() ?: return
        _state.value = r.copy(grid = prev, undo = r.undo.dropLast(1), preview = null, announce = "Undone.")
        scheduleSave()
    }

    fun add(tile: String, size: String) {
        val r = ready() ?: return
        val (w, h) = size.split("x").map(String::toInt)
        val n = r.grid.items.count { it.tile == tile } + 1
        val res = HomeGridEngine.add(r.grid, "$tile-${System.currentTimeMillis().toString(36)}$n", tile, w, h)
        if (res.mode == MoveMode.Refused) { edit { it.copy(notice = Notice(true, "There is no room for that tile.")) }; return }
        commit(res.layout, "${labelOf(tile)} added.")
    }

    /** Names a page; an empty name makes it "Page N" again. */
    fun renamePage(page: Int, name: String) {
        val r = ready() ?: return
        val next = r.grid.withPageName(page, name)
        if (next != r.grid) commit(next, "${next.pageLabel(page)} named.")
    }

    // ---- pages by time of day ----------------------------------------------

    /** Replaces the page rules; off with no rules goes back to having none. */
    fun setRules(next: PageRules) {
        val r = ready() ?: return
        val rules = next.copy(rules = next.rules.take(PageRulesLogic.MAX_RULES).map { it.copy(page = it.page.coerceIn(0, HomeGrid.MAX_PAGE_NAMES - 1)) })
        commit(r.grid.copy(pageRules = if (rules.mode == "off" && rules.rules.isEmpty()) null else rules), "Page rules changed.")
    }

    fun loadKinds() {
        val g = key?.first ?: return
        scope.launch { backend()?.let { _kinds.value = it.dayKindsToday(g, LocalDate.now().toString()).kinds } }
    }

    /**
     * Applies the rules now: Automatic scrolls to the page, Suggest offers it. Called when Home opens and when the person returns to it,
     * never while arranging or choosing a starter, and it never moves a tile.
     */
    fun applyRules(now: LocalDateTime = LocalDateTime.now()) {
        val r = ready() ?: return
        edit { it.copy(suggestion = null) }
        val rules = r.grid.pageRules
        if (rules == null || rules.mode == "off" || r.arranging || r.choosing || r.shown.pages < 2) return
        val g = key?.first ?: return
        scope.launch {
            val kind = if (PageRulesLogic.usesKind(rules)) backend()?.dayKindsToday(g, now.toLocalDate().toString())?.today else null
            val cur = ready() ?: return@launch
            if (cur.arranging || cur.choosing) return@launch
            val page = PageRulesLogic.pick(cur.grid.pageRules, now, kind, cur.shown.pages) ?: return@launch
            edit { if (rules.mode == "automatic") it.copy(goTo = page) else it.copy(suggestion = page) }
        }
    }

    fun acceptSuggestion() = edit { it.copy(goTo = it.suggestion, suggestion = null) }
    fun dismissSuggestion() = edit { it.copy(suggestion = null) }
    fun wentTo() = edit { it.copy(goTo = null) }

    private fun commit(next: HomeGrid, said: String) {
        edit { it.copy(undo = it.undo + it.grid, grid = next, preview = null, announce = said) }
        scheduleSave()
    }

    // ---- saving ------------------------------------------------------------

    private fun scheduleSave() {
        dirty = true
        saveJob?.cancel()
        saveJob = scope.launch { delay(saveDelayMs); save() }
    }

    /** Send anything unsaved now (leaving the screen, finishing arranging). */
    fun flushNow() {
        if (!dirty) return
        saveJob?.cancel()
        saveJob = scope.launch { save() }
    }

    /** Try again after the connection returns. */
    fun retry() { if (dirty) flushNow() }

    private suspend fun save() {
        if (!dirty) return
        val b = backend() ?: return
        val k = key ?: return
        val grid = ready()?.grid ?: return
        dirty = false
        try {
            version = b.saveHome(k.first, k.second, k.third, version, grid)
            edit { it.copy(notice = null) }
        } catch (e: ShellProblem) {
            when {
                e.signedOut -> onSignedOut()
                e.conflict -> fetch(k, Notice(true, "Your Home was changed somewhere else, so it was reloaded. Your last change was not kept."))
                e.offline -> { dirty = true; edit { it.copy(notice = Notice(false, "You are offline. Your change is on this screen only until the connection returns.")) } }
                else -> fetch(k, Notice(true, e.message ?: "Could not save your Home."))
            }
        }
    }

    companion object {
        fun labelOf(tile: String) = TileCatalog.find(tile)?.label ?: tile

        /** Words for a screen reader after a move. */
        fun describeMove(id: String, grid: HomeGrid): String {
            val item = grid.items.first { it.id == id }
            return "${labelOf(item.tile)} moved to column ${item.col + 1}, row ${item.row % grid.pageRows + 1}, page ${item.row / grid.pageRows + 1}."
        }

        /**
         * Turn a starter template into a layout for this screen. Where tiles land is decided by the same grid
         * engine as everything else, so the result always passes the server's rules. A tile wider than the screen
         * is narrowed to fit, never dropped silently.
         */
        fun placeStarter(columns: Int, pageRows: Int, tiles: List<StarterTile>): HomeGrid {
            var l = HomeGrid(columns, pageRows, emptyList())
            val seen = mutableMapOf<String, Int>()
            for (t in tiles) {
                val (w, h) = t.size.split("x").map(String::toInt)
                val n = (seen[t.tile] ?: 0) + 1
                seen[t.tile] = n
                val r = HomeGridEngine.add(l, "${t.tile}-$n", t.tile, minOf(w, columns), minOf(h, pageRows))
                if (r.mode != MoveMode.Refused) l = r.layout
            }
            return l
        }
    }
}
