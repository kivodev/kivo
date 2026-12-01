import { useEffect, useSyncExternalStore } from "react";
import { isTv } from "./flag";

let holders = 0;
const listeners = new Set<() => void>();

function notify() {
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/**
 * Claims ownership of the TV remote while `active` is true and this component
 * is mounted. While any holder is active, the TV shell pauses spatial
 * navigation and Back so the player's own key dispatcher owns every key.
 */
export function useOwnTvRemote(active: boolean) {
  const claim = isTv && active;
  useEffect(() => {
    if (!claim) return;
    const wasActive = holders > 0;
    holders++;
    if (!wasActive) notify();
    return () => {
      if (holders > 0) {
        holders--;
        if (holders === 0) notify();
      }
    };
  }, [claim]);
}

/** Whether the video player currently owns the TV remote. */
export function useTvPlayerActive(): boolean {
  return useSyncExternalStore(subscribe, () => holders > 0);
}

/** Releases all TV remote holders, for test teardown (`stopTv`). */
export function resetTvPlayerActive() {
  if (holders === 0) return;
  holders = 0;
  notify();
}
