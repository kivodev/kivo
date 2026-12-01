import { Trans, useLingui } from "@lingui/react/macro";
import { type ReactNode, useEffect, useState } from "react";
import { Button as AriaButton } from "react-aria-components";
import type { Play, PlayTrack } from "@/api/schemas";
import { Button } from "@/components/Button";
import { Icon } from "@/components/Icon";
import { output, transcodeOutput } from "@/components/trackLabels";
import { formatBitrate, formatClock } from "@/i18n/format";
import { describeReason, methodLabel, playMethod } from "@/i18n/playback";
import { PlayDetailsSheet } from "./PlayDetailsSheet";
import { aheadOf, methodBadge, PlayArt, PlayProgress, StopDialog, selectedOf, sourceOf, titleOf } from "./playSummary";

// The Overview's play cards. Each shows the artwork with the play state,
// the method and the progress over it, then what is playing, who is
// watching and the stream, with Stop. A card opens its play's details,
// which also have Stop stream…. Both ask first, with an optional message
// to the viewer.

/** The first reason a track isn't played directly, for the card's hover line. */
function mainReason(play: Play): string | undefined {
  if (playMethod(play.tracks) === "directPlay") return undefined;
  const tracks = selectedOf(play);
  const d =
    tracks.find((t) => t.type !== "subtitle" && t.delivery !== "file" && t.reason) ?? tracks.find((t) => t.reason);
  return d?.reason ? describeReason(d.reason) : undefined;
}

/**
 * Video as it is sent, such as "H.264 1080p · 8.2 Mb/s". It describes the
 * output, or else the source in full. A book's audio is described the same
 * way.
 */
function streamOf(play: Play): string | undefined {
  const video = selectedOf(play).find((t) => t.type === "video");
  if (video) {
    const parts = [labelOf(play, video), play.bitrateBps ? formatBitrate(play.bitrateBps) : undefined];
    return parts.filter(Boolean).join(" · ") || undefined;
  }
  const audio = selectedOf(play).find((t) => t.type === "audio");
  if (!audio) return undefined;
  return labelOf(play, audio);
}

/** What a track is sent as: its output, or else its source in full. */
function labelOf(play: Play, track: PlayTrack): string | undefined {
  const out = transcodeOutput(track);
  if (out) return output(out);
  const source = sourceOf(play, track);
  return source?.fullName;
}

/** The user's initial in a circle, as the user menu shows it. */
function Avatar({ name }: { name: string }) {
  return (
    <span
      aria-hidden="true"
      className="flex size-5 shrink-0 items-center justify-center rounded-full bg-accent text-xs font-bold text-on-accent"
    >
      {name.charAt(0).toUpperCase()}
    </span>
  );
}

/** A play's card, which opens its details, with Stop in its corner. */
function PlayCard({ play, onOpen }: { play: Play; onOpen: () => void }) {
  const { t } = useLingui();
  const [stopping, setStopping] = useState(false);
  const { title } = titleOf(play);
  const user = play.username;
  return (
    <div className="relative transition duration-300 ease-standard hover:-translate-y-1">
      <CardButton play={play} onOpen={onOpen} />
      <Button
        size="sm"
        className="absolute right-3 bottom-2.5"
        aria-label={t`Stop ${title} for ${user}`}
        onPress={() => setStopping(true)}
      >
        <Trans>Stop</Trans>
      </Button>
      <StopDialog play={play} isOpen={stopping} onClose={() => setStopping(false)} />
    </div>
  );
}

function CardButton({ play, onOpen }: { play: Play; onOpen: () => void }) {
  const { t } = useLingui();
  const { title, detail } = titleOf(play);
  const reason = mainReason(play);
  const ahead = aheadOf(play);
  const duration = play.durationMs ?? play.work?.durationMs;
  const stream = streamOf(play);
  const who = [play.username, play.clientName, play.local ? t`Local` : t`Remote`].filter(Boolean).join(" · ");
  return (
    <AriaButton
      data-part="play"
      data-method={playMethod(play.tracks)}
      aria-label={t`${title}, ${who}`}
      onPress={onOpen}
      className="group flex w-full cursor-pointer flex-col overflow-hidden rounded-lg border border-border bg-surface text-left transition duration-300 ease-standard outline-none hover:border-text-subtle hover:shadow-card data-focus-visible:outline-2 data-focus-visible:outline-offset-2 data-focus-visible:outline-focus data-focus-visible:outline-solid"
    >
      <div className="relative">
        <PlayArt play={play} width={480} />
        <div className="absolute inset-0 bg-linear-to-t from-player-scrim via-transparent to-transparent" />
        <span className="absolute top-2 left-2 flex size-7 items-center justify-center rounded-full bg-badge text-on-badge">
          <Icon name={play.state === "paused" ? "pause" : "play"} className="size-3.5" />
          <span className="sr-only">{play.state === "paused" ? t`Paused` : t`Playing`}</span>
        </span>
        <span
          data-part="play-summary"
          className="absolute top-2 right-2 max-w-3/4 truncate rounded-sm bg-badge px-1.5 py-0.5 text-xs font-semibold text-on-badge"
        >
          {methodBadge(play)}
        </span>
        <div className="absolute inset-x-0 bottom-0 flex flex-col gap-0.5 px-3 pb-2.5 text-xs text-on-player">
          {reason && (
            <p className="truncate font-medium opacity-0 transition-opacity group-hover:opacity-100 group-data-focus-visible:opacity-100">
              {methodLabel(playMethod(play.tracks) ?? "")}: {reason}
            </p>
          )}
          <p className="flex justify-between gap-2 tabular-nums">
            <span>
              {formatClock(play.positionMs)}
              {duration ? ` / ${formatClock(duration)}` : ""}
            </span>
            {ahead !== undefined && <span className="text-on-player-muted">{t`${formatClock(ahead)} ahead`}</span>}
          </p>
        </div>
        <PlayProgress play={play} on="artwork" />
      </div>
      {/* Room on the right for the card's Stop. */}
      <div className="flex min-w-0 flex-col gap-1 py-2.5 pr-20 pl-3">
        <p className="truncate font-semibold">
          {title}
          {detail && <span className="font-normal text-text-muted"> · {detail}</span>}
        </p>
        <p className="flex min-w-0 items-center gap-2 text-sm text-text-muted">
          <Avatar name={play.username} />
          <span className="truncate">{who}</span>
        </p>
        {stream && <p className="truncate text-sm text-text-muted">{stream}</p>}
      </div>
    </AriaButton>
  );
}

type Shown = { play: Play; leaving: boolean };

/** How long a card takes to leave, matching its duration-300 transition. */
const leaveMs = 300;

/** The cards shown. They are the current plays, and the plays that just ended, fading out where they were. */
function merge(shown: Shown[], plays: Play[]): Shown[] {
  const now = new Map(plays.map((s) => [s.id, s]));
  const known = new Set(shown.map((s) => s.play.id));
  return [
    ...shown.map(({ play }) => {
      const current = now.get(play.id);
      return current ? { play: current, leaving: false } : { play, leaving: true };
    }),
    ...plays.filter((s) => !known.has(s.id)).map((play) => ({ play, leaving: false })),
  ];
}

function useLeaving(plays: Play[]): Shown[] {
  const [source, setSource] = useState(plays);
  const [shown, setShown] = useState<Shown[]>(() => merge([], plays));
  if (source !== plays) {
    setSource(plays);
    setShown(merge(shown, plays));
  }
  const leaving = shown.some((s) => s.leaving);
  useEffect(() => {
    if (!leaving) return;
    const timer = setTimeout(() => setShown((list) => list.filter((s) => !s.leaving)), leaveMs);
    return () => clearTimeout(timer);
  }, [leaving]);
  return shown;
}

/**
 * Plays as cards in a grid, as many across as fit. A card opens its
 * play's details beside the page. A play that ends fades out, and when
 * none are left, `empty` shows.
 */
export function PlayCards({ plays, empty }: { plays: Play[]; empty: ReactNode }) {
  const shown = useLeaving(plays);
  const [openId, setOpenId] = useState<string>();
  const open = plays.find((s) => s.id === openId);
  if (shown.length === 0) return empty;
  return (
    <>
      <ul data-part="plays" className="grid grid-cols-(--layout-play-card-grid) gap-4 pt-1">
        {shown.map(({ play, leaving }) => (
          <li
            key={play.id}
            inert={leaving}
            className={`transition duration-300 ease-standard ${leaving ? "scale-95 opacity-0" : ""}`}
          >
            <PlayCard play={play} onOpen={() => setOpenId(play.id)} />
          </li>
        ))}
      </ul>
      <PlayDetailsSheet play={open} onClose={() => setOpenId(undefined)} />
    </>
  );
}
