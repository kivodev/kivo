import { createContext, use } from "react";
import type { WorkDetail } from "@/api/schemas";
import type { PlayerController } from "@/features/player/engine/controller";
import type { PlayerState } from "@/features/player/engine/reducer";

export type BookPlayer = {
  book: WorkDetail | undefined;
  /**
   * Plays a book from the resume position, or from a position on its
   * timeline such as a chapter's start. If the book is already loaded, it
   * seeks there.
   */
  play: (book: WorkDetail, positionMs?: number) => void;
  /** Stops the book, saving its position, and closes the player. */
  close: () => void;
};

export type BookPlayback = {
  state: PlayerState;
  /** The user's speed for books. */
  speed: number;
  /** Runs a command on the loaded book's controller. */
  run: (command: (controller: PlayerController) => void) => void;
  /** Sets the user's speed for books, on every client. */
  setSpeed: (speed: number) => void;
};

export const BookPlayerContext = createContext<BookPlayer | null>(null);
export const BookPlaybackContext = createContext<BookPlayback | null>(null);

/** The loaded book and actions to start or close it. Stable across playback ticks. */
export function useBookPlayer(): BookPlayer {
  const player = use(BookPlayerContext);
  if (!player) throw new Error("useBookPlayer outside BookPlayerProvider");
  return player;
}

/** Live playback state, speed, and controller commands for the loaded book. */
export function useBookPlayback(): BookPlayback {
  const playback = use(BookPlaybackContext);
  if (!playback) throw new Error("useBookPlayback outside BookPlayerProvider");
  return playback;
}
