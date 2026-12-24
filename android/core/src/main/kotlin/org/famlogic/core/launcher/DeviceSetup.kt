package org.famlogic.core.launcher

/**
 * What a device is, asked once after sign-in (spec 06AZ, the prototype's first-start question): a personal phone or
 * tablet, the same in the easy-to-read layout, a child's tablet a grown-up manages, or a shared family screen.
 * It decides which layout the launcher shows and nothing else: permissions always come from the server.
 */
enum class DeviceKind(val id: String, val title: String, val words: String, val button: String) {
    Personal("personal", "My phone or tablet", "Your own home screen, with your tasks, calendar and apps.", "This is my phone or tablet"),
    Easy("easy", "My phone or tablet, easy to read", "The same, with bigger buttons and simpler pages.", "Make it easy to read"),
    Kids("kids", "A child's tablet", "A grown-up sets which apps open and when. The tablet must be added under Screen time first.", "This is a child's tablet"),
    Display("display", "A TV or shared family screen", "Shows the family's day for everyone in the room, without anyone signing in.", "This is a TV or family screen");

    companion object {
        fun from(id: String?): DeviceKind? = entries.firstOrNull { it.id == id }
    }
}

/** Where the choice is kept on the device. */
interface DeviceKindStore {
    fun kind(): DeviceKind?
    fun setKind(k: DeviceKind)

    /** Whether the person has already been asked to make FamLogic their Home app, so it is asked once. */
    fun homeAsked(): Boolean
    fun setHomeAsked()

    /** A grown-up adding a child's tablet from the tablet itself: see [DeviceSetup.signOutPhase]. */
    fun handOver(): HandOver
    fun setHandOver(h: HandOver)
    fun clear()
}

/** Where a grown-up handing a tablet to a child has got to. It is kept on the device so a closed app cannot lose it. */
enum class HandOver { None, Adding, SignOut }

class MemoryDeviceKindStore : DeviceKindStore {
    private var k: DeviceKind? = null
    private var asked = false
    override fun kind() = k
    override fun setKind(k: DeviceKind) { this.k = k }
    override fun homeAsked() = asked
    override fun setHomeAsked() { asked = true }
    private var hand = HandOver.None
    override fun handOver() = hand
    override fun setHandOver(h: HandOver) { hand = h }
    override fun clear() { k = null; asked = false; hand = HandOver.None }
}

/** The steps after sign-in, worked out from what is known, so the screen only draws the one that is next. */
enum class SetupStep { Kind, ChooseChildDevice, SharedScreen, HomeApp, Done }

object DeviceSetup {
    /**
     * Which step comes next. A device a grown-up already chose in an earlier version counts as a child's tablet, so
     * nobody is asked again. Choosing a child's tablet leads to the list of devices a grown-up added; that step ends
     * when one is picked, or when the person goes back and chooses something else.
     */
    fun next(kind: DeviceKind?, deviceChosen: Boolean, homeAsked: Boolean, isHomeApp: Boolean): SetupStep {
        val k = kind ?: if (deviceChosen) DeviceKind.Kids else return SetupStep.Kind
        if (k == DeviceKind.Kids && !deviceChosen) return SetupStep.ChooseChildDevice
        if (k == DeviceKind.Display) return SetupStep.SharedScreen
        return if (!homeAsked && !isHomeApp) SetupStep.HomeApp else SetupStep.Done
    }

    /**
     * Whether the signed-in grown-up must be signed out of this tablet now. It is set before a tablet is added and
     * stays set until the server has ended the sign-in, so closing the app or losing the network part-way (even
     * after the device was added) still ends in the grown-up being signed out. A start-up that finds the
     * adding step half done treats it as needing the sign-out, because the device may or may not have been made.
     */
    fun signOutPhase(h: HandOver): HandOver = if (h == HandOver.Adding) HandOver.SignOut else h

    /** The layout a kind starts in. */
    fun easy(kind: DeviceKind?) = kind == DeviceKind.Easy
}
