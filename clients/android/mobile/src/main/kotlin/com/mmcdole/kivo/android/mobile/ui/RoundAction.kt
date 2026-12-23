package com.mmcdole.kivo.android.mobile.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp

/** One of a detail page's round buttons, its [glyph] on a circle that lets the page through, read out as [description]. */
@Composable
fun RoundAction(description: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, glyph: @Composable () -> Unit) {
    Box(
        modifier
            .size(48.dp)
            .clip(CircleShape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .semantics { contentDescription = description }
            .padding(2.dp)
            .background(MaterialTheme.colorScheme.onSurface.copy(alpha = 0.12f), CircleShape),
        contentAlignment = Alignment.Center,
    ) { glyph() }
}
