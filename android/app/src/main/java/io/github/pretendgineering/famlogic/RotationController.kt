package io.github.pretendgineering.famlogic

/** Home's content turn; a pending candidate must remain in its snap region before it is applied. */
internal class RotationController(initialTurn: Int, enabled: Boolean) {
    var turn: Int = initialTurn
        private set
    private var enabled = enabled
    private var pending: Int? = null
    private var latest: Int? = null

    fun setEnabled(value: Boolean): Boolean {
        enabled = value
        pending = null
        return if (value) latest?.let { observe(it) } ?: false else false
    }

    /** Returns true only when a new candidate needs a stabilization timer. */
    fun observe(degrees: Int): Boolean {
        latest = degrees.takeIf { it in 0..359 }
        if (!enabled || latest == null) {
            pending = null
            return false
        }
        val candidate = Upright.snap(degrees, turn)
        if (candidate == turn) {
            pending = null
            return false
        }
        if (candidate == pending) return false
        pending = candidate
        return true
    }

    fun settle(): Int {
        if (enabled) pending?.let { turn = it }
        pending = null
        return turn
    }

    fun cancel() { pending = null }
}
