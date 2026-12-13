import type { PlayStarted, PlayTrack } from "@/api/schemas";

/** An explicit choice (including Off) takes precedence over the server's selection. */
export function playTrack(
  play: PlayStarted | undefined,
  type: "audio" | "subtitle",
  trackId?: string,
): PlayTrack | undefined {
  return play?.tracks.find(
    (track) => track.type === type && (trackId === undefined ? track.selected : track.trackId === trackId),
  );
}
