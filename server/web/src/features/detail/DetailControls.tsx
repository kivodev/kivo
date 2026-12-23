import type { ReactNode } from "react";
import type { WorkDetail } from "@/api/schemas";
import { TvFocusGroup } from "@/tv/focus";
import { DetailMenu, type SeasonMark } from "./DetailMenu";
import { WatchToggles } from "./WatchToggles";

type Props = {
  work: WorkDetail;
  /** Play or Resume, or why it can't play. */
  primary?: ReactNode;
  /** Restart, in the ⋯ menu once there's progress. */
  onRestart?: () => void;
  /** Marking the open season watched, in the ⋯ menu of a series with several. */
  season?: SeasonMark;
  /** How many episodes marking played covers, so a series or season can ask first. */
  cascadeCount?: number;
  /** Audio & Subtitles, under the line. */
  children?: ReactNode;
};

/**
 * A detail page's controls: Play and its round actions on one line, over
 * what plays. On a phone Play is as wide as the page, with the rest
 * centered under it.
 */
export function DetailControls({ work, primary, onRestart, season, cascadeCount, children }: Props) {
  return (
    <div data-part="controls" className="flex flex-col items-start gap-2 phone:items-stretch phone:gap-3">
      <TvFocusGroup focusKey="hero-actions" enterOn="play" returns line>
        <div className="flex flex-wrap items-center gap-3 phone:flex-col phone:items-stretch phone:gap-4 [&_button]:rounded-full [&_[data-part=play]]:h-12 [&_[data-part=play]]:min-w-32 [&_[data-part=play]]:rounded-full [&_[data-part=play]]:px-6 phone:[&_[data-part=play]]:w-full">
          {primary}
          <div className="flex gap-3 phone:justify-center phone:gap-5">
            <WatchToggles work={work} cascadeCount={cascadeCount} />
            <DetailMenu work={work} onRestart={onRestart} season={season} />
          </div>
        </div>
      </TvFocusGroup>
      {children}
    </div>
  );
}
