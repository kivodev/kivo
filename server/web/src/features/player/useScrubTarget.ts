import { useState } from "react";
import type { PlayStarted } from "@/api/schemas";
import type { PlayerController } from "./engine/controller";
import { scrubStepMs } from "./keys";

type Options = {
  play: PlayStarted | undefined;
  live: boolean;
  positionMs: number;
  paused: boolean;
  /** Shows the controls. */
  reveal: () => void;
  run: (command: (controller: PlayerController) => void) => void;
};

/**
 * useScrubTarget tracks where a remote's Left and Right have moved the scrub
 * bar. Presses add up. The first press pauses playback, and nothing seeks
 * until commit, which seeks to the target. Cancel drops it where playback
 * stands. Either plays on if it played before the scrub.
 */
export function useScrubTarget({ play, live, positionMs, paused, reveal, run }: Options) {
  const [scrub, setScrub] = useState<{ target: number; wasPlaying: boolean }>();
  const move = (deltaMs: number) => {
    reveal();
    if (!play || !live) return;
    const wasPlaying = scrub ? scrub.wasPlaying : !paused;
    if (!scrub && wasPlaying) run((c) => c.pause());
    const from = scrub?.target ?? positionMs;
    setScrub({ target: Math.min(play.durationMs, Math.max(0, from + deltaMs)), wasPlaying });
  };
  return {
    target: scrub?.target,
    /** A step back or forward, longer as the key is held. */
    scrub: (direction: -1 | 1, repeatCount: number) => move(direction * scrubStepMs(repeatCount)),
    /** Back 10 or forward 30 seconds, from the target while there is one and otherwise from the position. */
    skipBy: (deltaMs: number) => {
      if (scrub) return move(deltaMs);
      reveal();
      run((c) => c.skip(deltaMs));
    },
    /**
     * Seeks to the target, if there is one, and returns whether there was.
     * It plays on if `andPlay`, which is whether it played before the scrub
     * unless given.
     */
    commit: (andPlay = scrub?.wasPlaying) => {
      if (!scrub) return false;
      setScrub(undefined);
      run((c) => {
        c.seek(scrub.target);
        if (andPlay) c.resume();
      });
      return true;
    },
    /** Drops the target without seeking, playing on if it played before, and returns whether there was one. */
    cancel: () => {
      if (!scrub) return false;
      setScrub(undefined);
      if (scrub.wasPlaying) run((c) => c.resume());
      return true;
    },
  };
}
