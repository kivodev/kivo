import { useQuery } from "@tanstack/react-query";
import { getRouteApi, Navigate } from "@tanstack/react-router";
import type { WorkDetail } from "@/api/schemas";
import { workQueries } from "@/api/works";
import { LoadError } from "@/components/LoadError";
import { useDocumentTitle } from "@/components/useDocumentTitle";
import { labelledTitle } from "@/components/workLabels";
import { BookDetail } from "./BookDetail";
import { DetailHeader } from "./DetailHeader";
import { DetailSkeleton, useSummary } from "./DetailSkeleton";
import { EpisodeDetail } from "./EpisodeDetail";
import { PlaybackChoices } from "./PlaybackChoices";
import { PlayActions, useRestart } from "./PlaybackControls";
import { SeriesDetail } from "./SeriesDetail";
import { WorkRows } from "./WorkRows";

const workRoute = getRouteApi("/authed/works/$workId");

/** A movie, other video or extra, which is anything with versions of its own. */
function MovieDetail({ work }: { work: WorkDetail }) {
  const onRestart = useRestart(work);
  return (
    <div data-part="detail" data-kind={work.kind}>
      <DetailHeader work={work} primary={<PlayActions work={work} />} onRestart={onRestart}>
        <PlaybackChoices work={work} />
      </DetailHeader>
      <WorkRows work={work} />
    </div>
  );
}

/**
 * The detail page for any work, by kind. A season opens as its series'
 * page with that season shown. Kinds this client doesn't know get the
 * generic page. Until the work arrives, the hero shows what the card it
 * was opened from showed, and keeps that if the work fails to load.
 */
export function WorkScreen() {
  const { workId } = workRoute.useParams();
  const summary = useSummary();
  const read = useQuery(workQueries.detail(workId));
  const work = read.data;
  const known = work ?? summary;
  useDocumentTitle(known && (known.episode ? `${known.episode.seriesTitle}: ${known.title}` : labelledTitle(known)));
  if (!work) {
    if (!read.isError) return <DetailSkeleton work={summary} />;
    const failure = <LoadError error={read.error} onRetry={() => void read.refetch()} />;
    return summary ? <DetailSkeleton work={summary} failure={failure} /> : failure;
  }
  if (work.kind === "season" && work.season) {
    return (
      <Navigate to="/works/$workId" params={{ workId: work.season.seriesId }} search={{ season: work.id }} replace />
    );
  }
  return detailOf(work);
}

function detailOf(work: WorkDetail) {
  switch (work.kind) {
    case "series":
      return <SeriesDetail work={work} />;
    case "episode":
      return <EpisodeDetail work={work} />;
    case "book":
      return <BookDetail work={work} />;
    default:
      return <MovieDetail work={work} />;
  }
}
