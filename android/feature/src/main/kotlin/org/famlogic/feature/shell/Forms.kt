package org.famlogic.feature.shell

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardType
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Ask which server this is. Setup and sign in come after the server is known. */
@Composable
fun ServerScreen(initial: String, error: String, onConnect: (String) -> Unit) {
    var address by rememberSaveable { mutableStateOf(initial) }
    FamCard(title = "Connect to your server") {
        FamText("Enter the address of your family's FamLogic server. Whoever runs it can tell you.", color = Fam.colors.muted)
        FamField("Server address", address, { address = it }, keyboardType = KeyboardType.Uri, placeholder = "family.example.com")
        if (error.isNotEmpty()) FamBanner(BannerKind.Error, error)
        FamButton("Connect", onClick = { onConnect(address) })
    }
}

@Composable
fun SetupScreen(busy: Boolean, error: String, onSubmit: (setupPassword: String, username: String, password: String, groupName: String) -> Unit) {
    var setupPassword by rememberSaveable { mutableStateOf("") }
    var username by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var groupName by rememberSaveable { mutableStateOf("") }
    FamCard(title = "Set up this server") {
        FamText("Create the first account and your family's first group. You become its admin.", color = Fam.colors.muted)
        FamField("Setup password (the one the person running the server chose)", setupPassword, { setupPassword = it }, password = true)
        FamField("Your username", username, { username = it })
        FamField("Your password (at least 10 characters)", password, { password = it }, password = true)
        FamField("Group name", groupName, { groupName = it })
        if (error.isNotEmpty()) FamBanner(BannerKind.Error, error)
        FamButton("Create account", onClick = { onSubmit(setupPassword, username, password, groupName) }, busy = busy)
    }
}

@Composable
fun SignInScreen(busy: Boolean, error: String, server: String?, onSubmit: (username: String, password: String) -> Unit, onChangeServer: () -> Unit) {
    var username by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    FamCard(title = "Sign in") {
        if (server != null) FamText(server, style = FamTextStyle.Hint, color = Fam.colors.muted)
        FamField("Username", username, { username = it })
        FamField("Password", password, { password = it }, password = true)
        if (error.isNotEmpty()) FamBanner(BannerKind.Error, error)
        FamButton("Sign in", onClick = { onSubmit(username, password) }, busy = busy)
        FamButton("Use a different server", onClick = onChangeServer, kind = ButtonKind.Secondary)
    }
}

@Composable
fun SetupOffScreen(onCheckAgain: () -> Unit, onChangeServer: () -> Unit) {
    FamCard(title = "Setup is turned off") {
        FamText(
            "This server has not been set up yet, and it has no setup password. Whoever runs the server sets " +
                "FAMLOGIC_SETUP_PASSWORD (at least 12 characters) and restarts it. Then this screen asks for it.",
        )
        FamButton("Check again", onClick = onCheckAgain)
        FamButton("Use a different server", onClick = onChangeServer, kind = ButtonKind.Secondary)
    }
}

@Composable
fun UnreachableScreen(message: String, onTryAgain: () -> Unit, onChangeServer: () -> Unit) {
    FamCard(title = "Cannot reach the server") {
        FamBanner(BannerKind.Error, message)
        FamButton("Try again", onClick = onTryAgain)
        FamButton("Use a different server", onClick = onChangeServer, kind = ButtonKind.Secondary)
    }
}
