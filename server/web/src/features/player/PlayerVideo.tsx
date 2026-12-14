import { useLingui } from "@lingui/react/macro";
import { type RefObject, useEffect, useRef } from "react";
import { mediaUrl } from "@/api/playback";
import type { PlayTrack, Track } from "@/api/schemas";
import { toast } from "@/components/Toast";
import { isTv } from "@/tv/flag";
import { isMediaTrack } from "./engine/engineTypes";
import { canvasRenderer, SubtitleCanvas } from "./SubtitleCanvas";

type Props = {
  videoRef: RefObject<HTMLVideoElement | null>;
  /** The chosen subtitle track's ID, or `off`. */
  subtitle: string | undefined;
  subtitleTrack: Track | undefined;
  /** How the chosen subtitle shows, as the play's tracks say. */
  shown: PlayTrack | undefined;
};

/**
 * PlayerVideo is the picture: the video with the chosen subtitle as a text
 * track, or drawn over it by the renderers.
 */
export function PlayerVideo({ videoRef, subtitle, subtitleTrack, shown }: Props) {
  const { t } = useLingui();
  const layerRef = useRef<HTMLDivElement>(null);
  const subtitleFailed = () => toast({ title: t`Couldn’t display subtitles.`, tone: "danger" });
  const textTrackUrl = shown?.delivery === "external" && !canvasRenderer(shown) ? shown.url : undefined;

  // Enable the <track> element explicitly so both browser cues and AVPlay's cue mirror render it.
  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    for (const track of Array.from(video.textTracks)) {
      if (!isMediaTrack(track)) track.mode = textTrackUrl ? "showing" : "disabled";
    }
  }, [videoRef, textTrackUrl]);

  return (
    <>
      {/* biome-ignore lint/a11y/useMediaCaption: captions come from the chosen subtitle, shown as a text track, by the stream or by the renderers. */}
      <video ref={videoRef} playsInline data-surface className="absolute inset-0 size-full bg-player object-contain">
        {textTrackUrl && (
          <track
            key={textTrackUrl}
            id={`subtitle-${subtitle}`}
            kind="subtitles"
            onErrorCapture={subtitleFailed}
            src={mediaUrl(textTrackUrl)}
            srcLang={subtitleTrack?.language}
            label={subtitleTrack?.title ?? subtitleTrack?.language ?? t`Subtitles`}
          />
        )}
      </video>
      {/* Subtitle layer stays mounted before controls and menus; AVPlay mounts its cue box here on Samsung TVs. */}
      <div ref={layerRef} data-part="subtitle-layer" className="pointer-events-none absolute inset-0">
        {!isTv && <SubtitleCanvas videoRef={videoRef} layerRef={layerRef} shown={shown} onError={subtitleFailed} />}
      </div>
    </>
  );
}
