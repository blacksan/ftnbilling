package ke.co.ftw.ftnadmin.ui.home

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import ke.co.ftw.ftnadmin.core.network.ApiClient
import ke.co.ftw.ftnadmin.core.network.MemoryTokenStore
import ke.co.ftw.ftnadmin.core.network.Session
import ke.co.ftw.ftnadmin.core.network.SessionManager
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.core.prefs.Settings
import ke.co.ftw.ftnadmin.data.accounts.AccountsRepository
import ke.co.ftw.ftnadmin.data.payments.PaymentsRepository
import ke.co.ftw.ftnadmin.data.routers.RouterContext
import ke.co.ftw.ftnadmin.data.routers.RouterLiveRepository
import ke.co.ftw.ftnadmin.data.sites.SitesRepository
import java.io.File
import java.time.LocalDate
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Test

/**
 * Pins Home's requests at the HTTP layer: the network series (path, period=today, and site= only for a picked router) and
 * the payments range (from= and to= as Nairobi dates, router=, limit=).
 */
class HomeSourceRequestTest {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private lateinit var file: File
    private lateinit var server: MockWebServer
    private lateinit var source: HomeSource

    private val body = """{"period":"today","from":"2026-12-02T00:00:00+03:00","to":"2026-12-02T09:14:03Z","bucket_s":300,
        "t":["2026-12-02T09:00:00Z","2026-12-02T09:05:00Z"],"down_bps":[41250000,null],"up_bps":[5120000,null],
        "latency_ms":[18.42,null],"routers_total":3,"routers_included":2,
        "now":{"down_bps":63500000,"up_bps":8200000,"latency_ms":null}}"""

    @Before fun setUp() {
        file = File.createTempFile("home-source-settings", ".preferences_pb").also { it.delete() }
        val settings = Settings(PreferenceDataStoreFactory.create(scope = scope, produceFile = { file }), scope)
        server = MockWebServer()
        server.start()
        val sessions = SessionManager(MemoryTokenStore(Session("a", "", "r", "", "d", UserInfo("1", "b", "owner"))))
        sessions.restore()
        val api = ApiClient.create(server.url("/").toString(), sessions)
        val sites = SitesRepository(api)
        source = HomeSource.of(RouterLiveRepository(api), sites, RouterContext(sites, settings, scope), PaymentsRepository(api), AccountsRepository(api))
    }

    @After fun tearDown() {
        server.shutdown()
        scope.cancel()
        file.delete()
    }

    @Test fun allRoutersAsksForTodayWithoutSite() = runBlocking {
        server.enqueue(MockResponse().setBody(body))
        val s = source.networkSeriesToday(null)
        val r = server.takeRequest()
        assertEquals("GET", r.method)
        assertEquals("/api/v1/network/series", r.requestUrl!!.encodedPath)
        assertEquals("today", r.requestUrl!!.queryParameter("period"))
        assertNull("no site= for all routers", r.requestUrl!!.queryParameter("site"))
        assertEquals(setOf("period"), r.requestUrl!!.queryParameterNames)
        // The answer parses, nulls included.
        assertEquals(listOf(41_250_000L, null), s.downBps)
        assertEquals(2, s.routersIncluded)
        assertEquals(3, s.routersTotal)
        assertNull(s.now.latencyMs)
    }

    @Test fun aPickedRouterAddsSite() = runBlocking {
        server.enqueue(MockResponse().setBody(body))
        source.networkSeriesToday("r7")
        val r = server.takeRequest()
        assertEquals("/api/v1/network/series", r.requestUrl!!.encodedPath)
        assertEquals("today", r.requestUrl!!.queryParameter("period"))
        assertEquals("r7", r.requestUrl!!.queryParameter("site"))
    }

    @Test fun aPaymentsRangeSendsFromToAndLimit() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"items":[{"key":"k1","amount_kes":1500,"status":"matched","paid_at":"2026-12-02T17:14:00Z"}],"next_cursor":"bzoy","totals":{"count":3,"revenue_kes":4000}}"""))
        val page = source.payments("r7", LocalDate.of(2026, 11, 3), LocalDate.of(2026, 12, 2), null, 200)
        val r = server.takeRequest()
        assertEquals("/api/v1/payments", r.requestUrl!!.encodedPath)
        assertEquals("2026-11-03", r.requestUrl!!.queryParameter("from"))
        assertEquals("2026-12-02", r.requestUrl!!.queryParameter("to"))
        assertEquals("200", r.requestUrl!!.queryParameter("limit"))
        assertEquals("r7", r.requestUrl!!.queryParameter("router"))
        assertNull(r.requestUrl!!.queryParameter("cursor"))
        assertEquals(listOf("k1"), page.items.map { it.key })
        assertEquals("bzoy", page.nextCursor)
        assertEquals(4_000L, page.totals.revenueKes)
    }
}
