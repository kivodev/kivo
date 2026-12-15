package com.mmcdole.kivo.android.settings

import watch.kivo.player.api.models.HomeLayoutRow

/**
 * Returns this list with the item matching [match] swapped with its neighbour
 * up ([by] -1) or down (1) among [listed], leaving items outside [listed] in place.
 */
fun <T> List<T>.moved(listed: List<T> = this, by: Int, match: (T) -> Boolean): List<T> {
    val from = listed.indexOfFirst(match)
    if (from < 0) return this
    val other = listed.getOrNull(from + by) ?: return this
    val a = indexOf(listed[from])
    val b = indexOf(other)
    if (a < 0 || b < 0) return this
    return toMutableList().apply {
        this[a] = other
        this[b] = listed[from]
    }
}

/**
 * [all] with the row [id] swapped with the next one up ([by] -1) or down (1)
 * among [listed], the rows the editor lists, the others staying where they
 * are; [all] itself when there's none.
 */
fun movedRow(all: List<HomeLayoutRow>, listed: List<HomeLayoutRow>, id: String, by: Int): List<HomeLayoutRow> =
    all.moved(listed, by) { it.id == id }
