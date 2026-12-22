package com.mmcdole.kivo.android.mobile.detail

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SecondaryScrollableTabRow
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import com.mmcdole.kivo.android.mobile.R
import com.mmcdole.kivo.android.mobile.app.CollectionRoute
import com.mmcdole.kivo.android.mobile.app.MobileNav
import com.mmcdole.kivo.android.mobile.app.PersonRoute
import com.mmcdole.kivo.android.mobile.theme.space
import com.mmcdole.kivo.android.mobile.ui.CardShape
import com.mmcdole.kivo.android.mobile.ui.CollectionCard
import com.mmcdole.kivo.android.mobile.ui.PersonPhoto
import com.mmcdole.kivo.android.mobile.ui.WorkMenu
import com.mmcdole.kivo.android.mobile.ui.roleName
import com.mmcdole.kivo.android.mobile.ui.rowCardWidth
import com.mmcdole.kivo.android.mobile.ui.tapAndHold
import watch.kivo.player.api.models.Credit
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.core.catalog.CreditRole
import watch.kivo.player.core.catalog.knownRole
import watch.kivo.player.core.catalog.localTrailers
import watch.kivo.player.core.catalog.otherExtras
import watch.kivo.player.core.catalog.youTubeTrailers

/**
 * The tabs of a page with a season's episodes, a series' or an episode's: a
 * season can be long, so what else the page has sits beside it.
 */
internal enum class DetailTab(val title: Int) {
    Episodes(R.string.mobile_episodes),
    Cast(R.string.mobile_cast_and_crew),
    Related(R.string.mobile_related),
}

/** The tabs with something in them; every one until the page is read. */
internal fun detailTabs(work: WorkDetail?): List<DetailTab> = DetailTab.entries.filter { tab ->
    work == null || when (tab) {
        DetailTab.Episodes -> true
        DetailTab.Cast -> work.credits.isNotEmpty()
        DetailTab.Related -> work.extras.isNotEmpty() || work.youTubeTrailers().isNotEmpty() || work.collections.isNotEmpty() || !work.similar.isNullOrEmpty()
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun DetailTabs(tabs: List<DetailTab>, open: DetailTab, onOpen: (DetailTab) -> Unit) {
    SecondaryScrollableTabRow(
        selectedTabIndex = tabs.indexOf(open),
        containerColor = Color.Transparent,
        contentColor = MaterialTheme.colorScheme.onSurface,
        edgePadding = 0.dp,
        modifier = Modifier.padding(top = space(2)),
    ) {
        tabs.forEach { tab ->
            Tab(
                selected = tab == open,
                onClick = { onOpen(tab) },
                text = { Text(stringResource(tab.title)) },
                unselectedContentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.testTag("tab:$tab"),
            )
        }
    }
}

/** Everyone in it, a row each: the cast with their characters, then the crew. */
internal fun LazyListScope.creditItems(credits: List<Credit>, nav: MobileNav) {
    val (cast, crew) = credits.partition { it.knownRole == CreditRole.Actor }
    creditGroup(R.string.mobile_cast, cast, nav)
    creditGroup(R.string.mobile_crew, crew, nav)
}

private fun LazyListScope.creditGroup(title: Int, credits: List<Credit>, nav: MobileNav) {
    if (credits.isEmpty()) return
    item(key = title) {
        Text(
            stringResource(title),
            Modifier.padding(start = space(4), top = space(4), end = space(4), bottom = space(1)).semantics { heading() },
            style = MaterialTheme.typography.titleSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
    itemsIndexed(credits, key = { index, _ -> "$title-$index" }, contentType = { _, _ -> "credit" }) { _, credit ->
        ListItem(
            leadingContent = { PersonPhoto(credit.name, credit.photo, 48.dp) },
            headlineContent = { Text(credit.name) },
            supportingContent = { Text(credit.character ?: roleName(credit.role)) },
            colors = ListItemDefaults.colors(containerColor = Color.Transparent),
            modifier = Modifier.tapAndHold({ nav.open(PersonRoute(credit.personId)) }, null),
        )
    }
}

/** What goes with a work: its trailers and extras, its collections, then titles like it. */
internal fun LazyListScope.relatedItems(work: WorkDetail, nav: MobileNav, openMenu: (WorkMenu) -> Unit) {
    val local = work.localTrailers()
    val online = work.youTubeTrailers()
    if (local.isNotEmpty() || online.isNotEmpty()) item(key = "trailers") { TrailersRow(local, online, nav, openMenu) }
    val extras = work.otherExtras()
    if (extras.isNotEmpty()) item(key = "extras") { WorksRow(stringResource(R.string.mobile_extras), extras, nav, openMenu) }
    if (work.collections.isNotEmpty()) {
        item(key = "collections") {
            Column(Modifier.padding(top = space(4))) {
                Text(stringResource(R.string.mobile_collections), Modifier.padding(horizontal = space(4), vertical = space(2)).semantics { heading() }, style = MaterialTheme.typography.titleMedium)
                LazyRow(contentPadding = PaddingValues(horizontal = space(4)), horizontalArrangement = Arrangement.spacedBy(space(3))) {
                    items(work.collections, key = { it.id }) { CollectionCard(it, rowCardWidth(CardShape.Poster), { nav.open(CollectionRoute(it.id)) }) }
                }
            }
        }
    }
    val similar = work.similar.orEmpty()
    if (similar.isNotEmpty()) item(key = "similar") { WorksRow(stringResource(R.string.mobile_more_like_this), similar, nav, openMenu) }
}
