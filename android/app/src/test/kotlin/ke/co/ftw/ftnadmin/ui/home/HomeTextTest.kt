package ke.co.ftw.ftnadmin.ui.home

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class HomeTextTest {
    @Test fun tilesStackOnlyOnAPhoneAtALargeFont() {
        assertFalse(stackTiles(wide = false, fontScale = 1.0f))
        assertFalse(stackTiles(wide = false, fontScale = 1.15f))
        assertTrue(stackTiles(wide = false, fontScale = LARGE_FONT_SCALE))
        assertTrue(stackTiles(wide = false, fontScale = 2.0f))
        assertFalse(stackTiles(wide = true, fontScale = 2.0f))
    }

    @Test fun deltasSayWhichWay() {
        assertEquals("▲ 3,500", deltaText(61_500, 58_000))
        assertEquals("▼ 1,500", deltaText(4_500, 6_000))
        assertEquals("0", deltaText(10, 10))
    }
}
