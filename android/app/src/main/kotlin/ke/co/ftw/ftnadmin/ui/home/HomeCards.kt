package ke.co.ftw.ftnadmin.ui.home

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.core.util.bpsToMbps
import ke.co.ftw.ftnadmin.core.util.formatMbps
import ke.co.ftw.ftnadmin.data.routers.OverviewRevenue
import ke.co.ftw.ftnadmin.domain.money.MonthRevenue
import ke.co.ftw.ftnadmin.domain.money.OTHER_KEY
import ke.co.ftw.ftnadmin.domain.money.PaymentDigest
import ke.co.ftw.ftnadmin.domain.money.Share
import ke.co.ftw.ftnadmin.domain.network.BUCKET_S
import ke.co.ftw.ftnadmin.domain.network.HourState
import ke.co.ftw.ftnadmin.domain.network.Inclusion
import ke.co.ftw.ftnadmin.domain.network.NetworkPerf
import ke.co.ftw.ftnadmin.domain.network.hourStrip
import ke.co.ftw.ftnadmin.ui.common.formatKes
import ke.co.ftw.ftnadmin.ui.common.paymentMethodLabel
import ke.co.ftw.ftnadmin.ui.designsystem.chart.BarChart
import ke.co.ftw.ftnadmin.ui.designsystem.chart.HourStrip
import ke.co.ftw.ftnadmin.ui.designsystem.chart.LatencyChart
import ke.co.ftw.ftnadmin.ui.designsystem.chart.SERVER_ZONE
import ke.co.ftw.ftnadmin.ui.designsystem.chart.Sparkline
import ke.co.ftw.ftnadmin.ui.designsystem.chart.ThroughputChart
import ke.co.ftw.ftnadmin.ui.designsystem.component.BigFigure
import ke.co.ftw.ftnadmin.ui.designsystem.component.CardHeader
import ke.co.ftw.ftnadmin.ui.designsystem.component.CompactCardPadding
import ke.co.ftw.ftnadmin.ui.designsystem.component.CompactGap
import ke.co.ftw.ftnadmin.ui.designsystem.component.InsetPanel
import ke.co.ftw.ftnadmin.ui.designsystem.component.LoadingSpinner
import ke.co.ftw.ftnadmin.ui.designsystem.component.MeterBar
import ke.co.ftw.ftnadmin.ui.designsystem.component.OdinCard
import ke.co.ftw.ftnadmin.ui.designsystem.component.OverlineLabel
import ke.co.ftw.ftnadmin.ui.designsystem.component.ShareBar
import ke.co.ftw.ftnadmin.ui.designsystem.component.ShareSwatch
import ke.co.ftw.ftnadmin.ui.designsystem.component.StatusChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.TintedIcon
import ke.co.ftw.ftnadmin.ui.designsystem.component.Tone
import ke.co.ftw.ftnadmin.ui.designsystem.component.color
import ke.co.ftw.ftnadmin.ui.designsystem.icon.OdinIcons
import ke.co.ftw.ftnadmin.ui.designsystem.theme.AppTheme
import java.time.format.DateTimeFormatter
import java.time.format.TextStyle as DateTextStyle
import java.util.Locale
import kotlin.math.roundToLong

/** "3 Nov": the first day under the 30-day bars. */
private val DAY_MONTH = DateTimeFormatter.ofPattern("d MMM", Locale.ENGLISH)

/** "14:00", 24-hour, Nairobi time: when today's download peaked. */
private val PEAK_CLOCK = DateTimeFormatter.ofPattern("HH:mm", Locale.ENGLISH).withZone(SERVER_ZONE)

// ---- the three views ----

/**
 * Today fits one phone screen, in three labelled groups: Finance (the revenue hero and today's payments), Customers (houses
 * and the plans ending soon) and Network (throughput with the routers and latency folded in).
 */
internal fun todayBlocks(ui: HomeUiState, actions: HomeActions, callbacks: HomeCallbacks, stack: Boolean): List<Block> = listOf(
    Block { m ->
        Group(stringResource(R.string.home_group_finance), m) {
            RevenueHero(ui, { callbacks.onView(HomeView.Money) }, Modifier.fillMaxWidth())
            TodayPaymentsRow(ui.money, actions.onPayments, callbacks.onRetry, Modifier.fillMaxWidth())
        }
    },
    Block { m ->
        Group(stringResource(R.string.home_group_customers), m) { TileGrid(ui, actions, stack, Modifier.fillMaxWidth()) }
    },
    Block { m ->
        Group(stringResource(R.string.home_group_network), m) {
            ThroughputCard(ui.perf, ui.routerId == null, callbacks.onRetry, Modifier.fillMaxWidth(), onOpen = { callbacks.onView(HomeView.Network) })
        }
    },
)

/** A labelled group of Today: a small overline heading (not a card) over its cards, [CompactGap] apart. */
@Composable
private fun Group(label: String, modifier: Modifier, content: @Composable ColumnScope.() -> Unit) {
    Column(modifier, verticalArrangement = Arrangement.spacedBy(CompactGap)) {
        OverlineLabel(label, Modifier.padding(start = 4.dp).semantics { heading() }, compact = true)
        content()
    }
}

internal fun moneyBlocks(ui: HomeUiState, callbacks: HomeCallbacks): List<Block> = listOf(
    Block { m -> RevenueDailyCard(ui.money, callbacks.onRetry, m) },
    Block { m -> RevenuePerMonthCard(ui, callbacks.onRetry, m) },
    Block { m -> ByPlanCard(ui.money, ui.planNames, callbacks.onRetry, m) },
    Block { m -> ByMethodCard(ui.money, callbacks.onRetry, m) },
    Block { m -> NewSubscribersCard(ui.newPerWeek, callbacks.onRetry, m) },
)

internal fun networkBlocks(ui: HomeUiState, callbacks: HomeCallbacks): List<Block> = listOf(
    Block { m -> ThroughputCard(ui.perf, ui.routerId == null, callbacks.onRetry, m) },
    Block { m -> UptimeCard(ui.perf, callbacks.onRetry, m) },
    Block { m -> LatencyCard(ui.perf, ui.routerId == null, callbacks.onRetry, m) },
    Block { m -> HousesOnlineCard(ui, callbacks.onRetry, m) },
)

// ---- shared pieces ----

/** A Home card: [OdinCard] (the app's edges in both themes) with the compact card padding and a 6 dp rhythm (or [gap]). */
@Composable
private fun HomeCard(modifier: Modifier, onClick: (() -> Unit)? = null, gap: Dp = CompactGap, content: @Composable ColumnScope.() -> Unit) {
    val body: @Composable ColumnScope.() -> Unit = {
        Column(Modifier.fillMaxWidth().padding(horizontal = CompactCardPadding, vertical = 10.dp), verticalArrangement = Arrangement.spacedBy(gap), content = content)
    }
    if (onClick != null) OdinCard(onClick = onClick, modifier = modifier, content = body) else OdinCard(modifier = modifier, content = body)
}

/** What a card shows while its data is [Loadable.Loading] (the app's loading indicator) or [Loadable.Failed] (the message and Try again). */
@Composable
private fun <T> Body(state: Loadable<T>, onRetry: () -> Unit, content: @Composable (T) -> Unit) {
    when (state) {
        is Loadable.Ready -> content(state.value)
        Loadable.Loading -> Waiting()
        is Loadable.Failed -> Column {
            Text(state.message, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error)
            TextButton(onClick = onRetry) { Text(stringResource(R.string.action_try_again)) }
        }
    }
}

@Composable
private fun Waiting() {
    Row(Modifier.fillMaxWidth().padding(vertical = 8.dp), horizontalArrangement = Arrangement.Center) { LoadingSpinner() }
}

@Composable
private fun Muted(text: String) {
    Text(text, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
}

/**
 * The line under a figure: it wraps, so nothing is cut at a narrow width or a large font. [maxLines] caps text that comes
 * from the server and could be any length (What's next), so one long line cannot grow the whole tile row.
 */
@Composable
private fun Foot(text: String) {
    Text(text, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
}

/** A card's big figure at the dense Home size. */
@Composable
private fun Figure(value: String, unit: String? = null, prefix: String? = null, color: Color = MaterialTheme.colorScheme.onSurface) {
    BigFigure(value, unit = unit, prefix = prefix, color = color, style = MaterialTheme.typography.headlineMedium)
}

/** A tile: a header, a big figure with its unit, and one line under it; the whole card opens [onClick] (at least 48 dp tall). */
@Composable
private fun Tile(
    title: String,
    icon: ImageVector,
    modifier: Modifier,
    loading: Boolean,
    value: String,
    unit: String?,
    foot: String?,
    onClick: (() -> Unit)? = null,
    tint: Color = MaterialTheme.colorScheme.primary,
) {
    HomeCard(modifier, onClick, gap = 2.dp) {
        CardHeader(title, icon, tint, compact = true)
        if (loading) {
            Waiting()
        } else {
            Figure(value, unit = unit)
            if (!foot.isNullOrBlank()) Foot(foot)
        }
    }
}

/** "3/4 routers in aggregate" with a small gold hazard triangle; TalkBack reads "Warning: 3 of 4 routers included". */
@Composable
private fun InclusionNote(inclusion: Inclusion) {
    val text = inclusion.note ?: return
    Row(
        Modifier.clearAndSetSemantics { contentDescription = inclusion.description },
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Icon(OdinIcons.Warning, contentDescription = null, tint = AppTheme.extended.warning, modifier = Modifier.size(14.dp))
        Text(text, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

/** Colour of a change: success up, error down, muted when flat. */
@Composable
private fun deltaColor(now: Long, before: Long): Color = when {
    now > before -> AppTheme.extended.success
    now < before -> MaterialTheme.colorScheme.error
    else -> MaterialTheme.colorScheme.onSurfaceVariant
}

private fun pct(v: Double): String = String.format(Locale.US, "%.0f%%", v)

private fun oneDecimal(v: Double): String = String.format(Locale.US, "%.1f", v)

private fun whole(v: Double): String = String.format(Locale.US, "%.0f", v)

// ---- Today ----

/**
 * The revenue hero: today's figure in gold with the change on yesterday and the month total, and a 30-day sparkline. The card
 * opens the Money view ([onOpen]), where the 30-day bars and the 12 months are.
 */
@Composable
private fun RevenueHero(ui: HomeUiState, onOpen: () -> Unit, modifier: Modifier) {
    val revenue = (ui.overview as? Loadable.Ready)?.value?.revenue
    HomeCard(modifier, onClick = onOpen, gap = 2.dp) {
        CardHeader(stringResource(R.string.ui_revenue), OdinIcons.Payments, MaterialTheme.colorScheme.secondary, compact = true) {
            if (revenue != null) {
                Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(stringResource(R.string.home_month_lower), Modifier.alignByBaseline(), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(formatKes(revenue.monthKes), Modifier.alignByBaseline(), style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.onSurface, maxLines = 1, softWrap = false)
                }
            }
        }
        val average = (ui.money as? Loadable.Ready)?.value?.average7?.lastOrNull()?.roundToLong()
        when (val o = ui.overview) {
            is Loadable.Ready -> RevenueFigures(o.value.revenue, average)
            Loadable.Loading -> Waiting()
            // The overview's own error and Try again are at the top of the screen.
            is Loadable.Failed -> Unit
        }
        // No "Try again" inside this card: the whole card is one button, and a button inside a button is not reachable with
        // TalkBack (the clickable card merges its contents into one node). The 30 days have their own Try again on Money.
        when (val d = ui.money) {
            is Loadable.Ready -> RevenueSpark(d.value)
            Loadable.Loading -> Waiting()
            is Loadable.Failed -> Text(d.message, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
        }
    }
}

/** "KES 4,500 today" in gold with "▼ 1,500 vs yesterday" and the 7-day average beside it (under it at large font sizes). */
@Composable
private fun RevenueFigures(r: OverviewRevenue, average7: Long?) {
    val amount = formatKes(r.todayKes).removePrefix("KES ")
    val averageText = average7?.let { stringResource(R.string.home_avg7, formatKes(it)) }
    val desc = listOfNotNull(stringResource(R.string.home_revenue_desc, formatKes(r.todayKes), formatKes(r.yesterdayKes), formatKes(r.monthKes)), averageText).joinToString(". ")
    val figure: @Composable () -> Unit = {
        BigFigure(amount, prefix = stringResource(R.string.ui_kes), unit = stringResource(R.string.home_today_lower), color = MaterialTheme.colorScheme.secondary, style = MaterialTheme.typography.headlineLarge)
    }
    val change: @Composable (Alignment.Horizontal) -> Unit = { align ->
        Column(horizontalAlignment = align, modifier = Modifier.padding(bottom = 2.dp)) {
            Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(deltaText(r.todayKes, r.yesterdayKes), style = MaterialTheme.typography.bodySmall, color = deltaColor(r.todayKes, r.yesterdayKes))
                Text(stringResource(R.string.home_vs_yesterday), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if (averageText != null) Text(averageText, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
    val m = Modifier.fillMaxWidth().clearAndSetSemantics { contentDescription = desc }
    if (LocalDensity.current.fontScale >= LARGE_FONT_SCALE) {
        Column(m) {
            figure()
            change(Alignment.Start)
        }
    } else {
        Row(m, verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.SpaceBetween) {
            figure()
            change(Alignment.End)
        }
    }
}

/** The last 30 days of revenue as a gold curve with today at the end; TalkBack reads today and the best day. */
@Composable
private fun RevenueSpark(d: PaymentDigest) {
    if (d.dailyKes.size < 2) {
        // Nothing to draw: say so in the space the curve would take.
        Box(Modifier.fillMaxWidth().height(32.dp), contentAlignment = Alignment.CenterStart) {
            Text(stringResource(R.string.home_no_revenue_30_days), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        return
    }
    val desc = stringResource(R.string.home_revenue_spark_desc, formatKes(d.dailyKes.lastOrNull() ?: 0L), formatKes(d.dailyKes.maxOrNull() ?: 0L))
    Sparkline(
        values = d.dailyKes.map { it.toDouble() },
        modifier = Modifier.clearAndSetSemantics { contentDescription = desc },
        color = MaterialTheme.colorScheme.secondary,
        height = 32.dp,
    )
}

/** Houses and Ending soon side by side (one under the other when [stack]); each opens the Customers tab. */
@Composable
private fun TileGrid(ui: HomeUiState, actions: HomeActions, stack: Boolean, modifier: Modifier) {
    val tiles: List<@Composable (Modifier) -> Unit> = listOf(
        { m -> HousesTile(ui, actions.onHouses, m) },
        { m -> EndingSoonTile(ui, actions.onHouses, m) },
    )
    if (stack) {
        Column(modifier, verticalArrangement = Arrangement.spacedBy(CompactGap)) { tiles.forEach { it(Modifier.fillMaxWidth()) } }
    } else {
        Row(modifier.height(IntrinsicSize.Max), horizontalArrangement = Arrangement.spacedBy(CompactGap)) {
            tiles.forEach { it(Modifier.weight(1f).fillMaxHeight()) }
        }
    }
}

/** 30 gold bars, today solid, with the 7-day average line. */
@Composable
private fun DailyBars(d: PaymentDigest) {
    val best = d.dailyKes.maxOrNull() ?: 0L
    BarChart(
        values = d.dailyKes.map { it.toDouble() },
        color = MaterialTheme.colorScheme.secondary,
        summary = stringResource(R.string.home_daily_bars_desc, formatKes(d.dailyKes.last()), formatKes(best), formatKes(d.totalKes)),
        average = d.average7,
        plotHeight = 88.dp,
        startLabel = DAY_MONTH.format(d.days.first()),
        endLabel = stringResource(R.string.period_today),
        averageLabel = stringResource(R.string.home_seven_day_average),
    )
}

/** 12 monthly bars (this month solid), month initials under them and a Y axis in thousands of KES. */
@Composable
private fun MonthBars(months: List<MonthRevenue>) {
    val last = months.lastOrNull() ?: return
    BarChart(
        values = months.map { it.kes / 1000.0 },
        color = MaterialTheme.colorScheme.secondary,
        summary = stringResource(R.string.home_month_bars_desc, formatKes(last.kes), formatKes(months.maxOf { it.kes })),
        plotHeight = 96.dp,
        axis = true,
        unit = stringResource(R.string.home_thousands_kes),
        xLabels = months.map { it.month.month.getDisplayName(DateTextStyle.NARROW, Locale.ENGLISH) },
    )
}

@Composable
private fun HousesTile(ui: HomeUiState, onOpen: () -> Unit, modifier: Modifier) {
    val o = (ui.overview as? Loadable.Ready)?.value
    val total = ui.housesTotal
    Tile(
        title = stringResource(R.string.home_houses),
        icon = OdinIcons.Home,
        modifier = modifier,
        loading = o == null && ui.overview is Loadable.Loading,
        value = o?.active?.toString() ?: "-",
        unit = total?.takeIf { it > 0 }?.let { stringResource(R.string.home_of_n, it) } ?: stringResource(R.string.home_active),
        foot = o?.let { h ->
            offlineHouses(h.active, h.onlineNow)?.let { stringResource(R.string.home_online_offline, h.onlineNow, it) }
                ?: stringResource(R.string.home_n_online, h.onlineNow)
        },
        onClick = onOpen,
    )
}

/**
 * Houses whose plan ends within 7 days (the overview's own count). The money those plans are worth is not on Today: it
 * would need every account and its package, which Today does not load.
 */
@Composable
private fun EndingSoonTile(ui: HomeUiState, onOpen: () -> Unit, modifier: Modifier) {
    val o = (ui.overview as? Loadable.Ready)?.value
    val n = o?.health?.expiring7d ?: 0
    Tile(
        title = stringResource(R.string.home_ending_soon),
        icon = OdinIcons.Timer,
        modifier = modifier,
        loading = o == null && ui.overview is Loadable.Loading,
        value = o?.let { n.toString() } ?: "-",
        unit = pluralStringResource(R.plurals.home_ending_houses, n),
        foot = stringResource(R.string.home_ending_foot),
        onClick = onOpen,
        tint = if (n > 0) AppTheme.extended.warning else MaterialTheme.colorScheme.primary,
    )
}

/** One row: today's payments, their count and total; it opens the Payments tab (the list, with each payment's status). */
@Composable
private fun TodayPaymentsRow(money: Loadable<PaymentDigest>, onPayments: () -> Unit, onRetry: () -> Unit, modifier: Modifier) {
    val d = (money as? Loadable.Ready)?.value
    if (d == null) {
        HomeCard(modifier) {
            CardHeader(stringResource(R.string.home_todays_payments), OdinIcons.Payments, MaterialTheme.colorScheme.secondary, compact = true)
            Body(money, onRetry) {}
        }
        return
    }
    val unmatched = unmatchedCount(d.today)
    val count = pluralStringResource(R.plurals.home_payments_count, d.today.size, d.today.size)
    val warning = AppTheme.extended.warning
    // "3 payments · 1 not matched": the unmatched part (payments that arrived today without a house) in the warning colour.
    val line = if (unmatched > 0) {
        val tail = pluralStringResource(R.plurals.home_unmatched, unmatched, unmatched)
        buildAnnotatedString {
            append(count)
            append(" · ")
            withStyle(SpanStyle(color = warning)) { append(tail) }
        }
    } else {
        AnnotatedString(count)
    }
    OdinCard(onClick = onPayments, modifier = modifier) {
        Row(
            Modifier.fillMaxWidth().heightIn(min = 48.dp).padding(horizontal = CompactCardPadding, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            TintedIcon(OdinIcons.Payments, MaterialTheme.colorScheme.secondary, size = 32.dp, iconSize = 18.dp)
            Column(Modifier.weight(1f)) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(stringResource(R.string.home_todays_payments), Modifier.weight(1f), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(formatKes(d.todayKes), style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.secondary, maxLines = 1, softWrap = false)
                }
                Text(line, style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.onSurface)
            }
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

// ---- Network (the Throughput card is on Today too, in its dense form) ----

/**
 * Throughput today. On Today ([onOpen] set) it is the whole Network group: the current figures, one line with the routers up,
 * the share up today and the latency, and a short curve (teal download, dotted gold upload); the card opens the Network view; on Network it keeps the full chart with its axes. The "N/M routers" hazard
 * note sits in the header in both.
 */
@Composable
private fun ThroughputCard(perf: Loadable<NetworkPerf>, all: Boolean, onRetry: () -> Unit, modifier: Modifier, onOpen: (() -> Unit)? = null) {
    val ready = (perf as? Loadable.Ready)?.value
    val note = ready?.inclusion
    val trailing: (@Composable () -> Unit)? = if (note?.note != null) { { InclusionNote(note) } } else null
    HomeCard(modifier, onClick = if (ready != null) onOpen else null, gap = if (onOpen != null) 2.dp else CompactGap) {
        CardHeader(
            stringResource(if (all) R.string.home_throughput_all else R.string.home_throughput),
            OdinIcons.Pulse,
            MaterialTheme.colorScheme.primary,
            compact = true,
            trailing = trailing,
        )
        Body(perf, onRetry) { p ->
            when {
                p.visible == 0 -> Muted(stringResource(R.string.home_no_routers))
                p.inclusion.none -> {
                    Muted(stringResource(R.string.home_no_routers_reachable))
                    if (onOpen != null) NetworkSummaryLines(p)
                }
                else -> {
                    val down = p.nowDownBps?.let { formatMbps(bpsToMbps(it)) }
                    val up = p.nowUpBps?.let { formatMbps(bpsToMbps(it)) }
                    Row(verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        Figure(down ?: "-", unit = stringResource(R.string.home_mbps_down_unit), color = MaterialTheme.colorScheme.primary)
                        up?.let {
                            Text(
                                stringResource(R.string.home_mbps_up, it),
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.secondary,
                                modifier = Modifier.padding(bottom = 4.dp),
                            )
                        }
                    }
                    if (onOpen != null) NetworkSummaryLines(p)
                    val t = p.aggregate.throughput
                    if (t.size > 1 && onOpen != null) {
                        val desc = stringResource(R.string.home_throughput_spark_desc, down ?: "-", up ?: "-")
                        Sparkline(
                            values = t.map { bpsToMbps(it.downBps) },
                            second = t.map { bpsToMbps(it.upBps) },
                            modifier = Modifier.clearAndSetSemantics { contentDescription = desc },
                            color = MaterialTheme.colorScheme.primary,
                            height = 38.dp,
                        )
                    } else if (t.size > 1) {
                        InsetPanel(compact = true) {
                            ThroughputChart(
                                downBps = t.map { it.downBps },
                                upBps = t.map { it.upBps },
                                times = p.aggregate.times,
                                plotHeight = 96.dp,
                                gapS = BUCKET_S,
                                zone = SERVER_ZONE,
                            )
                        }
                    } else {
                        Muted(stringResource(R.string.home_no_samples_today))
                    }
                }
            }
        }
    }
}

/**
 * The routers and latency of the Network card as two deliberate lines, so no phrase breaks mid-way: "2 of 2 routers up · 99.2%
 * today" and "18 ms latency · peak 92 Mbps at 14:00" (a line with nothing to say is left out).
 */
@Composable
private fun NetworkSummaryLines(p: NetworkPerf) {
    val s = networkSummary(p)
    val first = listOfNotNull(
        if (s.total > 0) stringResource(R.string.home_routers_up, s.up, s.total) else null,
        s.sharePct?.let { stringResource(R.string.home_pct_today, oneDecimal(it)) },
    )
    val second = listOfNotNull(
        s.latencyMs?.let { stringResource(R.string.home_latency_ms, whole(it)) },
        s.peak?.let { stringResource(R.string.home_peak, formatMbps(it.mbps), PEAK_CLOCK.format(it.at)) },
    )
    listOf(first, second).filter { it.isNotEmpty() }.forEach { Foot(it.joinToString(" · ")) }
}

@Composable
private fun UptimeCard(perf: Loadable<NetworkPerf>, onRetry: () -> Unit, modifier: Modifier) {
    val p = (perf as? Loadable.Ready)?.value
    val h = p?.uptime
    val up = h?.upNow ?: p?.up ?: 0
    val total = h?.total ?: p?.visible ?: 0
    HomeCard(modifier) {
        CardHeader(stringResource(R.string.home_uptime_today), OdinIcons.Router, MaterialTheme.colorScheme.primary, compact = true) {
            if (total > 0) StatusChip(stringResource(R.string.home_n_of_m_up, up, total), if (up >= total) Tone.Good else Tone.Bad)
        }
        Body(perf, onRetry) { v ->
            when {
                v.visible == 0 -> Muted(stringResource(R.string.home_no_routers))
                h == null -> {
                    // No history from the server (older server or the monitor off): the share up now only.
                    Figure(whole(v.upPercent), unit = stringResource(R.string.home_pct_up_now))
                    Foot(stringResource(R.string.ui_history_not_available_yet))
                }
                else -> {
                    Figure(h.overallPct?.let(::oneDecimal) ?: "-", unit = stringResource(R.string.home_pct_up))
                    val hours = h.hourStrip(SERVER_ZONE)
                    val down = hours.count { it == HourState.Down }
                    InsetPanel(compact = true) {
                        HourStrip(
                            hours = hours.map { s -> if (s == HourState.NoData) null else s == HourState.Up },
                            summary = pluralStringResource(R.plurals.home_hours_down_desc, down, down),
                            middleLabel = stringResource(R.string.home_by_hour),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun LatencyCard(perf: Loadable<NetworkPerf>, all: Boolean, onRetry: () -> Unit, modifier: Modifier) {
    HomeCard(modifier) {
        CardHeader(stringResource(if (all) R.string.home_latency_average else R.string.home_latency), OdinIcons.Gauge, MaterialTheme.colorScheme.primary, compact = true)
        Body(perf, onRetry) { p ->
            InclusionNote(p.inclusion)
            when {
                p.visible == 0 -> Muted(stringResource(R.string.home_no_routers))
                p.inclusion.none -> Muted(stringResource(R.string.home_no_routers_reachable))
                else -> {
                    val avg = p.aggregate.averageLatencyMs
                    if (avg != null) {
                        Figure(whole(avg), unit = stringResource(R.string.home_ms_average))
                    } else {
                        Figure(p.nowLatencyMs?.let(::whole) ?: "-", unit = stringResource(R.string.home_ms))
                    }
                    if (p.aggregate.latency.size > 1) {
                        InsetPanel(compact = true) {
                            LatencyChart(p.aggregate.latencyTimes, p.aggregate.latency.map { it.ms }, plotHeight = 72.dp, gapS = BUCKET_S)
                        }
                    } else {
                        Muted(stringResource(R.string.home_no_ping_today))
                    }
                }
            }
        }
    }
}

/** Houses online now of the houses in scope; the server keeps no history of it, so the card says so instead of a chart. */
@Composable
private fun HousesOnlineCard(ui: HomeUiState, onRetry: () -> Unit, modifier: Modifier) {
    HomeCard(modifier) {
        CardHeader(stringResource(R.string.home_houses_online), OdinIcons.Home, MaterialTheme.colorScheme.primary, compact = true)
        Body(ui.overview, onRetry) { o ->
            val total = ui.housesTotal
            Figure(o.onlineNow.toString(), unit = total?.takeIf { it > 0 }?.let { stringResource(R.string.home_of_n, it) } ?: stringResource(R.string.home_online_now))
            Foot(stringResource(R.string.ui_history_not_available_yet))
        }
    }
}

// ---- Money ----

/** The last 30 days, a bar per day (today solid) with the 7-day average line: what the Today hero's curve summarises. */
@Composable
private fun RevenueDailyCard(money: Loadable<PaymentDigest>, onRetry: () -> Unit, modifier: Modifier) {
    HomeCard(modifier) {
        CardHeader(stringResource(R.string.home_revenue_30_days), OdinIcons.Payments, MaterialTheme.colorScheme.secondary, compact = true)
        Body(money, onRetry) { d ->
            Figure(formatKes(d.totalKes).removePrefix("KES "), prefix = stringResource(R.string.ui_kes), color = MaterialTheme.colorScheme.secondary)
            InsetPanel(compact = true) { DailyBars(d) }
        }
    }
}

@Composable
private fun RevenuePerMonthCard(ui: HomeUiState, onRetry: () -> Unit, modifier: Modifier) {
    HomeCard(modifier) {
        CardHeader(stringResource(R.string.home_revenue_per_month), OdinIcons.Payments, MaterialTheme.colorScheme.secondary, compact = true)
        val o = (ui.overview as? Loadable.Ready)?.value
        if (o != null) Figure(formatKes(o.revenue.monthKes).removePrefix("KES "), prefix = stringResource(R.string.ui_kes), color = MaterialTheme.colorScheme.secondary)
        Body(ui.months, onRetry) { months ->
            val now = months.lastOrNull()
            val before = months.getOrNull(months.size - 2)
            if (now != null && before != null) {
                val month = before.month.month.getDisplayName(DateTextStyle.FULL, Locale.ENGLISH)
                val delta = deltaText(now.kes, before.kes)
                val tint = deltaColor(now.kes, before.kes)
                val tail = stringResource(R.string.home_on_month, month)
                Text(
                    buildAnnotatedString {
                        withStyle(SpanStyle(color = tint)) { append(delta) }
                        append(" ")
                        append(tail)
                    },
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            InsetPanel(compact = true) { MonthBars(months) }
        }
    }
}

@Composable
private fun planLabel(key: String, names: Map<String, String>): String = when (key) {
    OTHER_KEY -> stringResource(R.string.home_other_plans)
    "" -> stringResource(R.string.home_no_plan)
    // Names that could not be read are not "removed": show the plan's id until they load.
    else -> names[key] ?: if (names.isEmpty()) key else stringResource(R.string.home_unknown_plan)
}

@Composable
private fun ByPlanCard(money: Loadable<PaymentDigest>, names: Map<String, String>, onRetry: () -> Unit, modifier: Modifier) {
    HomeCard(modifier) {
        CardHeader(stringResource(R.string.home_revenue_by_plan), OdinIcons.Gauge, MaterialTheme.colorScheme.primary, compact = true)
        Body(money, onRetry) { d ->
            if (d.byPlan.isEmpty()) {
                Muted(stringResource(R.string.home_no_revenue_30_days))
            } else {
                val teal = MaterialTheme.colorScheme.primary
                ShareBar(d.byPlan.map { it.kes.toFloat() }, teal)
                d.byPlan.forEachIndexed { i, s -> ShareRow(i, planLabel(s.key, names), s, teal) }
            }
        }
    }
}

@Composable
private fun ShareRow(index: Int, label: String, s: Share, color: Color) {
    Row(Modifier.fillMaxWidth().semantics(mergeDescendants = true) {}, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        ShareSwatch(index, color)
        Text(label, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurface, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
        Text(pct(s.pct), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(formatKes(s.kes), style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurface, maxLines = 1, softWrap = false)
    }
}

@Composable
private fun ByMethodCard(money: Loadable<PaymentDigest>, onRetry: () -> Unit, modifier: Modifier) {
    HomeCard(modifier) {
        CardHeader(stringResource(R.string.home_revenue_by_method), OdinIcons.Ticket, MaterialTheme.colorScheme.primary, compact = true)
        Body(money, onRetry) { d ->
            if (d.byMethod.isEmpty()) {
                Muted(stringResource(R.string.home_no_revenue_30_days))
            } else {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    d.byMethod.forEach { s ->
                        Column(Modifier.semantics(mergeDescendants = true) {}, verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Text(paymentMethodLabel(s.key), style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.onSurface, modifier = Modifier.weight(1f))
                                Text(
                                    "${pct(s.pct)} · ${formatKes(s.kes)}",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    textAlign = TextAlign.End,
                                )
                            }
                            MeterBar((s.pct / 100.0).toFloat(), MaterialTheme.colorScheme.primary)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun NewSubscribersCard(weekly: Loadable<List<Int>>, onRetry: () -> Unit, modifier: Modifier) {
    HomeCard(modifier) {
        CardHeader(stringResource(R.string.home_new_subscribers), OdinIcons.Customers, MaterialTheme.colorScheme.primary, compact = true)
        Body(weekly, onRetry) { w ->
            val now = w.lastOrNull() ?: 0
            Figure(now.toString(), unit = stringResource(R.string.home_this_week))
            InsetPanel(compact = true) {
                BarChart(
                    values = w.map { it.toDouble() },
                    color = MaterialTheme.colorScheme.primary,
                    summary = stringResource(R.string.home_new_subscribers_desc, now, w.sum()),
                    plotHeight = 72.dp,
                    axis = true,
                    xLabels = w.indices.map { if (it == w.lastIndex) stringResource(R.string.home_now) else "" },
                )
            }
        }
    }
}
