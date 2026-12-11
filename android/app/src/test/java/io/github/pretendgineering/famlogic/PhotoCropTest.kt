package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Test

class PhotoCropTest {
    @Test fun thePictureAlwaysCoversTheCircle() {
        // 600×300 in a 300-pixel circle: at zoom 1 it can slide 150 sideways and not at all up or down.
        val s = CropState(dx = 999f, dy = -999f).clamped(600, 300, 300f)
        assertEquals(150f, s.dx, 0.01f)
        assertEquals(0f, s.dy, 0.01f)
        // Turned a quarter, the long side runs up and down instead.
        val t = CropState(turn = 1, dx = 999f, dy = 999f).clamped(600, 300, 300f)
        assertEquals(0f, t.dx, 0.01f)
        assertEquals(150f, t.dy, 0.01f)
        // Zoomed in twice, there's more room both ways.
        val z = CropState(zoom = 2f, dx = 999f, dy = 999f).clamped(600, 300, 300f)
        assertEquals(450f, z.dx, 0.01f)
        assertEquals(150f, z.dy, 0.01f)
    }

    @Test fun turningKeepsTheSamePartInView() {
        val s = CropState(dx = 100f, dy = 0f)
        val right = s.turned(1)
        assertEquals(1, right.turn)
        assertEquals(0f, right.dx, 0.01f)
        assertEquals(100f, right.dy, 0.01f)
        assertEquals(s, right.turned(-1))
        assertEquals(3, s.turned(-1).turn)
        assertEquals(0, s.turned(1).turned(1).turned(1).turned(1).turn)
    }
}
