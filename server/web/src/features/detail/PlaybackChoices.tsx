import { Trans, useLingui } from "@lingui/react/macro";
import { Fragment, lazy, type ReactNode, Suspense, useState } from "react";
import { Menu as AriaMenu, Button, Header, MenuItem, MenuSection, MenuTrigger } from "react-aria-components";
import { subtitlesOff } from "@/api/playback";
import type { Track, Version, WorkDetail } from "@/api/schemas";
import { useUpdateSeriesTrackPreferences } from "@/api/works";
import { Icon } from "@/components/Icon";
import { moveInColumns, openAtChosen } from "@/components/menuColumns";
import { Popover } from "@/components/Popover";
import type { Option } from "@/components/Select";
import { languageName, trackOptions, versionOption, versionWords } from "@/components/trackLabels";
import { isTv } from "@/tv/flag";
import { TvFocusable } from "@/tv/focus";
import { useTvDialog } from "@/tv/forms/dialog";
import { DetailAction } from "./DetailAction";
import { useDetailSearch } from "./detailSearch";
import { canPlay } from "./PlaybackControls";
import { selectedVersion } from "./versions";

/** Search subtitles, in its own chunk, loaded when the menu first offers it. */
const SubtitleSearch = lazy(() =>
  import("@/features/player/SubtitleSearch").then((m) => ({ default: m.SubtitleSearch })),
);

/** Leaves a track to the server, which for a show whose choices are kept forgets them. */
const automatic = "automatic";

/**
 * Audio & Subtitles: a button saying what the next play uses, "Audio
 * English  Subtitles Off", that opens the versions, with more than one, and the
 * version's tracks. Choices live in the URL and carry into playback. The
 * menu stays open through them. On TV the button is one of the hero's
 * actions, with its name alone, and the lists stand side by side.
 */
export function PlaybackChoices({ work }: { work: WorkDetail }) {
  const { t } = useLingui();
  const [search, setSearch] = useDetailSearch();
  const [open, setOpen] = useState(false);
  const [searching, setSearching] = useState(false);
  const choose = useUpdateSeriesTrackPreferences();
  // Back closes it on TV, and focus returns to its button.
  useTvDialog(open, () => setOpen(false));
  const version = selectedVersion(work, search.version);
  if (!version || !canPlay(work, search)) return null;

  const audio = version.tracks.filter((tr) => tr.type === "audio");
  const subtitles = version.tracks.filter((tr) => tr.type === "subtitle");
  const audioId = search.audio ?? version.audioTrackId;
  const subtitleId = search.subtitle ?? version.subtitleTrackId ?? subtitlesOff;
  // An episode keeps a track chosen for its show, so the next play of any
  // episode starts with it. Otherwise the choice is for the next play only.
  const keeps = work.rememberSeriesTracks === true;
  const remembers = (key: "audio" | "subtitle") => keeps && work.savedSeriesTracks?.includes(key) === true;
  const pick = (key: "audio" | "subtitle", id: string) => {
    // The series remembers a language. Keep the exact track for this play.
    setSearch({ ...search, [key]: id === automatic ? undefined : id });
    if (!keeps) return;
    choose.mutate({
      params: { path: { id: work.id } },
      body: key === "audio" ? { audioTrackId: id } : { subtitleTrackId: id },
    });
  };
  const fileId = version.parts[0]?.fileId;
  // Subtitle search's results are a web-only list for now, so the TV build
  // doesn't offer it rather than open a dialog the remote can't move in.
  const canSearch = !isTv && fileId !== undefined && version.tracks.some((tr) => tr.type === "video");
  const useAutomatic = { id: automatic, label: t`Use automatic` };
  const name = t`Audio & Subtitles`;
  // On TV the lists stand side by side.
  const tvWidth = work.versions.length > 1 ? "tv:w-240" : "tv:w-160";

  return (
    <>
      <MenuTrigger isOpen={open} onOpenChange={setOpen}>
        {isTv ? (
          <TvFocusable focusKey="playback-choices">
            <DetailAction>
              <Icon name="sliders" />
              {name}
            </DetailAction>
          </TvFocusable>
        ) : (
          <Button
            data-part="playback-choices"
            className="flex min-h-14 w-full max-w-form cursor-pointer items-center gap-3 rounded-lg bg-surface-raised px-4 py-2 text-left phone:max-w-none hover:bg-surface-hover"
          >
            <Icon name="sliders" className="size-5 shrink-0 text-text-muted" />
            <ChosenSettings
              work={work}
              version={version}
              audio={audio.find((tr) => tr.id === audioId) ?? audio[0]}
              subtitle={subtitles.find((tr) => tr.id === subtitleId)}
            />
            <Icon name="chevronDown" className="size-4 shrink-0 text-text-muted" />
          </Button>
        )}
        <Popover className={`w-96 phone:w-80 ${tvWidth}`} placement="bottom start">
          {/* The columns' own arrows go before the menu's, which would go through them as one list. */}
          <div className="contents" onKeyDownCapture={moveInColumns}>
            <AriaMenu
              ref={isTv ? openAtChosen : undefined}
              aria-label={name}
              className="outline-none tv:grid tv:auto-cols-fr tv:grid-flow-col tv:gap-x-2 tv:p-2"
            >
              {work.versions.length > 1 && (
                <Choices
                  column="version"
                  heading={t`Version`}
                  options={work.versions.map(versionOption)}
                  selected={version.id}
                  // Track IDs belong to one file, so another version's start at the server's choice.
                  onChoose={(id) => setSearch({ version: id })}
                />
              )}
              {audio.length > 0 && (
                <Choices
                  column="audio"
                  heading={t`Audio`}
                  remembered={remembers("audio")}
                  options={[...trackOptions(audio), ...(remembers("audio") ? [useAutomatic] : [])]}
                  selected={audioId}
                  onChoose={(id) => pick("audio", id)}
                />
              )}
              <Choices
                column="subtitles"
                heading={t`Subtitles`}
                remembered={remembers("subtitle")}
                options={[
                  { id: subtitlesOff, label: t`Off` },
                  ...trackOptions(subtitles),
                  ...(remembers("subtitle") ? [useAutomatic] : []),
                ]}
                selected={subtitleId}
                onChoose={(id) => pick("subtitle", id)}
              />
              {canSearch && (
                <MenuItem onAction={() => setSearching(true)} className={itemClass}>
                  <span className="size-4" />
                  {t`Search subtitles…`}
                </MenuItem>
              )}
            </AriaMenu>
          </div>
        </Popover>
      </MenuTrigger>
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
    </>
  );
}

/**
 * What plays, each value by its name: the version, with more than one and
 * unnamed as "4K" says what it is, the audio's language and the subtitles',
 * or that they're off.
 */
function ChosenSettings({
  work,
  version,
  audio,
  subtitle,
}: {
  work: WorkDetail;
  version: Version;
  audio: Track | undefined;
  subtitle: Track | undefined;
}) {
  const { t } = useLingui();
  const spoken = audio && languageName(audio.language);
  const settings = [
    { key: "version", value: versionWords(work, version) },
    { key: "audio", name: t`Audio`, value: audio?.commentary ? t`${spoken} commentary` : spoken },
    { key: "subtitles", name: t`Subtitles`, value: subtitle ? languageName(subtitle.language) : t`Off` },
  ];
  return (
    <span className="flex min-w-0 grow flex-wrap gap-x-4 gap-y-1 text-sm">
      {settings.map(
        ({ key, name, value }) =>
          value && (
            // The space keeps the button's name in separate words.
            <Fragment key={key}>
              <span>
                {name && <span className="mr-0.5 text-text-muted">{name}</span>}{" "}
                <span className="font-semibold text-text">{value}</span>
              </span>{" "}
            </Fragment>
          ),
      )}
    </span>
  );
}

const itemClass =
  "flex cursor-pointer items-center gap-3 rounded-sm px-3 py-2 text-sm text-text outline-none data-focused:bg-surface-hover";

/** One list of the menu's choices under its name, the one that plays checked. */
function Choices({
  column,
  heading,
  remembered = false,
  options,
  selected,
  onChoose,
}: {
  column: string;
  heading: ReactNode;
  /** Says a choice is kept for the rest of the show. */
  remembered?: boolean;
  options: readonly Option[];
  selected: string | undefined;
  onChoose: (id: string) => void;
}) {
  return (
    <MenuSection
      selectionMode="single"
      selectedKeys={selected === undefined ? [] : [selected]}
      data-column={column}
      className="relative pb-2 tv:max-h-96 tv:overflow-y-auto"
    >
      <Header className="px-3 pt-2 pb-1 text-xs font-semibold text-text-muted">
        {heading}
        {remembered && (
          <>
            {" · "}
            <Trans>Remembered for this show</Trans>
          </>
        )}
      </Header>
      {options.map((o) => (
        <MenuItem
          key={o.id}
          id={o.id}
          textValue={o.label}
          onAction={() => onChoose(o.id)}
          shouldCloseOnSelect={false}
          data-tv-face="row"
          className={itemClass}
        >
          {({ isSelected }) => (
            <>
              <Icon name="check" className={`size-4 shrink-0 text-accent ${isSelected ? "" : "invisible"}`} />
              <span className="flex min-w-0 flex-col">
                <span className={isSelected ? "font-semibold" : ""}>{o.label}</span>
                {o.detail && <span className="line-clamp-2 text-xs text-text-muted">{o.detail}</span>}
              </span>
            </>
          )}
        </MenuItem>
      ))}
    </MenuSection>
  );
}
