import { useLingui } from "@lingui/react/macro";
import type { WorkSummary } from "@/api/schemas";
import { formatEpisodeCode } from "@/i18n/format";

/** A work's title with its edition, "Blade Runner · Final Cut", for a movie whose cut is named. */
export function labelledTitle(work: Pick<WorkSummary, "title" | "movie">): string {
  const edition = work.movie?.edition;
  return edition ? `${work.title} · ${edition}` : work.title;
}

/** An episode's code, "S3 · E4", or "S1 · E1 to E2" for a multi-episode file. */
export function episodeCode(work: WorkSummary): string | undefined {
  return work.episode && formatEpisodeCode(work.episode);
}

export function useMarkLabel(kind: WorkSummary["kind"], played: boolean) {
  const { t } = useLingui();
  if (kind === "book") return played ? t`Mark as unfinished` : t`Mark as finished`;
  return played ? t`Mark as unwatched` : t`Mark as watched`;
}
