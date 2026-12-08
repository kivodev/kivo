import { useSuspenseQuery } from "@tanstack/react-query";
import { createRoute, lazyRouteComponent, redirect } from "@tanstack/react-router";
import { useEffect } from "react";
import { z } from "zod";
import { bookQueries } from "@/api/books";
import { historyQueries } from "@/api/history";
import { homeQueries } from "@/api/home";
import { libraryQueries } from "@/api/libraries";
import { listQueries } from "@/api/lists";
import type { Library } from "@/api/schemas";
import { serverQueries } from "@/api/server";
import { sessionQueries } from "@/api/session";
import { workQueries } from "@/api/works";
import { LibrarySkeleton, PageSkeleton } from "@/components/Skeleton";
import { browseSearchSchema, gridRequest, offersCollections, storedBrowse } from "@/features/browse/browseSearch";
import { LibrariesScreen } from "@/features/browse/LibrariesScreen";
import { LibrarySwitcher } from "@/features/browse/LibrarySwitcher";
import { DetailSkeleton, useSummary } from "@/features/detail/DetailSkeleton";
import { detailSearchSchema } from "@/features/detail/detailSearch";
import { HomeScreen } from "@/features/home/HomeScreen";
import { BookPlayerProvider } from "@/features/player/book/BookPlayer";
import { watchSearchSchema } from "@/features/player/watchSearch";
import { AppShell } from "@/features/shell/AppShell";
import { requireSignIn } from "./auth";
import { rootRoute } from "./root";

/**
 * Everything behind sign-in, inside the app's shell. The shell waits for
 * the sidebar's libraries, so they never fill in after it shows.
 */
export const authedRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: "authed",
  // This waits, because who is signed in decides whether the page or
  // sign-in shows.
  beforeLoad: ({ context, location }) => requireSignIn(context.queryClient, location.href),
  // This waits, because the shell shows with the sidebar's libraries.
  loader: ({ context }) => context.queryClient.ensureQueryData(libraryQueries.list()),
  pendingMs: Number.POSITIVE_INFINITY,
  component: AuthedLayout,
});

function AuthedLayout() {
  // What this browser can play is measured once it's idle after sign-in,
  // so Play doesn't wait for it.
  useEffect(() => {
    void import("@/features/player/engine/capabilities").then((m) => m.reportWhenIdle());
  }, []);
  return (
    <BookPlayerProvider>
      <AppShell />
    </BookPlayerProvider>
  );
}

export const homeRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/",
  loader: ({ context }) => void context.queryClient.prefetchQuery(homeQueries.rows()),
  component: HomeScreen,
});

// The libraries belong to the signed-in routes and are already loaded.
export const librariesRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/libraries",
  component: LibrariesScreen,
});

const LibraryScreen = lazyRouteComponent(() => import("@/features/browse/LibraryScreen"), "LibraryScreen");

export const libraryRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/libraries/$libraryId",
  validateSearch: browseSearchSchema,
  // Opened with no URL state, a library restores what this browser last
  // used there. A link with its own state opens as linked.
  beforeLoad: ({ params, search, cause }) => {
    if (cause !== "enter" || Object.keys(search).length > 0) return;
    const stored = storedBrowse(params.libraryId);
    if (Object.keys(stored).length > 0) {
      throw redirect({ to: "/libraries/$libraryId", params, search: stored, replace: true });
    }
  },
  loaderDeps: ({ search }) => ({ search }),
  loader: ({ context: { queryClient, user }, params: { libraryId }, deps }) => {
    void queryClient.prefetchQuery(libraryQueries.detail(libraryId));
    // The first page of the tab's section.
    const tab = deps.search.tab ?? "library";
    if (tab === "collections") {
      void queryClient.prefetchQuery(workQueries.collectionsPage(libraryId, 0));
    } else if (tab === "authors") {
      void queryClient.prefetchQuery(workQueries.authorsPage(libraryId, 0));
    } else if (tab === "series") {
      void queryClient.prefetchQuery(workQueries.bookSeriesPage(libraryId, 0));
    } else {
      // The grid's query names the library's kind, which the list of
      // libraries has. The collections' first page says whether the
      // Collections tab shows.
      const libraries = libraryQueries.list();
      void queryClient.prefetchQuery(libraries).then(() => {
        const library = queryClient
          .getQueryData<{ items: Library[] }>(libraries.queryKey)
          ?.items.find((l) => l.id === libraryId);
        if (!library) return;
        void queryClient.prefetchQuery(workQueries.browsePage(gridRequest(library, deps.search, user.admin), 0));
        if (offersCollections(library)) void queryClient.prefetchQuery(workQueries.collectionsPage(libraryId, 0));
      });
    }
  },
  // Another library is a new page, with fresh state.
  remountDeps: ({ params }) => params.libraryId,
  pendingComponent: LibraryPending,
  component: LibraryScreen,
});

/** The library while its screen's code loads, with its title from the list of libraries. */
function LibraryPending() {
  const { libraryId } = libraryRoute.useParams();
  const library = useSuspenseQuery(libraryQueries.list()).data.items.find((l) => l.id === libraryId);
  return <LibrarySkeleton title={library && <LibrarySwitcher title={library.name} current={library.id} />} />;
}

const ListsScreen = lazyRouteComponent(() => import("@/features/lists/ListsScreen"), "ListsScreen");
const ListScreen = lazyRouteComponent(() => import("@/features/lists/ListScreen"), "ListScreen");

export const listsRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/lists",
  loader: ({ context: { queryClient } }) => {
    void queryClient.prefetchQuery(listQueries.counted());
  },
  pendingComponent: PageSkeleton,
  component: ListsScreen,
});

export const listRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/lists/$listId",
  loader: ({ context: { queryClient }, params: { listId } }) => {
    void queryClient.prefetchQuery(listQueries.detail(listId));
    void queryClient.prefetchQuery(workQueries.listPage(listId, 0));
  },
  // Another list is a new page, with fresh state.
  remountDeps: ({ params }) => params.listId,
  pendingComponent: LibrarySkeleton,
  component: ListScreen,
});

const WorkScreen = lazyRouteComponent(() => import("@/features/detail/WorkScreen"), "WorkScreen");

export const workRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/works/$workId",
  validateSearch: detailSearchSchema,
  loaderDeps: ({ search }) => ({ season: search.season }),
  loader: ({ context: { queryClient }, params, deps }) => {
    void queryClient.prefetchQuery(listQueries.all());
    // The page's lists load side by side once the work is known, rather
    // than each after the one above it. For a series, these are its seasons
    // and its open season's episodes. For an episode, they are its season
    // and its series' seasons.
    void queryClient.fetchQuery(workQueries.detail(params.workId)).then(
      (work) => {
        if (work.kind === "series") {
          const open = deps.season ?? work.series?.nextUp?.episode?.seasonId;
          if (open) void queryClient.prefetchQuery(workQueries.children(open));
          void queryClient.prefetchQuery(workQueries.children(work.id));
        } else if (work.kind === "episode" && work.episode?.seasonId) {
          void queryClient.prefetchQuery(workQueries.children(work.episode.seasonId));
          void queryClient.prefetchQuery(workQueries.children(work.episode.seriesId));
        }
      },
      () => {},
    );
  },
  pendingComponent: WorkPending,
  component: WorkScreen,
});

/** The hero's shape while the page's code loads, with the card it was opened from. */
function WorkPending() {
  return <DetailSkeleton work={useSummary()} />;
}

const PersonScreen = lazyRouteComponent(() => import("@/features/detail/PersonScreen"), "PersonScreen");
const BookSeriesScreen = lazyRouteComponent(() => import("@/features/detail/BookSeriesScreen"), "BookSeriesScreen");

/** An author's or narrator's page. */
export const personRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/people/$personId",
  loader: ({ context, params }) => void context.queryClient.prefetchQuery(bookQueries.person(params.personId)),
  pendingComponent: PageSkeleton,
  component: PersonScreen,
});

/** A book series' page. */
export const bookSeriesRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/book-series/$seriesId",
  loader: ({ context, params }) => void context.queryClient.prefetchQuery(bookQueries.series(params.seriesId)),
  pendingComponent: PageSkeleton,
  component: BookSeriesScreen,
});

const CollectionScreen = lazyRouteComponent(() => import("@/features/detail/CollectionScreen"), "CollectionScreen");

/** The page of a movie collection or of a videos library's folder. */
export const collectionRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/collections/$collectionId",
  loader: ({ context, params }) => void context.queryClient.prefetchQuery(workQueries.collection(params.collectionId)),
  pendingComponent: PageSkeleton,
  component: CollectionScreen,
});

const SearchScreen = lazyRouteComponent(() => import("@/features/search/SearchScreen"), "SearchScreen");

export const searchRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/search",
  validateSearch: z.object({ q: z.string().max(200).optional().catch(undefined) }),
  component: SearchScreen,
});

const WatchScreen = lazyRouteComponent(() => import("@/features/player/WatchScreen"), "WatchScreen");

/**
 * The player's route. Its URL holds the work, and the version and tracks
 * chosen on its detail page. It's never preloaded, because hovering a Play link
 * must not start a play.
 */
export const watchRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/watch/$workId",
  validateSearch: watchSearchSchema,
  preload: false,
  component: WatchScreen,
});

const HistoryScreen = lazyRouteComponent(() => import("@/features/history/HistoryScreen"), "HistoryScreen");

/** Your watch history, from the user menu. */
export const historyRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/history",
  loader: ({ context }) => void context.queryClient.prefetchInfiniteQuery(historyQueries.mine()),
  component: HistoryScreen,
});

const SettingsScreen = lazyRouteComponent(() => import("@/features/user/SettingsScreen"), "SettingsScreen");

/** Your own and this device's settings, from the user menu. */
export const settingsRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/settings",
  // The user and the list of libraries belong to the signed-in routes and
  // are already loaded.
  loader: ({ context: { queryClient } }) => {
    void queryClient.prefetchQuery(sessionQueries.list());
    void queryClient.prefetchQuery(serverQueries.info());
  },
  component: SettingsScreen,
});
