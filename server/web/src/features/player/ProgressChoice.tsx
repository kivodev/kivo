import { useLingui } from "@lingui/react/macro";
import type { WorkUserState } from "@/api/schemas";
import { Button } from "@/components/Button";
import { formatClock } from "@/i18n/format";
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
      onPress={() => {
        if (finished) close();
        else run((c) => c.resolveProgress(progress, true));
      }}
    >
      {finished ? t`Keep finished` : t`Jump`}
    </Button>
  );
  const keep = (
    <Button variant="secondary" onPress={() => run((c) => c.resolveProgress(progress, false))}>{t`Keep here`}</Button>
  );
  return (
    <div
      data-part="progress-choice"
      className="flex flex-wrap items-center justify-center gap-2 rounded-lg bg-surface-raised p-2 text-text shadow-overlay"
    >
      <span role="status" className="px-2 text-sm font-semibold tabular-nums">
        {finished ? t`Already finished` : t`Continue from ${formatClock(position)}?`}
      </span>
      {tvDock ? <TvFocusable focusKey="dock:keep">{keep}</TvFocusable> : keep}
      {tvDock ? <TvFocusable focusKey="dock:jump">{jump}</TvFocusable> : jump}
    </div>
  );
}
