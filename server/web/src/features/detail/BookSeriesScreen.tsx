import { Plural } from "@lingui/react/macro";
import { useQuery } from "@tanstack/react-query";
import { getRouteApi } from "@tanstack/react-router";
import { bookQueries, useRenameSeries } from "@/api/books";
import type { BookSeries } from "@/api/schemas";
import { LoadError } from "@/components/LoadError";
import { GridSkeleton } from "@/components/Skeleton";
import { useDocumentTitle } from "@/components/useDocumentTitle";
import { useTvEmptyScreen } from "@/tv/focus";
import { BookShelf } from "./BookShelf";
import { RenameAction } from "./RenameDialog";

const bookSeriesRoute = getRouteApi("/authed/book-series/$seriesId");

/** A book series' page: its books in series order, each labelled with its position. */
export function BookSeriesScreen() {
  const { seriesId } = bookSeriesRoute.useParams();
  const read = useQuery(bookQueries.series(seriesId));
  if (read.data) return <BookSeriesPage series={read.data} />;
  return read.isError ? (
    <LoadError error={read.error} onRetry={() => void read.refetch()} />
  ) : (
    <div className="flex flex-col gap-6 px-4 py-6 sm:px-8">
      <div className="flex min-h-9 items-center">
        <div className="h-9 w-64 animate-pulse rounded-md bg-placeholder" />
      </div>
      <GridSkeleton rail={false} />
    </div>
  );
}

function BookSeriesPage({ series }: { series: BookSeries }) {
  const { seriesId } = bookSeriesRoute.useParams();
  const navigate = bookSeriesRoute.useNavigate();
  const rename = useRenameSeries();
  const name = series.name;
  useDocumentTitle(name);
  useTvEmptyScreen(series.items.length === 0);

  return (
    <div data-part="series-page" className="flex flex-col gap-6 px-4 py-6 sm:px-8">
      <header className="flex flex-wrap items-center gap-4">
        <h1 className="text-3xl font-bold text-text">{name}</h1>
        <span className="text-sm text-text-muted">
          <Plural value={series.items.length} one="# book" other="# books" />
        </span>
        <RenameAction
          id={seriesId}
          name={name}
          mutation={rename}
          onMerged={(id) => void navigate({ to: "/book-series/$seriesId", params: { seriesId: id }, replace: true })}
        />
      </header>
      <BookShelf books={series.items} seriesId={series.id} autoFocus />
    </div>
  );
}
