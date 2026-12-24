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
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout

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
        val prefs = getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        // The TV's own screens wear what the paired screen last wore, so setup and the error page match the day view.
        TvLook.use(prefs.getString(KEY_THEME, null), prefs.getString(KEY_SCHEME, null))
        root = FrameLayout(this).apply { setBackgroundColor(TvLook.background) }
        setContentView(root)
        address = prefs.getString(KEY_SERVER, null)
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

    // Ask the paired page now and then which theme it wears and keep the answer, so the setup and error
    // screens look like the day view. It is a read of two words from the page; nothing is sent anywhere.
    private val ui = android.os.Handler(android.os.Looper.getMainLooper())
    private val keepLook = object : Runnable {
        override fun run() {
            web?.evaluateJavascript(TvLook.ASK_PAGE) { answer ->
                TvLook.parseLook(answer)?.let { (theme, scheme) ->
                    getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putString(KEY_THEME, theme).putString(KEY_SCHEME, scheme).apply()
                }
            }
            if (web != null) ui.postDelayed(this, LOOK_EVERY_MS)
        }
    }

    private fun clearWeb() {
        ui.removeCallbacks(keepLook)
        web?.let {
            root.removeView(it)
            it.destroy()
        }
        web = null
    }

    /** The first thing a new TV shows. Used by the screenshot test too. */
    internal fun showSetup(error: String?) {
        clearWeb()
        root.removeAllViews()
        val field = TvLook.field(
            this,
            EditText(this).apply {
                hint = "famlogic.home"
                setText(address ?: "")
                setSingleLine()
                imeOptions = EditorInfo.IME_ACTION_DONE
                inputType = android.text.InputType.TYPE_TEXT_VARIATION_URI
            },
        )
        field.setOnEditorActionListener { _, _, _ ->
            connect(field.text.toString())
            true
        }
        val card = TvLook.card(
            this,
            TvLook.title(this, TvSetup.TITLE),
            TvLook.line(this, TvSetup.STEP_ONE, muted = true).apply { setPadding(0, 8, 0, 4) },
            TvLook.line(this, TvSetup.STEP_TWO, muted = true).apply { setPadding(0, 0, 0, 16) },
            field.also { it.layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT) },
            *(if (error.isNullOrEmpty()) emptyArray() else arrayOf(TvLook.line(this, error, problem = true).apply { setPadding(0, 16, 0, 16) })),
            TvLook.button(this, TvSetup.CONNECT, main = true) { connect(field.text.toString()) },
            TvLook.line(this, TvSetup.REMOTE_HINT, muted = true).apply { setPadding(0, 16, 0, 0) },
        )
        centred(card)
        field.requestFocus()
    }

    /** Puts a card in the middle of the screen, at most 1100 wide, inside the usual TV safe margins (5% of each side). */
    private fun centred(card: View) {
        val m = resources.displayMetrics
        root.setPadding((m.widthPixels * 0.05f).toInt(), (m.heightPixels * 0.05f).toInt(), (m.widthPixels * 0.05f).toInt(), (m.heightPixels * 0.05f).toInt())
        val width = minOf((resources.displayMetrics.widthPixels * 0.8f).toInt(), (1100 * resources.displayMetrics.density).toInt())
        root.addView(card, FrameLayout.LayoutParams(width, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.CENTER))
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
        root.setPadding(0, 0, 0, 0)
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
        ui.postDelayed(keepLook, LOOK_EVERY_MS)
    }

    private fun showFailure(base: String) {
        clearWeb()
        root.removeAllViews()
        val retry = TvLook.button(this, "Try again", main = true) { showScreen(base) }
        centred(
            TvLook.card(
                this,
                TvLook.title(this, "FamLogic"),
                TvLook.line(this, "Cannot reach the server. Check the connection and try again.").apply { setPadding(0, 16, 0, 16) },
                retry,
                TvLook.button(this, "Change server", main = false) { showSetup(null) },
            ),
        )
        retry.requestFocus()
    }

    private companion object {
        const val PREFS = "famlogic_tv"
        const val KEY_SERVER = "server"
        const val KEY_THEME = "look_theme"
        const val KEY_SCHEME = "look_scheme"
        const val LOOK_EVERY_MS = 30_000L
    }
}
