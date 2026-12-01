package com.mmcdole.kivo.android

import android.content.Context
import android.text.format.DateFormat
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import com.mmcdole.kivo.android.platform.R
import kotlinx.coroutines.delay
import java.util.Date

/**
 * "Ends at 9:42 PM": now plus [remainingMs], in the device's language and
 * its 12- or 24-hour clock, following the clock while it shows.
 */
@Composable
fun endsAt(context: Context, remainingMs: Long): String {
    val format = remember(context) { DateFormat.getTimeFormat(context) }
    val now by produceState(System.currentTimeMillis()) {
        while (true) {
            delay(1_000)
            value = System.currentTimeMillis()
        }
    }
    return context.getString(R.string.ends_at, format.format(Date(now + remainingMs.coerceAtLeast(0))))
}
