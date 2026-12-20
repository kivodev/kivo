package com.mmcdole.kivo.android.mobile.lists

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.runtime.DisposableEffect
import com.mmcdole.kivo.android.mobile.library.PagedGrid
import com.mmcdole.kivo.android.mobile.library.gridCardWidth
import com.mmcdole.kivo.android.mobile.library.gridColumns
import com.mmcdole.kivo.android.mobile.ui.CardShape
import com.mmcdole.kivo.android.mobile.ui.LocalWide
import com.mmcdole.kivo.android.mobile.ui.WorkCard
import com.mmcdole.kivo.android.mobile.ui.listShapeOf
import watch.kivo.player.core.session.GridItem
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.mmcdole.kivo.android.ServerSession
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.app.ListRoute
import com.mmcdole.kivo.android.mobile.app.MobileNav
import com.mmcdole.kivo.android.mobile.app.SmartListBuilderRoute
import com.mmcdole.kivo.android.mobile.settings.Choice
import com.mmcdole.kivo.android.mobile.settings.ChoiceRow
import com.mmcdole.kivo.android.mobile.settings.FailureRow
import com.mmcdole.kivo.android.mobile.settings.Footnote
import com.mmcdole.kivo.android.mobile.settings.Label
import com.mmcdole.kivo.android.mobile.settings.SettingRow
import com.mmcdole.kivo.android.mobile.settings.clear
import com.mmcdole.kivo.android.mobile.theme.space
import com.mmcdole.kivo.android.mobile.ui.Loading
import com.mmcdole.kivo.android.mobile.ui.Message
import com.mmcdole.kivo.android.mobile.ui.PageTopBar
import com.mmcdole.kivo.android.mobile.ui.Swipeable
import com.mmcdole.kivo.android.mobile.ui.sentence
import com.mmcdole.kivo.android.mobile.ui.wideWidth
import kotlin.math.roundToLong
import watch.kivo.player.api.models.RuleGroupMatch
import watch.kivo.player.api.models.SortDirection
import watch.kivo.player.api.models.SortKey
import watch.kivo.player.api.models.WorkField
import watch.kivo.player.api.models.WorkFieldType
import watch.kivo.player.api.models.WorkFieldValue
import watch.kivo.player.api.models.WorkFieldValueSource
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkQuery
import watch.kivo.player.core.catalog.RuleDraft
import watch.kivo.player.core.catalog.SmartListDraft
import watch.kivo.player.core.catalog.SmartListRefusal
import watch.kivo.player.core.catalog.SmartLists
import kotlinx.serialization.json.Json

/** The route opening the builder: on a new list from [query] and [name], or with [listId] on that list. */
internal fun smartListBuilderRoute(name: String, query: WorkQuery?, listId: String? = null) =
    SmartListBuilderRoute(listId, name, query?.let { Json.encodeToString(WorkQuery.serializer(), it) })

/**
 * The smart list builder, a page over the tabs: the name, what to show,
 * which libraries, the rules and groups, the sort, and how many works match,
 * driven by the server's field catalog. A saved query this app can't edit
 * whole is left alone, and says so.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SmartListBuilderScreen(session: ServerSession, route: SmartListBuilderRoute, nav: MobileNav) {
    val model = viewModel {
        SmartListBuilderViewModel(session.session, route.listId, route.name, route.query?.let { Json.decodeFromString(WorkQuery.serializer(), it) })
    }
    val state by model.state.collectAsStateWithLifecycle()
    val draft = state.draft
    val page = state.page
    val rule = (page as? BuilderPage.EditingRule)?.let { draft?.rule(it.id) }
    val fields = state.fields
    val refusal = state.refusal
    BackHandler(page != BuilderPage.Form) { model.show(BuilderPage.Form) }
    when {
        page == BuilderPage.Preview && draft != null -> PreviewPage(session, draft.query, nav, model)
        page == BuilderPage.Kinds && draft != null && fields != null -> KindsPage(draft, SmartLists.offeredKinds(fields), model)
        page == BuilderPage.Libraries && draft != null -> LibrariesPage(draft, state, model)
        page is BuilderPage.NewRule && draft != null && fields != null -> FieldsPage(SmartLists.offeredFields(fields, draft.kinds, null), model) { model.addRule(it, page.groupId) }
        page == BuilderPage.NewGroup && draft != null && fields != null -> FieldsPage(SmartLists.offeredFields(fields, draft.kinds, null), model, model::addGroup)
        rule != null && fields != null && draft != null -> RulePage(rule, SmartLists.offeredFields(fields, draft.kinds, rule.field), state.names, model)
        else -> Scaffold(
            topBar = {
                TopAppBar(
                    title = { Text(stringResource(if (route.listId == null) R.string.mobile_smart_new else R.string.mobile_smart_edit), maxLines = 1, overflow = TextOverflow.Ellipsis) },
                    navigationIcon = { TextButton(onClick = nav::back, Modifier.testTag("smartListCancel")) { Text(stringResource(R.string.mobile_cancel)) } },
                    actions = {
                        if (draft != null) {
                            TextButton(
                                onClick = { model.save { made -> if (made != null) nav.replaceBuilder(ListRoute(made.id, made.name)) else nav.back() } },
                                enabled = draft.isReady,
                                modifier = Modifier.testTag("smartListSave"),
                            ) { Text(stringResource(R.string.mobile_smart_save)) }
                        }
                    },
                    colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.background, scrolledContainerColor = MaterialTheme.colorScheme.background),
                )
            },
        ) { padding ->
            Box(Modifier.padding(padding).fillMaxSize()) {
                val failure = state.failure
                when {
                    refusal != null -> Message(
                        stringResource(R.string.mobile_smart_refused),
                        stringResource(if (refusal == SmartListRefusal.NewerVersion) R.string.mobile_smart_refused_newer else R.string.mobile_smart_refused_unknown),
                    )
                    draft != null && fields != null -> BuilderForm(draft, fields, state, model)
                    failure != null -> Column { FailureRow(sentence(failure), model::load) }
                    else -> Loading()
                }
            }
        }
    }
    state.problem?.let { problem ->
        AlertDialog(
            onDismissRequest = model::dismissProblem,
            text = { Text(nameProblem(problem)) },
            confirmButton = { TextButton(onClick = model::dismissProblem) { Text(stringResource(R.string.mobile_ok)) } },
        )
    }
}

@Composable
private fun PreviewPage(session: ServerSession, query: WorkQuery, nav: MobileNav, model: SmartListBuilderViewModel) {
    val pager = remember(query) { session.session.lists.preview(query, 0) }
    DisposableEffect(pager) { onDispose { pager.close() } }
    val pages by pager.state.collectAsStateWithLifecycle()
    Scaffold(topBar = { PageTopBar(stringResource(R.string.mobile_smart_preview), { model.show(BuilderPage.Form) }) }) { padding ->
        BoxWithConstraints(Modifier.padding(padding).fillMaxSize()) {
            val width = maxWidth - space(8)
            val wide = LocalWide.current
            val columns = gridColumns(width, CardShape.Poster, wide)
            val cardWidth = gridCardWidth(width, columns, wide)
            val problem = pages.problem
            when {
                problem != null -> Message(sentence(problem), null)
                pages.total == null -> Loading()
                pages.total == 0 -> Message(stringResource(R.string.mobile_smart_nothing_matches), null)
                else -> PagedGrid(pager, rememberLazyGridState(), columns, PaddingValues(horizontal = space(4), vertical = space(2))) { _, item ->
                    val work = (item as? GridItem.Work)?.work
                    WorkCard(work, work?.let(::listShapeOf) ?: CardShape.Poster, cardWidth, { if (work != null) nav.openWork(work) }, null, captionLines = 1)
                }
            }
        }
    }
}

/** The builder's form: Name, Show and Libraries, the rules, the groups, Sort and the live count; each rule is a row opening its own page. */
@Composable
private fun BuilderForm(draft: SmartListDraft, fields: List<WorkField>, state: BuilderUiState, model: SmartListBuilderViewModel) {
    Column(Modifier.wideWidth().fillMaxSize().imePadding()) {
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(bottom = space(2))) {
            OutlinedTextField(
                value = draft.name,
                onValueChange = model::setName,
                label = { Text(stringResource(R.string.mobile_list_name)) },
                singleLine = true,
                modifier = Modifier.fillMaxWidth().padding(horizontal = space(4), vertical = space(2)).testTag("smartListName"),
            )
            SettingRow(stringResource(R.string.mobile_show), "smartListShow", detail = draft.kinds.map { kindName(it) }.joinToString(", ")) { model.show(BuilderPage.Kinds) }
            SettingRow(stringResource(R.string.mobile_smart_libraries), "smartListLibraries", detail = librariesLabel(draft, state)) { model.show(BuilderPage.Libraries) }
            MatchRow(draft.match, model::setMatch)
            RuleRows(draft.rules, fields, state.names, model)
            for (group in draft.groups) {
                key(group.id) {
                    OutlinedCard(Modifier.padding(horizontal = space(4), vertical = space(2))) {
                        MatchRow(group.match, { model.setGroupMatch(group.id, it) }, { model.removeGroup(group.id) })
                        RuleRows(group.rules, fields, state.names, model)
                        ActionRow(stringResource(R.string.mobile_smart_add_rule), "addRule") { model.chooseField(BuilderPage.NewRule(group.id)) }
                    }
                }
            }
            ActionRow(stringResource(R.string.mobile_smart_add_rule), "addRule") { model.chooseField(BuilderPage.NewRule(null)) }
            ActionRow(stringResource(R.string.mobile_smart_add_group), "addGroup") { model.chooseField(BuilderPage.NewGroup) }
            SortRow(draft, fields, model)
        }
        matchingLine(draft, state)?.let { line ->
            if ((state.matching ?: 0) > 0) {
                SettingRow(line, "smartListCount", detail = stringResource(R.string.mobile_smart_preview)) { model.show(BuilderPage.Preview) }
            } else {
                Box(Modifier.testTag("smartListCount")) { Footnote(line) }
            }
        }
    }
}

@Composable
private fun librariesLabel(draft: SmartListDraft, state: BuilderUiState): String =
    if (draft.libraries.isEmpty()) stringResource(R.string.mobile_all) else state.libraries.filter { it.id in draft.libraries }.joinToString(", ") { it.name }

/** The live count as a line, null before the first answer or with no kinds. */
@Composable
private fun matchingLine(draft: SmartListDraft, state: BuilderUiState): String? {
    state.matchingProblem?.let { return sentence(it) }
    val total = state.matching ?: return null
    return stringResource(if (total == 1) R.string.mobile_smart_matches else R.string.mobile_smart_match, smartCount(total, draft.kinds))
}

@Composable
private fun ActionRow(label: String, tag: String, onClick: () -> Unit) {
    ListItem(
        headlineContent = { Text(label, color = MaterialTheme.colorScheme.primary) },
        colors = clear(),
        modifier = Modifier.testTag(tag).clickable(onClick = onClick),
    )
}

/** A section's rules, each opening its page and swiping away. */
@Composable
private fun RuleRows(rules: List<RuleDraft>, fields: List<WorkField>, names: Map<String, String>, model: SmartListBuilderViewModel) {
    for (rule in rules) {
        key(rule.id) {
            Swipeable(onDelete = { model.removeRule(rule.id) }) {
                RuleRow(rule, fields.firstOrNull { it.field == rule.field }, names, { model.removeRule(rule.id) }) { model.show(BuilderPage.EditingRule(rule.id)) }
            }
        }
    }
}

/** A rule's row: "Genre is Comedy", or "Choose" until it's complete. */
@Composable
private fun RuleRow(rule: RuleDraft, field: WorkField?, names: Map<String, String>, onRemove: () -> Unit, onOpen: () -> Unit) {
    if (field == null) return
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    ListItem(
        leadingContent = {
            IconButton(onClick = onRemove) { Icon(Icons.Default.Close, stringResource(R.string.mobile_smart_remove_rule)) }
        },
        overlineContent = { Text("${fieldName(field)} ${opName(rule.op, field.type)}", color = muted) },
        headlineContent = {
            Text(if (rule.isComplete) ruleValues(rule, field, names) else stringResource(R.string.mobile_smart_choose), maxLines = 2, overflow = TextOverflow.Ellipsis)
        },
        trailingContent = { Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, tint = muted) },
        // Opaque, over the swipe's red.
        colors = ListItemDefaults.colors(containerColor = MaterialTheme.colorScheme.background),
        modifier = Modifier.testTag("rule:${rule.field}").clickable(onClick = onOpen),
    )
}

@Composable
private fun MatchRow(match: RuleGroupMatch, onMatch: (RuleGroupMatch) -> Unit, removeGroup: (() -> Unit)? = null) {
    Row(Modifier.fillMaxWidth().padding(horizontal = space(4)), verticalAlignment = Alignment.CenterVertically) {
        Text(stringResource(R.string.mobile_smart_mode), Modifier.weight(1f))
        SingleChoiceSegmentedButtonRow {
            listOf(RuleGroupMatch.All, RuleGroupMatch.Any).forEachIndexed { index, mode ->
                SegmentedButton(match == mode, { onMatch(mode) }, SegmentedButtonDefaults.itemShape(index, 2)) {
                    Text(stringResource(if (mode == RuleGroupMatch.All) R.string.mobile_smart_match_all else R.string.mobile_smart_match_any))
                }
            }
        }
        if (removeGroup != null) {
            IconButton(removeGroup, Modifier.testTag("removeGroup")) { Icon(Icons.Default.Close, stringResource(R.string.mobile_smart_remove_group)) }
        }
    }
}

/** The sorts the kinds allow: each sortable field in both directions, its own first, the saved one if it isn't among them, and Random. */
@Composable
private fun SortRow(draft: SmartListDraft, fields: List<WorkField>, model: SmartListBuilderViewModel) {
    val sorts = draft.sortChoices(fields)
    val choices = sorts.map { sort ->
        val field = sort.field
        Choice(sort.tag, if (field == null) stringResource(R.string.mobile_smart_random) else sortName(field, sort.direction))
    }
    ChoiceRow(stringResource(R.string.mobile_smart_sort), choices, draft.sortTag(fields), "smartListSort") { tag ->
        val selected = sorts.firstOrNull { it.tag == tag } ?: return@ChoiceRow
        // Android omits the direction when the server's default was chosen.
        val default = selected.field?.defaultDirection ?: SortDirection.Asc
        model.setSort(listOf(if (selected.direction == default) SortKey(selected.key.field) else selected.key))
    }
}

/** A pushed page of the builder: back to the form. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun SubPage(title: String, model: SmartListBuilderViewModel, content: @Composable () -> Unit) {
    Scaffold(topBar = { PageTopBar(title, { model.show(BuilderPage.Form) }) }) { padding ->
        Column(Modifier.padding(padding).wideWidth().fillMaxSize().verticalScroll(rememberScrollState()).imePadding()) { content() }
    }
}

@Composable
private fun CheckRow(title: String, chosen: Boolean, tag: String, onClick: () -> Unit) {
    ListItem(
        headlineContent = { Text(title) },
        trailingContent = { if (chosen) Icon(Icons.Default.Check, null, tint = MaterialTheme.colorScheme.primary) },
        colors = clear(),
        modifier = Modifier.testTag(tag).clickable(onClick = onClick),
    )
}

/** Show: the kinds the catalog offers, in its order, any number of them. */
@Composable
private fun KindsPage(draft: SmartListDraft, offered: List<WorkKind>, model: SmartListBuilderViewModel) {
    SubPage(stringResource(R.string.mobile_show), model) {
        for (kind in offered) {
            CheckRow(kindName(kind), kind in draft.kinds, "kind:${kind.value}") { model.toggleKind(kind, offered) }
        }
    }
}

/** Libraries: All, or any of the libraries the user sees. */
@Composable
private fun LibrariesPage(draft: SmartListDraft, state: BuilderUiState, model: SmartListBuilderViewModel) {
    SubPage(stringResource(R.string.mobile_smart_libraries), model) {
        CheckRow(stringResource(R.string.mobile_all), draft.libraries.isEmpty(), "library:all", model::clearLibraries)
        for (library in state.libraries.filter(draft::offersLibrary)) {
            CheckRow(library.name, library.id in draft.libraries, "library:${library.name}") { model.toggleLibrary(library.id) }
        }
    }
}

/** The fields a new rule can start from, in the catalog's order. */
@Composable
private fun FieldsPage(fields: List<WorkField>, model: SmartListBuilderViewModel, onChoose: (WorkField) -> Unit) {
    SubPage(stringResource(R.string.mobile_smart_field), model) {
        for (field in fields) {
            CheckRow(fieldName(field), chosen = false, "field:${field.field}") { onChoose(field) }
        }
    }
}

/** A rule's page: its field, its operator, then values by the operator's arity, chosen from the field's values or typed. */
@Composable
private fun RulePage(rule: RuleDraft, fields: List<WorkField>, names: Map<String, String>, model: SmartListBuilderViewModel) {
    val field = fields.firstOrNull { it.field == rule.field }
    var search by rememberSaveable(rule.id, rule.field) { mutableStateOf("") }
    var found by remember(rule.id, rule.field) { mutableStateOf<List<WorkFieldValue>>(emptyList()) }
    LaunchedEffect(rule.id, rule.field, search) {
        if (field?.valueSource == null) return@LaunchedEffect
        model.values(field.field, search)?.let { found = it }
    }
    SubPage(field?.let { fieldName(it) }.orEmpty(), model) {
        ChoiceRow(stringResource(R.string.mobile_smart_field), fields.map { Choice(it.field, fieldName(it)) }, rule.field, "ruleField") { chosen ->
            fields.firstOrNull { it.field == chosen }?.let { picked -> if (picked.field != rule.field) model.changeRule(rule.id) { it.withField(picked) } }
        }
        if (field != null) {
            ChoiceRow(stringResource(R.string.mobile_smart_condition), field.ops.map { Choice(it.op, opName(it.op, field.type)) }, rule.op, "ruleOp") { chosen ->
                field.ops.firstOrNull { it.op == chosen }?.let { picked -> model.changeRule(rule.id) { it.withOp(picked) } }
            }
            if (rule.arity != 0) RuleValues(rule, field, names, search, found, { search = it }, model)
        }
    }
}

@Composable
private fun RuleValues(
    rule: RuleDraft,
    field: WorkField,
    names: Map<String, String>,
    search: String,
    found: List<WorkFieldValue>,
    onSearch: (String) -> Unit,
    model: SmartListBuilderViewModel,
) {
    when {
        SmartLists.isPeriod(rule.op) -> PeriodValue(rule, model)
        field.valueSource != null -> ValueChooser(rule, field, names, search, found, onSearch, model)
        else -> {
            for (index in rule.values.indices) {
                key(index) { TypedValue(rule, field, index, model) }
            }
            if (field.type == WorkFieldType.Date) Footnote(stringResource(R.string.mobile_smart_date_note))
            if (field.unit == "ms") Footnote(stringResource(R.string.mobile_smart_minutes_note))
        }
    }
}

/** A typed value; a duration is typed in minutes and held in milliseconds. */
@Composable
private fun TypedValue(rule: RuleDraft, field: WorkField, index: Int, model: SmartListBuilderViewModel) {
    val minutes = field.unit == "ms"
    // Kept as typed: the rule's value is trimmed, and a duration's is converted.
    var typed by rememberSaveable(rule.id, rule.field, rule.op, index) {
        mutableStateOf(rule.values[index].let { if (minutes && it.isNotEmpty()) minutesOf(it) else it })
    }
    OutlinedTextField(
        value = typed,
        onValueChange = { text ->
            typed = text
            val value = text.trim().let {
                if (minutes) {
                    it.replace(',', '.').toDoubleOrNull()
                        ?.takeIf { n -> n.isFinite() }
                        ?.let { number -> (number * 60_000).takeIf { ms -> ms.isFinite() }?.roundToLong()?.toString() }
                        .orEmpty()
                } else {
                    it
                }
            }
            model.changeRule(rule.id) { it.copy(values = it.values.toMutableList().also { values -> values[index] = value }) }
        },
        label = {
            Text(
                when {
                    rule.arity == 2 -> stringResource(if (index == 0) R.string.mobile_smart_from else R.string.mobile_smart_until)
                    field.type == WorkFieldType.Date -> stringResource(R.string.mobile_smart_date_format)
                    else -> stringResource(R.string.mobile_smart_value)
                },
            )
        },
        singleLine = true,
        keyboardOptions = KeyboardOptions(keyboardType = if (field.type == WorkFieldType.Number) KeyboardType.Decimal else KeyboardType.Text),
        modifier = Modifier.fillMaxWidth().padding(horizontal = space(4), vertical = space(2)).testTag("ruleValue$index"),
    )
}

/** A period: a number of days, weeks, months or years, held as P30D. */
@Composable
private fun PeriodValue(rule: RuleDraft, model: SmartListBuilderViewModel) {
    var unit by rememberSaveable(rule.id) { mutableStateOf(SmartLists.periodUnit(rule.values.firstOrNull())) }
    OutlinedTextField(
        value = SmartLists.periodAmount(rule.values.firstOrNull().orEmpty()),
        onValueChange = { text ->
            val digits = text.filter(Char::isDigit)
            model.changeRule(rule.id) { it.withValues(listOf(SmartLists.period(digits, unit))) }
        },
        label = { Text(stringResource(R.string.mobile_smart_number)) },
        singleLine = true,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
        modifier = Modifier.fillMaxWidth().padding(horizontal = space(4), vertical = space(2)).testTag("ruleValue0"),
    )
    val units = listOf(
        Choice("D", stringResource(R.string.mobile_smart_unit_days)),
        Choice("W", stringResource(R.string.mobile_smart_unit_weeks)),
        Choice("M", stringResource(R.string.mobile_smart_unit_months)),
        Choice("Y", stringResource(R.string.mobile_smart_unit_years)),
    )
    ChoiceRow(stringResource(R.string.mobile_smart_unit), units, unit, "ruleUnit") { picked ->
        unit = picked
        model.changeRule(rule.id) { current ->
            val value = current.values.firstOrNull().orEmpty()
            if (value.isEmpty()) current else current.withValues(listOf(SmartLists.period(SmartLists.periodAmount(value), picked)))
        }
    }
}

/** A rule's values chosen from the field's: its inline choices, or for a field with many, the ones chosen and what a search finds. */
@Composable
private fun ValueChooser(
    rule: RuleDraft,
    field: WorkField,
    names: Map<String, String>,
    search: String,
    found: List<WorkFieldValue>,
    onSearch: (String) -> Unit,
    model: SmartListBuilderViewModel,
) {
    val searches = field.valueSource == WorkFieldValueSource.Search
    if (searches) {
        OutlinedTextField(
            value = search,
            onValueChange = onSearch,
            label = { Text(stringResource(R.string.mobile_smart_search)) },
            singleLine = true,
            modifier = Modifier.fillMaxWidth().padding(horizontal = space(4), vertical = space(2)).testTag("valueSearch"),
        )
        if (rule.values.isNotEmpty()) {
            Label(stringResource(R.string.mobile_smart_chosen))
            for (value in rule.values) {
                CheckRow(names[SmartLists.nameKey(field.field, value)] ?: value, true, "chosen:$value") {
                    model.changeRule(rule.id) { it.togglingValue(value) }
                }
            }
        }
    }
    for (value in found.filter { !searches || it.value !in rule.values }) {
        val chosen = value.value in rule.values
        CheckRow(value.name, chosen, "value:${value.name}") {
            model.noteName(field.field, value)
            model.changeRule(rule.id) { it.togglingValue(value.value) }
        }
    }
}
