// The receiver: it takes a sender's LOAD, starts the play itself as the
// cast token's user with this device's own capabilities, plays it, sends
// its heartbeats, and runs track changes and up next, so the cast goes on
// when every sender has gone. Senders read its state from the media status
// and send its own messages on NAMESPACE.

import { ApiError, NetworkError, Server, ServerMismatch, chooseServer } from './api.js';
import { capabilities } from './capabilities.js';
import { NAMESPACE, PROTOCOL } from './config.js';
import { clock, heading, nextLine } from './format.js';
import { identityHeaders } from './identity.js';
import * as legacy from './legacy.js'; // Migration (api-naming): remove after every client has updated past this release.
import { receiverStatus, sanitizeMedia, sanitizeMediaStatus, selected, takeToken } from './status.js';
import * as upnext from './upnext.js';

const HEARTBEAT_MS = 10000;
/** How long the server may go unanswered before the TV says it can't be reached. */
const UNREACHABLE_MS = 30000;
/** Idle this long, the receiver closes. */
const IDLE_CLOSE_MS = 5 * 60000;
/** Paused this long, the play stops. */
const PAUSED_STOP_MS = 20 * 60000;
/** Resuming after a pause this long goes back a few seconds. */
const LONG_PAUSE_MS = 5 * 60000;
const RESUME_REWIND_S = 5;
const BACKDROP_WIDTH = 1920;
const STILL_WIDTH = 640;
const IDLE_BACKDROPS = 6;
/** How many times a play falls back: direct play to a transcode on an accelerator, then to one on the CPU. */
const MAX_FALLBACKS = 2;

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
    this.fallbacks = 0; // since the work's play started
    this.lastContact = 0;
    this.recovery = undefined; // reconnecting, reloaded, or fallback
    this.pausedAt = 0;
    this.prepared = undefined; // a play started here, which the next LOAD plays
    this.switching = false; // a new play replacing the current one is loading
    this.heartbeat = undefined;
    this.idleTimer = undefined;
    this.pausedTimer = undefined;
    this.objectUrls = [];
    this.generation = 0; // counts sender LOADs, so a slow idle screen doesn't cover a newer cast
    if (log.enabled) ui.onShow = (screen) => log.info('screen', { screen });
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
      this.apply(req, prepared.started);
      req.autoplay = !prepared.paused;
      return req;
    }
    return this.senderLoad(req, custom);
  }

  async senderLoad(req, sent) {
    const token = takeToken(sent);
    this.log.info('LOAD', { contentId: req.media?.contentId, customData: sent, currentTime: req.currentTime });
    const custom = legacy.load(sent); // Migration (api-naming): remove after every client has updated past this release.
    if (custom.protocol !== PROTOCOL || !token || !Array.isArray(custom.urls) || !custom.serverId) {
      const kind = typeof custom.protocol === 'number' && custom.protocol > PROTOCOL ? 'receiverOutdated' : 'invalidRequest';
      await this.endPlay('replaced');
      this.fail(kind);
      return this.loadError();
    }
    const workId = workOf(req.media);
    const generation = ++this.generation;
    await this.endPlay('replaced');
    this.setError(undefined);
    this.clearTimer('idleTimer');
    this.pausedAt = 0;
    this.fallbacks = 0;
    this.autoplayRun = Number.isInteger(custom.autoplayCount) ? custom.autoplayCount : 0;
    this.ui.loading({ title: req.media?.metadata?.title || '', sub: '', image: undefined });
    try {
      const protocols = { oldest: legacy.OLDEST_SERVER_PROTOCOL, newest: PROTOCOL }; // Migration (api-naming): remove after every client has updated past this release.
      const { base } = await chooseServer(custom.urls, custom.serverId, protocols, this.fetch);
      this.server = new Server(base, token, this.fetch, identityHeaders(this.userAgent));
      this.contacted();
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
      const started = await this.startPlay({ ...this.choices, positionMs: position }, () => generation === this.generation);
      if (generation !== this.generation) {
        // A newer LOAD came while this one started: it plays instead.
        server.stop(started.id, {}).catch(() => {});
        return this.loadError();
      }
      this.apply(req, started);
      return req;
    } catch (e) {
      this.failWith(e);
      return this.loadError();
    }
  }

  /**
   * Starts a play of choices with this device's capabilities, and reads its
   * work (and the next episode) for the screens. A play no longer
   * current() is returned without becoming the current play.
   */
  async startPlay(choices, current = () => true) {
    const body = { workId: choices.workId, capabilities: legacy.capabilities(this.capabilities()) }; // Migration (api-naming): remove after every client has updated past this release.
    for (const k of ['versionId', 'audioTrackId', 'subtitleTrackId', 'positionMs', 'saveForSeries']) {
      if (choices[k] !== undefined && choices[k] !== null && choices[k] !== '') body[k] = choices[k];
    }
    if (body.positionMs !== undefined) body.positionMs = Math.max(0, Math.round(body.positionMs));
    if (typeof choices.dialogueBoost === 'boolean') body.dialogueBoost = choices.dialogueBoost;
    const settings = { ...choices.settings };
    if (Object.keys(settings).length > 0) body.settings = legacy.settings(settings); // Migration (api-naming): remove after every client has updated past this release.
    const workP = this.work?.id === choices.workId ? Promise.resolve(this.work) : this.server.work(choices.workId);
    const started = await this.server.start(body);
    this.contacted();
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
    this.recovery = undefined;
    this.work = work;
    this.durationMs = started.durationMs;
    this.positionMs = started.startMs;
    this.shownSubtitle = undefined;
    if (!sameWork) {
      this.fallbacks = 0;
      this.upNext = upnext.hidden;
      this.next = undefined;
      this.loadNext();
    }
    this.ui.loading({ ...heading(work, { long: true }), image: undefined });
    this.backdropFor(work).then((url) => {
      if (url && this.started === started && !this.playingNow()) this.ui.loading({ ...heading(work, { long: true }), image: url });
    });
    this.startHeartbeat();
  }

  /** Reads the next episode, for the up-next card. */
  loadNext() {
    const nextId = this.work?.episode?.nextId;
    if (!nextId) return;
    const work = this.work;
    this.server.work(nextId).then(async (next) => {
      if (this.work !== work) return;
      this.next = next;
      const still = next.images?.still || next.images?.backdrop;
      if (still) this.next.stillUrl = await this.image(still.id, STILL_WIDTH).catch(() => undefined);
    }).catch(() => {});
  }

  /**
   * Fills a LOAD with the play: its media URL, format, start and subtitle
   * files. Subtitles in the stream are found once it has loaded.
   */
  apply(req, started) {
    const m = this.cf.messages;
    const media = req.media || (req.media = new m.MediaInformation());
    media.contentId = started.workId;
    media.contentUrl = this.server.url(started.url);
    media.streamType = m.StreamType.BUFFERED;
    if (started.delivery === 'stream') {
      media.contentType = 'application/x-mpegurl';
      media.hlsSegmentFormat = m.HlsSegmentFormat.FMP4;
      media.hlsVideoSegmentFormat = m.HlsVideoSegmentFormat.FMP4;
    } else {
      media.contentType = this.fileType(started.versionId);
    }
    media.duration = started.durationMs / 1000;
    const images = media.metadata?.images;
    media.metadata = this.metadata();
    if (images) media.metadata.images = images;
    media.customData = { protocol: PROTOCOL };
    this.textTracks = new Map();
    const tracks = [];
    let active;
    const subtitle = this.shownSubtitle ?? selected(started.tracks || [], 'subtitle');
    for (const s of started.tracks || []) {
      if (s.type !== 'subtitle' || s.delivery !== 'external' || s.codec !== 'webvtt' || !s.url) continue;
      const castId = tracks.length + 1;
      const t = new m.Track(castId, m.TrackType.TEXT);
      t.trackContentId = this.server.url(s.url);
      t.trackContentType = 'text/vtt';
      t.subtype = m.TextTrackType.SUBTITLES;
      const info = this.trackInfo(s.trackId);
      if (info?.language) t.language = info.language;
      t.name = info?.name || info?.language || `Subtitles ${castId}`;
      tracks.push(t);
      this.textTracks.set(castId, s.trackId);
      if (s.trackId === subtitle) active = castId;
    }
    media.tracks = tracks;
    req.activeTrackIds = active ? [active] : [];
    req.currentTime = started.startMs / 1000;
    req.autoplay = true;
  }

  metadata() {
    const m = this.cf.messages;
    const w = this.work;
    if (w?.episode) {
      const md = new m.TvShowMediaMetadata();
      md.title = w.title;
      md.seriesTitle = w.episode.seriesTitle;
      md.season = legacy.season(w.episode); // Migration (api-naming): remove after every client has updated past this release.
      md.episode = w.episode.number;
      return md;
    }
    const md = new m.MovieMediaMetadata();
    md.title = w?.title || '';
    if (w?.year) md.releaseDate = String(w.year);
    return md;
  }

  fileType(versionId) {
    const v = this.work?.versions?.find((x) => x.id === versionId);
    return v?.container?.includes('webm') && !v.container.includes('mp4') ? 'video/webm' : 'video/mp4';
  }

  trackInfo(trackId) {
    for (const v of this.work?.versions || []) {
      const t = v.tracks?.find((x) => x.id === trackId);
      if (t) return t;
    }
    return undefined;
  }

  /** Plays a play started here, through a LOAD of its own. */
  async loadStarted(started, paused = false) {
    const m = this.cf.messages;
    const req = new m.LoadRequestData();
    req.media = new m.MediaInformation();
    req.media.contentId = started.workId;
    // A random marker, not the play's ID: the framework can show it to senders.
    const key = Math.random().toString(36).slice(2);
    req.media.customData = { protocol: PROTOCOL, prepared: key };
    this.prepared = { key, started, paused };
    this.switching = true;
    try {
      await this.player.load(req);
    } finally {
      this.switching = false;
    }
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
    this.switching = true;
    try {
      await this.endPlay('switched', positionMs);
      const saveForSeries = [];
      if (changes.audioTrackId) saveForSeries.push('audio');
      if (changes.subtitleTrackId) saveForSeries.push('subtitle');
      const started = await this.startPlay({ ...this.choices, positionMs, saveForSeries });
      await this.loadStarted(started);
    } catch (e) {
      this.failWith(e);
    } finally {
      this.switching = false;
    }
  }

  /** The next episode, on its own when this one ended or by a sender's Play now. */
  async playNext(automatic) {
    const nextId = this.work?.episode?.nextId;
    if (!nextId || !this.server) return;
    this.autoplayRun = automatic ? this.autoplayRun + 1 : 0;
    const positionMs = this.currentMs();
    this.switching = true;
    try {
      await this.endPlay('next', positionMs);
      this.choices = { ...this.choices, workId: nextId, versionId: undefined, audioTrackId: undefined, subtitleTrackId: undefined };
      const started = await this.startPlay(this.choices);
      await this.loadStarted(started);
    } catch (e) {
      this.failWith(e);
    } finally {
      this.switching = false;
    }
  }

  /** Starts the play again at its position: the server lost it, as on a restart. */
  async restart() {
    if (!this.choices || !this.server) return;
    const positionMs = this.currentMs();
    const server = this.server;
    const generation = this.generation;
    const versionId = this.started?.versionId;
    const paused = !!this.pausedAt;
    this.started = undefined;
    try {
      const started = await this.startPlay(
        { ...this.choices, versionId, positionMs, saveForSeries: [] },
        () => generation === this.generation,
      );
      if (generation !== this.generation) return server.stop(started.id, {}).catch(() => {});
      await this.loadStarted(started, paused);
    } catch (e) {
      if (generation === this.generation) this.failWith(e);
    }
  }

  // ---- Playback events -------------------------------------------------------

  onPlaying() {
    if (!this.started) return;
    this.clearTimer('pausedTimer');
    this.clearTimer('idleTimer');
    this.pausedAt = 0;
    if (this.recovery !== 'fallback') this.recovery = undefined;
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

  startHeartbeat() {
    this.clearInterval('heartbeat');
    this.heartbeat = setInterval(() => this.beat(), HEARTBEAT_MS);
  }

  /** Reports the position and keeps the play alive. */
  async beat(state, saveForSeries) {
    const play = this.started;
    // A fallback consumes this play. A concurrent heartbeat could mistake it for an expired play.
    const recovery = this.recovery;
    if (!play || !this.server || recovery === 'fallback') return;
    const current = () => this.started === play && this.recovery === recovery;
    const body = { positionMs: Math.max(0, Math.round(this.currentMs())), state: state || this.heartbeatState() };
    if (saveForSeries) body.saveForSeries = saveForSeries;
    if (this.shownSubtitle) body.subtitleTrackId = this.shownSubtitle;
    try {
      await this.server.heartbeat(play.id, body);
    } catch (e) {
      if (!current()) return;
      return this.onPlayProblem(e);
    }
    if (!current()) return;
    this.contacted();
    if (recovery !== 'reconnecting') return;
    this.recovery = 'reloaded';
    try {
      await this.loadStarted({ ...play, startMs: Math.round(this.currentMs()) }, !!this.pausedAt);
    } catch (e) {
      if (this.started === play) this.failWith(e);
    }
  }

  heartbeatState() {
    switch (this.playerState()) {
      case 'PAUSED': return 'paused';
      case 'BUFFERING': return 'buffering';
      default: return 'playing';
    }
  }

  /** A heartbeat's or a request's failure while playing. */
  onPlayProblem(e) {
    if (e instanceof ApiError && e.status === 401) return this.fail('signedOut');
    if (e instanceof ApiError && e.code === 'playEnded') return this.fail('playEnded', e.problemMessage);
    if (e instanceof ApiError && e.status === 404) return this.restart();
    if (e instanceof NetworkError) return this.checkReachable();
    this.log.error('request failed', { status: e.status, code: e.code });
  }

  /** The server answered: an error saying it couldn't be reached clears. */
  contacted() {
    this.lastContact = this.now();
    if (this.error !== 'serverUnreachable') return;
    this.setError(undefined);
    if (this.playerState() === 'PAUSED') this.showPaused(false);
    else this.ui.playing();
  }

  /** Show an outage immediately if the stream stopped, after 30 seconds if still playing. */
  checkReachable() {
    if (this.error) return;
    if (this.recovery !== 'reconnecting' && this.now() - this.lastContact < UNREACHABLE_MS) return;
    this.setError('serverUnreachable');
    this.ui.error({ line: errorLines.serverUnreachable, sub: this.errorSub(), image: undefined });
  }

  /** A connection loss reloads the same play. Only media failures need another delivery. */
  async onMediaError(e) {
    const play = this.started;
    // Cast can report the same error twice before the first request finishes.
    if (!play || this.switching || this.recovery === 'reconnecting' || this.recovery === 'fallback') return;
    this.log.error('media error', { detailedErrorCode: e.detailedErrorCode, reason: e.reason });
    const code = failureCode(e.detailedErrorCode, e.error);
    if (code === 'networkError') {
      if (this.recovery === 'reloaded') {
        void this.endPlay('network');
        return this.fail('serverUnreachable');
      }
      this.recovery = 'reconnecting';
      return this.beat(this.pausedAt ? 'paused' : 'buffering');
    }
    if (this.fallbacks >= MAX_FALLBACKS) return this.fail('playbackFailed');
    this.recovery = 'fallback';
    this.fallbacks++;
    const server = this.server;
    let started;
    try {
      started = await server.fallback(play.id, {
        positionMs: Math.round(this.currentMs()), code, detail: String(e.detailedErrorCode || ''),
      });
    } catch (err) {
      if (this.started !== play) return;
      if (err instanceof ApiError && err.status === 404) return this.restart();
      this.failWith(err);
      return;
    }
    if (this.started !== play) {
      server.stop(started.id, {}).catch(() => {});
      return;
    }
    try {
      this.adopt(started, this.work);
      await this.loadStarted(started, !!this.pausedAt);
    } catch (err) {
      if (this.started === started) this.failWith(err);
    }
  }

  /** Shows an error that ends the cast: the play is gone or can't go on. */
  fail(code, message) {
    const sub = this.errorSub();
    const image = this.ui.images?.[0];
    this.started = undefined;
    this.clearInterval('heartbeat');
    this.setError(code, message);
    if (this.playerState() !== 'IDLE') {
      this.switching = true;
      try { this.player.stop(); } catch { /* nothing playing */ }
      this.switching = false;
    }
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

  loadError() {
    const m = this.cf.messages;
    const err = new m.ErrorData(m.ErrorType.LOAD_FAILED);
    err.reason = m.ErrorReason.INVALID_REQUEST;
    return err;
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

  // ---- Ending ----------------------------------------------------------------

  /** Stops the current play on the server, saving the position. */
  async endPlay(why, positionMs = this.currentMs()) {
    const play = this.started;
    this.clearInterval('heartbeat');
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
    this.switching = true;
    try { this.player.stop(); } catch { /* nothing playing */ }
    this.switching = false;
    this.goIdle();
  }

  /** Nothing plays: the idle screen with the user's backdrops, then closing after 5 minutes. */
  async goIdle() {
    const generation = this.generation;
    this.upNext = upnext.hidden;
    this.ui.idle([]);
    this.idleSoon();
    this.broadcast();
    const urls = await this.idleBackdrops().catch(() => []);
    if (generation === this.generation && !this.started && !this.error && urls.length > 0) this.ui.idle(urls);
  }

  idleSoon() {
    this.clearTimer('idleTimer');
    this.idleTimer = setTimeout(() => this.context.stop(), IDLE_CLOSE_MS);
  }

  /** The cast token's user's recently added backdrops. */
  async idleBackdrops() {
    if (!this.server) return [];
    const home = await this.server.home();
    const ids = [];
    for (const row of home?.rows || []) {
      if (row.kind !== 'recentlyAdded') continue;
      for (const item of row.items || []) {
        const b = item.images?.backdrop;
        if (b && !ids.includes(b.id)) ids.push(b.id);
      }
    }
    const urls = [];
    for (const id of ids.slice(0, IDLE_BACKDROPS)) {
      const url = await this.image(id, BACKDROP_WIDTH).catch(() => undefined);
      if (url) urls.push(url);
    }
    return urls;
  }

  async onShutdown() {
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
    const sent = typeof data === 'string' ? safeParse(data) : data;
    if (!sent || typeof sent.type !== 'string') return;
    const msg = legacy.message(sent); // Migration (api-naming): remove after every client has updated past this release.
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
    if (this.showSubtitle(subtitleTrackId)) {
      this.shownSubtitle = subtitleTrackId;
      this.choices = { ...this.choices, subtitleTrackId };
      this.beat(undefined, ['subtitle']);
      this.broadcast();
      return;
    }
    return this.switchTo({ subtitleTrackId });
  }

  /**
   * Shows a subtitle choice as its delivery says, if it has one the player
   * shows: off, a burned-in subtitle (already in the picture), a subtitle
   * file or a rendition of the stream. False when it needs a new play.
   */
  showSubtitle(trackId) {
    const track = (this.started.tracks || []).find((t) => t.type === 'subtitle' && t.trackId === trackId);
    switch (track?.delivery) {
      case 'none':
        this.setActiveText([]);
        return true;
      case 'burn':
        return true;
      case 'external':
      case 'stream': {
        const castId = [...this.textTracks].find(([, id]) => id === trackId)?.[0];
        if (castId === undefined) return false;
        this.setActiveText([castId]);
        return true;
      }
      default:
        return false;
    }
  }

  /** A stock sender's subtitle switch, among the play's subtitle files and renditions. */
  onEditTracks(req) {
    const ids = req.activeTrackIds;
    if (Array.isArray(ids) && this.started) {
      const text = ids.map((id) => this.textTracks.get(id)).filter(Boolean);
      this.shownSubtitle = text[0] || 'off';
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

  /**
   * A load completed. A stream's subtitle renditions become text tracks the
   * player has made: each is matched to its track by the ID the playlist
   * gives it (STABLE-RENDITION-ID) where the player keeps it, else by
   * order, as the playlist lists them in the order of the play's tracks.
   * Then the subtitle showing is set, since the player may pick its own.
   */
  onLoaded() {
    this.cleanQueue(true);
    const play = this.started;
    if (!play || play.delivery !== 'stream') return;
    const streamed = (play.tracks || []).filter((t) => t.type === 'subtitle' && t.delivery === 'stream');
    if (streamed.length === 0) return;
    let renditions = [];
    try {
      renditions = (this.player.getTextTracksManager().getTracks() || []).filter((t) => !this.textTracks.has(t.trackId));
    } catch { /* no text tracks */ }
    const byId = renditions.some((r) => streamed.some((t) => renditionCarries(r, t.trackId)));
    streamed.forEach((t, i) => {
      const r = byId ? renditions.find((x) => renditionCarries(x, t.trackId)) : renditions[i];
      if (r) this.textTracks.set(r.trackId, t.trackId);
    });
    const showing = this.shownSubtitle ?? selected(play.tracks, 'subtitle') ?? 'off';
    const castId = [...this.textTracks].find(([, id]) => id === showing)?.[0];
    this.setActiveText(castId === undefined ? [] : [castId]);
  }

  setActiveText(ids) {
    try { this.player.getTextTracksManager().setActiveByIds(ids); } catch { /* nothing loaded */ }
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
      const message = legacy.statusMessage({ type: 'kivo.status', ...this.status() }); // Migration (api-naming): remove after every client has updated past this release.
      this.context.sendCustomMessage(NAMESPACE, undefined, message);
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

  async backdropFor(work) {
    const img = work?.images?.backdrop || work?.images?.still;
    if (!img) return undefined;
    return this.image(img.id, BACKDROP_WIDTH).catch(() => undefined);
  }

  /** An image's object URL; the oldest are let go so a long cast doesn't fill the memory. */
  async image(id, width) {
    const url = await this.server.image(id, width);
    this.objectUrls.push(url);
    while (this.objectUrls.length > 24) URL.revokeObjectURL(this.objectUrls.shift());
    return url;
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

  clearInterval(name) {
    clearInterval(this[name]);
    this[name] = undefined;
  }
}

/** A LOAD's work: its contentId, or its entity's kivo://work/<id>. */
export function workOf(media) {
  if (media?.contentId) return media.contentId;
  const m = /^kivo:\/\/work\/(.+)$/.exec(media?.entity || '');
  return m ? m[1] : undefined;
}

/**
 * The play's settings from a LOAD's customData or a kivo.setQuality
 * message: the local quality, the remote quality and any other the sender
 * gives.
 */
export function settingsOf(custom) {
  const out = {};
  for (const k of ['localQuality', 'remoteQuality']) {
    if (custom?.[k] && typeof custom[k] === 'object') out[k] = custom[k];
  }
  for (const k of ['directPlay', 'burnSubtitles']) {
    if (typeof custom?.[k] === 'boolean') out[k] = custom[k];
  }
  return out;
}

/**
 * Whether a text track the player made from a rendition carries the track
 * ID trackId, in any of its own fields or its custom data.
 */
function renditionCarries(rendition, trackId) {
  return Object.values(rendition).includes(trackId) || Object.values(rendition.customData || {}).includes(trackId);
}

/**
 * The fallback code for the player's error, by the framework's detailed code
 * and the player's own error. A 500 is the server's answer that the
 * transcode failed, which loading the same play again would get again, so
 * it's the media's failure and not the network's.
 */
export function failureCode(detailed, error) {
  if (httpStatus(error) === 500) return 'mediaSourceError';
  if (detailed === 103) return 'mediaDecodeError';
  if (detailed === 105) return 'unsupported';
  if (detailed === 104 || (detailed >= 300 && detailed < 400)) return 'networkError';
  return 'mediaSourceError';
}

/**
 * The HTTP status of a request that failed with one, from Shaka's
 * BAD_HTTP_STATUS error (its data is the URL, then the status), as the
 * framework passes it on or nested in the error it caused.
 */
function httpStatus(error) {
  if (!error || typeof error !== 'object') return undefined;
  const code = error.shakaErrorCode ?? error.code;
  const data = error.shakaErrorData ?? error.data;
  if (code === 1001 && Array.isArray(data)) return data[1];
  return Array.isArray(data) ? data.map(httpStatus).find((s) => s !== undefined) : undefined;
}

function safeParse(s) {
  try { return JSON.parse(s); } catch { return undefined; }
}
