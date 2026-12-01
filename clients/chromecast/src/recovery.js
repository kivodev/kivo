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
 */
export class PlayRecovery {
  constructor(receiver) {
    this.receiver = receiver;
    this.fallbacks = 0; // since the work's play started
    this.lastContact = 0;
    this.unreachable = false;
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
    this.unreachable = false;
    this.restartWhenReachable = false;
  }

  /** Reports the position and keeps the play alive. */
  async beat(state) {
    const r = this.receiver;
    const play = r.started;
    if (!play || !r.server) return;
    const body = { positionMs: Math.max(0, Math.round(r.currentMs())), state: state || this.heartbeatState() };
    if (r.shownSubtitle) body.subtitleTrackId = r.shownSubtitle;
    try {
      await r.server.heartbeat(play.id, body);
      this.contacted();
    } catch (e) {
      if (r.started !== play) return;
      this.onPlayProblem(e);
    }
  }

  heartbeatState() {
    switch (this.receiver.playerState()) {
      case 'PAUSED': return 'paused';
      case 'BUFFERING': return 'buffering';
      default: return 'playing';
    }
  }

  /** A heartbeat's or a request's failure while playing. */
  onPlayProblem(e) {
    const r = this.receiver;
    if (e instanceof ApiError && e.status === 401) return r.fail('signedOut');
    if (e instanceof ApiError && e.code === 'playEnded') return r.fail('playEnded', e.problemMessage);
    if (e instanceof ApiError && e.status === 404) return r.restart();
    if (e instanceof NetworkError) return this.checkReachable();
    r.log.error('request failed', { status: e.status, code: e.code });
  }

  /** The server answered: an error saying it couldn't be reached clears. */
  contacted() {
    const r = this.receiver;
    this.lastContact = r.now();
    if (!this.unreachable) return;
    this.unreachable = false;
    r.setError(undefined);
    if (this.restartWhenReachable) {
      this.restartWhenReachable = false;
      r.restart();
      return;
    }
    if (r.playerState() === 'PAUSED') r.showPaused(false);
    else r.ui.playing();
  }

  /** After 30 seconds without an answer, the TV says the server can't be reached. */
  checkReachable() {
    const r = this.receiver;
    if (this.unreachable || r.now() - this.lastContact < UNREACHABLE_MS) return;
    this.unreachable = true;
    r.showUnreachable();
  }

  /**
   * The player failed. With the server reachable, the play falls back to a
   * transcode at the position, first on an accelerator and then on the CPU,
   * until the server has nothing left to try or it has fallen back
   * MAX_FALLBACKS times; after that, it can't play here.
   */
  async onMediaError(e) {
    const r = this.receiver;
    const play = r.started;
    // The framework reports one failure more than once, and the first
    // report claims it before anything is awaited: a second one handled
    // alongside would end the cast while the first falls back.
    if (!play || r.switching || this.failing === play) return;
    this.failing = play;
    try {
      await this.recover(play, e);
    } finally {
      if (this.failing === play) this.failing = undefined;
    }
  }

  async recover(play, e) {
    const r = this.receiver;
    r.log.error('media error', { detailedErrorCode: e.detailedErrorCode, reason: e.reason });
    try {
      await r.server.request('GET', 'server', undefined, { timeoutMs: 4000 });
      this.contacted();
    } catch {
      this.restartWhenReachable = true;
      this.lastContact = Math.min(this.lastContact, r.now() - UNREACHABLE_MS);
      this.checkReachable();
      return;
    }
    if (this.fallbacks >= MAX_FALLBACKS) return r.fail('playbackFailed');
    this.fallbacks++;
    try {
      const started = await r.server.fallback(play.id, {
        positionMs: Math.round(r.currentMs()), code: failureCode(e.detailedErrorCode, e.error), detail: String(e.detailedErrorCode || ''),
      });
      r.adopt(started, r.work);
      await r.loadStarted(started);
    } catch (err) {
      r.failWith(err);
    }
  }
}
