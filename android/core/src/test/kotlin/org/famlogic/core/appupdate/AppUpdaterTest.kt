package org.famlogic.core.appupdate

import java.io.File
import java.io.IOException
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val PKG = "org.famlogic.app.dev"
private const val KEY = "b4f07253f37913d6f08e4e38504653a7184ea01367996bde85ed4a00f0769af4"
private const val OTHER_KEY = "0000000000000000000000000000000000000000000000000000000000000001"
private val BYTES = "made-up apk bytes".toByteArray()
private const val SUM = "aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11"

private fun installed(code: Long = 12, installer: String? = null, signers: Set<String> = setOf(KEY)) =
    InstalledApp(PKG, code, "1.0.0-alpha.12", signers, installer)

private fun build(code: Long = 30, size: Long = BYTES.size.toLong(), signer: String = KEY, pkg: String = PKG) =
    OfferedBuild(pkg, "1.0.0-alpha.30", code, size, SUM, signer)

private fun newer(b: OfferedBuild = build(), path: String? = "/v1/app-update/file/$PKG", notes: String? = "Plain notes.") =
    ServerAnswer("newer", release = "1.0.0-alpha.30", notes = notes, build = b, downloadPath = path)

private class FakeBackend(var answer: ServerAnswer? = null, var checkError: Exception? = null, var downloadError: Exception? = null) : UpdateBackend {
    val downloaded = mutableListOf<String>()
    var bytes: ByteArray = BYTES
    override suspend fun check(packageName: String, installedVersionCode: Long): ServerAnswer {
        checkError?.let { throw it }
        return answer!!
    }
    override suspend fun download(downloadPath: String, into: File, progress: (Long) -> Unit) {
        downloadError?.let { throw it }
        downloaded += downloadPath
        into.writeBytes(bytes)
        progress(bytes.size.toLong())
    }
}

private class FakeInspector(var facts: ApkFacts?) : ApkInspector {
    override fun inspect(file: File) = facts
}

private class FakeInstaller(var result: InstallResult = InstallResult.Installed) : ApkInstaller {
    val installs = mutableListOf<File>()
    var quiet: Boolean? = null
    override suspend fun install(file: File, quiet: Boolean): InstallResult {
        installs += file
        this.quiet = quiet
        return result
    }
}

private class Rig(
    inst: InstalledApp = installed(),
    val backend: FakeBackend = FakeBackend(newer()),
    val inspector: FakeInspector = FakeInspector(ApkFacts(PKG, 30, setOf(KEY))),
    val installer: FakeInstaller = FakeInstaller(),
    val settings: InMemoryUpdateSettings = InMemoryUpdateSettings(),
    hash: String = SUM,
) {
    val dir: File = File.createTempFile("upd", "").also { it.delete(); it.mkdirs() }
    val updater = AppUpdater(inst, backend, inspector, installer, settings, dir) { hash }
    val state get() = updater.state.value
}

class AppUpdaterTest {
    @Test fun aNewerBuildIsOfferedWithNotes() = runBlocking {
        val r = Rig()
        r.updater.check()
        val s = r.state as UpdateState.Available
        assertEquals(30L, s.offer.versionCode)
        assertEquals("Plain notes.", s.notes)
        assertNull(s.managedBy)
    }

    @Test fun updatingDownloadsChecksAndInstalls() = runBlocking {
        val r = Rig()
        r.updater.check()
        r.updater.update()
        assertEquals(UpdateState.Done("1.0.0-alpha.30"), r.state)
        assertEquals(listOf("/v1/app-update/file/$PKG"), r.backend.downloaded)
        assertEquals(1, r.installer.installs.size)
        assertFalse("the file is removed once installed", r.installer.installs[0].exists())
    }

    @Test fun aFileWhoseHashDiffersIsDeletedAndNeverInstalled() = runBlocking {
        val r = Rig(hash = "bb22" + SUM.drop(4))
        r.updater.check()
        r.updater.update()
        assertEquals(UpdateState.Failed(UpdateWords.FILE_MISMATCH, fileRejected = true), r.state)
        assertTrue(r.installer.installs.isEmpty())
        assertEquals(0, r.dir.listFiles()!!.size)
    }

    @Test fun aFileSignedWithAnotherKeyIsRefused() = runBlocking {
        val r = Rig(inspector = FakeInspector(ApkFacts(PKG, 30, setOf(OTHER_KEY))))
        r.updater.check()
        r.updater.update()
        assertEquals(UpdateState.Failed(UpdateWords.FILE_MISMATCH, fileRejected = true), r.state)
        assertTrue(r.installer.installs.isEmpty())
    }

    @Test fun aFileForAnotherPackageOrAnOlderVersionIsRefused() = runBlocking {
        for (facts in listOf(ApkFacts("org.famlogic.app.google.dev", 30, setOf(KEY)), ApkFacts(PKG, 12, setOf(KEY)), ApkFacts(PKG, 5, setOf(KEY)), ApkFacts(PKG, 31, setOf(KEY)), ApkFacts(PKG, 30, emptySet()), null)) {
            val r = Rig(inspector = FakeInspector(facts))
            r.updater.check()
            r.updater.update()
            assertTrue("$facts", r.state is UpdateState.Failed && (r.state as UpdateState.Failed).fileRejected)
            assertTrue(r.installer.installs.isEmpty())
        }
    }

    @Test fun aFileOfTheWrongSizeIsRefused() = runBlocking {
        val r = Rig()
        r.backend.bytes = "short".toByteArray()
        r.updater.check()
        r.updater.update()
        assertEquals(UpdateState.Failed(UpdateWords.FILE_MISMATCH, fileRejected = true), r.state)
    }

    @Test fun anAnswerSignedWithAnotherKeyIsNeverOffered() = runBlocking {
        val r = Rig(backend = FakeBackend(newer(build(signer = OTHER_KEY))))
        r.updater.check()
        assertEquals(UpdateState.NothingToOffer(UpdateWords.NOT_SAME_KEY), r.state)
        r.updater.update()
        assertTrue(r.backend.downloaded.isEmpty())
    }

    @Test fun anAnswerForAnotherPackageIsNeverOffered() = runBlocking {
        val r = Rig(backend = FakeBackend(newer(build(pkg = "org.famlogic.app.google.dev"))))
        r.updater.check()
        assertEquals(UpdateState.NothingToOffer(UpdateWords.NOT_ASKED), r.state)
    }

    @Test fun aDownloadAddressOffThisServersFilePathIsRefused() = runBlocking {
        for (path in listOf("https://evil.example/app.apk", "//evil.example/a", "/v1/app-update/file/other.pkg", "/v1/app-update/file/$PKG/../x", null)) {
            val r = Rig(backend = FakeBackend(newer(path = path)))
            r.updater.check()
            assertEquals("$path", UpdateState.NothingToOffer(UpdateWords.BAD_LINK), r.state)
        }
    }

    @Test fun aBuildThatIsNotHigherIsNeverOfferedEvenIfTheServerSaysNewer() = runBlocking {
        for (code in listOf(12L, 3L)) {
            val r = Rig(backend = FakeBackend(newer(build(code = code))))
            r.updater.check()
            assertEquals(UpdateState.UpToDate("1.0.0-alpha.12"), r.state)
        }
    }

    @Test fun anOlderServerSaysSoAndOffersNothing() = runBlocking {
        val r = Rig(backend = FakeBackend(ServerAnswer("older", build = build(code = 5))))
        r.updater.check()
        assertEquals(UpdateState.ServerOlder("1.0.0-alpha.30", "1.0.0-alpha.12"), r.state)
        r.updater.update()
        assertTrue(r.backend.downloaded.isEmpty())
    }

    @Test fun noOfferStatesUseThePlainLines() = runBlocking {
        for ((reason, line) in mapOf("no_files" to UpdateWords.NO_FILES, "switched_off" to UpdateWords.SWITCHED_OFF, "unknown_package" to UpdateWords.NOT_THIS_APP)) {
            val r = Rig(backend = FakeBackend(ServerAnswer("none", reason = reason)))
            r.updater.check()
            assertEquals(UpdateState.NothingToOffer(line), r.state)
        }
        val cur = Rig(backend = FakeBackend(ServerAnswer("current")))
        cur.updater.check()
        assertEquals(UpdateState.UpToDate("1.0.0-alpha.12"), cur.state)
    }

    @Test fun obtainiumLooksAfterUpdatesUnlessThePersonSwitchesOver() = runBlocking {
        val r = Rig(inst = installed(installer = "dev.imranr.obtainium"))
        r.updater.check()
        assertEquals("Obtainium", (r.state as UpdateState.Available).managedBy)
        r.updater.update()
        assertTrue("no second updater", r.backend.downloaded.isEmpty())
        r.settings.updateHere = true
        r.updater.check()
        assertNull((r.state as UpdateState.Available).managedBy)
        r.updater.update()
        assertEquals(1, r.installer.installs.size)
    }

    @Test fun automaticUpdatesAreOffByDefaultAndOnlyRunWhenIdleAndCharging() = runBlocking {
        val r = Rig()
        r.updater.runAutomatic(phoneIdleAndCharging = true)
        assertEquals(UpdateState.Idle, r.state)
        r.settings.automatic = true
        r.updater.runAutomatic(phoneIdleAndCharging = false)
        assertEquals(UpdateState.Idle, r.state)
        r.updater.runAutomatic(phoneIdleAndCharging = true)
        assertEquals(UpdateState.Done("1.0.0-alpha.30"), r.state)
        assertEquals(true, r.installer.quiet)
    }

    @Test fun automaticUpdatesStepAsideForObtainium() = runBlocking {
        val r = Rig(inst = installed(installer = "dev.imranr.obtainium.fdroid"), settings = InMemoryUpdateSettings(automatic = true))
        r.updater.runAutomatic(phoneIdleAndCharging = true)
        assertTrue(r.state is UpdateState.Available)
        assertTrue(r.installer.installs.isEmpty())
    }

    @Test fun androidAskingIsShownAndAFailedInstallIsPlain() = runBlocking {
        val asking = Rig(installer = FakeInstaller(InstallResult.NeedsUserAction))
        asking.updater.check(); asking.updater.update()
        assertTrue(asking.state is UpdateState.AndroidAsking)
        val failed = Rig(installer = FakeInstaller(InstallResult.Failed("INSTALL_FAILED_UPDATE_INCOMPATIBLE")))
        failed.updater.check(); failed.updater.update()
        assertEquals(UpdateState.Failed(UpdateWords.COULD_NOT_INSTALL), failed.state)
    }

    @Test fun noConnectionAndServerRefusalsAreSaidPlainly() = runBlocking {
        val off = Rig(backend = FakeBackend(checkError = IOException("down")))
        off.updater.check()
        assertEquals(UpdateState.Failed(UpdateWords.OFFLINE, offline = true), off.state)
        val out = Rig(backend = FakeBackend(checkError = UpdateFailure("You were signed out. Sign in again.", signedOut = true)))
        out.updater.check()
        assertEquals(UpdateState.Failed("You were signed out. Sign in again."), out.state)
        val dl = Rig(backend = FakeBackend(newer(), downloadError = IOException("cut")))
        dl.updater.check(); dl.updater.update()
        assertEquals(UpdateState.Failed(UpdateWords.OFFLINE, offline = true), dl.state)
        assertEquals(0, dl.dir.listFiles()!!.size)
    }

    @Test fun anAppWithNoKnownSignerIsNeverUpdatedFromTheServer() = runBlocking {
        val r = Rig(inst = installed(signers = emptySet()))
        r.updater.check()
        assertEquals(UpdateState.NothingToOffer(UpdateWords.NOT_SAME_KEY), r.state)
    }

    @Test fun installSourceNamesOnlyKnownUpdaters() {
        assertEquals("Obtainium", InstallSource.managedBy("dev.imranr.obtainium"))
        assertNull(InstallSource.managedBy("com.android.vending"))
        assertNull(InstallSource.managedBy(null))
        assertNull(InstallSource.managedBy("org.famlogic.app.dev"))
    }

    @Test fun theHashOfAFileIsItsSha256() {
        val f = File.createTempFile("h", ".bin").also { it.writeBytes("abc".toByteArray()) }
        assertEquals("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", sha256Of(f))
    }
}
