package org.famlogic.launcher

import android.annotation.SuppressLint
import android.graphics.Color as AColor
import android.net.Uri
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.FamButton

/**
 * A device set up as a shared family screen runs the Family Display page itself, which shows the pairing code
 * straight away and then the family's day. It stays on the server's own address; any other link is refused. The
 * pairing token lives in the page's own storage, never in the launcher.
 */
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun ScreenHost(address: String, onChangeDevice: () -> Unit, modifier: Modifier = Modifier) {
    val base = address.trimEnd('/')
    Box(modifier.fillMaxSize()) {
        AndroidView(
            modifier = Modifier.fillMaxSize(),
            factory = { ctx ->
                WebView.setWebContentsDebuggingEnabled(false)
                WebView(ctx).apply {
                    setBackgroundColor(AColor.BLACK)
                    settings.apply {
                        javaScriptEnabled = true
                        domStorageEnabled = true
                        allowFileAccess = false
                        allowContentAccess = false
                        javaScriptCanOpenWindowsAutomatically = false
                        setSupportMultipleWindows(false)
                        mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
                        mediaPlaybackRequiresUserGesture = false
                    }
                    webViewClient = object : WebViewClient() {
                        override fun shouldOverrideUrlLoading(v: WebView, request: WebResourceRequest): Boolean = !sameOrigin(base, request.url)
                    }
                    loadUrl("$base/#/screen")
                }
            },
            onRelease = { it.destroy() },
        )
        FamButton("Change what this device is", onChangeDevice, Modifier.align(Alignment.BottomEnd).padding(16.dp), kind = ButtonKind.Secondary)
    }
}

internal fun sameOrigin(base: String, link: Uri): Boolean {
    val b = Uri.parse(base)
    return link.scheme == b.scheme && link.host == b.host && link.port == b.port
}
