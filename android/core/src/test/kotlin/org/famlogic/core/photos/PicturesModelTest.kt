package org.famlogic.core.photos

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.session.ShellProblem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PicturesModelTest {
    private class Fake(var refs: List<PictureRef>, var fail: ShellProblem? = null) : PicturesBackend {
        override suspend fun pictures(groupId: String, limit: Int): List<PictureRef> { fail?.let { throw it }; return refs.take(limit) }
        override suspend fun bytes(groupId: String, fileId: String) = fileId.toByteArray()
    }

    private val refs = (1..8).map { PictureRef("a", "p$it", "f$it") }
    private fun model(b: PicturesBackend, now: Long = 1_000_000L, out: () -> Unit = {}) =
        PicturesModel({ b }, CoroutineScope(Dispatchers.Unconfined), out, { now })

    @Test fun picturesComeInTheOrderTheServerGaveThem() {
        val m = model(Fake(refs)); m.load("g1")
        assertTrue(m.state.value.loaded)
        assertEquals(refs, m.ordered("sequential"))
    }

    @Test fun aShuffleKeepsEveryPictureAndHoldsForAnHour() {
        val m1 = model(Fake(refs), now = 5_000_000L); m1.load("g1")
        val m2 = model(Fake(refs), now = 5_000_000L + 60_000L); m2.load("g1")
        assertEquals(refs.toSet(), m1.ordered("shuffle").toSet())
        assertEquals(m1.ordered("shuffle"), m2.ordered("shuffle"))
    }

    @Test fun noAlbumsReadsAsLoadedAndEmpty() {
        val m = model(Fake(emptyList())); m.load("g1")
        assertTrue(m.state.value.loaded)
        assertTrue(m.ordered("sequential").isEmpty())
    }

    @Test fun aFailureLeavesNothingToShowAndSignedOutIsReported() {
        var out = false
        val m = model(Fake(refs, ShellProblem("x", signedOut = true)), out = { out = true }); m.load("g1")
        assertTrue(out)
        assertTrue(m.ordered("sequential").isEmpty())
        assertFalse(m.state.value.refs.isNotEmpty())
    }

    @Test fun clearForgetsEverything() {
        val m = model(Fake(refs)); m.load("g1"); m.clear()
        assertFalse(m.state.value.loaded)
    }
}
