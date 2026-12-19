package watch.kivo.player.core.session

import watch.kivo.player.api.infrastructure.ApiClient
import watch.kivo.player.api.models.BookSeries
import watch.kivo.player.api.models.BookSeriesSummaryPage
import watch.kivo.player.api.models.Collection
import watch.kivo.player.api.models.CollectionSource
import watch.kivo.player.api.models.CollectionSummaryPage
import watch.kivo.player.api.models.Home
import watch.kivo.player.api.models.HomeRow
import watch.kivo.player.api.models.HomeRowKind
import watch.kivo.player.api.models.LibraryKind
import watch.kivo.player.api.models.ListKind
import watch.kivo.player.api.models.ListSort
import watch.kivo.player.api.models.MatchState
import watch.kivo.player.api.models.Person
import watch.kivo.player.api.models.PersonBiography
import watch.kivo.player.api.models.PersonRef
import watch.kivo.player.api.models.PersonSummaryPage
import watch.kivo.player.api.models.Resolution
import watch.kivo.player.api.models.Rule
import watch.kivo.player.api.models.RuleGroup
import watch.kivo.player.api.models.RuleGroupMatch
import watch.kivo.player.api.models.SeriesInfo
import watch.kivo.player.api.models.SortKey
import watch.kivo.player.api.models.WorkDetail
import watch.kivo.player.api.models.WorkFieldValue
import watch.kivo.player.api.models.WorkFieldValueList
import watch.kivo.player.api.models.WorkImages
import watch.kivo.player.api.models.WorkKind
import watch.kivo.player.api.models.WorkList
import watch.kivo.player.api.models.WorkLists
import watch.kivo.player.api.models.WorkQuery
import watch.kivo.player.api.models.WorkQueryRequest
import watch.kivo.player.api.models.WorkSummary
import watch.kivo.player.api.models.WorkSummaryList
import watch.kivo.player.api.models.WorkSummaryPage
import watch.kivo.player.core.FakeServer
import watch.kivo.player.core.Load
import watch.kivo.player.core.MemoryPreferences
import watch.kivo.player.core.empty
import watch.kivo.player.core.json
import watch.kivo.player.core.catalog.DynamicRange
import watch.kivo.player.core.catalog.GridFilter
import watch.kivo.player.core.catalog.GridFilters
import watch.kivo.player.core.catalog.GridQuery
import watch.kivo.player.core.catalog.GridSort
import watch.kivo.player.core.catalog.LibraryFilters
import watch.kivo.player.core.catalog.LibraryTab
import watch.kivo.player.core.catalog.ListSorts
import watch.kivo.player.core.catalog.hasShelf
import watch.kivo.player.core.server.Invalidation
import io.ktor.client.engine.mock.respond
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.filterIsInstance
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals

class SessionLibraryTest {
    private fun TestScope.library(server: FakeServer, invalidations: Flow<Invalidation> = MutableSharedFlow()): SessionLibrary {
        val connection = server.connection()
        val prefs = MemoryPreferences()
        return SessionLibrary(connection, invalidations, Known(), emptyFlow(), backgroundScope, prefs, SavedGrids(prefs, backgroundScope))
    }

    @Test
    fun homeIsRefetchedWhenTheLiveEventsSaySo() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        var fetches = 0
        server.on("GET", "/api/v1/home") {
            fetches++
            json(Home.serializer(), Home(listOf(HomeRow("recentlyAdded:l1", HomeRowKind.RecentlyAdded, emptyList()))))
        }
        val invalidations = MutableSharedFlow<Invalidation>()
        val homes = mutableListOf<Home>()
        backgroundScope.launch { SessionHome(server.connection(), invalidations, Known()).feed().filterIsInstance<Load.Loaded<Home>>().map { it.value }.collect { homes += it } }
        runCurrent()
        assertEquals(1, homes.size)

        invalidations.emit(Invalidation.LibraryChanged(listOf("l1")))
        runCurrent()
        invalidations.emit(Invalidation.PlayEnded("p1"))
        runCurrent()
        invalidations.emit(Invalidation.Everything)
        runCurrent()

        assertEquals(3, homes.size)
        assertEquals(3, fetches)
    }

    private val movie = WorkDetail(
        id = "m", kind = WorkKind.Movie, title = "Dune", matchState = MatchState.Matched, available = true,
        images = WorkImages(), genres = emptyList(), studios = emptyList(), credits = emptyList(),
        externalIds = emptyList(), versions = emptyList(), extras = emptyList(), collections = emptyList(),
    )

    @Test
    fun anEpisodeEditDuringASeriesReadRefreshesNextUp() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        var release = CompletableDeferred<Unit>()
        var episode = WorkSummary("e1", WorkKind.Episode, "Old title", MatchState.Matched, true, WorkImages())
        server.on("GET", "/api/v1/works/show") {
            val show = movie.copy(id = "show", kind = WorkKind.Series, series = SeriesInfo(1, seasonCount = 1, nextUp = episode))
            release.await()
            json(WorkDetail.serializer(), show)
        }
        val events = MutableSharedFlow<Invalidation>()
        val library = library(server, events)
        backgroundScope.launch { library.work("show").collect { } }
        runCurrent()
        assertEquals(1, server.seen.size)
        episode = episode.copy(title = "New title")
        events.emit(Invalidation.WorkChanged("e1"))
        release.complete(Unit)
        runCurrent()
        assertEquals("New title", library.known("show")?.series?.nextUp?.title)

        events.emit(Invalidation.WorkChanged("other"))
        runCurrent()
        assertEquals(2, server.seen.size)

        // The next read changes which episode the series refers to.
        release = CompletableDeferred()
        episode = episode.copy(id = "e2", title = "Second")
        events.emit(Invalidation.UserStateChanged(setOf("e1")))
        runCurrent()
        assertEquals(3, server.seen.size)
        episode = episode.copy(title = "Updated second")
        events.emit(Invalidation.WorkChanged("e2"))
        release.complete(Unit)
        runCurrent()
        assertEquals("Updated second", library.known("show")?.series?.nextUp?.title)
    }

    @Test
    fun anOpenMovieIgnoresOtherWorksButRefreshesItsOwnStateAndLists() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        server.on("GET", "/api/v1/works/m") {
            json(WorkDetail.serializer(), movie)
        }
        val events = MutableSharedFlow<Invalidation>()
        val library = library(server, events)
        backgroundScope.launch { library.work("m").collect { } }
        runCurrent()
        events.emit(Invalidation.UserStateChanged(setOf("e1")))
        runCurrent()
        assertEquals(1, server.seen.size)

        events.emit(Invalidation.UserStateChanged(setOf("m")))
        runCurrent()
        events.emit(Invalidation.ListsChanged)
        runCurrent()
        assertEquals(3, server.seen.size)
    }

    @Test
    fun aCollectionAndAWorksChildrenAreTheirOwnReads() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        server.on("GET", "/api/v1/collections/c1") { json(Collection.serializer(), Collection("c1", "Dune Collection", WorkImages(), emptyList(), CollectionSource.Provider)) }
        server.on("GET", "/api/v1/works/s1/children") { json(WorkSummaryList.serializer(), WorkSummaryList(emptyList())) }
        val invalidations = MutableSharedFlow<Invalidation>()
        val lib = library(server, invalidations)
        val collections = mutableListOf<Collection>()
        backgroundScope.launch { lib.collection("c1").filterIsInstance<Load.Loaded<Collection>>().map { it.value }.collect { collections += it } }
        backgroundScope.launch { lib.children("s1").collect { } }
        runCurrent()
        assertEquals("Dune Collection", collections.single().name)
        assertEquals(listOf("/api/v1/collections/c1", "/api/v1/works/s1/children"), server.seen.map { it.path }.sorted())

        invalidations.emit(Invalidation.WorkChanged("other"))
        runCurrent()
        assertEquals(2, server.seen.size, "unrelated metadata leaves both pages alone")

        invalidations.emit(Invalidation.UserStateChanged(setOf("w1")))
        runCurrent()
        assertEquals(2, collections.size, "a played mark refetches the page")
    }

    @Test
    fun creditsArriveBeforeTheBiographyAndSurviveItsFailure() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        val person = Person("p1", "Actor", emptyList(), emptyList(), emptyList(), emptyList(), canLoadBiography = true)
        val ready = CompletableDeferred<Unit>()
        server.on("GET", "/api/v1/people/p1") { json(Person.serializer(), person) }
        server.on("GET", "/api/v1/people/p1/biography") {
            ready.await()
            json(PersonBiography.serializer(), PersonBiography("Biography"))
        }
        val lib = library(server)
        val pages = mutableListOf<Load<Person>>()
        val read = backgroundScope.launch { lib.person("p1").collect { pages += it } }
        runCurrent()
        assertEquals(person, pages.last().getOrNull())
        ready.complete(Unit)
        runCurrent()
        val loaded = person.copy(overview = "Biography", canLoadBiography = null)
        assertEquals(loaded, pages.last().getOrNull())
        read.cancel()

        server.on("GET", "/api/v1/people/p1/biography") { respond("", HttpStatusCode.ServiceUnavailable) }
        pages.clear()
        backgroundScope.launch { lib.person("p1").collect { pages += it } }
        runCurrent()
        assertEquals(loaded, pages.last().getOrNull())
        assertEquals(listOf("Biography"), pages.map { it.getOrNull()?.overview }.distinct())
    }

    @Test
    fun anAuthorsAndABookSeriesPageAreTheirOwnReadsNotWorks() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        server.on("GET", "/api/v1/people/p1") { json(Person.serializer(), Person("p1", "Ann Leckie", emptyList(), emptyList(), emptyList(), emptyList())) }
        server.on("GET", "/api/v1/book-series/s1") { json(BookSeries.serializer(), BookSeries("s1", "Imperial Radch", emptyList())) }
        val invalidations = MutableSharedFlow<Invalidation>()
        val lib = library(server, invalidations)
        val people = mutableListOf<Person>()
        val series = mutableListOf<BookSeries>()
        backgroundScope.launch { lib.person("p1").filterIsInstance<Load.Loaded<Person>>().map { it.value }.collect { people += it } }
        backgroundScope.launch { lib.bookSeries("s1").filterIsInstance<Load.Loaded<BookSeries>>().map { it.value }.collect { series += it } }
        runCurrent()
        assertEquals("Ann Leckie", people.single().name)
        assertEquals("Imperial Radch", series.single().name)

        invalidations.emit(Invalidation.PlayEnded("x"))
        runCurrent()
        invalidations.emit(Invalidation.UserStateChanged(setOf("b1")))
        runCurrent()
        assertEquals(2, people.size, "a book's played mark refetches the page")
        assertEquals(2, series.size)
    }

    @Test
    fun listsAreReadAndRefetchedAsTheyChange() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        server.on("GET", "/api/v1/lists") { json(WorkLists.serializer(), WorkLists(emptyList())) }
        server.on("GET", "/api/v1/lists/l1/works") { json(WorkSummaryPage.serializer(), WorkSummaryPage(emptyList(), total = 0)) }
        val invalidations = MutableSharedFlow<Invalidation>()
        val lists = SessionLists(server.connection(), invalidations, Known(), backgroundScope)
        val read = mutableListOf<List<WorkList>>()
        backgroundScope.launch { lists.all().filterIsInstance<Load.Loaded<List<WorkList>>>().map { it.value }.collect { read += it } }
        runCurrent()
        invalidations.emit(Invalidation.ListsChanged)
        runCurrent()
        assertEquals(2, read.size)
        invalidations.emit(Invalidation.HomeChanged)
        runCurrent()
        assertEquals(2, read.size)

        lists.listPage("l1", offset = 20)
        lists.listPage("l1", offset = 0, limit = 60)
        lists.listPage("l1", offset = 0, kinds = listOf(WorkKind.Movie, WorkKind.Series), sort = ListSort.DateAdded)
        assertEquals(
            listOf(setOf("offset=20"), setOf("limit=60"), setOf("kind=movie", "kind=series", "sort=dateAdded")),
            server.to("GET", "/api/v1/lists/l1/works").map { it.query.split('&').toSet() },
        )
    }

    @Test
    fun theListsPageShelvesAKnownListAndTheBuiltInOneOnlyWithSomethingInIt() {
        val myList = WorkList("my", "Watchlist", ListKind.Manual, builtIn = true, workCount = 1)
        val made = WorkList("d", "Date Night", ListKind.Manual, builtIn = false, workCount = 0)
        val smart = WorkList("s", "90s comedies", ListKind.Smart, builtIn = false, workCount = 0)
        val later = WorkList("x", "Later", ListKind.Unknown, builtIn = false, workCount = 1)
        assertEquals(listOf("my", "d", "s"), listOf(myList, made, smart, later).filter { it.hasShelf }.map { it.id })
        assertEquals(false, myList.copy(workCount = 0).hasShelf)
    }

    @Test
    fun aListIsSortedMovedAndReadInItsCustomOrder() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        val list = WorkList("l1", "Later", ListKind.Manual, builtIn = false, workCount = 201, sort = ListSort.Title)
        server.on("PATCH", "/api/v1/lists/l1") { json(WorkList.serializer(), list) }
        server.on("POST", "/api/v1/lists/l1/move") { empty() }
        server.on("GET", "/api/v1/lists/l1/works") { request ->
            val offset = request.url.parameters["offset"]?.toInt() ?: 0
            val works = (offset until minOf(offset + 200, 201)).map { WorkSummary("w$it", WorkKind.Movie, "Movie $it", MatchState.Matched, true, WorkImages()) }
            json(WorkSummaryPage.serializer(), WorkSummaryPage(works, total = 201.takeIf { offset == 0 }))
        }
        val lists = SessionLists(server.connection(), emptyFlow(), Known(), backgroundScope)

        assertEquals(ListSort.Title, ListSorts.of(lists.setSort("l1", ListSort.Title).getOrNull()!!))
        assertEquals("""{"sort":"title"}""", server.to("PATCH", "/api/v1/lists/l1").single().body)
        assertEquals(ListSort.Custom, ListSorts.of(list.copy(sort = ListSort.Unknown)))
        assertEquals(null, ListSorts.of(list.copy(kind = ListKind.Smart, sort = null)))

        lists.move("l1", listOf("w3", "w1"), after = "w7")
        lists.move("l1", listOf("w2"), after = null)
        assertEquals(
            listOf("""{"workIds":["w3","w1"],"afterWorkId":"w7"}""", """{"workIds":["w2"]}"""),
            server.to("POST", "/api/v1/lists/l1/move").map { it.body },
        )

        assertEquals((0..200).map { "w$it" }, lists.customOrder("l1").map { it.id })
        assertEquals(
            listOf(setOf("sort=custom", "limit=200"), setOf("sort=custom", "limit=200", "offset=200")),
            server.to("GET", "/api/v1/lists/l1/works").map { it.query.split('&').toSet() },
        )
    }

    @Test
    fun aGridPagesByOffsetAndHearsOnlyItsLibrary() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        server.on("POST", "/api/v1/works/query") { json(WorkSummaryPage.serializer(), WorkSummaryPage(emptyList(), total = 0)) }
        server.on("GET", "/api/v1/libraries/l1/collections") { json(CollectionSummaryPage.serializer(), CollectionSummaryPage(emptyList(), 0)) }
        server.on("GET", "/api/v1/libraries/l1/authors") { json(PersonSummaryPage.serializer(), PersonSummaryPage(emptyList(), 0)) }
        server.on("GET", "/api/v1/libraries/l1/book-series") { json(BookSeriesSummaryPage.serializer(), BookSeriesSummaryPage(emptyList(), 0)) }
        val invalidations = MutableSharedFlow<Invalidation>()
        val lib = library(server, invalidations)

        lib.gridWorksPage(GridQuery("l1"), LibraryKind.Movies, offset = 0, limit = 60)
        lib.gridWorksPage(GridQuery("l1", sort = GridSort.Author, genres = listOf("Drama"), yearFrom = 1990, yearTo = 1999), LibraryKind.Audiobooks, offset = 120, limit = 60)
        assertEquals(
            listOf(
                WorkQueryRequest(WorkQuery(listOf(WorkKind.Movie), sort = listOf(SortKey("title"))), libraryId = "l1", limit = 60),
                WorkQueryRequest(
                    WorkQuery(
                        listOf(WorkKind.Book),
                        where = RuleGroup(RuleGroupMatch.All, listOf(Rule("genre", "anyOf", listOf("Drama")), Rule("year", "between", listOf("1990", "1999")))),
                        sort = listOf(SortKey("author")),
                    ),
                    libraryId = "l1",
                    offset = 120,
                    limit = 60,
                ),
            ),
            server.to("POST", "/api/v1/works/query").map { ApiClient.JSON_DEFAULT.decodeFromString(WorkQueryRequest.serializer(), it.body) },
            "the library is the request's, not a rule",
        )

        var changes = 0
        backgroundScope.launch { lib.gridChanges("l1").collect { changes++ } }
        runCurrent()
        invalidations.emit(Invalidation.LibraryChanged(listOf("l2")))
        invalidations.emit(Invalidation.LibraryChanged(listOf("l1", "l2")))
        invalidations.emit(Invalidation.UserStateChanged(setOf("w1")))
        runCurrent()
        assertEquals(2, changes)
    }

    @Test
    fun homesRowsOfOneKindAreAskedForByItsName() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        server.on("GET", "/api/v1/home") {
            respond(
                """{"rows":[{"id":"continueWatching","kind":"continueWatching","items":[]},{"id":"shelf:1","kind":"shelf","items":[]}]}""",
                HttpStatusCode.OK,
                headersOf(HttpHeaders.ContentType, "application/json"),
            )
        }
        val homes = mutableListOf<Home>()
        backgroundScope.launch { SessionHome(server.connection(), emptyFlow(), Known()).feed(HomeRowKind.ContinueWatching).filterIsInstance<Load.Loaded<Home>>().map { it.value }.collect { homes += it } }
        runCurrent()
        assertEquals("kind=continueWatching", server.to("GET", "/api/v1/home").single().query)
        assertEquals(listOf(HomeRowKind.ContinueWatching, HomeRowKind.Unknown), homes.single().rows.map { it.kind }, "a row of a later server's kind is read, for the app to skip")
    }

    @Test
    fun aFilterValueALaterServerAddsIsLeftOut() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        val values = mapOf(
            "genre" to emptyList(), "year" to emptyList(), "contentRating" to emptyList(), "narrator" to emptyList(),
            "resolution" to listOf("8k", "4k", "sd"), "dynamicRange" to listOf("hdr", "hdr10000", "dolbyVision"),
        )
        for ((field, found) in values) {
            server.on("GET", "/api/v1/work-fields/$field/values") {
                json(WorkFieldValueList.serializer(), WorkFieldValueList(found.map { WorkFieldValue(it, it) }))
            }
        }
        server.on("GET", "/api/v1/libraries/l1/collections") { json(CollectionSummaryPage.serializer(), CollectionSummaryPage(emptyList(), 0)) }
        val read = mutableListOf<LibraryFilters>()
        backgroundScope.launch { library(server).libraryFilters("l1").collect { read += it } }
        runCurrent()
        assertEquals(listOf(Resolution.FourK, Resolution.Sd), read.single().resolutions)
        assertEquals(listOf(DynamicRange.Hdr, DynamicRange.DolbyVision), read.single().dynamicRanges)
    }

    @Test
    fun aLibrarysFiltersAreItsWorksValuesReadAgainAsItChangesAlone() = runTest {
        val server = FakeServer(StandardTestDispatcher(testScheduler))
        val values = mapOf(
            "genre" to listOf("Crime", "Drama"),
            "year" to listOf("1995", "2021"),
            "contentRating" to listOf("PG", "R"),
            "resolution" to listOf("4k"),
            "dynamicRange" to listOf("hdr"),
        )
        for ((field, found) in values) {
            server.on("GET", "/api/v1/work-fields/$field/values") {
                json(WorkFieldValueList.serializer(), WorkFieldValueList(found.map { WorkFieldValue(it, it) }))
            }
        }
        server.on("GET", "/api/v1/work-fields/narrator/values") {
            json(WorkFieldValueList.serializer(), WorkFieldValueList(listOf(WorkFieldValue("p1", "Ray Porter"))))
        }
        server.on("GET", "/api/v1/libraries/l1/collections") { json(CollectionSummaryPage.serializer(), CollectionSummaryPage(emptyList(), 2)) }
        val invalidations = MutableSharedFlow<Invalidation>()
        val lib = library(server, invalidations)

        val read = mutableListOf<LibraryFilters>()
        backgroundScope.launch { lib.libraryFilters("l1").collect { read += it } }
        runCurrent()
        assertEquals(
            LibraryFilters(
                listOf("Crime", "Drama"), listOf(1995, 2021), listOf("PG", "R"), listOf(Resolution.FourK), listOf(DynamicRange.Hdr),
                listOf(PersonRef("p1", "Ray Porter")), collections = true,
            ),
            read.single(),
        )
        assertEquals(
            (values.keys + "narrator").map { "/api/v1/work-fields/$it/values" to "libraryId=l1" }.toSet() + ("/api/v1/libraries/l1/collections" to "limit=1"),
            server.seen.map { it.path to it.query }.toSet(),
        )
        invalidations.emit(Invalidation.LibraryChanged(listOf("l2")))
        invalidations.emit(Invalidation.UserStateChanged(setOf("w1")))
        runCurrent()
        assertEquals(1, read.size, "another library's change and a played mark leave them")
        invalidations.emit(Invalidation.LibraryChanged(listOf("l1")))
        runCurrent()
        assertEquals(2, read.size)
    }
}
