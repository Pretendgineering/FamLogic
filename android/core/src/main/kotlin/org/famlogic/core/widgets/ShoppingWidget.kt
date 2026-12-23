package org.famlogic.core.widgets

import org.famlogic.core.api.models.Task
import org.famlogic.core.home.TileRules

/** What a Shopping lists widget on another launcher says. Each state is plain words; none shows anything it should not. */
sealed interface ShoppingBody {
    data object SignedOut : ShoppingBody
    data object NoGroup : ShoppingBody
    data object Offline : ShoppingBody
    data object NoAccess : ShoppingBody
    /** There is no list with anything left on it. */
    data object Nothing : ShoppingBody
    /** [items] is empty when the widget is set to hide the items and show only how many are left. */
    data class List(val title: String?, val open: Int, val items: kotlin.collections.List<String>, val more: Int) : ShoppingBody
}

object ShoppingWidget {
    const val MAX_LINES = 6

    fun empty(body: ShoppingBody) = when (body) {
        ShoppingBody.SignedOut -> "Sign in to FamLogic to see your shopping list."
        ShoppingBody.NoGroup -> "Open FamLogic and choose a group."
        ShoppingBody.Offline -> "Cannot reach the server. Check the connection and try again."
        ShoppingBody.NoAccess -> "You can no longer see these lists."
        ShoppingBody.Nothing -> "Nothing to buy."
        is ShoppingBody.List -> ""
    }

    /** The shopping checklist the Home tile would pick: the first whose title says shop or grocer, else the first checklist. Items still to tick, in list order. */
    fun body(checklists: kotlin.collections.List<Task>, showItems: Boolean, max: Int = MAX_LINES): ShoppingBody {
        val list = TileRules.shoppingList(checklists, "") ?: return ShoppingBody.Nothing
        if (list.open == 0) return ShoppingBody.Nothing
        if (!showItems) return ShoppingBody.List(null, list.open, emptyList(), 0)
        val shown = list.lines.take(max)
        return ShoppingBody.List(list.title, list.open, shown, list.open - shown.size)
    }

    fun countWords(open: Int) = if (open == 1) "1 item to buy" else "$open items to buy"
}
