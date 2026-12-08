import { useSuspenseQuery } from "@tanstack/react-query";
import { lazy, type ReactNode, Suspense, useEffect, useEffectEvent, useReducer, useRef, useState } from "react";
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
  // Counts closes and the unmount, so a player whose code loads after one doesn't start.
  const closes = useRef(0);
  // Counts play calls so a slower dynamic import doesn't start an earlier book over a newer one.
  const playGen = useRef(0);
  const speed = useSuspenseQuery(currentUserQueries.current()).data.playback.bookSpeed ?? 1;
  const update = useUpdateCurrentUser();

  // Set the default rate too, because loading each part resets the rate to the default rate.
  useEffect(() => {
    const audio = audioRef.current;
    if (!audio) return;
    audio.defaultPlaybackRate = speed;
    audio.playbackRate = speed;
  }, [speed]);

  const controller = async (): Promise<PlayerController | undefined> => {
    const audio = audioRef.current;
    if (!audio) return undefined;
    if (!controllerRef.current) {
      const opened = closes.current;
      const { PlayerController } = await import("@/features/player/engine/controller");
      if (closes.current !== opened) return undefined;
      controllerRef.current ??= new PlayerController(audio, dispatch, () => {}, { fallBack: false });
    }
    return controllerRef.current;
  };

  const play = (next: WorkDetail, positionMs?: number) => {
    const current = controllerRef.current;
    if (book?.id === next.id && current?.started) {
      if (positionMs !== undefined) current.seek(positionMs);
      current.resume();
      return;
    }
    const gen = ++playGen.current;
    if (book?.id !== next.id) dispatch({ type: "reset" });
    setBook(next);
    void controller().then((c) => {
      if (gen !== playGen.current) return;
      void c?.play({ workId: next.id, positionMs });
    });
  };

  const close = () => {
    playGen.current++;
    closes.current++;
    controllerRef.current?.dispose();
    controllerRef.current = null;
    setBook(undefined);
    dispatch({ type: "reset" });
  };

  useEndedElsewhere(state.play?.id, (id, message) => controllerRef.current?.playEnded(id, message));

  // Signing out unmounts the provider, which stops the play and releases listeners.
  const dispose = useEffectEvent(() => {
    playGen.current++;
    closes.current++;
    controllerRef.current?.dispose();
  });
  useEffect(() => () => dispose(), []);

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
