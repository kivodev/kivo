import { Trans, useLingui } from "@lingui/react/macro";
import { Link, useNavigate } from "@tanstack/react-router";
import { lazy, Suspense, useState } from "react";
import { subtitlesOff } from "@/api/playback";
import type { WorkDetail } from "@/api/schemas";
import { useUpdateSeriesTrackPreferences } from "@/api/works";
import { Button, buttonClass } from "@/components/Button";
import { Icon } from "@/components/Icon";
import { Select } from "@/components/Select";
import { automaticTrack, TrackPicker, trackChoices } from "@/components/TrackPicker";
import { codecName, versionOption } from "@/components/trackLabels";
import type { WatchSearch } from "@/features/player/watchSearch";
import { formatClock } from "@/i18n/format";
import { isTv } from "@/tv/flag";
import { TvFocusable, TvFocusGroup } from "@/tv/focus";
import { type DetailSearch, useDetailSearch } from "./detailSearch";
import { selectedVersion } from "./versions";

/** The subtitle picker's last item, which opens Search subtitles. */
const searchSubtitles = "search";

/** Search subtitles, in its own chunk, loaded when the picker first offers it. */
const SubtitleSearch = lazy(() =>
  import("@/features/player/SubtitleSearch").then((m) => ({ default: m.SubtitleSearch })),
);

/** Whether the work, in the version selected, can play. */
function canPlay(work: WorkDetail, search: DetailSearch): boolean {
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

/** Play from beginning, the button beside Resume once the work has started. */
export function usePlayFromStart(work: WorkDetail): (() => void) | undefined {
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

/** Play from beginning, a round button beside Resume. */
export function PlayFromStartButton({ onPress }: { onPress: () => void }) {
  const { t } = useLingui();
  return (
    <TvFocusable focusKey="restart">
      <Button size="icon" aria-label={t`Play from beginning`} data-part="restart" onPress={onPress}>
        <Icon name="replay" />
      </Button>
    </TvFocusable>
  );
}

/**
 * Play or Resume, and the version, audio
 * and subtitle pickers. Choices live in the URL and carry into playback.
 */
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
  return <PlayButton workId={work.id} positionMs={resumeAt(work, search)} search={playSearchOf(work, search)} />;
}

type PlayButtonProps = {
  workId: string;
  /** Where the work was left. When set, the button resumes from there. */
  positionMs: number | undefined;
  /** The version and tracks to play. */
  search?: WatchSearch;
};

/**
 * Play or Resume, opening the player. On
 * TV it has focus as the page opens.
 */
export function PlayButton({ workId, positionMs, search = {} }: PlayButtonProps) {
  return (
    <TvFocusable focusKey="play" className="flex grow" autoFocus>
      <Link to="/watch/$workId" params={{ workId }} search={search} className={buttonClass("primary")} data-part="play">
        <Icon name="play" />
        {positionMs ? (
          <Trans>
            Resume <span className="sr-only">{formatClock(positionMs)}</span>
          </Trans>
        ) : (
          <Trans>Play</Trans>
        )}
      </Link>
    </TvFocusable>
  );
}

/**
 * The version, audio and subtitle pickers. As `chips` they're buttons that
 * sit in the hero's row of buttons, as focus moves along it with them, as on
 * a TV's episode page.
 */
export function PlaybackPickers({ work, chips = false }: { work: WorkDetail; chips?: boolean }) {
  const { t } = useLingui();
  const [search, setSearch] = useDetailSearch();
  const version = selectedVersion(work, search.version);
  const tracks = version?.tracks ?? [];
  // A version change resets track choices, because track IDs belong to one
  // file.
  const pickVersion = (id: string) => setSearch({ version: id });
  const pickTrack = (key: "audio" | "subtitle", id: string) =>
    setSearch({ ...search, [key]: id === automaticTrack ? undefined : id });
  // An episode keeps a track chosen for its show, so the next play of any
  // episode starts with it. Otherwise the choice is for the next play only.
  const keeps = work.rememberSeriesTracks === true && version !== undefined;
  const choose = useUpdateSeriesTrackPreferences();
  const pick = (key: "audio" | "subtitle", id: string) => {
    // The series remembers a language. Keep the exact track for this play.
    pickTrack(key, id);
    if (!keeps) return;
    choose.mutate({
      params: { path: { id: work.id } },
      body: key === "audio" ? { audioTrackId: id } : { subtitleTrackId: id },
    });
  };
  const saved = keeps ? work.savedSeriesTracks : undefined;
  const [searching, setSearching] = useState(false);
  const fileId = version?.parts[0]?.fileId;
  // Subtitle search's results are a web-only list for now, so the TV build
  // doesn't offer it rather than open a dialog the remote can't move in.
  const canSearch = !isTv && fileId !== undefined && tracks.some((tr) => tr.type === "video");
  const audio = {
    kind: "audio",
    tracks: tracks.filter((tr) => tr.type === "audio"),
    effective: version?.audioTrackId,
    remembered: saved?.includes("audio"),
  } as const;
  const subtitle = {
    kind: "subtitle",
    tracks: tracks.filter((tr) => tr.type === "subtitle"),
    offId: subtitlesOff,
    effective: version?.subtitleTrackId ?? subtitlesOff,
    remembered: saved?.includes("subtitle"),
    extra: canSearch ? [{ id: searchSubtitles, label: t`Search subtitles…` }] : [],
  } as const;
  const video = version?.tracks.find((track) => track.type === "video");
  const audioPicker = trackChoices(audio);
  const subtitlePicker = trackChoices(subtitle);
  const fixedAudio = !isTv && !audioPicker && audio.tracks[0];
  if (work.versions.length < 2 && !audioPicker && !subtitlePicker && !fixedAudio) return null;
  const pickers = (
    <div
      data-part="pickers"
      className={
        chips
          ? "contents"
          : isTv
            ? "flex flex-wrap gap-x-6 gap-y-1"
            : "flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-y border-border py-3 [&>*]:max-w-full [&_button]:max-w-full [&_button]:min-h-11 [&_[data-part=version-picker]]:w-full [&_[data-part=version-picker]]:justify-between"
      }
    >
      {work.versions.length > 1 && (
        <TvFocusable focusKey="version" face="inside">
          <Select
            variant={chips ? "chip" : "inline"}
            part="version-picker"
            value={
              !isTv && version && video && version.available
                ? [version.name, codecName(video.codec)].join(" · ")
                : undefined
            }
            label={t`Version`}
            options={work.versions.map(versionOption)}
            selected={version?.id ?? ""}
            onChange={pickVersion}
          />
        </TvFocusable>
      )}
      {fixedAudio && (
        <span className="text-sm text-text-muted">
          <Trans>Audio</Trans> <span className="ml-2 font-semibold text-text">{fixedAudio.name}</span>
        </span>
      )}
      {audioPicker && (
        <TvFocusable focusKey="audio" face="inside">
          <TrackPicker {...audio} chip={chips} selected={search.audio} onChange={(id) => pick("audio", id)} />
        </TvFocusable>
      )}
      {subtitlePicker && (
        <TvFocusable focusKey="subtitle" face="inside">
          <TrackPicker
            {...subtitle}
            chip={chips}
            selected={search.subtitle}
            onChange={(id) => (id === searchSubtitles ? setSearching(true) : pick("subtitle", id))}
          />
        </TvFocusable>
      )}
      {canSearch && (
        <Suspense fallback={null}>
          <SubtitleSearch
            fileId={fileId}
            isOpen={searching}
            onClose={() => setSearching(false)}
            onDownloaded={(trackId) => {
              setSearching(false);
              pick("subtitle", trackId);
            }}
          />
        </Suspense>
      )}
    </div>
  );
  return chips ? pickers : <TvFocusGroup focusKey="pickers">{pickers}</TvFocusGroup>;
}
