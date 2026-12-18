import { Plural, Trans, useLingui } from "@lingui/react/macro";
import { useInfiniteQuery } from "@tanstack/react-query";
import { getRouteApi, Link } from "@tanstack/react-router";
import { type ReactNode, useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { Button as ClearButton, Input, SearchField } from "react-aria-components";
import { errorCode } from "@/api/problem";
import type { PersonSummary, WorkSummary } from "@/api/schemas";
import { searchQueries } from "@/api/search";
import { onSignedOut } from "@/api/session";
import { Artwork, type ArtworkShape } from "@/components/Artwork";
import { Button } from "@/components/Button";
import { EmptyState } from "@/components/EmptyState";
import { Icon } from "@/components/Icon";
import { PersonCard, useRoleLabel } from "@/components/PersonCard";
import { usePhoneLayout } from "@/components/phoneLayout";
import { Row } from "@/components/Row";
import { useDocumentTitle } from "@/components/useDocumentTitle";
import { episodeCode, labelledTitle } from "@/components/workLabels";
import { CollectionCard } from "@/features/browse/GroupCard";
import { WorkCard } from "@/features/browse/WorkCard";
import { describeProblem } from "@/i18n/problems";
import { isTv } from "@/tv/flag";
import { TvFocusable, TvFocusGroup } from "@/tv/focus";
import { focusTv } from "@/tv/spatial";
import { GridKeyboard } from "./GridKeyboard";

// On TV the results sit beside the keyboard, in two thirds of the screen, so
// a row fits four posters, each the size it is on Home, rather than six.
const searchAcross = 4;

const debounceMs = 350;

type Group = { kind: string; title: string; shape: ArtworkShape };

// A scan can move an item across a page boundary. Keep its first position.
function uniqueResults<T extends { id: string }>(items: T[]): T[] {
  const seen = new Set<string>();
  return items.filter(({ id }) => {
    if (seen.has(id)) return false;
    seen.add(id);
    return true;
  });
}

const searchRoute = getRouteApi("/authed/search");

// The last search typed on TV, which Search opens on while the app runs.
// It lives in the page, so a restart starts clean, and signing
// out forgets it so the next person on a shared TV doesn't see it.
let lastSearch = "";

/** Forgets the last search. */
export function forgetLastSearch() {
  lastSearch = "";
}
onSignedOut(forgetLastSearch);

/**
 * The query in the URL, and a change to it, which replaces it in history.
 * On TV, Search opened without one takes the last search typed.
 */
function useSearchQuery() {
  const inUrl = searchRoute.useSearch().q;
  const q = inUrl ?? (isTv ? lastSearch : "");
  const navigate = searchRoute.useNavigate();
  const setQuery = useCallback(
    (next: string) => {
      if (isTv) lastSearch = next;
      void navigate({ search: { q: next || undefined }, replace: true });
    },
    [navigate],
  );
  useEffect(() => {
    if (isTv && inUrl === undefined && lastSearch !== "") void navigate({ search: { q: lastSearch }, replace: true });
  }, [inUrl, navigate]);
  return [q, setQuery] as const;
}

/**
 * The server orders the shelves. A scoped search pages one kind. While the next
 * query loads, the last results stay, dimmed, and the new ones replace
 * them at once.
 */
export function SearchScreen() {
  const phone = usePhoneLayout();
  const { t } = useLingui();
  const [q, setQuery] = useSearchQuery();
  useDocumentTitle(q ? t`Search: ${q}` : t`Search`);
  const [text, setText] = useState(q);
  // A query set from outside the box, as by Back, replaces what it shows.
  const [shownQ, setShownQ] = useState(q);
  if (q !== shownQ) {
    setShownQ(q);
    setText(q);
  }
  const query = q.trim();
  const { kind } = searchRoute.useSearch();
  const results = useInfiniteQuery({
    ...searchQueries.results(query, kind, kind ? 40 : phone && !isTv ? 3 : 6),
    enabled: query !== "",
    placeholderData: (p) => p,
  });

  useEffect(() => {
    if (text === q) return;
    const timer = setTimeout(() => setQuery(text), debounceMs);
    return () => clearTimeout(timer);
  }, [text, q, setQuery]);

  const groups: Group[] = [
    { kind: "movie", title: t`Movies`, shape: "poster" },
    { kind: "series", title: t`Shows`, shape: "poster" },
    { kind: "episode", title: t`Episodes`, shape: "landscape" },
    { kind: "video", title: t`Other videos`, shape: "landscape" },
    { kind: "book", title: t`Books`, shape: "square" },
  ];
  const pages = query === "" ? [] : (results.data?.pages ?? []);
  const first = pages[0];
  const works = uniqueResults(pages.flatMap((p) => p.works));
  const people = uniqueResults(pages.flatMap((p) => p.people));
  const collections = uniqueResults(pages.flatMap((p) => p.collections));
  const loading = query !== "" && results.isPlaceholderData;
  const byKind = (kind: string): WorkSummary[] => works.filter((w) => w.kind === kind);

  const field = (
    <SearchField
      value={text}
      onChange={setText}
      onClear={() => {
        setText("");
        setQuery("");
      }}
      aria-label={t`Search`}
      // The TV's keyboard opens when the field takes focus, so it waits
      // for OK on it.
      autoFocus={!isTv}
      className="flex max-w-prose items-center gap-2 rounded-md border border-border bg-surface px-3 tv:max-w-none"
    >
      <Icon name="search" className="size-5 text-text-muted" />
      <Input
        placeholder={t`Search titles and people`}
        className="h-12 min-w-0 flex-1 bg-transparent text-lg text-text outline-none placeholder:text-text-subtle [&::-webkit-search-cancel-button]:hidden"
      />
      {!isTv && text && (
        <ClearButton aria-label={t`Clear search`} className="rounded-full p-2 text-text-muted hover:bg-surface-hover">
          <Icon name="close" className="size-4" />
        </ClearButton>
      )}
    </SearchField>
  );
  const hasResults = works.length + people.length + collections.length > 0;
  const available = useRef(hasResults);
  useLayoutEffect(() => {
    available.current = hasResults;
  }, [hasResults]);
  const toResults = useCallback(() => {
    if (!available.current) return true;
    focusTv("search:results");
    return false;
  }, []);
  const type = useCallback((c: string) => setText((current) => current + c), []);
  const backspace = useCallback(() => setText((current) => current.slice(0, -1)), []);
  const clear = useCallback(() => {
    setText("");
    setQuery("");
  }, [setQuery]);

  return (
    <div
      data-part="search"
      className="flex flex-col gap-8 px-4 py-6 sm:px-8 tv:fixed tv:inset-y-0 tv:left-(--layout-tv-content-left) tv:right-(--layout-tv-overscan-x) tv:flex-row tv:items-stretch tv:gap-12 tv:py-(--layout-tv-overscan-y)"
    >
      {isTv ? (
        <div data-part="search-keyboard" className="flex w-1/3 shrink-0 flex-col gap-6">
          <TvFocusable focusKey="search:field" kind="field">
            {field}
          </TvFocusable>
          <GridKeyboard
            name="search"
            autoFocus
            onType={type}
            onBackspace={backspace}
            onClear={clear}
            onRight={toResults}
          />
        </div>
      ) : (
        <div className="flex flex-col gap-4">
          <h1 className="text-2xl font-semibold">
            <Trans>Search</Trans>
          </h1>
          {field}
        </div>
      )}
      {/* Up and Down stay among the results. The keyboard beside them is
          nearer than the next row down can be, and would otherwise take
          focus back; Left is the way to it. */}
      <TvFocusGroup
        focusKey="search:results"
        part="search-results"
        column
        scroller
        className="min-w-0 flex-1 tv:-mx-4 tv:overflow-y-auto tv:px-4"
      >
        <div
          aria-busy={loading || undefined}
          className={`flex flex-col gap-8 transition-opacity ${loading ? "opacity-60" : ""}`}
        >
          {query === "" && (
            <div data-part="search-prompt" className="flex flex-col items-center gap-4 pt-24 text-center">
              <Icon name="search" className="size-16 text-text-subtle" />
              <p className="text-xl font-semibold text-text-muted">
                <Trans>Search your libraries by title, person or collection</Trans>
              </p>
            </div>
          )}
          {first?.kind && !isTv && (
            <Link to="/search" search={{ q: first.q }} className="text-accent">
              <Trans>All results</Trans>
            </Link>
          )}
          {query !== "" && results.isError && !first && (
            <EmptyState tone="error" title={t`Search failed.`}>
              {describeProblem(errorCode(results.error))}
            </EmptyState>
          )}
          {query !== "" &&
            results.isSuccess &&
            works.length === 0 &&
            people.length === 0 &&
            collections.length === 0 && (
              <EmptyState
                title={t`No results for “${query}”.`}
                action={
                  isTv && (
                    <TvFocusable focusKey="search:clear">
                      <Button
                        variant="primary"
                        onPress={() => {
                          setText("");
                          setQuery("");
                        }}
                      >
                        <Trans>Clear search</Trans>
                      </Button>
                    </TvFocusable>
                  )
                }
              />
            )}
          {first?.sections.map((section) => {
            const action = first.kind
              ? results.hasNextPage && (
                  <Button isDisabled={results.isFetchingNextPage} onPress={() => void results.fetchNextPage()}>
                    {results.isFetchNextPageError ? t`Try again` : t`Load more`}
                  </Button>
                )
              : section.hasMore && (
                  <Link to="/search" search={{ q: first.q, kind: section.kind }} className="text-accent tv:text-text">
                    <Trans>See all</Trans>
                  </Link>
                );
            const expanded = first.kind !== undefined;
            if (section.kind === "person")
              return <PeopleRow key="person" people={people} action={action} expanded={expanded} />;
            if (section.kind === "collection")
              return (
                <SearchCards
                  key="collection"
                  kind="collection"
                  title={t`Collections`}
                  shape="poster"
                  action={action}
                  items={collections}
                  expanded={expanded}
                  renderItem={(c) => <CollectionCard collection={c} shape="poster" />}
                />
              );
            const group = groups.find((g) => g.kind === section.kind);
            if (!group) return null;
            const compact = phone && !isTv;
            return (
              <SearchCards
                key={group.kind}
                {...group}
                items={byKind(group.kind)}
                expanded={expanded}
                action={action}
                compact={compact}
                renderItem={(work) =>
                  compact ? (
                    <SearchResult work={work} shape={group.shape} />
                  ) : (
                    <WorkCard
                      work={work}
                      shape={group.shape}
                      subtitle={work.kind === "movie" || work.kind === "series" ? work.year : undefined}
                    />
                  )
                }
              />
            );
          })}
        </div>
      </TvFocusGroup>
    </div>
  );
}

/** The full category uses the available width. A remote keeps its horizontal shelf. */
function SearchCards<T extends { id: string }>({
  title,
  kind,
  shape,
  items,
  action,
  expanded,
  compact,
  renderItem,
}: Group & {
  items: readonly T[];
  action: ReactNode;
  expanded: boolean;
  compact?: boolean;
  renderItem: (item: T) => ReactNode;
}) {
  const columns = compact
    ? "grid-cols-1"
    : shape === "landscape"
      ? "grid-cols-2 xl:grid-cols-3"
      : "grid-cols-3 md:grid-cols-4 xl:grid-cols-6";
  return (
    <div data-part="search-group" data-kind={kind}>
      {compact || (expanded && !isTv) ? (
        <section className="flex flex-col gap-4">
          <div className="flex items-center justify-between">
            <h2 className="text-lg font-semibold">{title}</h2>
            {!expanded && action}
          </div>
          <div className={`grid gap-4 ${columns}`}>
            {items.map((item) => (
              <div className="min-w-0" key={item.id}>
                {renderItem(item)}
              </div>
            ))}
          </div>
          {expanded && action}
        </section>
      ) : (
        <Row
          title={title}
          action={action}
          endsInAction
          focusKey={`search:${kind}`}
          tvAcross={searchAcross}
          shape={shape}
          items={items}
          itemKey={(item) => item.id}
          renderItem={renderItem}
        />
      )}
    </div>
  );
}

function SearchResult({ work, shape }: { work: WorkSummary; shape: ArtworkShape }) {
  const image = shape === "landscape" ? (work.images.still ?? work.images.backdrop) : work.images.poster;
  const detail = work.episode
    ? [work.episode.seriesTitle, episodeCode(work)].filter(Boolean).join(" · ")
    : (work.book?.authors[0]?.name ?? work.year);
  return (
    <Link
      to="/works/$workId"
      params={{ workId: work.id }}
      state={{ work }}
      className="flex items-center gap-4 rounded-md hover:bg-surface-hover"
    >
      <div className={shape === "landscape" ? "w-24 shrink-0" : "w-12 shrink-0"}>
        <Artwork image={image} shape={shape} title={work.title} width={144} />
      </div>
      <div className="min-w-0 flex-1">
        <p className="line-clamp-2 font-medium">{labelledTitle(work)}</p>
        {detail && <p className="line-clamp-2 text-sm text-text-muted">{detail}</p>}
      </div>
      <Icon name="chevronRight" className="size-4 text-text-muted" />
    </Link>
  );
}

/** The people who match, each with their most frequent role and their count of root works. */
function PeopleRow({
  people,
  action,
  expanded,
}: {
  people: readonly PersonSummary[];
  action: ReactNode;
  expanded: boolean;
}) {
  const { t } = useLingui();
  const roleLabel = useRoleLabel();
  if (!isTv)
    return (
      <section data-part="search-group" data-kind="person" className="flex flex-col gap-4">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold">
            <Trans>People</Trans>
          </h2>
          {!expanded && action}
        </div>
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          {people.map((p) => (
            <Link
              key={p.id}
              to="/people/$personId"
              params={{ personId: p.id }}
              data-part="person"
              className="flex min-w-0 items-center gap-4 rounded-md hover:bg-surface-hover"
            >
              <div className="w-14 shrink-0">
                <Artwork image={p.photo} title={p.name} shape="square" width={112} corners="full" />
              </div>
              <div className="min-w-0 flex-1">
                <div data-part="person-name" className="truncate font-medium">
                  {p.name}
                </div>
                <div className="text-sm text-text-muted">
                  {roleLabel(p.role)} · <Plural value={p.workCount} one="# title" other="# titles" />
                </div>
              </div>
              <Icon name="chevronRight" className="size-4 text-text-muted" />
            </Link>
          ))}
        </div>
        {expanded && action}
      </section>
    );
  return (
    <div data-part="search-group" data-kind="person">
      <Row
        title={t`People`}
        action={action}
        endsInAction
        focusKey="search:person"
        tvAcross={searchAcross}
        shape="poster"
        items={people}
        itemKey={(p) => p.id}
        renderItem={(p) => (
          <PersonCard
            personId={p.id}
            name={p.name}
            image={p.photo}
            detail={
              <>
                {roleLabel(p.role)} · <Plural value={p.workCount} one="# title" other="# titles" />
              </>
            }
          />
        )}
      />
    </div>
  );
}
