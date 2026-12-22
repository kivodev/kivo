import { i18n } from "@lingui/core";
import { msg } from "@lingui/core/macro";
import type { Track } from "@/api/schemas";
import type { Option } from "./Select";
import { trackOptions } from "./trackLabels";

type Choices = {
  kind: "audio" | "subtitle";
  /** The tracks of this kind to choose from. */
  tracks: readonly Track[];
  /** The ID of an Off option, listed before the tracks. Subtitles have one. */
  offId?: string;
  /** Options after the tracks, such as Search subtitles. */
  extra?: readonly Option[];
};

/** An audio or subtitle list's heading and options. */
export type TrackChoices = { label: string; options: Option[] };

/**
 * What the player's Audio & Subtitles menu lists for one kind: the tracks
 * by their short names, with Off for subtitles. It is undefined when
 * there's no choice, which is with fewer than two tracks or with Off alone.
 */
export function trackChoices({ kind, tracks, offId, extra = [] }: Choices): TrackChoices | undefined {
  const options: Option[] = [
    ...(offId !== undefined ? [{ id: offId, label: i18n._(msg`Off`) }] : []),
    ...trackOptions(tracks),
    ...extra,
  ];
  if (options.length < 2) return undefined;
  return { label: kind === "audio" ? i18n._(msg`Audio`) : i18n._(msg`Subtitles`), options };
}
