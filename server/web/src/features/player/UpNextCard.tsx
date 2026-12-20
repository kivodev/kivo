import { plural } from "@lingui/core/macro";
import { useLingui } from "@lingui/react/macro";
import { useQuery } from "@tanstack/react-query";
import { Button as AriaButton } from "react-aria-components";
import { workQueries } from "@/api/works";
import { Artwork } from "@/components/Artwork";
import { Button } from "@/components/Button";
import { playerButton } from "@/features/player/PlayerMenu";
import { type UpNextShown, upNextCountdownSeconds } from "./upNext";

type Props = {
  nextId: string;
  /** The card's phase and countdown. */
  upNext: UpNextShown;
  onPlay: () => void;
  /** Hides the card for the rest of the episode. This is Hide, or Watch credits at the credits. */
  onHide: () => void;
};

/**
 * UpNextCard shows the next episode at the bottom right. It counts down to
 * play, waits for Play now, or asks "Still watching?".
 */
export function UpNextCard({ nextId, upNext, onPlay, onHide }: Props) {
  const { t } = useLingui();
  const next = useQuery(workQueries.detail(nextId)).data;
  const seconds = upNext.phase === "countingDown" ? upNext.secondsLeft : undefined;

  const episode = next?.episode;
  const countdown =
    seconds === undefined ? undefined : plural(seconds, { one: "Up next in # second", other: "Up next in # seconds" });
  return (
    <section
      data-part="up-next"
      aria-label={t`Up next`}
      className="relative flex w-(--layout-up-next-width) max-w-full flex-col gap-3 rounded-md bg-player-panel p-3 shadow-overlay sm:p-4"
    >
      <div className="flex items-center gap-3 sm:gap-4">
        {next && (
          <Artwork
            image={next.images.still}
            title={next.title}
            shape="landscape"
            width={320}
            className="w-1/3 max-w-36 shrink-0 sm:w-2/5"
          />
        )}
        <div className="flex min-w-0 flex-col gap-1">
          <span className="text-xs font-semibold text-accent light:text-on-player sm:text-sm">
            {upNext.phase === "stillWatching" ? t`Still watching?` : (countdown ?? t`Up next`)}
          </span>
          <span className="truncate font-semibold text-on-player">{next?.title}</span>
          {episode && (
            <span className="flex gap-1 text-sm text-on-player-muted">
              <span className="truncate">{episode.seriesTitle}</span>
              <span className="shrink-0">
                · S{episode.seasonNumber} E{episode.number}
              </span>
            </span>
          )}
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <Button variant="primary" size="sm" data-tv-face="" onPress={onPlay}>
          {t`Play now`}
        </Button>
        <AriaButton className={playerButton.text} data-tv-face="" onPress={onHide}>
          {upNext.atCredits ? t`Watch credits` : t`Hide`}
        </AriaButton>
      </div>
      {upNext.atCredits && seconds !== undefined && (
        <div
          aria-hidden="true"
          className="absolute inset-x-0 bottom-0 h-1 overflow-hidden rounded-b-md bg-player-track"
        >
          <div
            className="h-full bg-accent light:bg-on-player"
            style={{ width: `${(seconds / upNextCountdownSeconds) * 100}%` }}
          />
        </div>
      )}
    </section>
  );
}
