import { useLingui } from "@lingui/react/macro";
import { type RefObject, useEffect, useRef } from "react";
import { mediaUrl } from "@/api/playback";
import type { PlayTrack, Track } from "@/api/schemas";
import { isTv } from "@/tv/flag";
import { canvasRenderer } from "./useTrackChoices";

type Props = {
  videoRef: RefObject<HTMLVideoElement | null>;
  /** The chosen subtitle track's ID, or `off`. */
  subtitle: string | undefined;
  /** The chosen subtitle's WebVTT file, when the browser shows it as a text track. */
  textTrackUrl: string | undefined;
  subtitleTrack: Track | undefined;
  /** How the chosen subtitle shows, as the play's tracks say. */
  shown: PlayTrack | undefined;
};

/**
 * PlayerVideo is the picture: the video with the chosen subtitle as a text
 * track, or drawn over it by the renderers.
 */
export function PlayerVideo({ videoRef, subtitle, textTrackUrl, subtitleTrack, shown }: Props) {
  const { t } = useLingui();
  return (
    <>
      {/* biome-ignore lint/a11y/useMediaCaption: captions come from the chosen subtitle, shown as a text track, by the stream or by the renderers. */}
      <video ref={videoRef} playsInline data-surface className="absolute inset-0 size-full bg-player object-contain">
        {textTrackUrl && (
          <track
            key={textTrackUrl}
            id={`subtitle-${subtitle}`}
            kind="subtitles"
            src={mediaUrl(textTrackUrl)}
            srcLang={subtitleTrack?.language}
            label={subtitleTrack?.title ?? subtitleTrack?.language ?? t`Subtitles`}
          />
        )}
      </video>
      <SubtitleCanvas videoRef={videoRef} shown={shown} />
    </>
  );
}

/**
 * SubtitleCanvas draws an ASS or PGS subtitle file over the video. A
 * renderer owns its canvas and hands it to a worker, so each renderer gets a
 * new canvas inside this layer and removes it when it stops. The renderers
 * load only when a play shows one of them.
 */
function SubtitleCanvas({
  videoRef,
  shown,
}: {
  videoRef: RefObject<HTMLVideoElement | null>;
  shown: PlayTrack | undefined;
}) {
  const layerRef = useRef<HTMLDivElement>(null);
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
    const composited = "opacity-99";
    canvas.className =
      kind === "pgs" ? `absolute inset-0 size-full object-contain ${composited}` : `absolute ${composited}`;
    layer.append(canvas);
    let stop: (() => void) | undefined;
    let stopped = false;
    void import("./engine/renderers").then(({ drawAss, drawPgs }) => {
      if (stopped) return;
      stop =
        kind === "ass"
          ? drawAss(video, canvas, mediaUrl(url), fonts ? fonts.split("\n").map(mediaUrl) : [])
          : drawPgs(video, canvas, mediaUrl(url));
    });
    return () => {
      stopped = true;
      stop?.();
      canvas.remove();
    };
  }, [videoRef, kind, url, fonts]);

  return <div ref={layerRef} data-part="subtitle-layer" className="pointer-events-none absolute inset-0" />;
}
