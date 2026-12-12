import { useEffect, useEffectEvent, useSyncExternalStore } from "react";
import { subtitlesOff } from "@/api/playback";
import type { PlayerState } from "@/features/player/engine/reducer";
import { castLink, unavailableCast } from "./castSession";

/**
 * The page's Cast session. It loads Google's sender library on first use.
 * A TV casts nothing, so its build has none; the flag is read directly
 * rather than isTv, which the bundler wouldn't drop the session for.
 */
export const useCast = import.meta.env.VITE_KIVO_TV === "1" ? useUnavailableCast : useWebCast;

function useUnavailableCast() {
  return unavailableCast;
}

function useWebCast() {
  useEffect(() => castLink.start(), []);
  return useSyncExternalStore(castLink.subscribe, castLink.getSnapshot);
}

/** A new Cast session picks up the latest local position and track choices. */
export function useCastHandoff(state: PlayerState, autoplayCount: number) {
  const local = useEffectEvent(
    () =>
      state.play && {
        workId: state.play.workId,
        versionId: state.play.versionId,
        audioTrackId: state.audioTrackId,
        subtitleTrackId: state.subtitleTrackId ?? subtitlesOff,
        positionMs: state.positionMs,
        autoplayCount,
      },
  );
  useEffect(() => {
    if (import.meta.env.VITE_KIVO_TV === "1") return;
    castLink.setLocal(() => local());
    return () => castLink.setLocal(undefined);
  }, []);
}
