package org.famlogic.app

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.lifecycle.lifecycleScope
import org.famlogic.core.session.ApiBackend
import org.famlogic.core.session.ShellModel
import org.famlogic.feature.shell.ShellRoot

class MainActivity : ComponentActivity() {
    private lateinit var model: ShellModel

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val sessions = KeystoreSessionStore(applicationContext)
        model = ShellModel(
            SharedPrefsSettings(applicationContext),
            { url -> ApiBackend(url, sessions, deviceName = android.os.Build.MODEL ?: "Android device") },
            lifecycleScope,
        )
        if (savedInstanceState == null) model.start()
        setContent { ShellRoot(model) }
    }
}
