import { Trans } from "@lingui/react/macro";
import { Link, useNavigate } from "@tanstack/react-router";
import type { WorkDetail, WorkSummary } from "@/api/schemas";
import { buttonClass } from "@/components/Button";
import { Icon } from "@/components/Icon";
import type { WatchSearch } from "@/features/player/watchSearch";
import { formatTimeLeft } from "@/i18n/format";
import { TvFocusable } from "@/tv/focus";
import { type DetailSearch, useDetailSearch } from "./detailSearch";
import { selectedVersion } from "./versions";

/** Whether the work, in the version selected, can play. */
export function canPlay(work: WorkDetail, search: DetailSearch): boolean {
  return work.available && selectedVersion(work, search.version)?.available === true;
}

/**
 * Where the work resumes when the version selected plays. A position
 * belongs to the edition of the version it was saved on, so a version of
 * another edition starts from the beginning.
 */
function resumeAt(work: WorkDetail, search: DetailSearch): number | undefined {
  const position = work.userState?.positionMs;
  const saved = work.versions.find((v) => v.id === work.userState?.versionId);
  const selected = selectedVersion(work, search.version);
  return saved && selected && saved.edition !== selected.edition ? undefined : position;
}

/** The picks the player starts with: the version selected, and the tracks chosen. */
function playSearchOf(work: WorkDetail, search: DetailSearch): WatchSearch {
  return { version: selectedVersion(work, search.version)?.id, audio: search.audio, subtitle: search.subtitle };
}

/** Restart, in the ⋯ menu once the work has started. */
export function useRestart(work: WorkDetail): (() => void) | undefined {
  const [search] = useDetailSearch();
  const navigate = useNavigate();
  const position = canPlay(work, search) ? resumeAt(work, search) : undefined;
  return position
    ? () =>
        void navigate({
          to: "/watch/$workId",
          params: { workId: work.id },
          search: { ...playSearchOf(work, search), from: "start" },
        })
    : undefined;
}

/** Play or Resume, with the version and tracks chosen, which live in the URL. */
export function PlayActions({ work }: { work: WorkDetail }) {
  const [search] = useDetailSearch();
  if (!canPlay(work, search)) {
    return (
      <p data-part="missing" role="status" className="flex items-center gap-2 font-semibold text-warning">
        <Icon name="alert" />
        <Trans>This file is missing</Trans>
      </p>
    );
  }
  return <PlayButton work={work} positionMs={resumeAt(work, search)} search={playSearchOf(work, search)} />;
}

type PlayButtonProps = {
  work: WorkSummary;
  /** Where the work was left. When set, the button resumes from there. */
  positionMs: number | undefined;
  /** The version and tracks to play. */
  search?: WatchSearch;
};

/**
 * Play, or Resume with how much is left, opening the player. On TV it has
 * focus as the page opens.
 */
export function PlayButton({ work, positionMs, search = {} }: PlayButtonProps) {
  return (
    <TvFocusable focusKey="play" className="flex grow" autoFocus>
      <Link
        to="/watch/$workId"
        params={{ workId: work.id }}
        search={search}
        className={buttonClass("primary")}
        data-part="play"
      >
        <Icon name="play" />
        <PlayLabel durationMs={work.durationMs} positionMs={positionMs} />
      </Link>
    </TvFocusable>
  );
}

/** "Play", or "Resume" and "1 hr 5 min left". */
export function PlayLabel({ durationMs, positionMs }: { durationMs?: number; positionMs: number | undefined }) {
  if (!positionMs) return <Trans>Play</Trans>;
  return (
    <>
      <Trans>Resume</Trans>{" "}
      {durationMs !== undefined && durationMs > positionMs && (
        <span className="font-medium opacity-80">{formatTimeLeft(durationMs - positionMs)}</span>
      )}
    </>
  );
}
