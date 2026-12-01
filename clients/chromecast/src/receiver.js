// The receiver: it takes a sender's LOAD, starts the play itself as the
// cast token's user with this device's own capabilities, plays it, sends
// its heartbeats, and runs track changes and up next, so the cast goes on
// when every sender has gone. Senders read its state from the media status
// and send its own messages on NAMESPACE.

import { ApiError, NetworkError, Server, ServerMismatch, chooseServer } from './api.js';
import { ArtCache } from './art.js';
import { capabilities } from './capabilities.js';
import { NAMESPACE, PROTOCOL } from './config.js';
import { clock, heading, nextLine } from './format.js';
import { identityHeaders } from './identity.js';
import { applyPlay, loadError, preparedLoadRequest, settingsOf, workOf } from './media.js';
import { PlayRecovery } from './recovery.js';
import { receiverStatus, sanitizeMedia, sanitizeMediaStatus, selected, takeToken } from './status.js';
import { matchStreamRenditions, selectedTextTrack, showSubtitleTrack } from './subtitles.js';
import * as upnext from './upnext.js';

/** Idle this long, the receiver closes. */
const IDLE_CLOSE_MS = 5 * 60000;
/** Paused this long, the play stops. */
const PAUSED_STOP_MS = 20 * 60000;
/** Resuming after a pause this long goes back a few seconds. */
const LONG_PAUSE_MS = 5 * 60000;
const RESUME_REWIND_S = 5;

/** What the TV says for an error, by the status's error code. */
const errorLines = {
  signedOut: 'Signed out. Cast again from your phone.',
  playEnded: 'Playback was stopped.',
  serverUnreachable: "Can't reach the server.",
  otherServer: "Can't reach the server.",
  serverOutdated: 'Update the server to cast to this TV.',
  receiverOutdated: 'This receiver is older than the server. Try again later.',
  streamLimit: 'Stream limit reached. Stop another stream and try again.',
  notPlayable: "This can't be played on this TV.",
  playbackFailed: "This can't be played on this TV.",
  noFallback: "This can't be played on this TV.",
  transcodeBusy: "The server can't start another transcode right now. Try again shortly.",
  notFound: "This title isn't available.",
  invalidRequest: 'Something went wrong.',
};

export class Receiver {
  /**
   * cf is the Cast receiver framework (cast.framework); ui the screens;
   * log the debug log; fetch the network; userAgent the device's.
   */
  constructor({
    cf, ui, log, fetch: fetchImpl = globalThis.fetch.bind(globalThis), now = () => Date.now(),
    userAgent = globalThis.navigator?.userAgent || '',
  }) {
    this.cf = cf;
    this.context = cf.CastReceiverContext.getInstance();
    this.player = this.context.getPlayerManager();
    this.ui = ui;
    this.log = log;
    this.fetch = fetchImpl;
    this.now = now;
    this.userAgent = userAgent;
    this.art = new ArtCache();
    this.recovery = new PlayRecovery({
      now: () => this.now(),
      logError: (msg, data) => this.log.error(msg, data),
      snapshot: () => ({
        play: this.started,
        server: this.server,
        positionMs: Math.max(0, Math.round(this.currentMs())),
        playerState: this.playerState(),
        subtitleTrackId: this.shownSubtitle,
        switching: this.switching,
        unreachable: Boolean(this.started) && this.error === 'serverUnreachable',
      }),
      onUnreachable: () => this.showUnreachable(),
      onReachable: (restart) => this.onServerReachable(restart),
      onFallback: (started) => this.applyFallback(started),
      restart: () => this.restart(),
      fail: (code, message) => this.fail(code, message),
      failWith: (err) => this.failWith(err),
    });

    this.server = undefined; // the Server, with the cast token
    this.choices = undefined; // what the play was asked for: the work, version, tracks, boost and settings
    this.started = undefined; // the play: PlayStarted
    this.work = undefined; // its work's detail
    this.next = undefined; // the next episode's detail, for the card
    this.autoplayRun = 0;
    this.upNext = upnext.hidden;
    this.shownSubtitle = undefined; // a subtitle switched to without a new play, or 'off'
    this.textTracks = new Map(); // the play's subtitles the player shows: Cast track ID → track ID
    this.positionMs = 0;
    this.durationMs = 0;
    this.error = undefined;
    this.errorMessage = '';
    this.pausedAt = 0;
    this.prepared = undefined; // a play started here, which the next LOAD plays
    this.switchingCount = 0; // nesting counter while replacing or stopping a play
    this.idleTimer = undefined;
    this.pausedTimer = undefined;
    this.generation = 0; // counts sender LOADs, so a slow idle screen doesn't cover a newer cast
    if (log.enabled) ui.onShow = (screen) => log.info('screen', { screen });
  }

  get switching() {
    return this.switchingCount > 0;
  }

  /** Clears timers and intervals held by the receiver. */
  dispose() {
    this.recovery.stopHeartbeat();
    this.clearTimer('idleTimer');
    this.clearTimer('pausedTimer');
  }

  /** Wires the framework's messages and events, then starts the receiver. */
  start(options) {
    const { MessageType } = this.cf.messages;
    const E = this.cf.events.EventType;
    this.player.setMessageInterceptor(MessageType.LOAD, (req) => this.onLoad(req));
    this.player.setMessageInterceptor(MessageType.MEDIA_STATUS, (s) => sanitizeMediaStatus(s, this.status()));
    this.player.setMessageInterceptor(MessageType.EDIT_TRACKS_INFO, (req) => this.onEditTracks(req));
    this.player.addEventListener(E.PLAYING, () => this.onPlaying());
    this.player.addEventListener(E.PAUSE, () => this.onPause());
    this.player.addEventListener(E.BUFFERING, (e) => this.onBuffering(e.isBuffering));
    this.player.addEventListener(E.SEEKED, () => this.beat());
    this.player.addEventListener(E.TIME_UPDATE, (e) => this.onTime(e.currentMediaTime));
    this.player.addEventListener(E.ENDED, () => this.onEnded());
    this.player.addEventListener(E.MEDIA_FINISHED, (e) => this.onFinished(e.endedReason));
    this.player.addEventListener(E.PLAYER_LOADING, () => this.cleanQueue(false));
    this.player.addEventListener(E.PLAYER_LOAD_COMPLETE, () => this.onLoaded());
    this.player.addEventListener(E.ERROR, (e) => this.onMediaError(e));
    for (const request of [E.REQUEST_PLAY, E.REQUEST_PAUSE, E.REQUEST_SEEK]) {
      this.player.addEventListener(request, () => { this.autoplayRun = 0; });
    }
    this.player.addEventListener(E.REQUEST_PLAY, () => this.onResumeRequest());
    this.context.addCustomMessageListener(NAMESPACE, (e) => this.onMessage(e.data));
    this.context.addEventListener(this.cf.system.EventType.SHUTDOWN, () => this.onShutdown());
    this.ui.launching();
    this.context.start(options);
  }

  // ---- Loading -------------------------------------------------------------

  /** A LOAD: a sender's cast, or a play this receiver started itself. */
  async onLoad(req) {
    const custom = req.media?.customData || {};
    if (this.prepared && custom.prepared === this.prepared.key) {
      const prepared = this.prepared;
      this.prepared = undefined;
      this.textTracks = applyPlay(this.cf, req, prepared.started, this.work, this.server);
      return req;
    }
    return this.senderLoad(req, custom);
  }

  async senderLoad(req, custom) {
    const token = takeToken(custom);
    this.log.info('LOAD', { contentId: req.media?.contentId, customData: custom, currentTime: req.currentTime });
    if (custom.protocol !== PROTOCOL || !token || !Array.isArray(custom.urls) || !custom.serverId) {
      const kind = typeof custom.protocol === 'number' && custom.protocol > PROTOCOL ? 'receiverOutdated' : 'invalidRequest';
      await this.endPlay('replaced');
      this.fail(kind);
      return loadError(this.cf);
    }
    const workId = workOf(req.media);
    const generation = ++this.generation;
    await this.endPlay('replaced');
    this.clearError();
    this.clearTimer('idleTimer');
    this.recovery.resetFallbacks();
    this.autoplayRun = Number.isInteger(custom.autoplayCount) ? custom.autoplayCount : 0;
    this.ui.loading({ title: req.media?.metadata?.title || '', sub: '', image: undefined });
    try {
      const protocols = { oldest: PROTOCOL, newest: PROTOCOL };
      const { base } = await chooseServer(custom.urls, custom.serverId, protocols, this.fetch);
      this.server = new Server(base, token, this.fetch, identityHeaders(this.userAgent));
      this.recovery.contacted();
      this.choices = {
        workId,
        versionId: custom.versionId,
        audioTrackId: custom.audioTrackId,
        subtitleTrackId: custom.subtitleTrackId,
        dialogueBoost: custom.dialogueBoost,
        settings: settingsOf(custom),
      };
      const position = typeof req.currentTime === 'number' && req.currentTime >= 0 ? Math.round(req.currentTime * 1000) : undefined;
      const server = this.server;
      const started = await this.startPlay({ ...this.choices, positionMs: position }, false, () => generation === this.generation);
      if (generation !== this.generation) {
        // A newer LOAD came while this one started: it plays instead.
        server.stop(started.id, {}).catch(() => {});
        return loadError(this.cf);
      }
      this.textTracks = applyPlay(this.cf, req, started, this.work, this.server);
      return req;
    } catch (e) {
      this.failWith(e);
      return loadError(this.cf);
    }
  }

  /**
   * Starts a play of choices with this device's capabilities, and reads its
   * work (and the next episode) for the screens. A version in parts is
   * asked for again as one stream, with direct play off. A play no longer
   * current() is returned without becoming the current play.
   */
  async startPlay(choices, oneStream = false, current = () => true) {
    const body = { workId: choices.workId, capabilities: this.capabilities() };
    for (const k of ['versionId', 'audioTrackId', 'subtitleTrackId', 'positionMs']) {
      if (choices[k] !== undefined && choices[k] !== null && choices[k] !== '') body[k] = choices[k];
    }
    if (body.positionMs !== undefined) body.positionMs = Math.max(0, Math.round(body.positionMs));
    if (typeof choices.dialogueBoost === 'boolean') body.dialogueBoost = choices.dialogueBoost;
    const settings = { ...choices.settings };
    if (oneStream) settings.directPlay = false;
    if (Object.keys(settings).length > 0) body.settings = settings;
    const workP = this.work?.id === choices.workId ? Promise.resolve(this.work) : this.server.work(choices.workId);
    const started = await this.server.start(body);
    this.recovery.contacted();
    if (started.delivery === 'file' && started.parts.length > 1 && !oneStream) {
      await this.server.stop(started.id, {}).catch(() => {});
      return this.startPlay(choices, true, current);
    }
    const work = await workP.catch(() => this.work);
    if (!current()) return started;
    this.adopt(started, work);
    this.log.info('play started', { delivery: started.delivery, local: started.local });
    return started;
  }

  /** Makes started the current play, of work. */
  adopt(started, work) {
    const sameWork = this.work?.id === work?.id;
    this.started = started;
    this.work = work;
    this.durationMs = started.durationMs;
    this.positionMs = started.startMs;
    this.shownSubtitle = undefined;
    if (!sameWork) {
      this.recovery.resetFallbacks();
      this.upNext = upnext.hidden;
      this.next = undefined;
      this.loadNext();
    }
    this.ui.loading({ ...heading(work, { long: true }), image: undefined });
    this.art.backdropFor(this.server, work).then((url) => {
      if (url && this.started === started && !this.playingNow()) this.ui.loading({ ...heading(work, { long: true }), image: url });
    });
    this.recovery.startHeartbeat();
  }

  /** Reads the next episode, for the up-next card. */
  loadNext() {
    const nextId = this.work?.episode?.nextId;
    if (!nextId) return;
    const work = this.work;
    this.server.work(nextId).then(async (next) => {
      if (this.work !== work) return;
      this.next = next;
      const url = await this.art.stillFor(this.server, next);
      if (url) this.next.stillUrl = url;
    }).catch(() => {});
  }

  /** Runs fn while ignoring MEDIA_FINISHED / ERROR from a play being replaced or stopped. */
  withSwitching(fn) {
    this.switchingCount++;
    try {
      const result = fn();
      if (result && typeof result.finally === 'function') {
        return result.finally(() => { this.switchingCount--; });
      }
      this.switchingCount--;
      return result;
    } catch (e) {
      this.switchingCount--;
      throw e;
    }
  }

  /** Plays a play started here, through a LOAD of its own. */
  async loadStarted(started) {
    // A random marker, not the play's ID: the framework can show it to senders.
    const key = Math.random().toString(36).slice(2);
    const req = preparedLoadRequest(this.cf, started.workId, key);
    this.prepared = { key, started };
    return this.withSwitching(() => this.player.load(req));
  }

  /** Ends the current play when `why` is given, starts the replacement and loads it, guarding `switching`. */
  async replacePlay(why, positionMs, start) {
    return this.withSwitching(async () => {
      try {
        if (why) await this.endPlay(why, positionMs);
        const started = await start();
        await this.loadStarted(started);
      } catch (e) {
        this.failWith(e);
      }
    });
  }

  /**
   * A new play at the position with changed choices: another audio track, a
   * subtitle the play can't switch to by itself, the dialogue boost, the
   * quality or the version.
   */
  async switchTo(changes) {
    if (!this.started || !this.server) return;
    const positionMs = this.currentMs();
    this.choices = { ...this.choices, ...changes };
    return this.replacePlay('switched', positionMs, () => this.startPlay({ ...this.choices, positionMs }));
  }

  /** The next episode, on its own when this one ended or by a sender's Play now. */
  async playNext(automatic) {
    const nextId = this.work?.episode?.nextId;
    if (!nextId || !this.server) return;
    this.autoplayRun = automatic ? this.autoplayRun + 1 : 0;
    const positionMs = this.currentMs();
    return this.replacePlay('next', positionMs, () => {
      this.choices = { ...this.choices, workId: nextId, versionId: undefined, audioTrackId: undefined, subtitleTrackId: undefined };
      return this.startPlay(this.choices);
    });
  }

  /** Starts the play again at its position: the server lost it, as on a restart. */
  async restart() {
    if (!this.choices || !this.server) return;
    const positionMs = this.currentMs();
    this.started = undefined;
    return this.replacePlay(undefined, positionMs, () => this.startPlay({ ...this.choices, positionMs }));
  }

  // ---- Playback events -------------------------------------------------------

  onPlaying() {
    if (!this.started) return;
    this.clearTimer('pausedTimer');
    this.clearTimer('idleTimer');
    this.pausedAt = 0;
    if (!this.error) this.ui.playing();
    this.renderUpNext();
    this.beat('playing');
  }

  onPause() {
    if (!this.started) return;
    this.pausedAt = this.now();
    this.showPaused(false);
    this.beat('paused');
    this.clearTimer('pausedTimer');
    this.pausedTimer = setTimeout(() => this.stopFromPause(), PAUSED_STOP_MS);
  }

  onBuffering(buffering) {
    if (!this.started || this.error) return;
    if (buffering) {
      if (this.playingNow() || this.ui.pausedShowing) this.showPaused(true);
      return;
    }
    if (this.playerState() === 'PAUSED') this.showPaused(false);
    else if (this.playerState() === 'PLAYING') this.ui.playing();
  }

  /** Resuming after a long pause goes back a few seconds, to pick up the thread. */
  onResumeRequest() {
    if (this.pausedAt && this.now() - this.pausedAt > LONG_PAUSE_MS) {
      const t = this.player.getCurrentTimeSec();
      this.player.seek(Math.max(0, t - RESUME_REWIND_S));
    }
  }

  onTime(seconds) {
    if (!this.started || typeof seconds !== 'number') return;
    this.positionMs = Math.round(seconds * 1000);
    if (this.ui.pausedShowing) this.ui.progress(this.positionMs, this.durationMs);
    if (this.work?.episode?.nextId) {
      const before = this.upNext;
      this.upNext = upnext.at(this.upNext, this.positionMs, this.durationMs, this.autoplayRun < upnext.AUTOPLAY_LIMIT);
      if (before !== this.upNext) this.renderUpNext();
    }
  }

  async onEnded() {
    if (!this.started) return;
    this.positionMs = this.durationMs;
    await this.beat('ended');
    const next = upnext.atEnd({
      episode: Boolean(this.work?.episode), hasNext: Boolean(this.work?.episode?.nextId),
      autoplayAllowed: this.autoplayRun < upnext.AUTOPLAY_LIMIT,
    });
    if (next === 'playNext') return this.playNext(true);
    if (next === 'stillWatching') {
      this.upNext = { phase: 'stillWatching', secondsLeft: 0 };
      this.renderUpNext();
      await this.endPlay('ended', this.durationMs);
      this.idleSoon();
      return;
    }
    await this.endPlay('ended', this.durationMs);
    this.goIdle();
  }

  /** The media ended other than at its end: a sender's Stop, or another LOAD. */
  async onFinished(reason) {
    if (reason !== 'STOPPED' || this.switching || !this.started) return;
    await this.endPlay('stopped', this.positionMs);
    this.goIdle();
  }

  // ---- Heartbeats and errors ---------------------------------------------

  beat(state) {
    return this.recovery.beat(state);
  }

  onMediaError(e) {
    return this.recovery.onMediaError(e);
  }

  showUnreachable() {
    this.setError('serverUnreachable');
    this.ui.error({ line: errorLines.serverUnreachable, sub: this.errorSub(), image: undefined });
  }

  onServerReachable(restart) {
    this.setError(undefined);
    if (restart) {
      this.restart();
      return;
    }
    if (this.playerState() === 'PAUSED') this.showPaused(false);
    else this.ui.playing();
  }

  async applyFallback(started) {
    this.adopt(started, this.work);
    await this.loadStarted(started);
  }

  /** Shows an error that ends the cast: the play is gone or can't go on. */
  fail(code, message) {
    const sub = this.errorSub();
    const image = this.ui.images?.[0];
    this.started = undefined;
    this.recovery.stopHeartbeat();
    this.recovery.clearReachability();
    this.setError(code, message);
    if (this.playerState() !== 'IDLE') this.stopPlayer();
    this.ui.error({ line: message || errorLines[code] || 'Something went wrong.', sub, image });
    this.idleSoon();
  }

  failWith(e) {
    this.log.error('cast failed', { name: e?.name, status: e?.status, code: e?.code, kind: e?.kind });
    if (e instanceof ServerMismatch) return this.fail(e.kind);
    if (e instanceof NetworkError) return this.fail('serverUnreachable');
    if (e instanceof ApiError) {
      if (e.status === 401) return this.fail('signedOut');
      if (e.code === 'playEnded') return this.fail('playEnded', e.problemMessage);
      return this.fail(e.code || 'invalidRequest');
    }
    this.fail('invalidRequest');
  }

  errorSub() {
    if (!this.work) return '';
    const { title } = heading(this.work);
    return this.positionMs > 0 ? `${title} · ${clock(this.positionMs)}` : title;
  }

  setError(code, message = '') {
    this.error = code;
    this.errorMessage = message;
    this.broadcast();
  }

  clearError() {
    this.recovery.clearReachability();
    this.setError(undefined);
  }

  // ---- Ending ----------------------------------------------------------------

  /** Stops the Cast player without treating its MEDIA_FINISHED as a sender's Stop. */
  stopPlayer() {
    this.withSwitching(() => {
      try { this.player.stop(); } catch { /* nothing playing */ }
    });
  }

  /** Stops the current play on the server, saving the position. */
  async endPlay(why, positionMs = this.currentMs()) {
    const play = this.started;
    this.recovery.stopHeartbeat();
    this.clearTimer('pausedTimer');
    if (!play || !this.server) return;
    this.started = undefined;
    this.log.info('play ends', { why });
    try {
      await this.server.stop(play.id, { positionMs: Math.max(0, Math.round(positionMs)) });
    } catch {
      // The play expires on the server by itself.
    }
  }

  async stopFromPause() {
    await this.endPlay('paused', this.currentMs());
    this.stopPlayer();
    this.goIdle();
  }

  /** Nothing plays: the idle screen with the user's backdrops, then closing after 5 minutes. */
  async goIdle() {
    const generation = this.generation;
    this.upNext = upnext.hidden;
    this.ui.idle([]);
    this.idleSoon();
    this.broadcast();
    const urls = await this.art.idleBackdrops(this.server).catch(() => []);
    if (generation === this.generation && !this.started && !this.error && urls.length > 0) this.ui.idle(urls);
  }

  idleSoon() {
    this.clearTimer('idleTimer');
    this.idleTimer = setTimeout(() => this.context.stop(), IDLE_CLOSE_MS);
  }

  async onShutdown() {
    this.dispose();
    const play = this.started;
    if (play && this.server) {
      this.started = undefined;
      this.server.stop(play.id, { positionMs: Math.round(this.currentMs()) }, { keepalive: true }).catch(() => {});
    }
    this.server?.endToken({ keepalive: true }).catch(() => {});
  }

  // ---- Senders -----------------------------------------------------------------

  /** A message on NAMESPACE from a sender. */
  async onMessage(data) {
    const msg = typeof data === 'string' ? safeParse(data) : data;
    if (!msg || typeof msg.type !== 'string') return;
    this.log.info('message', { type: msg.type });
    switch (msg.type) {
      case 'kivo.token':
        if (typeof msg.token === 'string' && this.server) this.server.token = msg.token;
        return;
      case 'kivo.setTracks':
        this.autoplayRun = 0;
        return this.setTracks(msg);
      case 'kivo.setDialogueBoost':
        return this.switchTo({ dialogueBoost: Boolean(msg.enabled) });
      case 'kivo.setQuality':
        return this.switchTo({ settings: { ...this.choices?.settings, ...settingsOf(msg) } });
      case 'kivo.setVersion':
        return this.switchTo({ versionId: msg.versionId, audioTrackId: undefined, subtitleTrackId: undefined });
      case 'kivo.playNext':
        this.autoplayRun = 0;
        return this.playNext(false);
      case 'kivo.hideUpNext':
        this.autoplayRun = 0;
        this.upNext = upnext.hide(this.upNext);
        this.renderUpNext();
        return;
      case 'kivo.getStatus':
        return this.broadcast();
    }
  }

  /**
   * Each choice shows as the play's tracks say. Another audio track starts
   * a new play, since the receiver selects none inside a play. A subtitle
   * with a delivery shows at once; one without starts a new play.
   */
  async setTracks({ audioTrackId, subtitleTrackId }) {
    if (!this.started) return;
    if (audioTrackId && audioTrackId !== selected(this.started.tracks || [], 'audio')) {
      return this.switchTo({ audioTrackId, ...(subtitleTrackId ? { subtitleTrackId } : {}) });
    }
    if (!subtitleTrackId) return;
    if (showSubtitleTrack(this.player, this.started, this.textTracks, subtitleTrackId)) {
      this.shownSubtitle = subtitleTrackId;
      this.choices = { ...this.choices, subtitleTrackId };
      this.beat();
      this.broadcast();
      return;
    }
    return this.switchTo({ subtitleTrackId });
  }

  /** A stock sender's subtitle switch, among the play's subtitle files and renditions. */
  onEditTracks(req) {
    const ids = req.activeTrackIds;
    if (Array.isArray(ids) && this.started) {
      this.shownSubtitle = selectedTextTrack(ids, this.textTracks);
      setTimeout(() => this.beat(), 0);
    }
    return req;
  }

  /**
   * Cleans the framework's queue items, which it keeps as the sender's LOAD
   * came, token and all, and gives any sender that asks for the queue. As a
   * load starts, the token goes and the media URLs stay, since the item can
   * be the media the player is about to load; once loaded, the URLs go too.
   */
  cleanQueue(urls) {
    let items = [];
    try { items = this.player.getQueueManager()?.getItems() || []; } catch { /* no queue */ }
    sanitizeMedia(items, this.status(), urls);
  }

  /** A load completed: clean the queue and match any HLS stream subtitle renditions. */
  onLoaded() {
    this.cleanQueue(true);
    matchStreamRenditions(this.player, this.started, this.shownSubtitle, this.textTracks);
  }

  /** The receiver's own status, for the media status and its namespace. */
  status() {
    return receiverStatus({
      workId: this.work?.id, nextWorkId: this.work?.episode?.nextId, started: this.started,
      shownSubtitle: this.shownSubtitle, upNext: this.upNext, error: this.error, errorMessage: this.errorMessage,
    });
  }

  broadcast() {
    try {
      this.context.sendCustomMessage(NAMESPACE, undefined, { type: 'kivo.status', ...this.status() });
    } catch {
      // No sender connected.
    }
  }

  // ---- Screens -------------------------------------------------------------

  showPaused(buffering) {
    if (this.error) return;
    this.ui.paused({ ...heading(this.work), positionMs: this.currentMs(), durationMs: this.durationMs, buffering });
  }

  renderUpNext() {
    const s = this.upNext;
    if (!upnext.shows(s) || !this.work?.episode?.nextId) {
      this.ui.hideUpNext();
      return;
    }
    const next = this.next;
    this.ui.upNext({
      image: next?.stillUrl, line: nextLine(next), title: next?.title || '', secondsLeft: s.secondsLeft,
      stillWatching: s.phase === 'stillWatching',
    });
    this.broadcast();
  }

  // ---- Helpers ---------------------------------------------------------------

  capabilities() {
    let device = {};
    try { device = this.context.getDeviceCapabilities() || {}; } catch { /* not ready */ }
    const caps = this.cf.system.DeviceCapabilities || {};
    return capabilities({
      canDisplay: (mime, codecs, ...size) => this.context.canDisplayType(mime, codecs, ...size),
      hdr: Boolean(device[caps.IS_HDR_SUPPORTED]),
      dolbyVision: Boolean(device[caps.IS_DV_SUPPORTED]),
    });
  }

  currentMs() {
    try {
      const t = this.player.getCurrentTimeSec();
      if (typeof t === 'number' && t > 0) return t * 1000;
    } catch { /* nothing loaded */ }
    return this.positionMs;
  }

  playerState() {
    try { return this.player.getPlayerState(); } catch { return 'IDLE'; }
  }

  playingNow() {
    return this.playerState() === 'PLAYING';
  }

  clearTimer(name) {
    clearTimeout(this[name]);
    this[name] = undefined;
  }
}

function safeParse(s) {
  try { return JSON.parse(s); } catch { return undefined; }
}
