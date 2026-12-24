package org.famlogic.feature.people

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.stateDescription
import org.famlogic.core.people.PeopleWords
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.collectAsState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.api.models.Member
import org.famlogic.core.people.PeopleModel
import org.famlogic.core.people.PeopleState
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Who is in the group. Group Admins can also invite, approve or decline, and change roles. */
@Composable
fun PeopleCard(group: GroupMembership, model: PeopleModel, onShare: (String) -> Unit = rememberShare(), onCopy: (String) -> Unit = rememberCopy()) {
    val s by model.state.collectAsState()
    PeopleContent(group, s, model, onShare, onCopy)
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PeopleContent(group: GroupMembership, s: PeopleState, model: PeopleModel, onShare: (String) -> Unit, onCopy: (String) -> Unit) {
    FamCard(title = "People in ${group.groupName}") {
        if (s.loading) FamSkeleton(lines = 3)
        for ((sec, list) in PeopleWords.grouped(s.members)) {
            FamText(sec.title, style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
            FamText(sec.note, style = FamTextStyle.Hint, color = Fam.colors.muted)
            Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for (m in list) MemberRow(m, s.members.indexOf(m), group, s, model)
            }
        }
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (group.isGroupAdmin) Invite(s, model, onShare, onCopy)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun MemberRow(m: Member, index: Int, group: GroupMembership, s: PeopleState, model: PeopleModel) {
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("tile"))
    val waiting = m.awaitingApproval == true
    val open = s.open == m.membershipId || waiting
    val role = if (m.isGroupAdmin) "Group admin" else s.roleLabel(m.preset).takeIf { m.preset != null }.orEmpty()
    val color = PeopleWords.colorOf(s.colors[m.membershipId], index)
    val ink = if (PeopleWords.lightInk(color)) androidx.compose.ui.graphics.Color(0xFF1B1B1B) else androidx.compose.ui.graphics.Color.White
    Column(
        Modifier.fillMaxWidth().background(c.surface, shape).border(1.dp, c.line, shape).padding(Fam.space(3)),
        verticalArrangement = Arrangement.spacedBy(Fam.space(2)),
    ) {
        Row(
            Modifier.fillMaxWidth().defaultMinSize(minHeight = maxOf(Fam.sizes.controlMin, 48.dp))
                .semantics(mergeDescendants = true) { contentDescription = m.displayName + if (role.isNotEmpty()) ", $role" else ""; stateDescription = if (open) "Open" else "Closed" }
                .clickable(role = Role.Button, onClickLabel = if (open) "Close ${m.displayName}" else "Open ${m.displayName}") { model.toggle(m.membershipId) },
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2)),
        ) {
            Box(Modifier.size(40.dp).background(androidx.compose.ui.graphics.Color(android.graphics.Color.parseColor(color)), CircleShape), contentAlignment = Alignment.Center) {
                FamText(PeopleWords.letter(m.displayName), weight = FontWeight.Bold, color = ink)
            }
            FamText(m.displayName, weight = FontWeight.Bold, modifier = Modifier.weight(1f))
            if (role.isNotEmpty()) FamText(role, style = FamTextStyle.Hint, color = c.secondary, modifier = Modifier.background(c.accentSoft, CircleShape).padding(horizontal = Fam.space(2), vertical = Fam.space(1)))
            FamText(if (open) "\u25B4" else "\u25BE", color = c.muted)
        }
        if (open) {
            if (waiting) FamText("Waiting for approval", style = FamTextStyle.Hint, color = c.muted)
            else if (m.suspended) FamText("Suspended", style = FamTextStyle.Hint, color = c.muted)
            if (m.isGroupAdmin) FamText("Group admins can invite people and set roles.", style = FamTextStyle.Hint, color = c.muted)
            m.awayUntil?.let { FamText("Away until $it", style = FamTextStyle.Hint, color = c.muted) }
            if (waiting && group.isGroupAdmin) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Approve", { model.approve(m) }, busy = s.busy)
                    FamButton("Decline", { model.decline(m) }, kind = ButtonKind.Secondary, enabled = !s.busy)
                }
            }
            if (group.isGroupAdmin && !m.isGroupAdmin && !waiting && m.preset != null && s.presets.isNotEmpty()) {
                FamButton(
                    if (s.choosingFor == m.membershipId) "Close role choices" else "Change role",
                    { model.chooseRoleFor(m.membershipId) }, kind = ButtonKind.Secondary,
                    modifier = Modifier.semantics { contentDescription = "Change role of ${m.displayName}" },
                )
                if (s.choosingFor == m.membershipId) {
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                        for (p in s.presets) FamButton(p.label, { model.setRole(m, p.id) }, kind = if (p.id == m.preset) ButtonKind.Primary else ButtonKind.Secondary, enabled = !s.busy)
                    }
                }
            } else if (!m.isGroupAdmin && !m.suspended && !waiting && m.awayUntil == null) {
                FamText("Only a Group admin changes a role.", style = FamTextStyle.Hint, color = c.muted)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Invite(s: PeopleState, model: PeopleModel, onShare: (String) -> Unit, onCopy: (String) -> Unit) {
    val c = Fam.colors
    FamText("Invite someone", style = FamTextStyle.Card)
    FamText("They start as", weight = FontWeight.SemiBold)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        for (p in s.presets) FamButton(p.label, { model.startRole(p.id) }, kind = if (p.id == s.startRole) ButtonKind.Primary else ButtonKind.Secondary)
    }
    Row(verticalAlignment = Alignment.CenterVertically) {
        FamSwitch(s.needsApproval, model::needsApproval, label = "A group admin approves them first")
        FamText("A group admin approves them first", modifier = Modifier.weight(1f))
    }
    FamButton("Make an invitation link", model::invite, busy = s.busy)
    if (s.link.isNotEmpty()) {
        FamText("Send this link. It works once and then stops working.", style = FamTextStyle.Hint, color = c.muted)
        SelectionContainer { FamText(s.link, modifier = Modifier.semantics { contentDescription = "Invitation link" }) }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Share", { onShare(s.link) })
            FamButton("Copy", { onCopy(s.link) }, kind = ButtonKind.Secondary)
        }
    }
    if (s.pending.isNotEmpty()) {
        FamText("Waiting to be used", weight = FontWeight.SemiBold)
        for (i in s.pending) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamText("${s.roleLabel(i.preset)}${if (i.needsApproval) ", needs approval" else ""}", modifier = Modifier.weight(1f))
                FamButton("Cancel", { model.revoke(i.id) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Cancel the ${s.roleLabel(i.preset)} invitation" })
            }
        }
    }
}

@Composable
fun rememberShare(): (String) -> Unit {
    val context = LocalContext.current
    return { text ->
        val send = Intent(Intent.ACTION_SEND).apply { type = "text/plain"; putExtra(Intent.EXTRA_TEXT, text) }
        context.startActivity(Intent.createChooser(send, "Share the invitation").addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }
}

@Composable
fun rememberCopy(): (String) -> Unit {
    val context = LocalContext.current
    return { text ->
        (context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager).setPrimaryClip(ClipData.newPlainText("Invitation link", text))
    }
}
