package ke.co.ftw.ftnadmin.data.onu

import ke.co.ftw.ftnadmin.core.network.ApiJson
import ke.co.ftw.ftnadmin.data.equipment.TreeOnu
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The serial-first identity fields the server adds to every ONU: parsed, and the serial leads. */
class OnuIdentityTest {
    private val register = """
        {"id":"e1","kind":"ont","serial":"LABEL01","gpon_serial":"ZTEG0001","tr069_serial":"ZTEGTR069001","mac":"AA:BB:CC:00:10:01","model":"F670L","status":"installed",
         "primary_serial":"ZTEGTR069001","device_id":"0019C6 / F670L / ZTEGTR069001","ident_state":"linked","ident_class":"linked","ident_class_title":"Linked",
         "bound_by":"exact","bound_at":"2026-12-03T10:21:45Z"}
    """.trimIndent()

    @Test fun registerItemLeadsWithTheTr069SerialAndKeepsTheMac() {
        val e = ApiJson.decodeFromString(RegisterItem.serializer(), register)
        assertEquals("ZTEGTR069001", e.primary)
        assertEquals("0019C6 / F670L / ZTEGTR069001", e.deviceId)
        assertEquals("linked", e.identState)
        assertTrue(e.isCleanlyLinked)
        assertEquals("exact, 2026-12-03 10:21", e.boundSummary)
        assertEquals("AA:BB:CC:00:10:01", e.mac)
        assertEquals("LABEL01", e.serial)
    }

    @Test fun anOlderServerSendsNoIdentityAndTheSerialStillLeads() {
        val e = ApiJson.decodeFromString(RegisterItem.serializer(), """{"id":"e2","kind":"ont","serial":"LABEL02","gpon_serial":"ZTEG0002","mac":"AA:BB:CC:00:10:02"}""")
        assertEquals("ZTEG0002", e.primary)
        assertEquals("", e.deviceId)
        assertFalse(e.isCleanlyLinked)
        assertEquals("", e.boundSummary)
        assertEquals("LABEL02", RegisterItem(serial = "LABEL02").primary)
    }

    @Test fun anUnboundItemSendsYearOneAndShowsNoBind() {
        val e = ApiJson.decodeFromString(RegisterItem.serializer(), """{"id":"e3","serial":"S3","bound_at":"0001-01-01T00:00:00Z"}""")
        assertEquals("", e.boundSummary)
        val owner = ApiJson.decodeFromString(RegisterItem.serializer(), """{"id":"e4","serial":"S4","bound_by":"owner","bound_at":"0001-01-01T00:00:00Z"}""")
        assertEquals("owner", owner.boundSummary)
    }

    @Test fun treeOnuIsNamedBySerialAndAcceptsANullBind() {
        val t = ApiJson.decodeFromString(
            TreeOnu.serializer(),
            """{"id":"e1","serial":"LABEL01","mac":"AA:BB:CC:00:10:01","primary_serial":"ZTEGTR069001","device_id":"0019C6 / F670L / ZTEGTR069001","ident_class":"unknown","ident_class_title":"Contacted, not in inventory","bound_at":null}""",
        )
        assertEquals("ZTEGTR069001", t.title)
        assertNull(t.boundAt)
        assertEquals("", t.boundSummary)
        assertFalse(t.isCleanlyLinked)
        assertEquals("AA:BB:CC:00:10:01", TreeOnu(mac = "AA:BB:CC:00:10:01").title)
    }

    @Test fun acsOnuUsesItsTr069SerialAsPrimary() {
        val o = ApiJson.decodeFromString(Onu.serializer(), """{"id":"o1","serial":"ZTEGTR069001","primary_serial":"ZTEGTR069001","device_id":"0019C6 / F670L / ZTEGTR069001","ident_state":"contacted","ident_class":"contacted_not_linked","ident_class_title":"Contacted, not linked","bound_at":null}""")
        assertEquals("ZTEGTR069001", o.primary)
        assertEquals("contacted", o.identState)
        assertEquals("ZTEGTR069001", Onu(serial = "ZTEGTR069001").primary)
    }
}
