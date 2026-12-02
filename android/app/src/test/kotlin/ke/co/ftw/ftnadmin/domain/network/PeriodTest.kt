package ke.co.ftw.ftnadmin.domain.network

import org.junit.Assert.assertEquals
import org.junit.Test

class PeriodTest {
    @Test fun wireValuesAreTheServers() {
        assertEquals(listOf("24h", "7d", "30d"), Period.entries.map { it.qoeWire })
        assertEquals(listOf("today", "7d", "30d"), Period.entries.map { it.availabilityWire })
    }
}
