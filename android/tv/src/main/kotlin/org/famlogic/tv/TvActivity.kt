package org.famlogic.tv

import android.annotation.SuppressLint
import android.app.Activity
import android.content.Context
import android.graphics.Color
import android.os.Bundle
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.view.WindowManager
import android.view.inputmethod.EditorInfo
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView

/**
 * FamLogic on a TV: the same shared screen as `#/screen` in a browser, full screen, with the remote's
 * direction keys and centre button reaching the page. The screen is paired from Family Display with
 * the code it shows, exactly as in a browser; the TV keeps only the server's address.
 *
 * The page is held to the server's own address: any other link is refused, never opened.
 */
class TvActivity : Activity() {
    private lateinit var root: FrameLayout
    private var web: WebView? = null
    private var address: String? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        root = FrameLayout(this).apply { setBackgroundColor(Color.BLACK) }
        setContentView(root)
        address = getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString(KEY_SERVER, null)
            ?.let { ServerAddress.parse(it, BuildConfig.DEBUG) }
        if (address == null) showSetup(null) else showScreen(address!!)
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) {
            @Suppress("DEPRECATION")
            window.decorView.systemUiVisibility = View.SYSTEM_UI_FLAG_FULLSCREEN or View.SYSTEM_UI_FLAG_HIDE_NAVIGATION or View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY or
                View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN or View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION or View.SYSTEM_UI_FLAG_LAYOUT_STABLE
        }
    }

    // Menu (or Settings) on the remote changes the server, whatever the screen is showing.
    override fun onKeyDown(keyCode: Int, event: KeyEvent): Boolean {
        if ((keyCode == KeyEvent.KEYCODE_MENU || keyCode == KeyEvent.KEYCODE_SETTINGS) && web != null) {
            showSetup(null)
            return true
        }
        return super.onKeyDown(keyCode, event)
    }

    override fun onDestroy() {
        web?.destroy()
        web = null
        super.onDestroy()
    }

    private fun clearWeb() {
        web?.let {
            root.removeView(it)
            it.destroy()
        }
        web = null
    }

    private fun label(text: String, size: Float, color: Int = Color.WHITE) = TextView(this).apply {
        this.text = text
        textSize = size
        setTextColor(color)
        gravity = Gravity.CENTER
    }

    private fun showSetup(error: String?) {
        clearWeb()
        root.removeAllViews()
        val field = EditText(this).apply {
            hint = "famlogic.home"
            setText(address ?: "")
            setSingleLine()
            textSize = 28f
            setTextColor(Color.WHITE)
            setHintTextColor(Color.GRAY)
            imeOptions = EditorInfo.IME_ACTION_DONE
            inputType = android.text.InputType.TYPE_TEXT_VARIATION_URI
        }
        val problem = label(error ?: "", 20f, Color.rgb(0xe2, 0x7f, 0x86))
        val go = Button(this).apply {
            text = "Connect"
            textSize = 24f
            setOnClickListener { connect(field.text.toString()) }
        }
        field.setOnEditorActionListener { _, _, _ ->
            connect(field.text.toString())
            true
        }
        root.addView(
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER
                setPadding(120, 60, 120, 60)
                addView(label("FamLogic", 40f))
                addView(label("Type the address of your FamLogic server", 24f).apply { setPadding(0, 24, 0, 24) })
                addView(field, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT))
                addView(problem)
                addView(go)
            },
            FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT),
        )
        field.requestFocus()
    }

    private fun connect(raw: String) {
        val parsed = ServerAddress.parse(raw, BuildConfig.DEBUG)
        if (parsed == null) {
            showSetup(
                if (BuildConfig.DEBUG) "That is not an address. Use a name or address such as famlogic.home."
                else "That is not an address this TV can use. It must start with https:// or be a plain name such as famlogic.home.",
            )
            return
        }
        address = parsed
        getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putString(KEY_SERVER, parsed).apply()
        showScreen(parsed)
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun showScreen(base: String) {
        clearWeb()
        root.removeAllViews()
        WebView.setWebContentsDebuggingEnabled(BuildConfig.DEBUG)
        val view = WebView(this).apply {
            setBackgroundColor(Color.BLACK)
            settings.apply {
                // The screen is a web app and the pairing token lives in its own storage.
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
                override fun shouldOverrideUrlLoading(v: WebView, request: WebResourceRequest): Boolean =
                    !ServerAddress.sameOrigin(base, request.url.toString())

                override fun onReceivedError(v: WebView, request: WebResourceRequest, error: WebResourceError) {
                    if (request.isForMainFrame) showFailure(base)
                }
            }
            isFocusable = true
            isFocusableInTouchMode = true
        }
        web = view
        root.addView(view, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
        view.loadUrl(ServerAddress.screenPage(base))
        view.requestFocus()
    }

    private fun showFailure(base: String) {
        clearWeb()
        root.removeAllViews()
        val retry = Button(this).apply {
            text = "Try again"
            textSize = 24f
            setOnClickListener { showScreen(base) }
        }
        val change = Button(this).apply {
            text = "Change server"
            textSize = 24f
            setOnClickListener { showSetup(null) }
        }
        root.addView(
            LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER
                addView(label("Cannot reach the server. Check the connection and try again.", 28f))
                addView(retry)
                addView(change)
            },
            FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT),
        )
        retry.requestFocus()
    }

    private companion object {
        const val PREFS = "famlogic_tv"
        const val KEY_SERVER = "server"
    }
}
