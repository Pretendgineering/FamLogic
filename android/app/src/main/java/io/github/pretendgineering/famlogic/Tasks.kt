package io.github.pretendgineering.famlogic

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

/** Tasks' part names, as the family calls them. */
fun taskPartName(t: Tab): String = when (t) {
    Tab.Lists -> "To-dos & lists"
    Tab.Chores -> Access.name("chores")
    Tab.Routines -> Access.name("routines")
    else -> ""
}

/**
 * Tasks: everything to do in one place. Its parts (To-Do and lists, Chores, Routines) are tabs
 * along the top; each is the same screen it always was. The status bar's space is taken here, so
 * each part's own top bar sits right under the tabs.
 */
@Composable
fun TasksScreen(prefs: Prefs, parts: List<Tab>) {
    if (parts.isEmpty()) return
    val part = TasksNav.part?.takeIf { it in parts } ?: parts.first()
    Column(Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.statusBars)) {
        if (parts.size > 1) {
            Row(
                Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 12.dp, vertical = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                parts.forEach { t ->
                    FilterChip(
                        selected = t == part,
                        onClick = { TasksNav.part = t },
                        label = { Text(taskPartName(t)) },
                        leadingIcon = { TabIcon(t, t == part, 18.dp) },
                    )
                }
            }
        }
        Box(Modifier.weight(1f)) {
            when (part) {
                Tab.Lists -> ListsScreen(prefs)
                Tab.Chores -> ChoreBoardScreen(prefs)
                Tab.Routines -> RoutinesScreen(prefs)
                else -> {}
            }
        }
    }
}
