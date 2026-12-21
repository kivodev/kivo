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
      {isTv && !tvDock ? t`Keep watching here` : t`Keep here`}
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
      className="flex flex-wrap items-center justify-center gap-2 rounded-lg bg-surface-raised p-2 text-text shadow-overlay"
    >
      <span role="status" className="px-2 text-sm font-semibold tabular-nums">
        {finished ? t`Already finished` : t`Continue from ${formatClock(position)}?`}
      </span>
      {isTv ? (
        <>
          {tvDock ? <TvFocusable focusKey="dock:jump">{jump}</TvFocusable> : jump}
          {tvDock ? <TvFocusable focusKey="dock:keep">{keep}</TvFocusable> : keep}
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
