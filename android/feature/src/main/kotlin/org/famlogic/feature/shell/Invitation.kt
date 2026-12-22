package org.famlogic.feature.shell

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.text.input.KeyboardType
import org.famlogic.core.session.Screen
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText

/** Where a person pastes the invitation they were sent. The whole link also says which server it is for. */
@Composable
fun InvitationEntry(busy: Boolean, onOpen: (String) -> Unit) {
    var text by rememberSaveable { mutableStateOf("") }
    FamCard(title = "Have an invitation?") {
        FamText("Paste the link you were sent. It is for the family server that invited you, so you do not need its address.", color = Fam.colors.muted)
        FamField("Invitation link or code", text, { text = it }, keyboardType = KeyboardType.Uri)
        FamButton("Continue", { onOpen(text) }, enabled = text.isNotBlank(), busy = busy, kind = ButtonKind.Secondary)
    }
}

/** Join the group an invitation is for: make an account, sign in with one, or use the account already signed in. */
@Composable
fun InvitationScreen(inv: Screen.Invitation, busy: Boolean, error: String, server: String?, actions: InvitationActions) {
    var username by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var name by rememberSaveable { mutableStateOf("") }
    when {
        inv.signedInAs != null -> FamCard(title = "Join ${inv.groupName}") {
            FamText("You are invited to join ${inv.groupName} as ${inv.signedInAs}.")
            FamField("Your name in this group", name, { name = it })
            if (error.isNotEmpty()) FamBanner(BannerKind.Error, error)
            FamButton("Join ${inv.groupName}", { actions.joinSignedIn(name) }, busy = busy)
            FamButton("Not now", actions.leave, kind = ButtonKind.Secondary)
        }
        inv.haveAccount -> FamCard(title = "Sign in to join ${inv.groupName}") {
            if (server != null) FamText(server, color = Fam.colors.muted)
            FamField("Username", username, { username = it })
            FamField("Password", password, { password = it }, password = true)
            FamField("Your name in this group", name, { name = it })
            if (error.isNotEmpty()) FamBanner(BannerKind.Error, error)
            FamButton("Sign in and join", { actions.joinExisting(username, password, name) }, busy = busy)
            FamButton("I need an account", { actions.haveAccount(false) }, kind = ButtonKind.Secondary)
            FamButton("Not now", actions.leave, kind = ButtonKind.Secondary)
        }
        else -> FamCard(title = "Join ${inv.groupName}") {
            if (server != null) FamText(server, color = Fam.colors.muted)
            FamText("You are invited to join ${inv.groupName}. Choose a username and password to make your account.")
            FamField("Username", username, { username = it })
            FamField("Password (at least 10 characters)", password, { password = it }, password = true)
            FamField("Your name in this group", name, { name = it })
            if (error.isNotEmpty()) FamBanner(BannerKind.Error, error)
            FamButton("Create account and join", { actions.joinNew(username, password, name) }, busy = busy)
            FamButton("I already have an account", { actions.haveAccount(true) }, kind = ButtonKind.Secondary)
            FamButton("Not now", actions.leave, kind = ButtonKind.Secondary)
        }
    }
}

class InvitationActions(
    val joinNew: (String, String, String) -> Unit,
    val joinExisting: (String, String, String) -> Unit,
    val joinSignedIn: (String) -> Unit,
    val haveAccount: (Boolean) -> Unit,
    val leave: () -> Unit,
)
