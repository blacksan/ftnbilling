package ke.co.ftw.ftnadmin.ui.designsystem.component

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import ke.co.ftw.ftnadmin.R

/**
 * The app's bottom sheet (every sheet goes through here): an optional [title], then [content]. With [scroll] the content
 * scrolls and moves up with the keyboard; pass false when the content has its own lazy list. [skipPartiallyExpanded]: forms
 * open fully; an information sheet over a map may open half way.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun OdinSheet(
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    title: String? = null,
    scroll: Boolean = true,
    skipPartiallyExpanded: Boolean = true,
    content: @Composable ColumnScope.() -> Unit,
) {
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = skipPartiallyExpanded)) {
        val scrolling = if (scroll) Modifier.imePadding().verticalScroll(rememberScrollState()) else Modifier
        Column(
            modifier.fillMaxWidth().then(scrolling).padding(horizontal = 16.dp).padding(bottom = 16.dp),
            verticalArrangement = Arrangement.spacedBy(ListGap),
        ) {
            if (title != null) Text(title, style = MaterialTheme.typography.titleLarge, color = MaterialTheme.colorScheme.onSurface)
            content()
        }
    }
}

/**
 * Bottom sheet for forms that were tall dialogs: the content scrolls, the sheet moves up with the keyboard (the sheet takes the
 * IME and navigation-bar insets; [imePadding] on the column covers the open-keyboard case), and Cancel and the confirm button sit
 * under the fields, wrapping onto two lines at large font sizes instead of leaving the screen.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun FormSheet(
    title: String,
    onDismiss: () -> Unit,
    confirmLabel: String,
    onConfirm: () -> Unit,
    modifier: Modifier = Modifier,
    confirmEnabled: Boolean = true,
    content: @Composable ColumnScope.() -> Unit,
) {
    OdinSheet(onDismiss = onDismiss, modifier = modifier, title = title) {
        content()
        FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp, androidx.compose.ui.Alignment.End), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_cancel)) }
            Button(onClick = onConfirm, enabled = confirmEnabled) { Text(confirmLabel) }
        }
    }
}
