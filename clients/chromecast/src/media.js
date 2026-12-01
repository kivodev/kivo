// Cast LOAD media building, track metadata lookup, and error classification.

import { PROTOCOL } from './config.js';
import { buildExternalTracks } from './subtitles.js';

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

/** Cast metadata for a work (TV show episode or movie). */
export function buildMetadata(cf, work) {
  const m = cf.messages;
  if (work?.episode) {
    const md = new m.TvShowMediaMetadata();
    md.title = work.title;
    md.seriesTitle = work.episode.seriesTitle;
    md.season = work.episode.seasonNumber;
    md.episode = work.episode.number;
    return md;
  }
  const md = new m.MovieMediaMetadata();
  md.title = work?.title || '';
  if (work?.year) md.releaseDate = String(work.year);
  return md;
}

/** The MIME type of a file-delivered play's container. */
export function fileType(work, versionId) {
  const v = work?.versions?.find((x) => x.id === versionId);
  return v?.container?.includes('webm') && !v.container.includes('mp4') ? 'video/webm' : 'video/mp4';
}

/**
 * Fills a LOAD request with the play: its media URL, format, start, metadata
 * and external WebVTT subtitle tracks. Returns the Cast track ID → play track ID map.
 */
export function applyPlay(cf, req, started, work, server) {
  const m = cf.messages;
  const media = req.media || (req.media = new m.MediaInformation());
  media.contentId = started.workId;
  media.contentUrl = server.url(started.url);
  media.streamType = m.StreamType.BUFFERED;
  if (started.delivery === 'stream') {
    media.contentType = 'application/x-mpegurl';
    media.hlsSegmentFormat = m.HlsSegmentFormat.FMP4;
    media.hlsVideoSegmentFormat = m.HlsVideoSegmentFormat.FMP4;
  } else {
    media.contentType = fileType(work, started.versionId);
  }
  media.duration = started.durationMs / 1000;
  const images = media.metadata?.images;
  media.metadata = buildMetadata(cf, work);
  if (images) media.metadata.images = images;
  media.customData = { protocol: PROTOCOL };

  const { tracks, textTracks, activeTrackId } = buildExternalTracks(cf, started, work, server);
  media.tracks = tracks;
  req.activeTrackIds = activeTrackId ? [activeTrackId] : [];
  req.currentTime = started.startMs / 1000;
  req.autoplay = true;
  return textTracks;
}

/** Builds a LOAD request for a play already started by the receiver. */
export function preparedLoadRequest(cf, workId, key) {
  const m = cf.messages;
  const req = new m.LoadRequestData();
  req.media = new m.MediaInformation();
  req.media.contentId = workId;
  req.media.customData = { protocol: PROTOCOL, prepared: key };
  return req;
}

/** A Cast LOAD_FAILED ErrorData for a refused or failed LOAD. */
export function loadError(cf) {
  const m = cf.messages;
  const err = new m.ErrorData(m.ErrorType.LOAD_FAILED);
  err.reason = m.ErrorReason.INVALID_REQUEST;
  return err;
}
