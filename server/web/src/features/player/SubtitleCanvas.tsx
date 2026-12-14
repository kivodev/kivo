import { type RefObject, useEffect, useEffectEvent } from "react";
import { mediaUrl } from "@/api/playback";
import type { PlayTrack } from "@/api/schemas";
import { isTv } from "@/tv/flag";

type Props = {
  videoRef: RefObject<HTMLVideoElement | null>;
  layerRef: RefObject<HTMLDivElement | null>;
  /** How the chosen subtitle shows, as the play's tracks say. */
  shown: PlayTrack | undefined;
  onError: () => void;
};

/** The renderer that draws a subtitle delivered external over the video, for the codecs a text track can't show. */
export function canvasRenderer(track: PlayTrack | undefined): "ass" | "pgs" | undefined {
  if (track?.delivery !== "external") return undefined;
  if (track.codec === "ass") return "ass";
  return track.codec === "hdmv_pgs_subtitle" ? "pgs" : undefined;
}

/**
 * SubtitleCanvas draws an ASS or PGS subtitle file over the video. A
 * renderer owns its canvas and hands it to a worker, so each renderer gets a
 * new canvas inside the subtitle layer and removes it when it stops. The
 * renderers load only when a play shows one of them.
 */
export function SubtitleCanvas({ videoRef, layerRef, shown, onError }: Props) {
  const reportError = useEffectEvent(onError);
  const kind = canvasRenderer(shown);
  const url = kind && shown?.url;
  const fonts = kind === "ass" ? (shown?.fonts ?? []).join("\n") : "";

  useEffect(() => {
    const video = videoRef.current;
    const layer = layerRef.current;
    // The TV build reports that it draws neither, so the server burns them in. The flag is a constant, so the TV build leaves out the renderers' chunk.
    if (isTv) return;
    if (!video || !layer || !kind || !url) return;
    const canvas = document.createElement("canvas");
    // Just under full opacity keeps the browser compositing the canvas over
    // the video itself. Fully opaque, a GPU path in some Chromium builds on
    // Windows (seen in Brave) shows the canvas's transparent pixels as black
    // after a while, hiding the video behind the subtitles.
    const shown = "opacity-99";
    canvas.className = kind === "pgs" ? `absolute inset-0 size-full object-contain ${shown}` : `absolute ${shown}`;
    layer.append(canvas);
    let stop: (() => void) | undefined;
    let stopped = false;
    const dispose = () => {
      if (stopped) return;
      stopped = true;
      stop?.();
      canvas.remove();
    };
    const failed = () => {
      if (stopped) return;
      dispose();
      reportError();
    };
    void import("./engine/renderers")
      .then(({ drawAss, drawPgs }) => {
        if (stopped) return;
        stop =
          kind === "ass"
            ? drawAss(video, canvas, mediaUrl(url), fonts ? fonts.split("\n").map(mediaUrl) : [], failed)
            : drawPgs(video, canvas, mediaUrl(url), failed);
      })
      .catch(failed);
    return dispose;
  }, [videoRef, layerRef, kind, url, fonts]);

  return null;
}
