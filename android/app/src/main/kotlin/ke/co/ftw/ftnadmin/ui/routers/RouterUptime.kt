package ke.co.ftw.ftnadmin.ui.routers

import ke.co.ftw.ftnadmin.ui.common.labelRes
import ke.co.ftw.ftnadmin.domain.network.Period
import androidx.compose.ui.semantics.Role
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import ke.co.ftw.ftnadmin.R
import ke.co.ftw.ftnadmin.data.routers.Availability
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipLabel
import ke.co.ftw.ftnadmin.ui.designsystem.component.ChipRow
import ke.co.ftw.ftnadmin.ui.designsystem.component.LabeledValue
import ke.co.ftw.ftnadmin.core.result.Loadable
import ke.co.ftw.ftnadmin.ui.designsystem.component.LoadingSpinner
import ke.co.ftw.ftnadmin.ui.app.LocalContainer
import ke.co.ftw.ftnadmin.ui.designsystem.component.PillChip
import ke.co.ftw.ftnadmin.ui.designsystem.component.SectionCard
import ke.co.ftw.ftnadmin.ui.designsystem.chart.UptimeChart
import ke.co.ftw.ftnadmin.domain.network.UptimeHistory
import ke.co.ftw.ftnadmin.core.result.apiResult
import ke.co.ftw.ftnadmin.domain.network.isMissingEndpoint
import ke.co.ftw.ftnadmin.domain.network.toHistory
import ke.co.ftw.ftnadmin.core.result.userMessage
import ke.co.ftw.ftnadmin.ui.app.vmFactory
import java.util.Locale
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp

/** The router page's uptime view model (the page's pull to refresh also refreshes it). */
@Composable
fun routerUptimeViewModel(routerId: String): RouterUptimeViewModel {
    val container = LocalContainer.current
    return viewModel(
        key = "router-uptime-$routerId",
        factory = vmFactory { RouterUptimeViewModel(routerId) { id, p -> container.routerLive.routerAvailability(id, p) } },
    )
}

/** Router page card: period chips, the router's overall share and the stepped uptime chart (or "History not available yet"). */
@Composable
fun RouterUptimeSection(vm: RouterUptimeViewModel, modifier: Modifier = Modifier) {
    val ui by vm.state.collectAsStateWithLifecycle()
    SectionCard(stringResource(R.string.ui_uptime), modifier) {
        ChipRow(horizontalPadding = 0.dp, exclusive = true) {
            Period.entries.forEach { p -> PillChip(selected = ui.period == p, onClick = { vm.setPeriod(p) }, label = { ChipLabel(stringResource(p.labelRes)) }, role = Role.RadioButton) }
        }
        when (val h = ui.history) {
            Loadable.Loading -> Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) { LoadingSpinner() }
            is Loadable.Failed -> {
                Text(h.message, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
                TextButton(onClick = vm::refresh) { Text(stringResource(R.string.action_try_again)) }
            }
            is Loadable.Ready -> {
                val v = h.value
                if (v == null) {
                    Text(stringResource(R.string.ui_history_not_available_yet), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                } else {
                    LabeledValue(stringResource(R.string.ui_up_for_the_period), v.overallPct?.let { String.format(Locale.US, "%.2f %%", it) } ?: "-")
                    if (v.pct.size > 1) UptimeChart(v.times, v.pct, v.bucketS, overallPct = v.overallPct, end = v.end) else Text(stringResource(R.string.ui_no_samples_yet), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
    }
}
