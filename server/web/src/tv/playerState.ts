// Whether the video player owns the TV remote. While it does, the shell
// pauses spatial navigation and its own Back, so every key reaches the
// player's key handling.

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

/** Takes the TV remote for the player while `active` is true and the caller is mounted. */
export function useOwnTvRemote(active: boolean) {
  const claim = isTv && active;
  useEffect(() => {
    if (!claim) return;
    if (holders++ === 0) notify();
    return () => {
      if (--holders === 0) notify();
    };
  }, [claim]);
}

/** Whether the player owns the TV remote now. */
export function useTvPlayerActive(): boolean {
  return useSyncExternalStore(subscribe, () => holders > 0);
}
