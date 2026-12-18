import { Trans, useLingui } from "@lingui/react/macro";
import { useQuery } from "@tanstack/react-query";
import { getRouteApi, useLocation } from "@tanstack/react-router";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { Button as AriaButton } from "react-aria-components";
import { useLibrary } from "@/api/libraries";
import type { LetterStart, Library } from "@/api/schemas";
import { useIsAdmin } from "@/api/users";
import { type GridPageQuery, workQueries } from "@/api/works";
import type { ArtworkShape } from "@/components/Artwork";
import { Banner } from "@/components/Banner";
import { Button } from "@/components/Button";
import { EmptyState } from "@/components/EmptyState";
import { Icon } from "@/components/Icon";
import { LoadError } from "@/components/LoadError";
import { usePhoneLayout } from "@/components/phoneLayout";
import { CountSkeleton, GridSkeleton, LibrarySkeleton, NumberSkeleton } from "@/components/Skeleton";
import { useDocumentTitle } from "@/components/useDocumentTitle";
import { SmartListDialog } from "@/features/lists/SmartListDialog";
import { isTv } from "@/tv/flag";
import { TvFocusable, TvFocusGroup } from "@/tv/focus";
import { BatchEditDialog } from "./BatchEditDialog";
import {
  type BrowseSearch,
  bookSorts,
  clearFilters,
  gridRequest,
  hasFilters,
  listQueryFromGrid,
  offersCollections,
  showSorts,
  storeBrowse,
  useBrowseSearch,
  videoSorts,
} from "./browseSearch";
import { Chip } from "./Chip";
import { CountNoun, SortMenu, useEmptyTitle, useSortWords } from "./CountLine";
import { FilterPanel, useFilterValues } from "./FilterPanel";
import { filterChips } from "./filterChips";
import { AuthorCard, BookSeriesCard, CollectionCard } from "./GroupCard";
import { LetterRail, letterAt, letterOffset, type RailLetter } from "./LetterRail";
import { ListRow, SelectableCard, SelectionBar } from "./LibrarySelection";
import { LibrarySwitcher } from "./LibrarySwitcher";
import { useBrowseLabels } from "./useBrowseLabels";
import { type GridHandle, usePagedGrid, VirtualGrid } from "./VirtualGrid";
import { WorkCard } from "./WorkCard";

const libraryRoute = getRouteApi("/authed/libraries/$libraryId");

function unreachable(library: Library): boolean {
  return (library.folders ?? []).some((f) => !f.reachable);
}

/** The library's screen: its view once the library is read. */
export function LibraryScreen() {
  const { libraryId } = libraryRoute.useParams();
  const read = useLibrary(libraryId);
  useDocumentTitle(read.data?.name);
  if (!read.data) {
    return read.isError ? <LoadError error={read.error} onRetry={() => void read.refetch()} /> : <LibrarySkeleton />;
  }
  return <LibraryView library={read.data} />;
}

/**
 * The library view, a virtualized grid with sort and filters in the URL.
 * Its title and controls show at once, from the list of libraries, and so
 * does a change of sort or filter. The count and grid show placeholders
 * until the first page arrives.
 *
 * On TV the grid has focus first, six posters across, and Up from its
 * first row reaches the sections, filters and sort. The rail lists the
 * libraries, so the title is not a menu, and there's no list view or
 * multi-select.
 */
function LibraryView({ library }: { library: Library }) {
  const { t } = useLingui();
  const libraryId = library.id;
  const isAdmin = useIsAdmin();
  const [search, setSearch] = useBrowseSearch();
  // Next time, the library opens as it was left, unless this visit is a one-off.
  // Read as the screen opens: on its way out, the location is already the next page's.
  const opened = useLocation({ select: (location) => location.state.oneOffSort === true });
  const [oneOff] = useState(opened);
  useEffect(() => {
    if (!oneOff) storeBrowse(libraryId, search);
  }, [libraryId, search, oneOff]);
  const books = library.kind === "audiobooks";
  const labels = useBrowseLabels(books);
  const values = useFilterValues(libraryId, books);
  const request = gridRequest(library, search, isAdmin);
  const tab = search.tab ?? "library";
  // The first page of the section the tab shows. The collections' first
  // page also says whether the Collections tab shows: a library that has
  // any shows it, and a failed read doesn't.
  const collectionsTab = offersCollections(library);
  const worksRead = useQuery({ ...workQueries.browsePage(request, 0), enabled: tab === "library" });
  const collectionsRead = useQuery({
    ...workQueries.collectionsPage(libraryId, 0),
    enabled: tab === "collections" || collectionsTab,
  });
  const sectionsSettled = !collectionsTab || collectionsRead.data !== undefined || collectionsRead.isError;
  const authorsRead = useQuery({ ...workQueries.authorsPage(libraryId, 0), enabled: tab === "authors" });
  const seriesRead = useQuery({ ...workQueries.bookSeriesPage(libraryId, 0), enabled: tab === "series" });
  const firstRead = { library: worksRead, collections: collectionsRead, authors: authorsRead, series: seriesRead }[tab];
  const first = firstRead.data;
  // An admin's multi-select of books, for a batch edit. It is undefined
  // when not selecting.
  const [selected, setSelected] = useState<Set<string> | undefined>(undefined);
  const [editing, setEditing] = useState(false);
  const [saving, setSaving] = useState(false);
  const chips = filterChips(search, labels, isAdmin, values.narrator);
  // The header's controls take focus once the grid has first shown, so the
  // screen's initial focus is the grid's first card, not a control above it.
  // A read that failed counts as shown, so the header is still reachable.
  const [shown, setShown] = useState(false);
  const settled = (first !== undefined || firstRead.isError) && sectionsSettled;
  if (settled && !shown) setShown(true);

  // The Collections tab and an audiobooks library's Authors and Series tabs
  // list collections, people and series by name, with no sort, filters or
  // list view.
  const listing = tab !== "library";
  const view = listing || isTv ? "grid" : (search.view ?? "grid");
  const sort = search.sort ?? "title";
  const sortWords = useSortWords();
  const sortOptions = books ? bookSorts : library.kind === "shows" ? showSorts : videoSorts;
  const shape = books ? "square" : library.kind === "videos" ? "landscape" : "poster";
  const set = (patch: Partial<BrowseSearch>) => setSearch({ ...search, ...patch });
  // The count and the grid wait for the first page and for whether the
  // sections above show.
  const ready = first !== undefined && sectionsSettled;
  // The library's sections, as chips. An audiobooks library has Books,
  // Authors and Series. A movies or shows library that has collections has
  // Collections beside the works. A library with only one section shows
  // no chips.
  const hasCollections = tab === "collections" || (collectionsTab && (collectionsRead.data?.total ?? 0) > 0);
  const phone = usePhoneLayout();
  const menu = phone && !isTv && hasCollections && !books;
  const sections = books
    ? ([
        ["library", t`Books`],
        ["authors", t`Authors`],
        ["series", t`Series`],
      ] as const)
    : hasCollections
      ? ([
          ["library", library.kind === "shows" ? t`Shows` : t`Movies`],
          ["collections", t`Collections`],
        ] as const)
      : [];
  const selecting = selected !== undefined && books && !listing && !isTv;
  const toggle = (id: string, on: boolean) => {
    const next = new Set(selected);
    if (on) next.add(id);
    else next.delete(id);
    setSelected(next);
  };

  return (
    // On TV the page runs right to the overscan, where the Filter button and
    // the letter rail sit, close to the screen's edge.
    <div data-part="library" className="flex flex-col gap-4 px-4 py-6 sm:px-8 tv:pr-0">
      <TvFocusGroup focusKey="library-header">
        <header data-part="library-header" className="flex flex-col gap-3">
          <div className="flex min-h-10 items-center gap-4">
            <LibrarySwitcher
              title={library.name}
              current={library.id}
              collections={
                menu
                  ? {
                      active: tab === "collections",
                      choose: (active) => set({ tab: active ? "collections" : undefined }),
                    }
                  : undefined
              }
            />
            <div className="ml-auto flex shrink-0 items-center gap-2">
              {books && isAdmin && !listing && !isTv && (
                <SelectionBar
                  selected={selected}
                  onStart={() => setSelected(new Set())}
                  onEdit={() => setEditing(true)}
                  onCancel={() => setSelected(undefined)}
                />
              )}
              {isTv && !listing && (
                <HeaderFocusable focusKey="filter" enabled={isTv && shown}>
                  <FilterPanel values={values} labels={labels} books={books} />
                </HeaderFocusable>
              )}
              {!isTv && (
                <fieldset className={listing ? "hidden" : "flex max-sm:hidden"}>
                  <legend className="sr-only">
                    <Trans>View</Trans>
                  </legend>
                  <Button
                    size="icon"
                    variant={view === "grid" ? "secondary" : "ghost"}
                    aria-label={t`Grid`}
                    aria-pressed={view === "grid"}
                    onPress={() => set({ view: undefined })}
                  >
                    <Icon name="grid" />
                  </Button>
                  <Button
                    size="icon"
                    variant={view === "list" ? "secondary" : "ghost"}
                    aria-label={t`List`}
                    aria-pressed={view === "list"}
                    onPress={() => set({ view: "list" })}
                  >
                    <Icon name="list" />
                  </Button>
                </fieldset>
              )}
            </div>
          </div>
          {!menu && sections.length > 0 && (
            <nav data-part="library-sections" className="flex flex-wrap gap-2" aria-label={t`Library sections`}>
              {sections.map(([section, label]) => {
                const active = tab === section;
                return (
                  <HeaderFocusable key={section} focusKey={`section:${section}`} enabled={isTv && shown}>
                    <AriaButton
                      aria-current={active ? "page" : false}
                      data-current={active || undefined}
                      onPress={() => {
                        setSelected(undefined);
                        set({ tab: section === "library" ? undefined : section });
                      }}
                      className="inline-flex h-8 cursor-pointer items-center rounded-full bg-surface-raised px-4 touch-target text-sm font-semibold text-text-muted transition-colors hover:bg-surface-hover hover:text-text data-current:bg-accent data-current:text-on-accent"
                    >
                      {label}
                    </AriaButton>
                  </HeaderFocusable>
                );
              })}
            </nav>
          )}
          {unreachable(library) && (
            <Banner tone="warning">
              <Trans>{library.name} can't be reached. Nothing has been removed.</Trans>
            </Banner>
          )}
          {chips.length > 0 && (
            <div className="flex flex-wrap items-center gap-2">
              {chips.map((chip) => (
                <HeaderFocusable key={chip.key} focusKey={`chip:${chip.key}`} enabled={isTv && shown}>
                  <Chip label={chip.label} onRemove={() => setSearch(chip.without)} />
                </HeaderFocusable>
              ))}
              <HeaderFocusable focusKey="clear-all" enabled={isTv && shown}>
                <Button size="sm" variant="ghost" onPress={() => setSearch(clearFilters(search))}>
                  <Trans>Clear all</Trans>
                </Button>
              </HeaderFocusable>
              {!isTv && tab === "library" && chips.some((chip) => chip.key !== "matchState") && (
                <Button size="sm" variant="ghost" onPress={() => setSaving(true)}>
                  <Icon name="sparkle" className="size-4 text-accent" />
                  <Trans>Save as Smart List</Trans>
                </Button>
              )}
            </div>
          )}
          {ready || !listing ? (
            // On TV the count and the sort are one focusable. Up from the grid
            // goes to the item nearest its column, and the sort alone, set to
            // the right of the count, would lose to the tabs above it.
            <HeaderFocusable
              focusKey="sort"
              enabled={isTv && shown && !listing}
              face="inside"
              className="w-full tv:w-fit"
            >
              <div data-part="library-count" className="flex flex-wrap items-center gap-1.5 text-sm text-text-muted">
                {!isTv && !listing && <FilterPanel values={values} labels={labels} books={books} />}
                {ready ? (
                  <span className={isTv || listing ? "" : "order-last ml-auto mr-9 phone:sr-only"}>
                    <CountNoun count={totalOf(first)} kind={library.kind} tab={search.tab} />
                  </span>
                ) : (
                  <NumberSkeleton />
                )}
                {!listing && (
                  <>
                    {isTv && <span aria-hidden="true">·</span>}
                    <SortMenu
                      options={sortOptions}
                      selected={sort}
                      labels={labels.sort}
                      words={sortWords}
                      onChange={(s) => set({ sort: s })}
                    />
                    {!isTv && !books && (
                      <Button
                        size="sm"
                        aria-pressed={search.played === "unplayed"}
                        variant={search.played === "unplayed" ? "primary" : "secondary"}
                        onPress={() => set({ played: search.played === "unplayed" ? undefined : "unplayed" })}
                      >
                        {labels.played.unplayed}
                      </Button>
                    )}
                  </>
                )}
              </div>
            </HeaderFocusable>
          ) : (
            <CountSkeleton />
          )}
        </header>
      </TvFocusGroup>
      {firstRead.isError ? (
        <LoadError error={firstRead.error} onRetry={() => void firstRead.refetch()} />
      ) : ready && tab === "library" && worksRead.data ? (
        <LibraryGrid
          library={library}
          first={worksRead.data}
          page={(i) => workQueries.browsePage(request, i)}
          view={view}
          shape={shape}
          letterSort={sort === "title"}
          oneFilter={chips.length === 1}
          renderCard={(work, width) =>
            selecting ? (
              <SelectableCard
                work={work}
                width={width}
                isSelected={selected?.has(work.id) ?? false}
                onChange={(on) => toggle(work.id, on)}
              />
            ) : (
              <WorkCard work={work} shape={shape} width={width} inLibrary />
            )
          }
          renderListRow={(work) => <ListRow work={work} />}
        />
      ) : ready && tab === "collections" && collectionsRead.data ? (
        <LibraryGrid
          library={library}
          first={collectionsRead.data}
          page={(i) => workQueries.collectionsPage(library.id, i)}
          view="grid"
          shape={shape}
          letterSort
          oneFilter={false}
          renderCard={(c, width) => <CollectionCard collection={c} shape={shape} width={width} />}
        />
      ) : ready && tab === "authors" && authorsRead.data ? (
        <LibraryGrid
          library={library}
          first={authorsRead.data}
          page={(i) => workQueries.authorsPage(library.id, i)}
          view="grid"
          shape={shape}
          letterSort
          oneFilter={false}
          renderCard={(a, width) => <AuthorCard author={a} width={width} />}
        />
      ) : ready && tab === "series" && seriesRead.data ? (
        <LibraryGrid
          library={library}
          first={seriesRead.data}
          page={(i) => workQueries.bookSeriesPage(library.id, i)}
          view="grid"
          shape={shape}
          letterSort
          oneFilter={false}
          renderCard={(s, width) => <BookSeriesCard series={s} width={width} />}
        />
      ) : (
        <GridSkeleton rail shape={shape} />
      )}
      <BatchEditDialog
        workIds={[...(selected ?? [])]}
        isOpen={editing}
        onClose={() => setEditing(false)}
        onDone={() => {
          setEditing(false);
          setSelected(undefined);
        }}
      />
      {saving && (
        <SmartListDialog
          name={library.name}
          query={listQueryFromGrid(library, search)}
          onClose={() => setSaving(false)}
        />
      )}
    </div>
  );
}

/** A page of one of a library's grids, whatever it lists. */
type GridPage = { items: { id: string }[]; total?: number; letters?: LetterStart[] };

/** How many items a grid has, which its first page says. */
const totalOf = (first: GridPage) => first.total ?? first.items.length;

type GridProps<P extends GridPage> = {
  library: Library;
  /** The result's first page, which holds its total and letters. */
  first: P;
  /** Page `index` of the result. */
  page: (index: number) => GridPageQuery<P>;
  view: "grid" | "list";
  shape: ArtworkShape;
  /** Whether the result is in letter order, which the letter rail jumps through. */
  letterSort: boolean;
  /** Whether a single filter narrows the result, for the empty state's title. */
  oneFilter: boolean;
  renderCard: (item: P["items"][number], width: number) => ReactNode;
  /** The list view's row. A grid without one has no list view. */
  renderListRow?: (item: P["items"][number]) => ReactNode;
};

/**
 * The library's grid and letter rail, from the result's first page. The
 * pages around where the grid settles load as it needs them.
 */
function LibraryGrid<P extends GridPage>({
  library,
  first,
  page,
  view,
  shape,
  letterSort,
  oneFilter,
  renderCard,
  renderListRow,
}: GridProps<P>) {
  const { t } = useLingui();
  const [search, setSearch] = useBrowseSearch();
  const { items, total, range, setRange } = usePagedGrid(first, page);
  const grid = useRef<GridHandle>(null);
  const emptyTitle = useEmptyTitle(library.kind, search.tab, search, oneFilter);

  // The rail scrolls the grid to where a letter starts, and # is the top.
  // It marks the letter of the top row's first item, or the letter it
  // scrolled to while that letter's start is in the top row. The title
  // sort has the rail, and so do the Authors and Series tabs, which list by
  // name.
  const letters = letterSort ? first.letters : undefined;
  const [jumpedTo, setJumpedTo] = useState(-1);
  // The grid holds off loading while the rail is held. It stops holding
  // off once the rail is gone, as on a sort change mid-scrub.
  const [scrubbing, setScrubbing] = useState(false);
  const jump = (letter: RailLetter) => {
    const offset = letter === "#" ? -1 : letterOffset(letters ?? [], letter, total);
    setJumpedTo(offset);
    if (offset < 0) window.scrollTo({ top: 0, behavior: "instant" });
    else grid.current?.scrollToIndex(offset);
  };
  const shown = jumpedTo >= range.top && jumpedTo < range.topEnd ? jumpedTo : range.top;

  if (total === 0) {
    return hasFilters(search) ? (
      <EmptyState
        title={emptyTitle}
        action={
          <TvFocusable focusKey="clear-filters" autoFocus>
            <Button variant="primary" onPress={() => setSearch(clearFilters(search))}>
              <Trans>Clear filters</Trans>
            </Button>
          </TvFocusable>
        }
      />
    ) : (
      <EmptyState title={t`Nothing in this library yet.`}>
        <Trans>Items appear here as the library's folders are scanned.</Trans>
      </EmptyState>
    );
  }
  return (
    // On TV the grid keeps its width without the letter rail.
    <div className={letters ? "flex gap-2" : "flex gap-2 tv:pr-14"}>
      <div className="min-w-0 flex-1">
        <VirtualGrid
          ref={grid}
          items={items}
          shape={shape}
          view={view}
          onRangeChange={setRange}
          scrubbing={scrubbing && letters !== undefined}
          renderCard={renderCard}
          renderListRow={renderListRow}
        />
      </div>
      {letters && (
        <LetterRail letters={letters} onJump={jump} onScrub={setScrubbing} current={letterAt(letters, shown)} />
      )}
    </div>
  );
}

/** A header control that takes focus on TV once `enabled`, and is the control alone elsewhere. */
function HeaderFocusable({
  focusKey,
  enabled,
  face,
  className,
  children,
}: {
  focusKey: string;
  enabled: boolean;
  /** Which element inside lights up, when it isn't the first (TvFocusable). */
  face?: "inside";
  className?: string;
  children: ReactNode;
}) {
  if (!enabled) return children;
  return (
    <TvFocusable focusKey={focusKey} face={face} className={className}>
      {children}
    </TvFocusable>
  );
}
