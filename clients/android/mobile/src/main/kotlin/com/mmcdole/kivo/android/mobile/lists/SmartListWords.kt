package com.mmcdole.kivo.android.mobile.lists

import androidx.compose.runtime.Composable
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import com.mmcdole.kivo.android.mobile.R
import watch.kivo.player.api.models.Rule
import watch.kivo.player.api.models.RuleGroup
import watch.kivo.player.api.models.RuleGroupMatch
import watch.kivo.player.api.models.SortDirection
import watch.kivo.player.api.models.WorkField
import watch.kivo.player.api.models.WorkFieldType
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkQuery
import watch.kivo.player.core.catalog.RuleDraft
import watch.kivo.player.core.catalog.SmartLists
import kotlin.math.abs
import kotlin.math.roundToLong

/** "42 movies", or "42 titles" over more than one kind. */
@Composable
internal fun smartCount(count: Int, kinds: List<WorkKind>): String = pluralStringResource(
    when (kinds.singleOrNull()) {
        WorkKind.Movie -> R.plurals.mobile_count_movies
        WorkKind.Series -> R.plurals.mobile_count_shows
        WorkKind.Season -> R.plurals.mobile_count_seasons
        WorkKind.Episode -> R.plurals.mobile_count_episodes
        WorkKind.Video -> R.plurals.mobile_count_videos
        WorkKind.Book -> R.plurals.mobile_count_books
        else -> R.plurals.mobile_count_titles
    },
    count,
    count,
)

@Composable
internal fun kindName(kind: WorkKind): String = when (kind) {
    WorkKind.Movie -> stringResource(R.string.mobile_tab_movies)
    WorkKind.Series -> stringResource(R.string.mobile_tab_shows)
    WorkKind.Season -> stringResource(R.string.mobile_seasons)
    WorkKind.Episode -> stringResource(R.string.mobile_episodes)
    WorkKind.Video -> stringResource(R.string.mobile_tab_videos)
    WorkKind.Book -> stringResource(R.string.mobile_tab_books)
    else -> kind.value
}

/** A field's label by its key, or the catalog's name for one this app doesn't know. */
@Composable
internal fun fieldName(field: WorkField): String = when (field.field) {
    SmartLists.LIBRARY_FIELD -> stringResource(R.string.mobile_smart_field_library)
    "contentRating" -> stringResource(R.string.mobile_smart_field_content_rating)
    "playState" -> stringResource(R.string.mobile_smart_field_play_state)
    "genre" -> stringResource(R.string.mobile_smart_field_genre)
    "tag" -> stringResource(R.string.mobile_smart_field_tag)
    "company" -> stringResource(R.string.mobile_smart_field_company)
    "resolution" -> stringResource(R.string.mobile_resolution)
    "dynamicRange" -> stringResource(R.string.mobile_dynamic_range)
    "collection" -> stringResource(R.string.mobile_smart_field_collection)
    "bookSeries" -> stringResource(R.string.mobile_smart_field_book_series)
    "inList" -> stringResource(R.string.mobile_smart_field_in_list)
    "rootWork" -> stringResource(R.string.mobile_smart_field_root_work)
    "actor" -> stringResource(R.string.mobile_smart_field_actor)
    "director" -> stringResource(R.string.mobile_smart_field_director)
    "author" -> stringResource(R.string.mobile_smart_field_author)
    "narrator" -> stringResource(R.string.mobile_smart_field_narrator)
    "rating" -> stringResource(R.string.mobile_smart_field_rating)
    "runtimeMs" -> stringResource(R.string.mobile_smart_field_runtime)
    "year" -> stringResource(R.string.mobile_smart_field_year)
    "addedAt" -> stringResource(R.string.mobile_smart_field_added_at)
    "lastEpisodeAddedAt" -> stringResource(R.string.mobile_smart_field_last_episode_added_at)
    "releaseDate" -> stringResource(R.string.mobile_smart_field_release_date)
    "lastPlayedAt" -> stringResource(R.string.mobile_smart_field_last_played_at)
    "title" -> stringResource(R.string.mobile_smart_field_title)
    else -> field.name
}

@Composable
internal fun opName(op: String, type: WorkFieldType): String = when (op) {
    "anyOf", "eq" -> stringResource(R.string.mobile_smart_op_is)
    "allOf" -> stringResource(R.string.mobile_smart_op_all_of)
    "noneOf" -> stringResource(R.string.mobile_smart_op_is_not)
    "isSet" -> stringResource(R.string.mobile_smart_op_is_set)
    "isNotSet" -> stringResource(R.string.mobile_smart_op_is_not_set)
    "gte" -> stringResource(if (type == WorkFieldType.Date) R.string.mobile_smart_op_on_or_after else R.string.mobile_smart_op_at_least)
    "lte" -> stringResource(if (type == WorkFieldType.Date) R.string.mobile_smart_op_on_or_before else R.string.mobile_smart_op_at_most)
    "between" -> stringResource(R.string.mobile_smart_op_between)
    "within" -> stringResource(R.string.mobile_smart_op_within)
    "notWithin" -> stringResource(R.string.mobile_smart_op_not_within)
    "contains" -> stringResource(R.string.mobile_smart_op_contains)
    "notContains" -> stringResource(R.string.mobile_smart_op_not_contains)
    "startsWith" -> stringResource(R.string.mobile_smart_op_starts_with)
    else -> op
}

/** A sort as the Sort row names it: "Rating, highest first". */
@Composable
internal fun sortName(field: WorkField, direction: SortDirection): String {
    val ascending = direction == SortDirection.Asc
    val order = when (field.type) {
        WorkFieldType.Date -> if (ascending) R.string.mobile_smart_oldest_first else R.string.mobile_smart_newest_first
        WorkFieldType.Text -> if (direction == SortDirection.Desc) R.string.mobile_smart_z_to_a else R.string.mobile_smart_a_to_z
        else -> when {
            field.unit == "ms" -> if (ascending) R.string.mobile_smart_shortest_first else R.string.mobile_smart_longest_first
            ascending -> R.string.mobile_smart_lowest_first
            else -> R.string.mobile_smart_highest_first
        }
    }
    return stringResource(R.string.mobile_smart_sort_named, fieldName(field), stringResource(order))
}

/** A period value, "P30D", as words: "30 days". */
@Composable
internal fun periodWords(value: String): String {
    val amount = SmartLists.periodAmount(value).toIntOrNull() ?: 0
    val plural = when (SmartLists.periodUnit(value)) {
        "D" -> R.plurals.mobile_smart_days
        "W" -> R.plurals.mobile_smart_weeks
        "M" -> R.plurals.mobile_smart_months
        else -> R.plurals.mobile_smart_years
    }
    return pluralStringResource(plural, amount, amount)
}

/** A value in milliseconds as minutes, formatted with a dot decimal so typed values parse in every locale. */
internal fun minutesOf(value: String): String {
    val ms = value.toDoubleOrNull()?.takeIf { it.isFinite() } ?: return value
    val scaled = ms / 60.0
    if (!scaled.isFinite() || abs(scaled) >= Long.MAX_VALUE / 2.0) return value
    val thousandths = scaled.roundToLong()
    val sign = if (thousandths < 0) "-" else ""
    val abs = abs(thousandths)
    val whole = abs / 1_000
    val frac = abs % 1_000
    if (frac == 0L) return "$sign$whole"
    return "$sign$whole.${frac.toString().padStart(3, '0').trimEnd('0')}"
}

/**
 * A rule's values to read: names where the values are chosen, joined by
 * "or" ("and" for all of them), a period in words, a duration in minutes,
 * the two ends of a range joined by [to].
 */
@Composable
internal fun ruleValues(rule: RuleDraft, field: WorkField, names: Map<String, String>, to: String = stringResource(R.string.mobile_smart_and)): String {
    if (SmartLists.isPeriod(rule.op)) return rule.values.firstOrNull()?.let { periodWords(it) }.orEmpty()
    if (rule.arity == -1) {
        val joiner = stringResource(if (rule.op == "allOf") R.string.mobile_smart_and else R.string.mobile_smart_or)
        return rule.values.joinToString(" $joiner ") { names[SmartLists.nameKey(rule.field, it)] ?: it }
    }
    val shown = if (field.unit == "ms") rule.values.map { stringResource(R.string.mobile_smart_minutes, minutesOf(it)) } else rule.values
    return shown.joinToString(" $to ")
}

/** [query]'s rules in a line: "Comedy or Drama, no Animation, (Unplayed or Rating at least 7)". */
@Composable
internal fun rulesSummary(query: WorkQuery, fields: List<WorkField>, names: Map<String, String>): String {
    val root = query.where ?: return ""
    val joiner = if (root.match == RuleGroupMatch.Any) " ${stringResource(R.string.mobile_smart_or)} " else ", "
    return phrases(root, fields, names).joinToString(joiner)
}

@Composable
private fun phrases(group: RuleGroup, fields: List<WorkField>, names: Map<String, String>): List<String> {
    val rules = group.rules.orEmpty().filter { it.field != SmartLists.LIBRARY_FIELD }.mapNotNull { rule ->
        fields.firstOrNull { it.field == rule.field }?.let { rulePhrase(rule, it, names) }
    }
    val nested = group.groups.orEmpty().map { inner ->
        val joiner = stringResource(if (inner.match == RuleGroupMatch.All) R.string.mobile_smart_and else R.string.mobile_smart_or)
        "(${phrases(inner, fields, names).joinToString(" $joiner ")})"
    }
    return rules + nested
}

@Composable
private fun rulePhrase(rule: Rule, field: WorkField, names: Map<String, String>): String {
    val draft = SmartLists.ruleDraft(rule, listOf(field))
    val label = fieldName(field)
    return when (rule.op) {
        "anyOf", "allOf" -> ruleValues(draft, field, names)
        "noneOf" -> stringResource(R.string.mobile_smart_no, ruleValues(draft, field, names))
        "isSet" -> stringResource(R.string.mobile_smart_rule_is_set, label)
        "isNotSet" -> stringResource(R.string.mobile_smart_rule_is_not_set, label)
        "between" -> {
            val range = ruleValues(draft, field, names, to = stringResource(R.string.mobile_smart_to))
            if (field.field == "year") range else "$label $range"
        }
        else -> "$label ${opName(rule.op, field.type)} ${ruleValues(draft, field, names)}"
    }
}
