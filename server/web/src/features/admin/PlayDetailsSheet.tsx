import { Trans, useLingui } from "@lingui/react/macro";
import { useState } from "react";
import type { ClientDevice, Play, PlayTrack, Track } from "@/api/schemas";
import { Artwork } from "@/components/Artwork";
import { Button } from "@/components/Button";
import { ModalDialog } from "@/components/ModalDialog";
import { codecName, hdrName, trackBrief, trackChange } from "@/components/trackLabels";
import { episodeCode } from "@/features/browse/WorkCard";
import { usePlatformName } from "@/i18n/display";
import { formatBitrate, formatClock, formatTimeOfDay, formatTimes } from "@/i18n/format";
import { describeReason, mismatchLabel, playMethod } from "@/i18n/playback";
import { aheadOf, methodBadge, PlayArt, PlayProgress, StopDialog, selectedOf, sourceOf, titleOf } from "./playSummary";

/** The details' thumbnail: the card's artwork, or a book's square cover. */
function PlayThumb({ play }: { play: Play }) {
  const poster = play.work?.images?.poster;
  if (play.work?.kind === "book" && poster) {
    return (
      <div className="w-14 shrink-0">
        <Artwork image={poster} title="" shape="square" width={56} />
      </div>
    );
  }
  return (
    <div className="w-24 shrink-0 overflow-hidden rounded-md">
      <PlayArt play={play} width={96} />
    </div>
  );
}

/**
 * The line under the details' title. For an episode it is the episode's
 * code and its own title. Otherwise it is what follows the title on the
 * card.
 */
function aboutOf(play: Play): string | undefined {
  const work = play.work;
  return work?.episode ? [episodeCode(work), work.title].join(" · ") : titleOf(play).detail;
}

/** Reasons that a subtitle gives, which a video converted to carry it shares. */
const subtitleReasons = ["subtitleCodecUnsupported", "burnSubtitlesEnabled", "subtitlePreparing"];

/**
 * Why a track isn't sent as it is. Names the specific codec or HDR format
 * when the source has one, marks video converted for burned-in subtitles,
 * and falls back to the shared reason description.
 */
function useBriefReason() {
  const { t } = useLingui();
  return (code: string, track: PlayTrack, source: Track | undefined, burned: boolean): string => {
    const codec = source && codecName(source.codec);
    const hdr = source?.video?.hdr && hdrName(source.video.hdr);
    // Video converted to burn in subtitles says so. The subtitles' row says why.
    if (track.type !== "subtitle" && burned && subtitleReasons.includes(code)) return t`Burned-in subtitles`;
    switch (code) {
      case "videoCodecUnsupported":
      case "audioCodecUnsupported":
        return codec ? t`Can't play ${codec}` : describeReason(code);
      case "streamCodecUnsupported":
        return codec ? t`Can't stream ${codec}` : describeReason(code);
      case "subtitleCodecUnsupported":
        return codec ? t`Can't show ${codec}` : describeReason(code);
      case "videoHdrUnsupported":
        return hdr ? t`Can't show ${hdr}` : describeReason(code);
      default:
        return describeReason(code);
    }
  };
}

/**
 * Each track from its source to what's sent. It shows Same, or what the
 * track becomes, marked, with the reason under it.
 */
function PlayTracks({ play }: { play: Play }) {
  const { t } = useLingui();
  const brief = useBriefReason();
  const names: Record<string, string> = { video: t`Video`, audio: t`Audio`, subtitle: t`Subtitles` };
  // Off isn't a track the play sends.
  const tracks = selectedOf(play).filter((tr) => tr.delivery !== "none");
  const burned = tracks.some((tr) => tr.delivery === "burn");
  return (
    <table data-part="play-tracks" className="w-full table-fixed text-sm">
      <thead>
        <tr className="text-left text-xs text-text-subtle">
          <td className="w-21" />
          <th scope="col" className="px-3 pb-1 font-normal">
            <Trans>Source</Trans>
          </th>
          <th scope="col" className="pb-1 font-normal">
            <Trans>Sending</Trans>
          </th>
        </tr>
      </thead>
      <tbody>
        {tracks.map((track) => {
          const source = sourceOf(play, track);
          const change = trackChange(track, source);
          // A repackaged file's reason belongs to the panel, not to each
          // copied track. Subtitles burned in on request need no reason
          // beyond "Burned in".
          const quiet =
            track.reason === "containerUnsupported" ||
            (track.type === "subtitle" && track.reason === "burnSubtitlesEnabled");
          const why = track.delivery !== "file" && track.reason && !quiet ? track.reason : undefined;
          return (
            <tr key={`${track.type}-${track.trackId}`} className="align-baseline">
              <th scope="row" className="py-1 text-left font-normal text-text-muted">
                {names[track.type] ?? track.type}
              </th>
              <td className="px-3 py-1 break-words">{source && trackBrief(source)}</td>
              <td className="py-1 break-words">
                <span className={change ? "text-warning" : "text-text-muted"}>{change ?? t`Same`}</span>
                {why && <span className="block text-xs text-text-muted">{brief(why, track, source, burned)}</span>}
                {why && track.mismatch && (
                  <span className="block text-xs text-text-subtle">{mismatchLabel(track.mismatch)}</span>
                )}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

/**
 * The app and device a play came from, in brief: "Android TV · SHIELD
 * Android TV · OS 11 · kivo-android 1.4.0". A browser goes by its family
 * and version, as "Safari 17 · OS 17.5 · kivo-web".
 */
function useDeviceLine(device: ClientDevice | undefined): string | undefined {
  const { t } = useLingui();
  const platformName = usePlatformName();
  if (!device) return undefined;
  const platform = device.platform === "browser" ? undefined : platformName(device.platform);
  const app = device.app && [device.app, device.appVersion].filter(Boolean).join(" ");
  const version = device.osVersion;
  const os = version && t`OS ${version}`;
  return [platform, device.deviceModel, os, app].filter(Boolean).join(" · ") || undefined;
}

type Stat = { label: string; value: string; detail?: string };

/**
 * The transcoder's speed and how far ahead it is, and the bitrate with the
 * bandwidth available. Each shows when known.
 */
function usePlayStats(play: Play): Stat[] {
  const { t } = useLingui();
  const stats: Stat[] = [];
  const speed = play.transcode?.speed;
  if (speed !== undefined) {
    const ahead = aheadOf(play);
    const waiting = play.transcode?.state === "paused";
    const clock = ahead !== undefined ? formatClock(ahead) : undefined;
    stats.push({
      label: t`Transcoder`,
      value: t`${formatTimes(speed)} realtime`,
      detail:
        clock && waiting
          ? t`${clock} ahead, waiting for the player`
          : clock
            ? t`${clock} ahead`
            : waiting
              ? t`Waiting for the player`
              : undefined,
    });
  }
  const available = play.bandwidthBps ? t`${formatBitrate(play.bandwidthBps)} available` : undefined;
  if (play.bitrateBps) {
    stats.push({ label: t`Bandwidth`, value: formatBitrate(play.bitrateBps), detail: available });
  } else if (available) {
    stats.push({ label: t`Bandwidth`, value: available });
  }
  return stats;
}

function Stats({ stats }: { stats: Stat[] }) {
  return (
    <dl className="flex flex-col gap-2.5 text-sm">
      {stats.map((s) => (
        <div key={s.label} className="flex gap-3">
          <dt className="w-21 shrink-0 text-text-muted">{s.label}</dt>
          <dd className="flex min-w-0 flex-col gap-0.5">
            <span>{s.value}</span>
            {s.detail && <span className="text-xs text-text-muted">{s.detail}</span>}
          </dd>
        </div>
      ))}
    </dl>
  );
}

/** The play's ffmpeg job, to reproduce it by hand. */
function TranscodeDiagnostics({ transcode }: { transcode: NonNullable<Play["transcode"]> }) {
  const { t } = useLingui();
  const exitCode = transcode.exitCode;
  const states: Record<string, string> = { running: t`Running`, paused: t`Paused`, done: t`Done`, failed: t`Failed` };
  return (
    <dl data-part="transcode-diagnostics" className="flex flex-col gap-1 text-xs">
      {transcode.state && (
        <div>
          <dt className="inline font-semibold">{t`Job`}: </dt>
          <dd className="inline">
            {states[transcode.state] ?? transcode.state}
            {exitCode !== undefined ? ` (${t`exit code ${exitCode}`})` : ""}
          </dd>
        </div>
      )}
      <div>
        <dt className="font-semibold">{t`Command`}</dt>
        <dd className="font-mono break-all">{transcode.command}</dd>
      </div>
      {transcode.stderr && (
        <div>
          <dt className="font-semibold">{t`Error output`}</dt>
          <dd className="font-mono break-all whitespace-pre-wrap">{transcode.stderr}</dd>
        </div>
      )}
    </dl>
  );
}

/**
 * A play's details. They show who is playing, on what device and where.
 * Then come the progress with how far a transcode has encoded ahead, the
 * method, each track from source to what's sent with the reason, the
 * transcoder and the bandwidth, the diagnostics, and Stop stream.
 */
function PlayDetails({ play, onStopped }: { play: Play; onStopped: () => void }) {
  const { t } = useLingui();
  const [diagnostics, setDiagnostics] = useState(false);
  const [stopping, setStopping] = useState(false);
  const duration = play.durationMs ?? play.work?.durationMs;
  const method = playMethod(play.tracks);
  const repackaged = method === "directStream" && selectedOf(play).some((t) => t.reason === "containerUnsupported");
  const stats = usePlayStats(play);
  const device = useDeviceLine(play.device);
  const transcode = play.transcode;
  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-2">
        <p className="flex justify-between gap-3 text-sm">
          <span className="min-w-0 truncate">{[play.username, play.clientName].filter(Boolean).join(" · ")}</span>
          <span className="shrink-0 text-text-muted">
            {[play.local ? t`Local` : t`Remote`, play.address].filter(Boolean).join(" · ")}
          </span>
        </p>
        {device && (
          <p data-part="play-device" className="truncate text-xs text-text-muted">
            {device}
          </p>
        )}
        <PlayProgress play={play} on="panel" />
        <p className="flex justify-between gap-3 text-xs text-text-muted tabular-nums">
          <span>
            {formatClock(play.positionMs)}
            {duration ? ` / ${formatClock(duration)}` : ""}
          </span>
          <span>{t`Started ${formatTimeOfDay(play.startedAt)}`}</span>
        </p>
      </div>
      <section className="flex flex-col gap-1.5">
        <p className="flex items-center gap-2 font-semibold">
          <span
            aria-hidden="true"
            className={`size-2 rounded-full ${method === "directPlay" ? "bg-success" : "bg-warning"}`}
          />
          {methodBadge(play)}
        </p>
        {repackaged && (
          <p className="text-sm text-text-muted">
            <Trans>Repackaged for this device</Trans>
          </p>
        )}
      </section>
      <PlayTracks play={play} />
      {(stats.length > 0 || transcode?.command) && (
        <section className="flex flex-col gap-3 border-t border-border pt-5">
          {stats.length > 0 && <Stats stats={stats} />}
          {transcode?.command && (
            <>
              <Button
                size="sm"
                variant="ghost"
                className="-ml-3 self-start"
                onPress={() => setDiagnostics((open) => !open)}
              >
                {diagnostics ? <Trans>Hide diagnostics</Trans> : <Trans>Show diagnostics</Trans>}
              </Button>
              {diagnostics && (
                <div className="text-sm text-text-muted">
                  <TranscodeDiagnostics transcode={transcode} />
                </div>
              )}
            </>
          )}
        </section>
      )}
      <footer className="mt-1 flex flex-col gap-2.5">
        <Button onPress={() => setStopping(true)}>
          <span className="text-danger">
            <Trans>Stop stream…</Trans>
          </span>
        </Button>
        <StopDialog play={play} isOpen={stopping} onClose={() => setStopping(false)} onStopped={onStopped} />
      </footer>
    </div>
  );
}

/** Side sheet showing an active play's full details and stop action. */
export function PlayDetailsSheet({ play, onClose }: { play: Play | undefined; onClose: () => void }) {
  return (
    <ModalDialog
      isOpen={play !== undefined}
      onClose={onClose}
      title={play ? titleOf(play).title : ""}
      image={play && <PlayThumb play={play} />}
      subtitle={play && aboutOf(play)}
      width="form"
      placement="side"
      part="play-details"
    >
      {play && <PlayDetails play={play} onStopped={onClose} />}
    </ModalDialog>
  );
}
