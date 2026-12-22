package org.famlogic.feature.shell

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import org.famlogic.core.sync.SyncState
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * What still works with no connection and what waits, the web's offline banner words (spec 04D, 12.7).
 * The first line names what waits today (Tasks and Chores); it grows as more screens keep their changes.
 */
val OFFLINE_NOTES = listOf(
    "Adding a task, ticking tasks or checklist items and marking a chore done are kept on this device and sent when the connection returns. Other changes need a connection.",
    "Things that need a connection, such as permission changes, say so before you try them.",
    "Messages you write stay marked pending until the server confirms them.",
    "Locations are the last ones received, with their time, not live positions.",
    "Emergency alerts cannot be confirmed as delivered while you are offline.",
)

/** Shown whenever the device or the live stream is offline; the count says how many changes wait to be sent. */
@Composable
fun OfflineBanner(pending: Int, modifier: Modifier = Modifier) {
    var open by rememberSaveable { mutableStateOf(false) }
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("field"))
    Column(modifier.fillMaxWidth().background(c.surface2, shape).border(2.dp, c.accent, shape).semantics { stateDescription = if (open) "Expanded" else "Collapsed" }) {
        Row(
            Modifier.fillMaxWidth().clickable(role = Role.Button, onClickLabel = if (open) "Hide what still works" else "Show what still works") { open = !open }
                .padding(horizontal = Fam.space(4), vertical = Fam.space(3)),
            horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically,
        ) {
            FamText("Offline", weight = FontWeight.SemiBold)
            FamText(if (pending == 0) "nothing waiting" else "$pending waiting to send", style = FamTextStyle.Hint, color = c.muted)
        }
        if (open) Column(Modifier.padding(start = Fam.space(4), end = Fam.space(4), bottom = Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
            for (n in OFFLINE_NOTES) FamText(n, style = FamTextStyle.Hint)
        }
    }
}

/** A small still line: Live updates on, connecting or reconnecting, and how many changes were seen. */
@Composable
fun LiveLine(sync: SyncState, modifier: Modifier = Modifier) {
    val seen = sync.changesWords()
    FamText("Live updates: ${sync.liveWords}" + if (seen.isNotEmpty()) " \u00B7 $seen" else "", style = FamTextStyle.Hint, color = Fam.colors.muted, modifier = modifier)
}

/** What a waiting change was, in words, for the review list. */
fun describeChange(kind: String) = when (kind) {
    "task.create" -> "Adding a task"
    "task.complete" -> "Ticking a task"
    "task.item" -> "Ticking a checklist item"
    "chore.complete" -> "Marking a chore done"
    else -> "A change"
}

/** Changes the server did not accept after they waited on the device, each with its reason, until the person has seen it. */
@Composable
fun RejectedChanges(rows: List<org.famlogic.core.sync.Outbox.Row>, onDismiss: (String) -> Unit, modifier: Modifier = Modifier) {
    Column(modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        for (r in rows) {
            org.famlogic.core.ui.FamBanner(org.famlogic.core.ui.BannerKind.Error, "${describeChange(r.command.kind)} was not accepted. ${r.command.reason.orEmpty()}")
            org.famlogic.core.ui.FamButton("Dismiss", { onDismiss(r.key) }, kind = org.famlogic.core.ui.ButtonKind.Secondary)
        }
    }
}
