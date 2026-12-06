package io.github.pretendgineering.famlogic

import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue

/**
 * FamLogic modules. The family's admin switches them on or off on the server
 * (web console → Settings → Modules); the server lists the ones that are on as
 * "module:<id>" features, and the app hides the rest.
 */
object Modules {
    const val THEREABOUTS = "thereabouts" // location sharing, SOS, fences, trips
    const val CHAT = "chat"
    const val CALENDAR = "calendar"
    const val TODOS = "todos"
    const val CHORES = "chores"
    const val MEALS = "meals"
    const val ROUTINES = "routines"
    const val DISPLAY = "display"

    /** Modules hidden on this phone by its owner (Settings → Look and Feel). */
    var hidden by androidx.compose.runtime.mutableStateOf<Set<String>>(emptySet())

    /** A server from before modules (no "modules" feature) is all MapShare. */
    fun on(features: Set<String>?, id: String): Boolean =
        !hiddenHere(id) && (features == null || "modules" !in features || "module:$id" in features)

    /** For modules newer than Map: only when the server says it's on. */
    fun has(features: Set<String>?, id: String): Boolean = !hiddenHere(id) && features != null && "module:$id" in features

    /** Hidden on this phone: To-Do, Chores and Routines go with Tasks. */
    private fun hiddenHere(id: String): Boolean = id in hidden || (id in listOf(TODOS, CHORES, ROUTINES) && "tasks" in hidden)
}
