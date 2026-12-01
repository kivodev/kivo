import { i18n } from "@lingui/core";
import { msg } from "@lingui/core/macro";
import type { Track, Version } from "@/api/schemas";
import { formatSize } from "@/i18n/format";
import { codecName } from "@/i18n/tracks";
import { type Option, Select } from "./Select";

/** The tracks of one kind as a picker lists them: each by its name, with its title under it. */
function trackOptions(tracks: readonly Track[]): Option[] {
  return tracks.map((t) => ({ id: t.id, label: t.name, detail: t.title?.trim() || undefined }));
}

/** A version as the picker lists it: "Final Cut · 4K HDR" over "HEVC · 58 GB". */
export function versionOption(version: Version): Option {
  const video = version.tracks.find((t) => t.type === "video");
  const detail = [video ? codecName(video.codec) : undefined, formatSize(version.sizeBytes)]
    .filter(Boolean)
    .join(" · ");
  const name = version.name;
  return { id: version.id, label: version.available ? name : i18n._(msg`${name} (missing)`), detail };
}

/**
 * The choice that leaves the track to the server, which picks by the
 * user's settings, or for a show whose choices are kept, forgets them.
 */
export const automaticTrack = "automatic";

type Choices = {
  kind: "audio" | "subtitle";
  /** The tracks of this kind to choose from. */
  tracks: readonly Track[];
  /** The ID of an Off option, listed before the tracks. Subtitles have one. */
  offId?: string;
  /**
   * The track a play starts with when none is chosen, or `offId`. It is
   * offered as an Automatic option labelled with that track's name.
   */
  automatic?: string;
  /** Says a choice is kept for the rest of the show. */
  remembered?: boolean;
  /**
   * Whether choosing a track keeps it for the show. Automatic is then
   * Default, which forgets the show's choice, labelled with the track a
   * play goes back to.
   */
  resets?: boolean;
  /** Options after the tracks, such as Search subtitles. */
  extra?: readonly Option[];
};

/** An audio or subtitle picker's heading, note and options. */
export type TrackChoices = {
  label: string;
  /** "Remembered for this show", on an episode whose choices are kept. */
  description: string | undefined;
  options: Option[];
  /** What Automatic plays, by name, such as "English 5.1" or "Off". */
  plays: string | undefined;
};

/**
 * What the audio or subtitle picker offers, on the detail page and in the
 * player. It lists the tracks by their short names, Off for subtitles, and
 * Automatic when nothing's chosen yet. It is undefined when there's no
 * choice, which is with fewer than two tracks or with Off alone.
 */
export function trackChoices({
  kind,
  tracks,
  offId,
  automatic,
  remembered,
  resets = false,
  extra = [],
}: Choices): TrackChoices | undefined {
  const choices: Option[] = [
    ...(offId !== undefined ? [{ id: offId, label: i18n._(msg`Off`) }] : []),
    ...trackOptions(tracks),
    ...extra,
  ];
  if (choices.length < 2) return undefined;
  const plays =
    automatic === undefined
      ? undefined
      : automatic === offId
        ? i18n._(msg`Off`)
        : tracks.find((t) => t.id === automatic)?.name;
  const automaticLabel = resets
    ? plays
      ? i18n._(msg`Default (${plays})`)
      : i18n._(msg`Default`)
    : plays
      ? i18n._(msg`Automatic (${plays})`)
      : i18n._(msg`Automatic`);
  return {
    label: kind === "audio" ? i18n._(msg`Audio`) : i18n._(msg`Subtitles`),
    description: remembered ? i18n._(msg`Remembered for this show`) : undefined,
    options: [...(automatic !== undefined ? [{ id: automaticTrack, label: automaticLabel }] : []), ...choices],
    plays,
  };
}

type Props = Choices & {
  /** A track's ID, `offId`, or `automaticTrack`. */
  selected: string;
  onChange: (id: string) => void;
  /** A button in a row of them, saying what plays, rather than a labelled dropdown. */
  chip?: boolean;
};

/**
 * The detail page's audio or subtitle picker, as a labelled dropdown. The
 * player lists the same choices in its menu.
 */
export function TrackPicker({ selected, onChange, chip = false, ...choices }: Props) {
  const picker = trackChoices(choices);
  if (!picker) return null;
  return (
    <Select
      variant={chip ? "chip" : "inline"}
      value={chip && selected === automaticTrack ? picker.plays : undefined}
      part={`${choices.kind}-picker`}
      label={picker.label}
      options={picker.options}
      selected={selected}
      onChange={onChange}
      description={picker.description}
    />
  );
}
