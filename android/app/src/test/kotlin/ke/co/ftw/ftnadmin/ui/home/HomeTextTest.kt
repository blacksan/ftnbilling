package ke.co.ftw.ftnadmin.ui.home

import org.junit.Assert.assertEquals
import org.junit.Test

class HomeTextTest {
    @Test fun dayPartsFollowTheLocalClock() {
        assertEquals(DayPart.Morning, dayPart(0))
        assertEquals(DayPart.Morning, dayPart(11))
        assertEquals(DayPart.Afternoon, dayPart(12))
        assertEquals(DayPart.Afternoon, dayPart(16))
        assertEquals(DayPart.Evening, dayPart(17))
        assertEquals(DayPart.Evening, dayPart(23))
    }

    @Test fun theFirstNameIsTheFirstWordOfTheSignInName() {
        assertEquals("Brian", firstName("brian"))
        assertEquals("Brian", firstName("brian.kariuki"))
        assertEquals("Mary", firstName(" Mary Wanjiru "))
        assertEquals("McKenzie", firstName("McKenzie_ops"))
        assertEquals("Ops", firstName("ops@odin.co.ke"))
        assertEquals("", firstName("  "))
        assertEquals("", firstName("1234"))
    }

    @Test fun deltasSayWhichWay() {
        assertEquals("▲ 3,500", deltaText(61_500, 58_000))
        assertEquals("▼ 1,500", deltaText(4_500, 6_000))
        assertEquals("0", deltaText(10, 10))
    }
}
