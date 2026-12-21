import { useLingui } from "@lingui/react/macro";
import type { WorkUserState } from "@/api/schemas";
import { Button } from "@/components/Button";
import { Icon } from "@/components/Icon";
import { formatClock } from "@/i18n/format";
import { isTv } from "@/tv/flag";
import { TvFocusable } from "@/tv/focus";
import type { PlayerController } from "./engine/controller";

type Props = {
  progress: WorkUserState;
  run: (command: (player: PlayerController) => void) => void;
  close: () => void;
  tvDock?: boolean;
};

export function ProgressChoice({ progress, run, close, tvDock }: Props) {
  const { t } = useLingui();
  const tvVideo = isTv && !tvDock;
  const position = progress.positionMs ?? 0;
  const finished = progress.played && position === 0;
  const jump = (
    <Button
      data-tv-face=""
      onPress={() => {
        if (finished) close();
        else run((c) => c.resolveProgress(progress, true));
      }}
    >
      {finished ? t`Keep finished` : t`Jump`}
    </Button>
  );
  const keepHere = () => run((c) => c.resolveProgress(progress, false));
  const keep = (
    <Button data-tv-face="" variant="secondary" onPress={keepHere}>
      {tvVideo ? t`Keep watching here` : t`Keep here`}
    </Button>
  );
  const label = t`Keep playing here`;
  const dismiss = (
    <span title={label}>
      <Button variant="ghost" size="icon" aria-label={label} onPress={keepHere}>
        <Icon name="close" />
      </Button>
    </span>
  );
  return (
    <div
      data-part="progress-choice"
      className={
        tvVideo
          ? "flex flex-col items-start gap-3 rounded-lg bg-player-panel p-4 text-on-player shadow-overlay"
          : "flex flex-wrap items-center justify-center gap-2 rounded-lg bg-surface-raised p-2 text-text shadow-overlay"
      }
    >
      <span role="status" className={`font-semibold tabular-nums ${tvVideo ? "text-xl" : "px-2 text-sm"}`}>
        {finished ? t`Already finished` : t`Continue from ${formatClock(position)}?`}
      </span>
      {tvVideo ? (
        <div className="flex items-center gap-3">
          {jump}
          {keep}
        </div>
      ) : isTv ? (
        <>
          <TvFocusable focusKey="dock:jump">{jump}</TvFocusable>
          <TvFocusable focusKey="dock:keep">{keep}</TvFocusable>
        </>
      ) : finished ? (
        <>
          {keep}
          {jump}
        </>
      ) : (
        <div className="flex items-center gap-1">
          {jump}
          {dismiss}
        </div>
      )}
    </div>
  );
}
