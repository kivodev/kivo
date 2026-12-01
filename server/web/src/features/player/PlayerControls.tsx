import { type RefObject, useEffect, useRef } from "react";
import type { PlayStarted, PlayTrack, QualityRequest, Version } from "@/api/schemas";
import { isTv } from "@/tv/flag";
import { AudioSubtitlesMenu, audioSubtitles } from "./AudioSubtitlesMenu";
import { CastButton } from "./cast/CastButton";
import { PlaybackSettingsMenu } from "./PlaybackSettingsMenu";
import { TopBar, WindowButtons } from "./PlayerOverlays";
import { ScrubBar } from "./ScrubBar";
import { StreamInfo } from "./StreamInfo";
import { Transport } from "./Transport";
import { useEndsAt } from "./useEndsAt";
import type { PlayerMenuName } from "./usePlayerMenus";
import { VolumeControl } from "./VolumeControl";

type Props = {
  visible: boolean;
  remote: boolean;
  title: string;
  play: PlayStarted | undefined;
  version: Version | undefined;
  versions: Version[];
  episode: boolean;
  hasPrevious: boolean;
  hasNext: boolean;
  live: boolean;
  paused: boolean;
  positionMs: number;
  scrubTarget: number | undefined;
  audioTrackId: string | undefined;
  subtitle: string;
  shownSubtitle: PlayTrack | undefined;
  quality: QualityRequest | undefined;
  speed: number;
  fullscreen: boolean;
  menu: PlayerMenuName | undefined;
  videoRef: RefObject<HTMLVideoElement | null>;
  thumbRef: RefObject<HTMLInputElement | null>;
  playRef: RefObject<HTMLButtonElement | null>;
  transportRef: RefObject<HTMLDivElement | null>;
  onExit: () => void;
  onSeek: (positionMs: number) => void;
  onPrevious: () => void;
  onSkip: (deltaMs: number) => void;
  onTogglePlay: () => void;
  onNext: () => void;
  onAudio: (trackId: string) => void;
  onSubtitle: (trackId: string) => void;
  onSearchSubtitles: () => void;
  onDialogueBoost: (on: boolean) => void;
  onQuality: (quality: QualityRequest | undefined) => void;
  onVersion: (versionId: string) => void;
  onSpeed: ((speed: number) => void) | undefined;
  onOpenMenu: (menu: PlayerMenuName) => void;
  onMenuOpenChange: (name: PlayerMenuName) => (isOpen: boolean) => void;
  onFullscreen: () => void;
  onPictureInPicture: () => void;
};

/**
 * The controls overlay over the video: top bar, scrub bar, transport row,
 * audio/subtitle/settings/stream-info menus, Cast and window buttons.
 */
export function PlayerControls({
  visible,
  remote,
  title,
  play,
  version,
  versions,
  episode,
  hasPrevious,
  hasNext,
  live,
  paused,
  positionMs,
  scrubTarget,
  audioTrackId,
  subtitle,
  shownSubtitle,
  quality,
  speed,
  fullscreen,
  menu,
  videoRef,
  thumbRef,
  playRef,
  transportRef,
  onExit,
  onSeek,
  onPrevious,
  onSkip,
  onTogglePlay,
  onNext,
  onAudio,
  onSubtitle,
  onSearchSubtitles,
  onDialogueBoost,
  onQuality,
  onVersion,
  onSpeed,
  onOpenMenu,
  onMenuOpenChange,
  onFullscreen,
  onPictureInPicture,
}: Props) {
  const endsAt = useEndsAt(play && play.durationMs - positionMs, speed, 1000);
  const tracks =
    play &&
    audioSubtitles(play, version, {
      canSearch: version?.parts[0] !== undefined,
    });
  // The stream info opens over the menus' buttons, from the gear or from the Info key.
  const menusRef = useRef<HTMLDivElement>(null);

  // On TV the browser draws text subtitles at the foot of the picture,
  // under the controls. While they show, the subtitles lift clear of them
  // (index.css) by this much: from the screen's foot to the top of the scrub
  // bar, below the controls' gradient.
  const controlsRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const controls = controlsRef.current;
    const player = controls?.closest<HTMLElement>('[data-part="player"]');
    if (!isTv || !controls || !player) return;
    const observer = new ResizeObserver(() => {
      const top = controls.getBoundingClientRect().top + Number.parseFloat(getComputedStyle(controls).paddingTop);
      player.style.setProperty("--player-cue-lift", `${Math.max(0, player.getBoundingClientRect().bottom - top)}px`);
    });
    observer.observe(controls);
    return () => observer.disconnect();
  }, []);

  return (
    <div
      inert={!visible}
      data-surface
      className={`absolute inset-0 flex flex-col justify-between pr-(--layout-safe-area-right) pb-(--layout-safe-area-bottom) pl-(--layout-safe-area-left) transition-opacity tv:px-(--layout-tv-overscan-x) tv:py-(--layout-tv-overscan-y) ${visible ? "opacity-100" : "opacity-0"}`}
    >
      <TopBar remote={remote} title={title} onExit={onExit} />

      <div
        ref={controlsRef}
        data-part="player-controls"
        className="flex flex-col gap-2 bg-linear-to-t from-player-scrim to-transparent px-4 pt-16 pb-4"
      >
        {/* Until the play arrives, an empty row holds the scrub bar's height. */}
        {play ? (
          <ScrubBar
            play={play}
            positionMs={positionMs}
            target={scrubTarget}
            thumbRef={thumbRef}
            endsAt={endsAt}
            onSeek={onSeek}
          />
        ) : (
          <div aria-hidden="true" className="h-6" />
        )}
        {/*
          The transport in the middle: the volume to its left, the track
          menus and the window's buttons to its right. On a phone the
          transport has a row of its own.
        */}
        <div ref={transportRef} className="flex flex-wrap items-center gap-y-2">
          <div className="flex flex-1 basis-0 items-center">{!remote && <VolumeControl videoRef={videoRef} />}</div>
          <Transport
            episode={episode}
            hasPrevious={hasPrevious}
            hasNext={hasNext}
            live={live}
            paused={paused}
            playRef={playRef}
            onPrevious={onPrevious}
            onSkip={onSkip}
            onTogglePlay={onTogglePlay}
            onNext={onNext}
          />
          <div className="flex flex-1 basis-0 items-center justify-end gap-1">
            {play && (
              <div ref={menusRef} data-part="track-menus" className="flex items-center gap-1">
                {tracks && (
                  <AudioSubtitlesMenu
                    choices={tracks}
                    audioTrackId={audioTrackId}
                    subtitle={subtitle}
                    keepOpen={remote}
                    onAudio={onAudio}
                    onSubtitle={onSubtitle}
                    onSearchSubtitles={onSearchSubtitles}
                    onDialogueBoost={onDialogueBoost}
                    isOpen={menu === "tracks"}
                    onOpenChange={onMenuOpenChange("tracks")}
                  />
                )}
                <PlaybackSettingsMenu
                  play={play}
                  version={version}
                  versions={versions}
                  quality={quality}
                  speed={speed}
                  hasTracks={tracks !== undefined}
                  onTracks={() => onOpenMenu("tracks")}
                  onQuality={onQuality}
                  onVersion={onVersion}
                  onSpeed={onSpeed}
                  onStreamInfo={() => onOpenMenu("info")}
                  isOpen={menu === "settings"}
                  onOpenChange={onMenuOpenChange("settings")}
                />
                <StreamInfo
                  play={play}
                  version={version}
                  quality={quality}
                  subtitle={shownSubtitle}
                  isOpen={menu === "info"}
                  onOpenChange={onMenuOpenChange("info")}
                  anchorRef={menusRef}
                />
              </div>
            )}
            {!remote && <CastButton />}
            {!remote && (
              <WindowButtons
                fullscreen={fullscreen}
                live={live}
                onFullscreen={onFullscreen}
                onPictureInPicture={onPictureInPicture}
              />
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
