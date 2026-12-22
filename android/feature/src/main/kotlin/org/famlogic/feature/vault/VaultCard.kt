package org.famlogic.feature.vault

import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle
import org.famlogic.core.vault.VaultModel

/** The vault, for Group Admins (the same words as the web Vault card). */
@Composable
fun VaultCard(model: VaultModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    FamCard(title = "Vault") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (!s.loaded) { FamSkeleton(lines = 3); return@FamCard }
        FamText(
            "Shared tasks are kept as readable notes in the vault folder on the server. Changes made to a note there run as the person you choose, with that person's permissions. Who owns a task, who can see it and what is ticked off are changed in the app.",
            style = FamTextStyle.Hint, color = c.muted,
        )
        FamText("Edits in the vault run as", weight = FontWeight.SemiBold)
        FamChoice("Nobody (read-only copy)", selected = s.choice.isEmpty(), onSelect = { model.choose("") })
        for (p in s.people) FamChoice(p.name, selected = s.choice == p.membershipId, onSelect = { model.choose(p.membershipId) })
        FamText("With nobody chosen, edits made in the vault are not applied; they are kept here for review.", style = FamTextStyle.Hint, color = c.muted)
        FamButton("Save", { model.save() }, busy = s.busy == "save", enabled = s.changed && s.busy.isEmpty())
        if (s.editor.isNotEmpty()) FamText("Currently ${s.editorName}.", style = FamTextStyle.Hint, color = c.muted)
        FamText("Edits waiting for review", weight = FontWeight.SemiBold)
        if (s.reviews.isEmpty()) FamText("Nothing is waiting.", style = FamTextStyle.Hint, color = c.muted)
        for (r in s.reviews) {
            FamText(r.path, weight = FontWeight.Bold)
            FamText(r.reason)
            FamText("Your version is kept at ${r.copyPath}", style = FamTextStyle.Hint, color = c.muted)
            FamButton("Mark handled", { model.handled(r) }, kind = ButtonKind.Secondary, busy = s.busy == r.id, enabled = s.busy.isEmpty(),
                modifier = Modifier.semantics { contentDescription = "Mark handled: ${r.path}" })
        }
    }
}
