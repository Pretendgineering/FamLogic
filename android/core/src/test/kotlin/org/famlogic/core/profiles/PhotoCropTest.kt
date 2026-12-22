package org.famlogic.core.profiles

import org.junit.Assert.assertEquals
import org.junit.Test

class PhotoCropTest {
    @Test fun `a wide picture covers the square and can slide sideways only`() {
        val c = PhotoCrop(2000, 1000)
        val (mx, my) = c.maxPan(512f)
        assertEquals(256f, mx, 0.01f)
        assertEquals(0f, my, 0.01f)
    }

    @Test fun `moving is held inside the picture`() {
        val c = PhotoCrop(2000, 1000).moved(9999f, 9999f, 512f)
        assertEquals(256f, c.panX, 0.01f)
        assertEquals(0f, c.panY, 0.01f)
    }

    @Test fun `zoom stays between 1 and 4 and widens what can be moved`() {
        val c = PhotoCrop(1000, 1000).zoomed(10f, 512f)
        assertEquals(4f, c.zoom, 0f)
        assertEquals(768f, c.maxPan(512f).first, 0.01f)
        assertEquals(1f, c.zoomed(0.2f, 512f).zoom, 0f)
    }

    @Test fun `turning swaps the picture's sides and goes round after four`() {
        val c = PhotoCrop(2000, 1000).turned(512f)
        assertEquals(0f, c.maxPan(512f).first, 0.01f)
        assertEquals(256f, c.maxPan(512f).second, 0.01f)
        assertEquals(0, c.turned(512f).turned(512f).turned(512f).turn)
    }
}
