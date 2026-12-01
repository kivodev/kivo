package com.mmcdole.kivo.android.ui

import java.text.NumberFormat
import java.util.Locale

/** A rating out of ten, such as "8.2". */
fun formatRating(rating: Double, locale: Locale = Locale.getDefault()): String =
    NumberFormat.getNumberInstance(locale).apply {
        minimumFractionDigits = 1
        maximumFractionDigits = 1
    }.format(rating)
