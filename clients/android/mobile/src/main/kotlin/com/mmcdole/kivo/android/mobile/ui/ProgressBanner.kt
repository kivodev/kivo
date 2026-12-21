package com.mmcdole.kivo.android.mobile.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.mmcdole.kivo.android.mobile.R
import watch.kivo.player.core.display.Display
import watch.kivo.player.core.display.clock
import watch.kivo.player.core.player.ProgressConflict

@Composable
fun ProgressBanner(conflict: ProgressConflict, resolve: (Boolean) -> Unit) {
    Surface(shape = MaterialTheme.shapes.large, color = MaterialTheme.colorScheme.surfaceContainerHigh) {
        FlowRow(
            Modifier.padding(horizontal = 12.dp, vertical = 4.dp),
            horizontalArrangement = Arrangement.spacedBy(4.dp, Alignment.CenterHorizontally),
            itemVerticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                if (conflict.finished) stringResource(R.string.progress_finished)
                else stringResource(R.string.progress_continue, Display.clock(conflict.positionMs)),
                style = MaterialTheme.typography.labelLarge,
            )
            TextButton(onClick = { resolve(false) }) { Text(stringResource(R.string.progress_keep)) }
            Button(onClick = { resolve(true) }) {
                Text(stringResource(if (conflict.finished) R.string.progress_keep_finished else R.string.progress_jump))
            }
        }
    }
}
