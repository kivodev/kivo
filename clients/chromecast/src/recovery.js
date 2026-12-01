// Heartbeats, server reachability tracking, and fallback recovery when
// playback fails on the TV.

import { ApiError, NetworkError } from './api.js';
import { failureCode } from './media.js';

const HEARTBEAT_MS = 10000;
/** How long the server may go unanswered before the TV says it can't be reached. */
const UNREACHABLE_MS = 30000;
/** How many times a play falls back: direct play to a transcode on an accelerator, then to one on the CPU. */
const MAX_FALLBACKS = 2;

/**
 * Keeps the current play alive with periodic heartbeats, tracks whether the
 * server is reachable, and falls back to server transcodes when the Cast
 * media player reports a playback error.
 *
 * `host` is the narrow collaborator surface provided by Receiver:
 * `{ now, logError, snapshot, onUnreachable, onReachable, onFallback, restart, fail, failWith }`.
 */
export class PlayRecovery {
  constructor(host) {
    this.host = host;
    this.fallbacks = 0; // since the work's play started
    this.lastContact = 0;
    this.restartWhenReachable = false;
    this.failing = undefined; // the play whose media error is being handled
    this.heartbeat = undefined;
  }

  startHeartbeat() {
    this.stopHeartbeat();
    this.heartbeat = setInterval(() => this.beat(), HEARTBEAT_MS);
  }

  stopHeartbeat() {
    clearInterval(this.heartbeat);
    this.heartbeat = undefined;
  }

  resetFallbacks() {
    this.fallbacks = 0;
  }

  clearReachability() {
    this.restartWhenReachable = false;
  }

  /** Reports the position and keeps the play alive. */
  async beat(state) {
    const { play, server, positionMs, playerState, subtitleTrackId } = this.host.snapshot();
    if (!play || !server) return;
    const body = { positionMs, state: state || heartbeatState(playerState) };
    if (subtitleTrackId) body.subtitleTrackId = subtitleTrackId;
    try {
      await server.heartbeat(play.id, body);
      if (this.host.snapshot().play !== play) return;
      this.contacted();
    } catch (e) {
      if (this.host.snapshot().play !== play) return;
      this.onPlayProblem(e);
    }
  }

  /** A heartbeat's or a request's failure while playing. */
  onPlayProblem(e) {
    if (e instanceof ApiError && e.status === 401) return this.host.fail('signedOut');
    if (e instanceof ApiError && e.code === 'playEnded') return this.host.fail('playEnded', e.problemMessage);
    if (e instanceof ApiError && e.status === 404) return this.host.restart();
    if (e instanceof NetworkError) return this.checkReachable();
    this.host.logError('request failed', { status: e.status, code: e.code });
  }

  /** The server answered: an error saying it couldn't be reached clears. */
  contacted() {
    this.lastContact = this.host.now();
    if (!this.host.snapshot().unreachable) return;
    const restart = this.restartWhenReachable;
    this.restartWhenReachable = false;
    this.host.onReachable(restart);
  }

  /** After 30 seconds without an answer, the TV says the server can't be reached. */
  checkReachable() {
    if (this.host.snapshot().unreachable || this.host.now() - this.lastContact < UNREACHABLE_MS) return;
    this.host.onUnreachable();
  }

  /**
   * The player failed. With the server reachable, the play falls back to a
   * transcode at the position, first on an accelerator and then on the CPU,
   * until the server has nothing left to try or it has fallen back
   * MAX_FALLBACKS times; after that, it can't play here.
   */
  async onMediaError(e) {
    const { play, switching } = this.host.snapshot();
    // The framework reports one failure more than once, and the first
    // report claims it before anything is awaited: a second one handled
    // alongside would end the cast while the first falls back.
    if (!play || switching || this.failing === play) return;
    this.failing = play;
    try {
      await this.recover(play, e);
    } finally {
      if (this.failing === play) this.failing = undefined;
    }
  }

  async recover(play, e) {
    const { server } = this.host.snapshot();
    if (!server) return;
    this.host.logError('media error', { detailedErrorCode: e.detailedErrorCode, reason: e.reason });
    try {
      await server.request('GET', 'server', undefined, { timeoutMs: 4000 });
      if (this.host.snapshot().play !== play) return;
      this.contacted();
    } catch {
      if (this.host.snapshot().play !== play) return;
      this.restartWhenReachable = true;
      this.lastContact = Math.min(this.lastContact, this.host.now() - UNREACHABLE_MS);
      this.checkReachable();
      return;
    }
    if (this.fallbacks >= MAX_FALLBACKS) return this.host.fail('playbackFailed');
    this.fallbacks++;
    try {
      const { positionMs } = this.host.snapshot();
      const started = await server.fallback(play.id, {
        positionMs, code: failureCode(e.detailedErrorCode, e.error), detail: String(e.detailedErrorCode || ''),
      });
      if (this.host.snapshot().play !== play) {
        server.stop(started.id, { positionMs: started.startMs || 0 }).catch(() => {});
        return;
      }
      await this.host.onFallback(started);
    } catch (err) {
      if (this.host.snapshot().play !== play) return;
      this.host.failWith(err);
    }
  }
}

function heartbeatState(playerState) {
  switch (playerState) {
    case 'PAUSED': return 'paused';
    case 'BUFFERING': return 'buffering';
    default: return 'playing';
  }
}
