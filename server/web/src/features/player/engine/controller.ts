import { retryPlayWithTranscoding, sendPlayHeartbeat, startPlay, stopPlay, subtitlesOff } from "@/api/playback";
import { isProblem } from "@/api/problem";
import type { PlayCreate, PlayHeartbeat, PlayStarted, PlayTrack, QualityRequest, WorkUserState } from "@/api/schemas";
import { isTv } from "@/tv/flag";
import { lastBandwidth, measureBandwidth, withBandwidth } from "./bandwidth";
import { capabilityReport } from "./capabilities";
import { attachEngine } from "./engine";
import type { Engine, EngineFailure } from "./engineTypes";
import { playTrack } from "./playTrack";
import type { PlayerAction, PlayerFailure } from "./reducer";

// PlayerController runs the play behind the player. It starts plays and
// attaches their media. It sends a heartbeat every 10 seconds and on pause,
// seek and end. When media fails, it retries as a transcode through the
// fallback request, up to maxFallbacks times. A play in picture-in-picture asks for no external
// subtitles, since nothing drawn over the video shows there, and entering or
// leaving it starts a new play when the subtitle needs one to show. It stops
// the play when the player goes away. It plays, pauses and follows the play
// through the engine, and keeps the media element only to attach engines to
// and for picture-in-picture, which is the element's own. It is plain
// TypeScript holding mutable instances, and the React side only sees the
// reducer's actions.

const heartbeatMs = 10_000;
/** How many times a play falls back: direct play to a transcode on an accelerator, then to one on the CPU. */
const maxFallbacks = 2;

/** What to play: the route's choices, or the player's own on a switch. */
type PlayRequest = {
  workId: string;
  /** The version to play. Absent or empty lets the server pick, as absent tracks do. */
  versionId?: string;
  audioTrackId?: string;
  /** A subtitle track's ID, or `off`. */
  subtitleTrackId?: string;
  /** The quality on the server's local networks. */
  localQuality?: QualityRequest;
  /** The quality anywhere else, when it differs. The server picks between the two. */
  remoteQuality?: QualityRequest;
  /** Where to start on the version's timeline. Absent means the resume position. */
  positionMs?: number;
  /** Whether to boost dialogue, from this browser's setting or the switch in the player. */
  dialogueBoost?: boolean;
};

function failureOf(error: unknown): PlayerFailure {
  if (!isProblem(error)) return { kind: "problem", code: "network" };
  return {
    kind: "problem",
    code: error.code,
    reason: error.reason,
    mismatch: error.mismatch,
    plays: error.plays,
  };
}

const isGone = (error: unknown) => isProblem(error) && error.status === 404;

export class PlayerController {
  readonly #media: HTMLMediaElement;
  readonly #dispatch: (action: PlayerAction) => void;
  readonly #onEnded: () => void;
  readonly #removeListeners: () => void;
  #request: PlayRequest | undefined;
  #play: PlayStarted | undefined;
  #engine: Engine | undefined;
  /** Bumped by every start, fallback and teardown, so late answers to earlier ones are dropped. */
  #generation = 0;
  #choice: number | undefined;
  #timer: ReturnType<typeof setInterval> | undefined;
  #bandwidthAbort: AbortController | undefined;
  #ready = false;
  #pendingSeekMs: number | undefined;
  #seekStartedAt: number | undefined;
  #waiting = false;
  #lastPositionMs = 0;
  /** The fallbacks since the play started. A failure after the last one shows the error. */
  #fallbacks = 0;
  #reconnecting = false;
  /** Whether a failure is retried as a transcode. Books aren't, because they play directly or not at all. */
  readonly #canFallBack: boolean;
  /** Heartbeats report only in-place changes, never the server's defaults. */
  #subtitleOverride: string | undefined;
  #audioOverride: string | undefined;
  /** Whether the play was started in picture-in-picture, and so has no external subtitles. */
  #playInPictureInPicture = false;
  /** Whether the play starting should stay paused when ready, as one paused before a suspend does. */
  #startPaused = false;
  /** Whether suspend() stopped the play, and whether it was paused then. */
  #suspended: { paused: boolean; id: string } | undefined;

  constructor(
    media: HTMLMediaElement,
    dispatch: (action: PlayerAction) => void,
    onEnded: () => void,
    { fallBack = true }: { fallBack?: boolean } = {},
  ) {
    this.#canFallBack = fallBack;
    this.#media = media;
    this.#dispatch = dispatch;
    this.#onEnded = onEnded;
    const pictureInPicture = () => this.#followPictureInPicture();
    for (const type of ["enterpictureinpicture", "leavepictureinpicture"]) {
      media.addEventListener(type, pictureInPicture);
    }
    // Leaving the page stops the play with a request that outlives the page.
    // A page restored from the back/forward cache starts again where it was.
    const onPageHide = () => this.#stopOnExit();
    const onPageShow = (e: PageTransitionEvent) => {
      if (e.persisted) this.#restore();
    };
    // A TV hides the page without leaving it for standby, its Home key or
    // another input, and may freeze it there for good. Stopping then saves
    // the position before the play expires unheard, which would show it
    // ended elsewhere on return. A browser tab keeps playing hidden, so
    // only the TV build stops.
    const onVisibility = () => {
      if (document.visibilityState === "hidden") this.#suspend();
      else this.#resumeFromSuspend();
    };
    window.addEventListener("pagehide", onPageHide);
    window.addEventListener("pageshow", onPageShow);
    if (isTv) document.addEventListener("visibilitychange", onVisibility);
    this.#removeListeners = () => {
      for (const type of ["enterpictureinpicture", "leavepictureinpicture"]) {
        media.removeEventListener(type, pictureInPicture);
      }
      window.removeEventListener("pagehide", onPageHide);
      window.removeEventListener("pageshow", onPageShow);
      if (isTv) document.removeEventListener("visibilitychange", onVisibility);
    };
  }

  /** The position on the version's timeline. */
  positionMs(): number {
    if (this.#engine) this.#lastPositionMs = this.#engine.positionMs();
    return this.#lastPositionMs;
  }

  /** The play the player has, once one started. */
  get started(): PlayStarted | undefined {
    return this.#play;
  }

  /** Starts a play, ending the current one first. A play started paused loads and waits. */
  async play(
    request: PlayRequest,
    {
      paused = false,
      saveForSeries,
      continuationOf,
    }: { continuationOf?: string; paused?: boolean; saveForSeries?: string[] } = {},
  ): Promise<void> {
    this.#suspended = undefined;
    const generation = this.#end();
    this.#choice = undefined;
    this.#request = request;
    this.#startPaused = paused;
    this.#fallbacks = 0;
    this.#reconnecting = false;
    const pictureInPicture = this.#inPictureInPicture();
    if (request.positionMs !== undefined) this.#lastPositionMs = request.positionMs;
    this.#dispatch({ type: "start" });
    try {
      const auto = request.localQuality?.mode === "auto" || request.remoteQuality?.mode === "auto";
      let bandwidthBps: number | undefined;
      if (auto) {
        bandwidthBps = lastBandwidth();
        if (bandwidthBps === undefined) {
          const abort = new AbortController();
          this.#bandwidthAbort = abort;
          bandwidthBps = await measureBandwidth(abort.signal);
          if (this.#bandwidthAbort === abort) this.#bandwidthAbort = undefined;
          if (generation !== this.#generation) return;
        }
      }
      const localQuality = withBandwidth(request.localQuality, bandwidthBps);
      const remoteQuality = withBandwidth(request.remoteQuality, bandwidthBps);
      const body: PlayCreate = {
        workId: request.workId,
        saveForSeries,
        capabilities: capabilityReport({ pictureInPicture }),
        settings: { localQuality, remoteQuality },
        // An empty version is the server's pick, as is one left out.
        versionId: request.versionId || undefined,
        audioTrackId: request.audioTrackId,
        subtitleTrackId: request.subtitleTrackId,
        positionMs: request.positionMs === undefined ? undefined : Math.round(request.positionMs),
        dialogueBoost: request.dialogueBoost,
      };
      const play = await (continuationOf ? startPlay(body, continuationOf) : startPlay(body));
      if (generation !== this.#generation) {
        // Superseded while starting, as StrictMode's double effects do in development.
        stopPlay(play.id, play.startMs).catch(() => {});
        return;
      }
      this.#playInPictureInPicture = pictureInPicture;
      await this.#load(play, generation);
    } catch (error) {
      if (generation !== this.#generation) return;
      this.#end();
      this.#dispatch({ type: "fail", failure: failureOf(error) });
    }
  }

  /** Plays the current request again from the current position, with changes such as another audio track. */
  #restart(changes: Partial<PlayRequest>, saveForSeries: string[] = []): Promise<void> {
    if (!this.#request) return Promise.resolve();
    return this.play(
      { ...this.#request, ...changes, positionMs: changes.positionMs ?? this.positionMs() },
      { saveForSeries, continuationOf: this.#play?.id },
    );
  }

  /** The quality pick follows this video at home and away. Keep the subtitle the viewer sees. */
  chooseQuality(quality: QualityRequest): Promise<void> {
    // During a restart the pending request already carries the selection.
    const subtitleTrackId = this.#play
      ? (this.#subtitleShowing()?.trackId ?? subtitlesOff)
      : this.#request?.subtitleTrackId;
    return this.#restart({ localQuality: quality, remoteQuality: quality, subtitleTrackId });
  }

  /** Tracks belong to one version. Let the server pick them again. */
  chooseVersion(versionId: string): Promise<void> {
    return this.#restart({ versionId, audioTrackId: undefined, subtitleTrackId: undefined });
  }

  /** Plays on from the current position with the dialogue boost on or off. The server applies the boost only to a new play. */
  boostDialogue(on: boolean): Promise<void> {
    return this.#onThisVersion({ dialogueBoost: on });
  }

  /** Plays the current request again from the current position, with changes, on the play's version. */
  #onThisVersion(changes: Partial<PlayRequest>, saveForSeries: string[] = []): Promise<void> {
    const versionId = this.#play?.versionId ?? this.#request?.versionId;
    return this.#restart({ ...changes, versionId }, saveForSeries);
  }

  /**
   * Switches to a subtitle track (`trackId` or `subtitlesOff`). Tracks the
   * current play can deliver in place switch without a new play and are
   * reported on heartbeats; anything else (including burned-in subtitles)
   * starts a new play at the current position.
   */
  chooseSubtitle(trackId: string): Promise<void> {
    const play = this.#play;
    if (!play) return Promise.resolve();
    const current = this.#subtitleShowing()?.trackId ?? subtitlesOff;
    if (trackId === current) return Promise.resolve();
    const delivery = playTrack(play, "subtitle", trackId)?.delivery;
    this.#dispatch({ type: "subtitleTrack", trackId });
    if (delivery === "external" || delivery === "stream" || delivery === "file" || delivery === "none") {
      this.#subtitleOverride = trackId;
      if (this.#request) this.#request = { ...this.#request, subtitleTrackId: trackId };
      this.#engine?.showSubtitle(delivery === "stream" || delivery === "file" ? trackId : undefined);
      this.#beat(undefined, { saveForSeries: ["subtitle"] });
      this.#followPictureInPicture();
      return Promise.resolve();
    }
    return this.#onThisVersion({ subtitleTrackId: trackId }, ["subtitle"]);
  }

  /**
   * Switches to an audio track. A track whose delivery is `file` switches in
   * place and is reported on heartbeats; anything else starts a new play at
   * the current position.
   */
  chooseAudio(trackId: string): Promise<void> {
    const play = this.#play;
    if (!play) return Promise.resolve();
    const current = playTrack(play, "audio", this.#audioOverride)?.trackId;
    if (trackId === current) return Promise.resolve();
    const delivery = playTrack(play, "audio", trackId)?.delivery;
    this.#dispatch({ type: "audioTrack", trackId });
    if (delivery === "file") {
      this.#audioOverride = trackId;
      if (this.#request) this.#request = { ...this.#request, audioTrackId: trackId };
      this.#engine?.selectAudio?.(trackId);
      this.#beat(undefined, { saveForSeries: ["audio"] });
      return Promise.resolve();
    }
    return this.#onThisVersion(
      {
        audioTrackId: trackId,
        subtitleTrackId: this.#subtitleShowing()?.trackId ?? subtitlesOff,
      },
      ["audio"],
    );
  }

  /** Tries the last request again after a failure, from where it stopped. */
  retry(): Promise<void> {
    return this.#restart({});
  }

  seek(positionMs: number): void {
    const engine = this.#engine;
    const duration = this.#play?.durationMs;
    if (duration === undefined) return;
    if (!engine || !this.#ready) {
      this.#pendingSeekMs = positionMs;
      return;
    }
    const target = Math.min(Math.max(0, positionMs), duration);
    this.#seekStartedAt = performance.now();
    this.#dispatch({ type: "seek", positionMs: target });
    engine.seek(target);
  }

  skip(deltaMs: number): void {
    this.seek(this.positionMs() + deltaMs);
  }

  togglePlay(): void {
    if (this.#engine?.paused() ?? true) this.resume();
    else this.pause();
  }

  resume(): void {
    this.#startPaused = false;
    const engine = this.#engine;
    if (!engine || !this.#ready) return;
    if (engine.ended()) this.seek(0);
    engine.play().catch(() => {
      if (engine === this.#engine) this.#dispatch({ type: "pause" });
    });
  }

  pause(): void {
    if (!this.#engine || !this.#ready) this.#startPaused = true;
    this.#engine?.pause();
  }

  /**
   * Handles a play that the live events say ended elsewhere. If it is this
   * play (an admin or another client stopped it, or it expired), the player
   * stops without a stop request and shows why. A play this controller ended
   * itself, such as the one a switch replaces, is no longer current and is
   * ignored.
   */
  playEnded(playId: string, message?: string): void {
    if (this.#play?.id !== playId) return;
    this.#generation++;
    this.#release();
    this.#play = undefined;
    this.#dispatch({ type: "fail", failure: { kind: "ended", message } });
  }

  /** Stops the play as the page goes away, with a request that outlives the page. */
  #stopOnExit(): void {
    const play = this.#play;
    if (!play) return;
    stopPlay(play.id, this.positionMs(), { keepalive: true }).catch(() => {});
    this.#play = undefined;
    this.#generation++;
    this.#release();
  }

  /** Starts again where it was when the page comes back from the back/forward cache after #stopOnExit. */
  #restore(): void {
    if (this.#request && !this.#play) void this.retry();
  }

  /**
   * Stops the play as the app leaves the screen without leaving the page,
   * as a TV's standby, Home key or input switch does. A suspended app sends
   * no heartbeats, so the play would expire on the server after two
   * minutes and the player would show it ended elsewhere. Stopping it here
   * saves the position, as the stop carries it, and #resumeFromSuspend
   * starts again from there.
   */
  #suspend(): void {
    if (!this.#play) return;
    this.#suspended = { id: this.#play.id, paused: this.#engine?.paused() ?? true };
    this.#engine?.pause();
    this.#stopOnExit();
  }

  /** Starts again where #suspend stopped, paused if it was paused, as a play resumes. */
  #resumeFromSuspend(): void {
    const suspended = this.#suspended;
    this.#suspended = undefined;
    if (!suspended || !this.#request || this.#play) return;
    void this.play(
      { ...this.#request, positionMs: this.positionMs() },
      { paused: suspended.paused, continuationOf: suspended.id, saveForSeries: [] },
    );
  }

  /** Stops the play and releases everything. */
  dispose(): void {
    this.#end();
    this.#removeListeners();
  }

  /** Ends the current play, if any, and returns the next generation. */
  #end(): number {
    const play = this.#play;
    // A stop is never awaited. If it fails, the play expires on the server.
    if (play) stopPlay(play.id, this.positionMs()).catch(() => {});
    this.#play = undefined;
    this.#release();
    return ++this.#generation;
  }

  /**
   * Ends the play after its last failure, with a stop that says what
   * failed, so the server logs the failure that ended playback and not just
   * a stop. The engine is already released, so the position is the one
   * taken as the failure happened.
   */
  #endFailed(failure: EngineFailure, positionMs: number, code: string): void {
    const play = this.#play;
    if (play) {
      stopPlay(play.id, positionMs, { failure: { code: failure.code, detail: failure.detail.slice(0, 1000) } }).catch(
        () => {},
      );
    }
    this.#play = undefined;
    ++this.#generation;
    this.#dispatch({ type: "fail", failure: { kind: "problem", code }, detail: failure.detail });
  }

  /** Releases the engine and the heartbeat timer, keeping the play. */
  #release(): void {
    this.#bandwidthAbort?.abort();
    this.#bandwidthAbort = undefined;
    this.positionMs();
    clearInterval(this.#timer);
    this.#timer = undefined;
    const engine = this.#engine;
    this.#engine = undefined;
    this.#ready = false;
    if (engine) {
      engine.destroy();
      // Nothing plays once the engine is gone, and it reports nothing more.
      this.#dispatch({ type: "pause" });
    }
    this.#pendingSeekMs = undefined;
    this.#seekStartedAt = undefined;
    this.#waiting = false;
  }

  async #load(play: PlayStarted, generation: number): Promise<void> {
    if (play.id !== this.#play?.id) {
      this.#subtitleOverride = undefined;
      this.#audioOverride = undefined;
    }
    this.#ready = false;
    this.#play = play;
    this.#lastPositionMs = play.startMs;
    this.#dispatch({ type: "started", play });
    if (this.#audioOverride) this.#dispatch({ type: "audioTrack", trackId: this.#audioOverride });
    if (this.#subtitleOverride) this.#dispatch({ type: "subtitleTrack", trackId: this.#subtitleOverride });
    const current = () => generation === this.#generation;
    // The engine can signal readiness before attachEngine returns or afterwards.
    const startWhenReady = () => {
      if (!this.#engine || !this.#ready) return;
      this.#dispatch({ type: "ready" });
      if (this.#pendingSeekMs !== undefined) {
        this.seek(this.#pendingSeekMs);
        this.#pendingSeekMs = undefined;
      }
      if (this.#startPaused) {
        this.#startPaused = false;
        this.#dispatch({ type: "pause" });
      } else {
        this.resume();
      }
    };
    let wasPaused = false;
    const engine = await attachEngine(this.#media, play, {
      onReady: () => {
        if (!current()) return;
        this.#reconnecting = false;
        this.#ready = true;
        startWhenReady();
      },
      onPlay: () => {
        if (!current()) return;
        this.#dispatch({ type: "play" });
        if (wasPaused) this.#beat("playing");
        wasPaused = false;
      },
      onPause: () => {
        if (!current()) return;
        wasPaused = true;
        this.#dispatch({ type: "pause" });
        this.#beat("paused");
      },
      onWaiting: () => {
        if (!current()) return;
        this.#waiting = true;
        this.#dispatch({ type: "waiting" });
      },
      onPlaying: () => {
        if (!current()) return;
        this.#waiting = false;
        this.#dispatch({ type: "playing" });
      },
      onSeeked: () => {
        if (!current() || this.#seekStartedAt === undefined) return;
        const seekToFirstFrameMs = Math.round(performance.now() - this.#seekStartedAt);
        this.#seekStartedAt = undefined;
        this.#dispatch({ type: "seeked" });
        this.#beat(undefined, { seekToFirstFrameMs });
      },
      onTime: () => {
        if (current() && this.#engine) this.#dispatch({ type: "time", positionMs: this.positionMs() });
      },
      onEnded: () => {
        if (!current()) return;
        this.#dispatch({ type: "ended" });
        this.#beat("ended");
        this.#onEnded();
      },
      onFailure: (failure) => {
        if (current()) void this.#recover(failure);
      },
    });
    if (!current()) {
      engine?.destroy();
      return;
    }
    this.#engine = engine;
    startWhenReady();
    if (this.#audioOverride) engine?.selectAudio?.(this.#audioOverride);
    const subtitle = this.#subtitleShowing();
    engine?.showSubtitle(
      subtitle?.delivery === "stream" || subtitle?.delivery === "file" ? subtitle.trackId : undefined,
    );
    this.#timer = setInterval(() => this.#beat(), heartbeatMs);
    // Picture-in-picture may have started or ended while the play was on its way.
    this.#followPictureInPicture();
  }

  #inPictureInPicture(): boolean {
    return document.pictureInPictureElement === this.#media;
  }

  /** The subtitle choice showing: the one shown since the play started, or the play's own. */
  #subtitleShowing(): PlayTrack | undefined {
    return playTrack(this.#play, "subtitle", this.#subtitleOverride);
  }

  /** Starts a new play at the position when picture-in-picture started or ended and the subtitle needs one to show. */
  #followPictureInPicture(): void {
    if (!this.#engine) return;
    const needed = pictureInPictureNeedsNewPlay(
      this.#inPictureInPicture(),
      this.#playInPictureInPicture,
      this.#subtitleShowing(),
    );
    if (needed) void this.#onThisVersion({ subtitleTrackId: this.#subtitleShowing()?.trackId });
  }

  /** Reconnect to the same play for a lost connection. Only media failures need a new delivery. */
  async #recover(failure: EngineFailure): Promise<void> {
    const play = this.#play;
    if (!play) return;
    const positionMs = Math.round(this.positionMs());
    const paused = this.#startPaused || (this.#ready && !!this.#engine?.paused());
    const generation = ++this.#generation;
    this.#release();
    this.#startPaused = paused;
    try {
      if (failure.code === "networkError") {
        this.#dispatch({ type: "waiting" });
        await this.#report(play.id, { positionMs, state: paused ? "paused" : "buffering" });
        if (generation !== this.#generation) return;
        if (this.#reconnecting || failure.networkRetriesExhausted) {
          return this.#endFailed(failure, positionMs, "network");
        }
        this.#reconnecting = true;
        return await this.#load({ ...play, startMs: positionMs }, generation);
      }
      if (!this.#canFallBack || this.#fallbacks >= maxFallbacks) {
        return this.#endFailed(failure, positionMs, this.#canFallBack ? "noFallback" : "notPlayable");
      }
      this.#fallbacks++;
      this.#dispatch({ type: "fallback", detail: failure.detail });
      const next = await retryPlayWithTranscoding(play.id, {
        positionMs,
        code: failure.code,
        detail: failure.detail.slice(0, 1000),
      });
      if (generation !== this.#generation) {
        stopPlay(next.id, next.startMs).catch(() => {});
        return;
      }
      await this.#load(next, generation);
    } catch (error) {
      if (generation !== this.#generation) return;
      if (isGone(error)) {
        // The server restarted and forgot the play, so start a new one.
        this.#restartExpired(play, positionMs, this.#startPaused);
        return;
      }
      this.#end();
      this.#dispatch({ type: "fail", failure: failureOf(error) });
    }
  }

  #restartExpired(play: PlayStarted, positionMs: number, paused: boolean): void {
    this.#play = undefined;
    if (this.#request) {
      void this.play(
        { ...this.#request, versionId: play.versionId, positionMs },
        { paused, continuationOf: play.id, saveForSeries: [] },
      );
    }
  }

  resolveProgress(progress: WorkUserState, jump: boolean): void {
    this.#choice = progress.progressRevision;
    this.#dispatch({ type: "progressConflict" });
    if (jump) this.seek(progress.positionMs ?? 0);
    else this.#beat();
  }

  async #report(id: string, body: PlayHeartbeat): Promise<void> {
    const revision = this.#choice;
    const generation = this.#generation;
    try {
      if (revision === undefined) await sendPlayHeartbeat(id, body);
      else await sendPlayHeartbeat(id, body, revision);
      if (generation === this.#generation && this.#choice === revision) this.#choice = undefined;
    } catch (error) {
      if (!isProblem(error) || !error.progress) throw error;
      if (generation !== this.#generation || revision !== this.#choice) return;
      this.#choice = undefined;
      const progress = error.progress;
      const position = progress.positionMs ?? 0;
      if ((progress.played && position === 0) || Math.abs(position - body.positionMs) > 60_000) {
        this.#dispatch({ type: "progressConflict", progress });
      } else if (body.state === "playing") this.#choice = progress.progressRevision;
    }
  }

  #beat(state?: PlayHeartbeat["state"], extra: Partial<PlayHeartbeat> = {}): void {
    const play = this.#play;
    if (!play || !this.#engine) return;
    const bandwidthBps = this.#engine.bandwidthBps();
    const body: PlayHeartbeat = {
      positionMs: Math.round(this.positionMs()),
      state: state ?? (this.#engine.paused() ? "paused" : this.#waiting ? "buffering" : "playing"),
      bandwidthBps,
      subtitleTrackId: this.#subtitleOverride,
      audioTrackId: this.#audioOverride,
      ...extra,
    };
    const generation = this.#generation;
    this.#report(play.id, body).catch((error: unknown) => {
      // An unknown play means the server restarted, so start again at the saved position.
      if (isGone(error) && generation === this.#generation) {
        this.#restartExpired(play, body.positionMs, body.state === "paused");
      }
    });
  }
}

/**
 * Whether the play needs replacing, at the same position, for its subtitle
 * to show as picture-in-picture starts or ends. Nothing drawn over the
 * video shows in picture-in-picture, so a play started there asks for no
 * external subtitles. Entering it replaces a play whose subtitle showing is
 * delivered external. Leaving it replaces a play started there whose subtitle is
 * burned in, which an external file could show again. Any other subtitle shows the
 * same either way.
 */
export function pictureInPictureNeedsNewPlay(
  inPictureInPicture: boolean,
  playInPictureInPicture: boolean,
  subtitle: Pick<PlayTrack, "delivery"> | undefined,
): boolean {
  if (inPictureInPicture === playInPictureInPicture) return false;
  return subtitle?.delivery === (inPictureInPicture ? "external" : "burn");
}
