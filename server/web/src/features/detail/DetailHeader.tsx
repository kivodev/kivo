import type { ReactNode } from "react";
import type { ImageRef, WorkDetail, WorkSummary } from "@/api/schemas";
import { Artwork } from "@/components/Artwork";
import { hdrName, resolutionName } from "@/components/trackLabels";
import { labelledTitle } from "@/components/workLabels";
import { formatCommunityRating, formatRuntime } from "@/i18n/format";
import { isTv } from "@/tv/flag";
import { TvFocusGroup } from "@/tv/focus";
import { tvMotion } from "@/tv/motion";
import { DetailMenu } from "./DetailMenu";
import { useDetailSearch } from "./detailSearch";
import { Overview } from "./Overview";
import { PlayFromStartButton } from "./PlaybackControls";
import { selectedVersion } from "./versions";
import { WatchToggles } from "./WatchToggles";

type Props = {
  work: WorkDetail;
  /** Overrides the work's own backdrop, such as an episode's still. */
  backdrop?: ImageRef;
  /** Lines above the title, such as the series link on an episode. */
  eyebrow?: ReactNode;
  /** Replaces the default meta line. */
  meta?: ReactNode;
  /** The primary button, with a short label such as Play or Resume. */
  primary?: ReactNode;
  /** What the primary button plays, shown above Play or Resume. */
  playing?: ReactNode;
  /** Play from beginning, a button beside the primary one once there's progress. */
  onPlayFromStart?: () => void;
  /** Pickers under the actions. */
  children?: ReactNode;
  /** Buttons after the primary one in the row of actions, such as a TV's track pickers. */
  actions?: ReactNode;
  /**
   * On TV, a hero as wide as the screen with room for a long overview, as
   * short as its contents, so the row below it shows on the first screen
   * without the page scrolling.
   */
  tvWide?: boolean;
  /** How many episodes marking played covers, so a series or season can ask first. */
  cascadeCount?: number;
  /**
   * Keeps room for the collapsed overview's three lines even when it is
   * shorter or missing, so stepping between episodes keeps the hero's
   * height.
   */
  holdOverview?: boolean;
};

/** The community rating as the details line shows it, such as "★ 7.8". It is undefined without a rating. */
export function communityRating(work: WorkSummary): string | undefined {
  return work.communityRating === undefined ? undefined : `★ ${formatCommunityRating(work.communityRating)}`;
}

function MetaLine({ work }: { work: WorkDetail }) {
  const parts: ReactNode[] = [];
  if (work.year) parts.push(work.year);
  if (work.durationMs) parts.push(formatRuntime(work.durationMs));
  const rating = communityRating(work);
  if (rating) parts.push(rating);
  if (work.contentRating) parts.push(work.contentRating);
  if (isTv && work.genres.length > 0) parts.push(work.genres.slice(0, 2).join(", "));
  return <p className="text-sm text-text-muted">{parts.join(" · ")}</p>;
}

function Quality({ work }: { work: WorkDetail }) {
  const [search] = useDetailSearch();
  const version = selectedVersion(work, search.version);
  const labels = [version?.resolution && resolutionName(version.resolution), version?.hdr && hdrName(version.hdr)];
  return labels.map(
    (label) =>
      label && (
        <span
          key={label}
          className="whitespace-nowrap rounded-sm border border-current px-1 text-xs font-semibold uppercase text-text-muted"
        >
          {label}
        </span>
      ),
  );
}

/**
 * A hero's backdrop, behind it, darkened at the left and fading into the
 * page. On TV it fills the screen's width and its first screen, under the
 * rail and past the overscan, fading into the page by the screen's foot,
 * whatever the hero's height. Its hero mustn't clip it there, and what
 * follows the hero is positioned (tv:relative) so that it's drawn over it.
 * Without an image it's a neutral wash, so the hero keeps its look.
 */
export function HeroBackdrop({ image }: { image?: ImageRef }) {
  return (
    <div
      data-part="hero-backdrop"
      className="absolute inset-0 -z-10 phone:bottom-auto phone:aspect-landscape phone:max-h-full tv:-top-(--layout-tv-overscan-y) tv:-right-(--layout-tv-overscan-x) tv:bottom-auto tv:-left-(--layout-tv-content-left) tv:h-dvh"
    >
      {image ? (
        <Artwork image={image} title="" shape="landscape" width={1920} corners="none" className="size-full" blur />
      ) : (
        <div className="size-full bg-linear-to-bl from-surface-raised to-bg" />
      )}
      {/* Dark under the text on the left, clear on the right where the artwork shows. */}
      <div className="absolute inset-0 bg-linear-to-r from-bg from-0% via-bg/70 via-40% to-transparent to-85% phone:hidden" />
      <div className="absolute inset-0 bg-linear-to-t from-bg from-10% to-transparent to-60% phone:from-0% phone:to-55%" />
    </div>
  );
}

/**
 * The hero. The backdrop runs across the top of the page, darkened at the
 * left and fading into the page, with the title, actions and overview at
 * its foot. On TV focus in the hero keeps the whole hero in view. A TV's
 * hero is shorter, so a series' first episode shows on the first screen
 * below it, and is as tall without artwork as with it.
 */
export function DetailHeader({
  work,
  backdrop,
  eyebrow,
  meta,
  primary,
  playing,
  onPlayFromStart,
  children,
  actions,
  tvWide = false,
  cascadeCount = 0,
  holdOverview = false,
}: Props) {
  const image = backdrop ?? work.images.backdrop;
  const overview = (work.overview || holdOverview) && (
    <div className={tvWide ? "tv:max-w-prose-tv" : ""}>
      <Overview text={work.overview} lines={3} hold={holdOverview} tvLines={tvWide ? 4 : 3} title={work.title} />
    </div>
  );

  return (
    <section
      data-part="hero"
      className={`relative isolate flex flex-col justify-end overflow-hidden tv:min-h-(--layout-tv-hero-min-height) tv:overflow-visible ${image ? "min-h-(--layout-hero-min-height) phone:pt-28" : ""}`}
    >
      {(image || isTv) && <HeroBackdrop image={image} />}
      {/* Without a backdrop a TV's hero shows the poster, or its titled tile, on the right, so the screen isn't left empty. */}
      {!image && isTv && (
        <div aria-hidden data-part="hero-poster" className="absolute top-0 right-0 w-52">
          <Artwork image={work.images.poster} title={labelledTitle(work)} shape="poster" width={364} />
        </div>
      )}
      <TvFocusGroup
        focusKey="hero"
        onFocusWithin={(within) => {
          if (within) window.scrollTo({ top: 0, behavior: tvMotion() });
        }}
      >
        <div
          data-part="detail-header"
          className={`flex flex-col gap-5 px-4 pb-8 sm:px-8 pt-16 max-w-prose lg:max-w-xl ${tvWide ? "tv:gap-2 tv:pt-0 tv:pb-2 tv:max-w-none" : "tv:gap-3 tv:pt-6 tv:pb-4"}`}
        >
          {eyebrow}
          <h1
            className={`${tvWide ? "tv:line-clamp-1" : ""} -mb-2 line-clamp-2 text-3xl tv:mb-0 lg:text-5xl tv:text-3xl font-bold text-text`}
          >
            {labelledTitle(work)}
          </h1>
          <div className="flex flex-wrap items-center gap-2">
            {meta ?? <MetaLine work={work} />}
            {!isTv && <Quality work={work} />}
          </div>
          <div className="flex flex-col gap-2">
            {playing && (
              <p data-part="playing" className="line-clamp-2 font-semibold text-text tv:line-clamp-1">
                {playing}
              </p>
            )}

            {primary && (
              <TvFocusGroup focusKey="hero-playback" enterOn="play" returns line>
                <div className="flex max-w-sm items-center gap-3 tv:max-w-64 [&_[data-part=play]]:grow [&_[data-part=play]]:min-h-12 [&_[data-part=play]]:rounded-full [&_[data-part=restart]]:rounded-full">
                  {primary}
                  {onPlayFromStart && <PlayFromStartButton onPress={onPlayFromStart} />}
                </div>
              </TvFocusGroup>
            )}
            <TvFocusGroup focusKey="hero-actions" enterOn="my-list" returns line>
              <div className="flex flex-wrap items-center gap-2 phone:justify-around phone:gap-0">
                <WatchToggles work={work} cascadeCount={cascadeCount} />
                <DetailMenu work={work} />
                {actions}
              </div>
            </TvFocusGroup>
          </div>
          {isTv && children}
          {overview}
          {!isTv && children}
        </div>
      </TvFocusGroup>
    </section>
  );
}
