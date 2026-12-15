import { i18n } from "@lingui/core";
import { msg } from "@lingui/core/macro";
import type { Track } from "@/api/schemas";
import { type Option, Select } from "./Select";
import { trackOptions } from "./trackLabels";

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
   * The effective track, or `offId`. Only name it on Automatic when no series choice is saved.
   */
  effective?: string;
  /** Says a choice is kept for the rest of the show. */
  remembered?: boolean;
  /** Options after the tracks, such as Search subtitles. */
  extra?: readonly Option[];
};

/** An audio or subtitle picker's heading, note and options. */
export type TrackChoices = {
  label: string;
  /** "Remembered for this show", on an episode whose choices are kept. */
  description: string | undefined;
  options: Option[];
  /** The effective track name, such as "English 5.1" or "Off". */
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
  effective,
  remembered,
  extra = [],
}: Choices): TrackChoices | undefined {
  const choices: Option[] = [
    ...(offId !== undefined ? [{ id: offId, label: i18n._(msg`Off`) }] : []),
    ...trackOptions(tracks),
    ...extra,
  ];
  if (choices.length < 2 && !remembered) return undefined;
  const plays =
    effective === undefined
      ? undefined
      : effective === offId
        ? i18n._(msg`Off`)
        : tracks.find((t) => t.id === effective)?.name;
  const automaticLabel = !remembered && plays ? i18n._(msg`Automatic (${plays})`) : i18n._(msg`Automatic`);
  return {
    label: kind === "audio" ? i18n._(msg`Audio`) : i18n._(msg`Subtitles`),
    description: remembered ? i18n._(msg`Remembered for this show`) : undefined,
    options: [
      ...(effective !== undefined || remembered ? [{ id: automaticTrack, label: automaticLabel }] : []),
      ...choices,
    ],
    plays,
  };
}

type Props = Choices & {
  /** A local pick, if any. The server resolves the rest. */
  selected?: string;
  onChange: (id: string) => void;
  /** A button in a row of them, saying what plays, rather than a labelled dropdown. */
  chip?: boolean;
};

/**
 * The detail page's audio or subtitle picker, as a labelled dropdown. The
 * player lists the same choices in its menu.
 */
export function TrackPicker({ selected: local, onChange, chip = false, ...choices }: Props) {
  const picker = trackChoices(choices);
  if (!picker) return null;
  const selected = local ?? (choices.remembered ? choices.effective : undefined) ?? automaticTrack;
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
