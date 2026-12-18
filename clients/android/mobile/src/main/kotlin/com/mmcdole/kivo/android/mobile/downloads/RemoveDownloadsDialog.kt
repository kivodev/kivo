package com.mmcdole.kivo.android.mobile.downloads

import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import com.mmcdole.kivo.android.mobile.R
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.size
import watch.kivo.player.core.downloads.DownloadStorage

@Composable
internal fun RemoveDownloadsDialog(storage: DownloadStorage, deviceWide: Boolean, onDismiss: () -> Unit, onConfirm: () -> Unit) {
    val size = Display.size(if (deviceWide) storage.totalBytes else storage.usedBytes)
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(if (deviceWide) R.string.mobile_clear_all_title else R.string.mobile_remove_mine_title)) },
        text = { Text(stringResource(if (deviceWide) R.string.mobile_clear_all_detail else R.string.mobile_remove_mine_detail, size)) },
        confirmButton = {
            TextButton(onClick = onConfirm) {
                Text(stringResource(if (deviceWide) R.string.mobile_clear_all else R.string.mobile_remove_mine), color = MaterialTheme.colorScheme.error)
            }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.mobile_cancel)) } },
    )
}
