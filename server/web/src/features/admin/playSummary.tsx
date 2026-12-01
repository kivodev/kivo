import { i18n } from "@lingui/core";
import { msg } from "@lingui/core/macro";
import { Trans, useLingui } from "@lingui/react/macro";
import { type CSSProperties, useState } from "react";
import { useStopPlay } from "@/api/playback";
import type { Play, PlayTrack, Track } from "@/api/schemas";
import { Artwork } from "@/components/Artwork";
import { ModalDialog, useDismissal } from "@/components/ModalDialog";
import { SubmitForm } from "@/components/SubmitForm";
import { TextField } from "@/components/TextField";
import { episodeCode } from "@/features/browse/WorkCard";
import { methodLabel, playMethod } from "@/i18n/playback";

/** The play's source track a play track names. */
export function sourceOf(play: Play, track: PlayTrack): Track | undefined {
  return play.sourceTracks?.find((t) => t.id === track.trackId);
}

/** The tracks the play shows. */
export const selectedOf = (play: Play) => play.tracks.filter((t) => t.selected);

/**
 * The card's title and what follows it. A series has "S3 · E4", a film has
 * its year, and a book has its author.
 */
export function titleOf(play: Play): { title: string; detail?: string } {
  const work = play.work;
  if (!work) return { title: play.title };
  const detail = work.episode ? episodeCode(work) : work.book ? work.book.authors[0]?.name : work.year?.toString();
  return { title: work.episode?.seriesTitle ?? work.title, detail };
}

/** The play's method, marking a video transcode on an accelerator: "Transcode (hw)". */
export function methodBadge(play: Play): string {
  const method = playMethod(play.tracks);
  if (!method) return "";
  const label = methodLabel(method);
  return method === "transcode" && play.videoProcessing === "accelerator" ? i18n._(msg`${label} (hw)`) : label;
}

/** How far a transcode has encoded ahead of the viewer, if at all. */
export function aheadOf(play: Play): number | undefined {
  const encoded = play.transcode?.encodedMs;
  return encoded !== undefined && encoded > play.positionMs ? encoded - play.positionMs : undefined;
}

/**
 * The backdrop, or an episode's still, at 16:9. A book shows its square
 * cover over a blurred copy of itself.
 */
export function PlayArt({ play, width }: { play: Play; width: number }) {
  const images = play.work?.images;
  const { title } = titleOf(play);
  const landscape = play.work?.episode ? (images?.still ?? images?.backdrop) : images?.backdrop;
  if (play.work?.kind !== "book" || !images?.poster) {
    return <Artwork image={landscape} title={title} shape="landscape" width={width} corners="none" />;
  }
  return (
    <div className="relative aspect-landscape overflow-hidden bg-placeholder">
      <div className="absolute inset-0 flex scale-125 items-center opacity-60 blur-xl">
        <Artwork image={images.poster} title="" shape="square" width={64} corners="none" className="w-full" />
      </div>
      <div className="absolute top-3 bottom-9 left-1/2 aspect-square -translate-x-1/2 shadow-card">
        <Artwork image={images.poster} title={title} shape="square" width={width / 2} />
      </div>
    </div>
  );
}

const progressStyles = {
  artwork: { bar: "absolute inset-x-0 bottom-0", encoded: "bg-player-track" },
  panel: { bar: "relative overflow-hidden rounded-full", encoded: "bg-text-subtle" },
} as const;

/**
 * How much has played, and for a transcode how far it has encoded ahead.
 * It shows along the artwork's bottom edge or in the details.
 */
export function PlayProgress({ play, on }: { play: Play; on: keyof typeof progressStyles }) {
  const duration = play.durationMs ?? play.work?.durationMs;
  if (!duration) return null;
  const pct = (ms: number) => `${Math.min(100, Math.max(0, (ms / duration) * 100))}%`;
  const style = {
    "--played": pct(play.positionMs),
    "--encoded": pct(play.transcode?.encodedMs ?? 0),
  } as CSSProperties;
  return (
    <div
      role="progressbar"
      aria-valuenow={Math.round((play.positionMs / duration) * 100)}
      aria-valuemin={0}
      aria-valuemax={100}
      className={`h-1 bg-progress-track ${progressStyles[on].bar}`}
      style={style}
    >
      <div className={`absolute inset-y-0 left-0 w-(--encoded) ${progressStyles[on].encoded}`} />
      <div className="absolute inset-y-0 left-0 w-(--played) bg-progress" />
    </div>
  );
}

type StopProps = {
  play: Play;
  isOpen: boolean;
  onClose: () => void;
  /** Called after the server stopped the play, once the dialog has closed. */
  onStopped?: () => void;
};

/**
 * "Stop <title> for <user>?", with an optional message the viewer's player
 * shows. The play keeps the position the viewer last reported.
 */
export function StopDialog({ play, isOpen, onClose, onStopped }: StopProps) {
  const { t } = useLingui();
  const { title } = titleOf(play);
  const user = play.username;
  return (
    <ModalDialog isOpen={isOpen} onClose={onClose} title={t`Stop ${title} for ${user}?`} width="form">
      <StopForm
        play={play}
        onCancel={onClose}
        onStopped={() => {
          onClose();
          onStopped?.();
        }}
      />
    </ModalDialog>
  );
}

function StopForm({ play, onCancel, onStopped }: { play: Play; onCancel: () => void; onStopped: () => void }) {
  const { t } = useLingui();
  const stop = useStopPlay();
  const [message, setMessage] = useState("");
  useDismissal(message ? "ask" : "close");
  return (
    <SubmitForm
      onSubmit={() => {
        const text = message.trim();
        stop.mutate(
          { params: { path: { id: play.id } }, body: { message: text || undefined } },
          { onSuccess: onStopped },
        );
      }}
      submitLabel={<Trans>Stop stream</Trans>}
      tone="danger"
      isPending={stop.isPending}
      onCancel={onCancel}
      error={stop.error}
    >
      <p className="text-text-muted">
        <Trans>The viewer can resume from where it stopped.</Trans>
      </p>
      <TextField
        variant="form"
        label={t`Message to the viewer (optional)`}
        value={message}
        onChange={setMessage}
        maxLength={500}
        autoFocus
      />
    </SubmitForm>
  );
}
