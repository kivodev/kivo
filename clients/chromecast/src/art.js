// Artwork fetching with a bounded object-URL cache so a long cast doesn't
// leak memory on a TV.

const BACKDROP_WIDTH = 1920;
const STILL_WIDTH = 640;
const IDLE_BACKDROPS = 6;
const MAX_OBJECT_URLS = 24;

export class ArtCache {
  constructor() {
    this.objectUrls = [];
  }

  /** Fetches an image as an object URL, revoking the oldest once the cache is full. */
  async image(server, id, width) {
    const url = await server.image(id, width);
    this.objectUrls.push(url);
    while (this.objectUrls.length > MAX_OBJECT_URLS) URL.revokeObjectURL(this.objectUrls.shift());
    return url;
  }

  /** The backdrop (or still) for the loading screen. */
  async backdropFor(server, work) {
    const img = work?.images?.backdrop || work?.images?.still;
    if (!img || !server) return undefined;
    return this.image(server, img.id, BACKDROP_WIDTH).catch(() => undefined);
  }

  /** The still (or backdrop) for an up-next episode card. */
  async stillFor(server, work) {
    const img = work?.images?.still || work?.images?.backdrop;
    if (!img || !server) return undefined;
    return this.image(server, img.id, STILL_WIDTH).catch(() => undefined);
  }

  /** The cast token's user's recently added backdrops for the idle screen. */
  async idleBackdrops(server) {
    if (!server) return [];
    const home = await server.home();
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
      const url = await this.image(server, id, BACKDROP_WIDTH).catch(() => undefined);
      if (url) urls.push(url);
    }
    return urls;
  }
}
