// Subtitle tracks on Cast: external WebVTT tracks built at LOAD time,
// HLS stream renditions matched once the player loads, and in-place switching.

import { selected } from './status.js';

function trackInfo(work, trackId) {
  for (const v of work?.versions || []) {
    const t = v.tracks?.find((x) => x.id === trackId);
    if (t) return t;
  }
  return undefined;
}

/**
 * Builds Cast TEXT Track objects for the play's external WebVTT subtitle files.
 * Returns the tracks array, the Cast track ID → play track ID map, and the
 * active Cast track ID (if one is selected).
 */
export function buildExternalTracks(cf, started, work, server) {
  const m = cf.messages;
  const textTracks = new Map();
  const tracks = [];
  let activeTrackId;
  const subtitle = selected(started.tracks || [], 'subtitle');
  for (const s of started.tracks || []) {
    if (s.type !== 'subtitle' || s.delivery !== 'external' || s.codec !== 'webvtt' || !s.url) continue;
    const castId = tracks.length + 1;
    const t = new m.Track(castId, m.TrackType.TEXT);
    t.trackContentId = server.url(s.url);
    t.trackContentType = 'text/vtt';
    t.subtype = m.TextTrackType.SUBTITLES;
    const info = trackInfo(work, s.trackId);
    if (info?.language) t.language = info.language;
    t.name = info?.name || info?.language || `Subtitles ${castId}`;
    tracks.push(t);
    textTracks.set(castId, s.trackId);
    if (s.trackId === subtitle) activeTrackId = castId;
  }
  return { tracks, textTracks, activeTrackId };
}

/**
 * Shows a subtitle choice as its delivery says, if it has one the player
 * shows: off, a burned-in subtitle (already in the picture), a subtitle
 * file or a rendition of the stream. False when it needs a new play.
 */
export function showSubtitleTrack(player, started, textTracks, trackId) {
  const track = (started.tracks || []).find((t) => t.type === 'subtitle' && t.trackId === trackId);
  switch (track?.delivery) {
    case 'none':
      setActiveText(player, []);
      return true;
    case 'burn':
      return true;
    case 'external':
    case 'stream': {
      const castId = castIdFor(textTracks, trackId);
      if (castId === undefined) return false;
      setActiveText(player, [castId]);
      return true;
    }
    default:
      return false;
  }
}

/**
 * Matches an HLS stream's subtitle renditions (after PLAYER_LOAD_COMPLETE) to
 * the play's streamed subtitle tracks by STABLE-RENDITION-ID where exposed,
 * else by playlist order, and activates the currently chosen subtitle.
 */
export function matchStreamRenditions(player, started, shownSubtitle, textTracks) {
  if (!started || started.delivery !== 'stream') return;
  const streamed = (started.tracks || []).filter((t) => t.type === 'subtitle' && t.delivery === 'stream');
  if (streamed.length === 0) return;
  let renditions = [];
  try {
    renditions = (player.getTextTracksManager().getTracks() || []).filter((t) => !textTracks.has(t.trackId));
  } catch { /* no text tracks */ }
  const byId = renditions.some((r) => streamed.some((t) => renditionCarries(r, t.trackId)));
  streamed.forEach((t, i) => {
    const r = byId ? renditions.find((x) => renditionCarries(x, t.trackId)) : renditions[i];
    if (r) textTracks.set(r.trackId, t.trackId);
  });
  const showing = shownSubtitle ?? selected(started.tracks, 'subtitle') ?? 'off';
  const castId = castIdFor(textTracks, showing);
  setActiveText(player, castId === undefined ? [] : [castId]);
}

/** Resolves a stock sender's activeTrackIds to the shown subtitle track ID, or 'off'. */
export function selectedTextTrack(activeTrackIds, textTracks) {
  const text = activeTrackIds.map((id) => textTracks.get(id)).filter(Boolean);
  return text[0] || 'off';
}

export function setActiveText(player, ids) {
  try { player.getTextTracksManager().setActiveByIds(ids); } catch { /* nothing loaded */ }
}

function castIdFor(textTracks, trackId) {
  return [...textTracks].find(([, id]) => id === trackId)?.[0];
}

/**
 * Whether a text track the player made from a rendition carries the track
 * ID trackId, in any of its own fields or its custom data.
 */
function renditionCarries(rendition, trackId) {
  return Object.values(rendition).includes(trackId) || Object.values(rendition.customData || {}).includes(trackId);
}
