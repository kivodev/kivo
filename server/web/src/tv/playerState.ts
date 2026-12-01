import { useSyncExternalStore } from "react";

let active = false;
const listeners = new Set<() => void>();

/**
 * Sets whether the video player is currently mounted and live (not showing an
 * error) on TV. While active, the TV shell pauses spatial navigation and Back
 * so the player's own key dispatcher owns every key.
 */
export function setTvPlayerActive(next: boolean) {
  if (active === next) return;
  active = next;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/** Whether the video player currently owns the TV remote. */
export function useTvPlayerActive(): boolean {
  return useSyncExternalStore(subscribe, () => active);
}
