package ke.co.ftw.ftnadmin.data.routers

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.toArgb
import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import ke.co.ftw.ftnadmin.core.network.ApiClient
import ke.co.ftw.ftnadmin.core.network.MemoryTokenStore
import ke.co.ftw.ftnadmin.core.network.Session
import ke.co.ftw.ftnadmin.core.network.SessionManager
import ke.co.ftw.ftnadmin.core.network.UserInfo
import ke.co.ftw.ftnadmin.core.prefs.AppSettings
import ke.co.ftw.ftnadmin.core.prefs.Settings
import ke.co.ftw.ftnadmin.core.prefs.ThemeMode
import ke.co.ftw.ftnadmin.data.routers.RouterContext
import ke.co.ftw.ftnadmin.data.sites.SitesRepository
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.theme.OdinConnectBrand
import java.io.File
import kotlin.math.pow
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/**
 * The Odin Connect brand (palette of android/design/mock_gen.py and text contrast), the theme preference
 * (System/Light/Dark) and the persisted router selection, on a real DataStore file.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class ThemeAndRouterContextTest {
    /** A folder that is unique to each test and deleted after it, so no two tests ever share a DataStore file. */
    @get:Rule val tmp = TemporaryFolder()

    // Unconfined test dispatcher: DataStore writes, the selection flow and the repository calls run on the
    // calling thread instead of racing on Dispatchers.IO, and nothing runs after [tearDown] cancels the scope.
    private val dispatcher = UnconfinedTestDispatcher()
    private val scope = CoroutineScope(SupervisorJob() + dispatcher)
    private lateinit var file: File
    private lateinit var settings: Settings

    @Before fun setUp() {
        file = File(tmp.newFolder(), "settings.preferences_pb")
        settings = Settings(PreferenceDataStoreFactory.create(scope = scope, produceFile = { file }), scope)
    }

    @After fun tearDown() {
        // Cancel and wait for the scope's children (DataStore actor, stateIn collectors) before the folder is removed.
        scope.cancel()
        runBlocking { scope.coroutineContext[Job]?.join() }
    }

    private fun eventually(what: String, cond: () -> Boolean) {
        val end = System.currentTimeMillis() + 20_000
        while (!cond() && System.currentTimeMillis() < end) Thread.sleep(20)
        assertTrue(what, cond())
    }

    /** WCAG 2 contrast ratio of two opaque colours. */
    private fun contrast(a: Color, b: Color): Double {
        fun lum(c: Color): Double {
            val argb = c.toArgb()
            fun ch(shift: Int): Double {
                val v = ((argb shr shift) and 0xFF) / 255.0
                return if (v <= 0.03928) v / 12.92 else ((v + 0.055) / 1.055).pow(2.4)
            }
            return 0.2126 * ch(16) + 0.7152 * ch(8) + 0.0722 * ch(0)
        }
        val (hi, lo) = listOf(lum(a), lum(b)).sortedDescending()
        return (hi + 0.05) / (lo + 0.05)
    }

    private fun assertContrast(what: String, fg: Color, bg: Color, min: Double = 4.5) {
        val r = contrast(fg, bg)
        assertTrue("$what contrast ${"%.2f".format(r)} < $min", r >= min)
    }

    @Test fun brandIsOdinConnectWithTheMockUpPalette() {
        val b = OdinConnectBrand
        assertEquals("Odin Connect", b.name)
        // Dark: deep teal-ink page, cards, bars; teal primary, gold secondary.
        assertEquals(Color(0xFF0A1316), b.dark.background)
        assertEquals(Color(0xFF0A1316), b.dark.surface)
        assertEquals(Color(0xFF111D21), b.dark.surfaceContainerLow)
        assertEquals(Color(0xFF111D21), b.dark.surfaceContainer)
        assertEquals(Color(0xFF172A2F), b.dark.surfaceContainerHigh)
        assertEquals(Color(0xFF1A2D32), b.dark.surfaceContainerHighest)
        assertEquals(Color(0xFF5CC8C2), b.dark.primary)
        assertEquals(Color(0xFF06282A), b.dark.onPrimary)
        assertEquals(Color(0xFFF4B43A), b.dark.secondary)
        assertEquals(Color(0xFFEAF3F2), b.dark.onSurface)
        assertEquals(Color(0xFF8CA5A8), b.dark.onSurfaceVariant)
        assertEquals(Color(0xFFFF8A7A), b.dark.error)
        assertEquals(Color(0xFF5BD69B), b.extendedDark.success)
        assertEquals(Color(0xFFF4B43A), b.extendedDark.warning)
        // Light: pale page, white cards, deep teal primary, ink inverse surface (the selected bottom-bar pill).
        assertEquals(Color(0xFFF2F6F6), b.light.background)
        assertEquals(Color(0xFFFFFFFF), b.light.surfaceContainerLow)
        assertEquals(Color(0xFFFFFFFF), b.light.surfaceContainerLowest)
        assertEquals(Color(0xFF187C79), b.light.primary)
        assertEquals(Color(0xFFFFFFFF), b.light.onPrimary)
        assertEquals(Color(0xFFA46800), b.light.secondary)
        assertEquals(Color(0xFF0E2A30), b.light.onSurface)
        assertEquals(Color(0xFF567075), b.light.onSurfaceVariant)
        assertEquals(Color(0xFF0E2A30), b.light.inverseSurface)
        assertEquals(Color(0xFFFFFFFF), b.light.inverseOnSurface)
        assertEquals(Color(0xFFB3382A), b.light.error)
        assertEquals(Color(0xFF187346), b.extended.success)
    }

    @Test fun brandTextKeepsReadableContrastInBothSchemes() {
        val b = OdinConnectBrand
        listOf("dark" to (b.dark to b.extendedDark), "light" to (b.light to b.extended)).forEach { (name, pair) ->
            val (s, x) = pair
            listOf(s.background, s.surfaceContainerLow, s.surfaceContainerHigh, s.surfaceContainerHighest).forEachIndexed { i, bg ->
                assertContrast("$name onSurface on surface $i", s.onSurface, bg)
                assertContrast("$name onSurfaceVariant on surface $i", s.onSurfaceVariant, bg)
            }
            assertContrast("$name onPrimary on primary", s.onPrimary, s.primary)
            assertContrast("$name primary on cards", s.primary, s.surfaceContainerLow)
            assertContrast("$name error on cards", s.error, s.surfaceContainerLow)
            assertContrast("$name onError on error", s.onError, s.error)
            assertContrast("$name inverse pair", s.inverseOnSurface, s.inverseSurface)
            assertContrast("$name primary container pair", s.onPrimaryContainer, s.primaryContainer)
            assertContrast("$name secondary container pair", s.onSecondaryContainer, s.secondaryContainer)
            assertContrast("$name error container pair", s.onErrorContainer, s.errorContainer)
            assertContrast("$name success on cards", x.success, s.surfaceContainerLow)
            assertContrast("$name warning on cards", x.warning, s.surfaceContainerLow)
            assertContrast("$name success container pair", x.onSuccessContainer, x.successContainer)
            assertContrast("$name warning container pair", x.onWarningContainer, x.warningContainer)
            assertContrast("$name secondary on cards", s.secondary, s.surfaceContainerLow)
            assertContrast("$name onSecondary on secondary", s.onSecondary, s.secondary)
            // The 14 dp hazard icon of the "N/M routers in aggregate" note (warning colour) is a graphic: 3:1 on cards.
            assertContrast("$name warning icon on cards", x.warning, s.surfaceContainerLow, min = 3.0)
            // Unselected filter chips: the outline border is their control boundary on the page, cards and sheets.
            listOf(s.background, s.surfaceContainerLow).forEachIndexed { i, bg ->
                assertContrast("$name chip outline on surface $i", s.outline, bg, min = 3.0)
            }
            assertContrast("$name primary on page", s.primary, s.background)
            // Home's inset wells (chart panels, the range switch track, "See all"): their text and chart labels.
            assertContrast("$name onSurface on inset", s.onSurface, x.inset)
            assertContrast("$name onSurfaceVariant on inset", s.onSurfaceVariant, x.inset)
            // Status pills (StatusChip): the tone's text on a faint tint of the tone, over the page and over cards.
            val tint = if (name == "dark") 0.14f else 0.10f
            listOf(s.background, s.surfaceContainerLow).forEachIndexed { i, page ->
                listOf("good" to x.success, "warn" to x.warning, "bad" to s.error).forEach { (tone, fg) ->
                    assertContrast("$name $tone pill on surface $i", fg, fg.copy(alpha = tint).compositeOver(page))
                }
                // Neutral pills tint with onSurfaceVariant and write in onSurface.
                assertContrast("$name neutral pill on surface $i", s.onSurface, s.onSurfaceVariant.copy(alpha = tint).compositeOver(page))
            }
        }
    }

    @Test fun themeModeResolvesLightDarkAndFollowsTheSystem() {
        assertTrue(ThemeMode.Dark.isDark(systemDark = false))
        assertFalse(ThemeMode.Light.isDark(systemDark = true))
        assertTrue(ThemeMode.System.isDark(systemDark = true))
        assertFalse(ThemeMode.System.isDark(systemDark = false))
    }

    @Test fun themeModeKeysRoundTripAndUnknownMeansSystem() {
        ThemeMode.entries.forEach { assertEquals(it, ThemeMode.fromKey(it.key)) }
        assertEquals(ThemeMode.System, ThemeMode.fromKey(null))
        assertEquals(ThemeMode.System, ThemeMode.fromKey("sepia"))
        assertEquals(ThemeMode.System, AppSettings().themeMode)
    }

    @Test fun chosenThemeIsSavedAndEmittedAtRuntime() = runBlocking {
        assertEquals(ThemeMode.System, settings.flow.first().themeMode)
        settings.update { it.copy(themeMode = ThemeMode.Dark) }
        assertEquals(ThemeMode.Dark, settings.flow.first().themeMode)
        settings.update { it.copy(themeMode = ThemeMode.Light) }
        assertEquals(ThemeMode.Light, settings.flow.first().themeMode)
        // Other settings are untouched by a theme change.
        assertTrue(settings.flow.first().flagSecure)
    }

    @Test fun themeAndRouterChoicesAreWrittenToDisk() = runBlocking {
        settings.update { it.copy(themeMode = ThemeMode.Dark, selectedRouterId = "r1") }
        val read = settings.flow.first()
        assertEquals(ThemeMode.Dark, read.themeMode)
        assertEquals("r1", read.selectedRouterId)
        eventually("saved to disk") { file.exists() && file.length() > 0 }
    }

    @Test fun selectedRouterIsPersistedAndFallsBackToAllWhenItDisappears() {
        val server = MockWebServer()
        server.start()
        try {
            val sessions = SessionManager(MemoryTokenStore(Session("a", "", "r", "", "d", UserInfo("1", "b", "owner"))))
            sessions.restore()
            val api = ApiClient.create(server.url("/").toString(), sessions, io = dispatcher)
            val ctx = RouterContext(SitesRepository(api), settings, scope)
            assertNull(ctx.selection.value)

            ctx.select("r1")
            eventually("selection saved") { ctx.selection.value == "r1" }

            server.enqueue(MockResponse().setBody("""{"items":[{"router_id":"r1","router_name":"Kilimani","online":true},{"id":"r2","name":"Lavington"}]}"""))
            ctx.refresh()
            eventually("routers loaded") { ctx.routers.value is Loadable.Ready }
            assertEquals("r1", ctx.selection.value)
            assertEquals("Kilimani", ctx.selectedRouter()?.label)

            // The saved router is gone from the server: back to "All routers".
            server.enqueue(MockResponse().setBody("""{"items":[{"id":"r2","name":"Lavington"}]}"""))
            ctx.refresh()
            eventually("fallback to all") { ctx.selection.value == null }
            assertNull(ctx.selectedRouter())

            ctx.select("r2")
            eventually("r2 selected") { ctx.selection.value == "r2" }
            ctx.select(null)
            eventually("all selected") { ctx.selection.value == null }
            // ...and "All routers" is what was written to disk, not just what the flow last showed.
            assertEquals("", runBlocking { settings.flow.first().selectedRouterId })
        } finally {
            server.shutdown()
        }
    }
}
