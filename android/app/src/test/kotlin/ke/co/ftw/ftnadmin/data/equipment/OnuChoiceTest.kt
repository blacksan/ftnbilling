package ke.co.ftw.ftnadmin.data.equipment

import ke.co.ftw.ftnadmin.data.onu.RegisterItem
import org.junit.Assert.assertEquals
import org.junit.Test

/** The ONU chooser's search: the same rule as the server's `GET /equipment?assignable=1&q=`. */
class OnuChoiceTest {
    private val vsol = RegisterItem(id = "e1", kind = "ont", serial = "V26051300488", mac = "68:22:9F:12:7C:87", model = "V2804N", status = "in_stock")
    private val zte = RegisterItem(id = "e2", kind = "ont", serial = "ZTEGC8A1B2C3", gponSerial = "ZTEG00112233", mac = "34:E7:0B:11:22:33", model = "F670L", status = "in_stock")
    private val all = listOf(vsol, zte)

    private fun ids(q: String) = all.matchingOnus(q).map { it.id }

    @Test fun matchesPartOfASerialOrTheModelInAnyCase() {
        assertEquals(listOf("e1"), ids("v2605"))
        assertEquals(listOf("e2"), ids("zteg001")) // the GPON serial
        assertEquals(listOf("e2"), ids("f670"))
    }

    @Test fun matchesPartOfTheMacWithOrWithoutSeparators() {
        assertEquals(listOf("e1"), ids("7C:87"))
        assertEquals(listOf("e1"), ids("7c87"))
        assertEquals(listOf("e1"), ids("12-7c-87"))
        assertEquals(listOf("e2"), ids("e70b"))
    }

    @Test fun emptyShowsAllAndNonsenseShowsNone() {
        assertEquals(listOf("e1", "e2"), ids("  "))
        assertEquals(emptyList<String>(), ids("zzz"))
        assertEquals(emptyList<String>(), ids("7c:99"))
    }

    @Test fun subtitleIsTheMacAndTheModel() {
        assertEquals("68:22:9F:12:7C:87  |  V2804N", vsol.onuSubtitle)
    }
}
