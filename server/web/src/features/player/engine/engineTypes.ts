// The types every playback engine shares, apart from engine.ts so avplay.ts uses them without an import cycle.

export type EngineKind = "file" | "avplay" | "hlsjs" | "native";

/** What failed, in the fallback request's codes. */
export type FailureCode = "mediaDecodeError" | "mediaSourceError" | "networkError" | "unsupported";
export type EngineFailure = {
  code: FailureCode;
  detail: string;
  /** The engine has already handled network retries for this load. */
  networkRetriesExhausted?: true;
};

export type EngineEvents = {
  /** Loaded at the play's start position, so playback can begin. */
  onReady: () => void;
  /** The last part played to its end. */
  onEnded: () => void;
  /** Media failed, and the engine can't be used again. Called at most once. */
  onFailure: (failure: EngineFailure) => void;
  /** Playback was started, by the controller or by the browser itself, as its media keys do. */
  onPlay: () => void;
  /** Playback was paused, likewise. Not called for the pause at the end of a part or of the last. */
  onPause: () => void;
  /** Playback stalled waiting for data. */
  onWaiting: () => void;
  /** Frames are moving, at the start, after a stall or after a seek. */
  onPlaying: () => void;
  /** A seek landed. */
  onSeeked: () => void;
  /** The position moved on, a few times a second while it plays. */
  onTime: () => void;
};

export type Engine = {
  kind: EngineKind;
  positionMs: () => number;
  seek: (positionMs: number) => void;
  paused: () => boolean;
  /** Whether the last part played to its end, until a seek. */
  ended: () => boolean;
  /** Starts playback. It rejects where it can't start, as when a browser refuses to play unasked. */
  play: () => Promise<void>;
  pause: () => void;
  /** The measured download rate, where the engine measures one. */
  bandwidthBps: () => number | undefined;
  /**
   * Shows the play's subtitle track with this ID from the media itself, a
   * rendition of the stream or a text track of the file, and hides the
   * rest. Undefined hides them all.
   */
  showSubtitle: (trackId: string | undefined) => void;
  /** Plays the file's audio track with this ID, where the element switches audio tracks. A stream has none. */
  selectAudio?: (trackId: string) => void;
  /** Releases the decoder. A leaked decoder breaks the next play on a TV. */
  destroy: () => void;
};

/**
 * Whether a text track comes with the media: a subtitle rendition of the
 * HLS stream, or a subtitle track of the file. Safari gives a rendition
 * for the hard of hearing the kind `captions`, and a forced one `forced`.
 * The player's own text tracks have IDs that start with "subtitle-".
 */
export const isMediaTrack = (track: TextTrack) =>
  ["subtitles", "captions", "forced"].includes(track.kind) && !track.id.startsWith("subtitle-");
