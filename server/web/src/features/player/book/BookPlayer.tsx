import { useSuspenseQuery } from "@tanstack/react-query";
import { lazy, type ReactNode, Suspense, useCallback, useEffect, useReducer, useRef, useState } from "react";
import type { WorkDetail } from "@/api/schemas";
import { currentUserQueries, useUpdateCurrentUser } from "@/api/users";
import type { PlayerController } from "@/features/player/engine/controller";
import { initialPlayerState, playerReducer } from "@/features/player/engine/reducer";
import { useEndedElsewhere } from "@/features/player/useEndedElsewhere";
import {
  type BookPlayback,
  BookPlaybackContext,
  type BookPlayer,
  BookPlayerContext,
  useBookPlayer,
} from "./useBookPlayer";

// The audio player for books is one audio element owned by the app shell,
// so a book keeps playing while you browse. It runs the same play machinery
// as the video player (PlayerController): plays, heartbeats, and a book's
// parts on one timeline. The controller and the player's screens load only
// once a book plays.

const MiniPlayer = lazy(() => import("./MiniPlayer").then((m) => ({ default: m.MiniPlayer })));

export function BookPlayerProvider({ children }: { children: ReactNode }) {
  const [state, dispatch] = useReducer(playerReducer, initialPlayerState);
  const [book, setBook] = useState<WorkDetail>();
  const audioRef = useRef<HTMLAudioElement>(null);
  const controllerRef = useRef<PlayerController | null>(null);
  // A newer play, close or unmount cancels a pending controller import.
  const loadId = useRef(0);
  const speed = useSuspenseQuery(currentUserQueries.current()).data.playback.bookSpeed ?? 1;
  const update = useUpdateCurrentUser();

  // Set the default rate too, because loading each part resets the rate to the default rate.
  useEffect(() => {
    const audio = audioRef.current;
    if (!audio) return;
    audio.defaultPlaybackRate = speed;
    audio.playbackRate = speed;
  }, [speed]);

  const play = (next: WorkDetail, positionMs?: number) => {
    const current = controllerRef.current;
    if (current?.started?.workId === next.id) {
      if (positionMs !== undefined) current.seek(positionMs);
      current.resume();
      return;
    }

    if (book?.id !== next.id) dispatch({ type: "reset" });
    setBook(next);
    const request = { workId: next.id, positionMs };
    if (current) {
      void current.play(request);
      return;
    }

    const id = ++loadId.current;
    void import("@/features/player/engine/controller").then(({ PlayerController }) => {
      const audio = audioRef.current;
      if (!audio || id !== loadId.current) return;
      const controller = new PlayerController(audio, dispatch, () => {}, { fallBack: false });
      controllerRef.current = controller;
      void controller.play(request);
    });
  };

  const dispose = useCallback(() => {
    loadId.current++;
    controllerRef.current?.dispose();
    controllerRef.current = null;
  }, []);

  // Signing out unmounts the provider.
  useEffect(() => dispose, [dispose]);

  const close = () => {
    dispose();
    setBook(undefined);
    dispatch({ type: "reset" });
  };

  useEndedElsewhere(state.play?.id, (id, message) => controllerRef.current?.playEnded(id, message));

  const player: BookPlayer = { book, play, close };
  const playback: BookPlayback = {
    state,
    speed,
    run: (command) => {
      const c = controllerRef.current;
      if (c) command(c);
    },
    setSpeed: (next) => {
      const audio = audioRef.current;
      if (audio) {
        audio.defaultPlaybackRate = next;
        audio.playbackRate = next;
      }
      update.mutate({ body: { playback: { bookSpeed: next } } });
    },
  };

  return (
    <BookPlayerContext value={player}>
      <BookPlaybackContext value={playback}>
        {children}
        {/* biome-ignore lint/a11y/useMediaCaption: a book has no captions. */}
        <audio ref={audioRef} preload="auto" hidden />
      </BookPlaybackContext>
    </BookPlayerContext>
  );
}

/** The docked mini player, shown while a book is loaded. The app shell places it. */
export function BookDock() {
  const { book } = useBookPlayer();
  if (!book) return null;
  return (
    <Suspense fallback={null}>
      <MiniPlayer />
    </Suspense>
  );
}
