import JASSUB from "jassub";
import wasmUrl from "jassub/dist/wasm/jassub-worker.wasm?url";
import modernWasmUrl from "jassub/dist/wasm/jassub-worker-modern.wasm?url";
import jassubWorkerUrl from "jassub/dist/worker/worker.js?worker&url";
import { PgsRenderer } from "libpgs";
import pgsWorkerUrl from "libpgs/dist/libpgs.worker.js?url";
import fallbackCjkUrl from "@/features/player/fonts/kivo-fallback-cjk.woff2?url";
import fallbackLatinUrl from "@/features/player/fonts/kivo-fallback-latin-400.woff2?url";
import fallbackLatinBoldUrl from "@/features/player/fonts/kivo-fallback-latin-700.woff2?url";

// The subtitle renderers for files the browser can't show as text tracks.
// JASSUB (libass in WebAssembly, in a worker) draws styled ASS with the
// file's fonts, and libpgs draws PGS pictures. Each draws on its own canvas
// over the video, kept in step with the video's time. This module is loaded
// only when a play shows one of them.

/** Stops a renderer and removes its canvas. */
export type StopRenderer = () => void;

/**
 * The family name of the bundled fallback fonts (see fonts/OFL.txt). It
 * holds Arimo, which is metric-compatible with Arial, for Latin, Greek and
 * Cyrillic. It also holds a subset of Noto Sans JP for kana and common kanji
 * and hanzi, renamed into the same family. When the file doesn't carry a
 * font, libass draws the text in its default family and picks among that
 * family's fonts by glyph.
 */
const fallbackFamily = "Kivo Fallback";
const fallbackFonts = [fallbackLatinUrl, fallbackLatinBoldUrl, fallbackCjkUrl].map(
  (u) => new URL(u, location.href).href,
);

/**
 * Draws an ASS file with its styling. The file's fonts and the fallback
 * fonts load before the first frame. The browser caches every font
 * permanently.
 */
export function drawAss(
  video: HTMLVideoElement,
  canvas: HTMLCanvasElement,
  url: string,
  fonts: readonly string[],
  failed: () => void,
): StopRenderer {
  const instance = new JASSUB({
    canvas,
    subUrl: url,
    workerUrl: jassubWorkerUrl,
    wasmUrl,
    modernWasmUrl,
    fonts: [...fonts, ...fallbackFonts],
    defaultFont: fallbackFamily,
    // Nothing loads by name later, because every font is loaded above.
    availableFonts: {},
    // Never ask for the viewer's own fonts, nor look any up online.
    queryFonts: false,
  });
  let ready = false;
  // Passing video to the constructor starts setVideo without observing its rejection.
  void instance.setVideo(video).then(() => {
    ready = true;
  }, failed);
  // A paused video hands the same frame on every tick: it is drawn once.
  let drawn = "";
  const stopClock = frameClock(video, (frame) => {
    const key = `${frame.mediaTime} ${frame.width}x${frame.height}`;
    if (!ready || key === drawn) return;
    drawn = key;
    void instance.manualRender(frame).catch(failed);
  });
  return () => {
    stopClock();
    // Destroy awaits the same ready promise, whose failure was already reported.
    void instance.destroy().catch(() => {});
  };
}

/** Draws a PGS file's pictures. */
export function drawPgs(
  video: HTMLVideoElement,
  canvas: HTMLCanvasElement,
  url: string,
  failed: () => void,
): StopRenderer {
  const renderer = new PgsRenderer({ video, canvas, subUrl: url, workerUrl: pgsWorkerUrl, aspectRatio: "contain" });
  void renderer.ready.catch(failed);
  return () => renderer.dispose();
}

// Safari's own HLS player never calls requestVideoFrameCallback, which
// JASSUB draws on, so a renderer there would never draw. frameClock stands
// in. While no frame callback has come for a while, it hands the renderer
// the video's current time and size on each animation frame.

/** What a renderer needs to draw the frame on screen. */
export type Frame = { mediaTime: number; expectedDisplayTime: number; width: number; height: number };

/** How long without a frame callback before the clock takes over. */
const quietMs = 250;

/** Calls draw for each frame the browser doesn't report itself. It returns a function that stops it. */
export function frameClock(video: HTMLVideoElement, draw: (frame: Frame) => void): () => void {
  let lastFrame = 0;
  let stopped = false;
  let raf = 0;
  const onFrame = () => {
    if (stopped) return;
    lastFrame = performance.now();
    video.requestVideoFrameCallback(onFrame);
  };
  if ("requestVideoFrameCallback" in video) video.requestVideoFrameCallback(onFrame);
  const tick = (now: number) => {
    if (stopped) return;
    if (now - lastFrame > quietMs && video.videoWidth > 0) {
      draw({
        mediaTime: video.currentTime,
        expectedDisplayTime: now,
        width: video.videoWidth,
        height: video.videoHeight,
      });
    }
    raf = requestAnimationFrame(tick);
  };
  raf = requestAnimationFrame(tick);
  return () => {
    stopped = true;
    cancelAnimationFrame(raf);
  };
}
