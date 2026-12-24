package org.famlogic.tv

/**
 * The words on a TV's first screen. A TV is a shared family screen, so setup goes straight to pairing: type the
 * server address once, then the screen shows a code that a grown-up enters under Family Display on the web.
 * No browser, no sign-in on the TV, and every button can be reached with the remote's arrows and OK.
 */
object TvSetup {
    const val TITLE = "Set up this TV"
    const val STEP_ONE = "1. Type the address of your FamLogic server, for example famlogic.home."
    const val STEP_TWO = "2. The TV then shows a code. A grown-up enters it under Family Display on the web."
    const val CONNECT = "Connect"
    const val REMOTE_HINT = "Use the arrows and OK on the remote. Menu changes the server later."
}
