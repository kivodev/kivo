import { useEffect, useSyncExternalStore } from "react";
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
