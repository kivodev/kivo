import { Plural, Trans, useLingui } from "@lingui/react/macro";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { Button as AriaButton } from "react-aria-components";
import type { WorkDetail, WorkSummary } from "@/api/schemas";
import { useSetPlayed, workQueries } from "@/api/works";
import { Button } from "@/components/Button";
import { ConfirmDialog } from "@/components/ConfirmDialog";
import { Icon } from "@/components/Icon";
import { LoadError } from "@/components/LoadError";
import { Menu, MenuItem } from "@/components/Menu";
import { usePhoneLayout } from "@/components/phoneLayout";
import { formatEpisodeCode } from "@/i18n/format";
import { isTv } from "@/tv/flag";
import { TvFocusable, TvFocusGroup } from "@/tv/focus";
import { communityRating, DetailHeader } from "./DetailHeader";
import { useDetailSearch } from "./detailSearch";
import { EpisodeShelfSkeleton, EpisodesSkeleton, SeasonEpisodes } from "./EpisodeList";
import { PlayButton } from "./PlaybackControls";
import { WorkRows } from "./WorkRows";

type Props = { work: WorkDetail };

function seasonLabel(season: WorkSummary, specials: string): string {
  const n = season.season?.number;
  return n === 0 ? specials : n !== undefined ? `S${n}` : season.title;
}

/**
 * A series' page: Next Up, then the season to choose and its
 * episode count over its episodes, which open on Next Up. The seasons are a
 * menu, or on TV a strip of pills. A single-season series has neither.
 */
export function SeriesDetail({ work }: Props) {
  const { t } = useLingui();
  const phone = usePhoneLayout();
  const update = useSetPlayed();
  const setPlayed = (id: string, played: boolean) => update.mutate({ params: { path: { id } }, body: { played } });
  // The header shows at once, from the work. The seasons show as they
  // arrive.
  const read = useQuery(workQueries.children(work.id));
  const seasons = read.data?.items ?? [];
  const [search, setSearch] = useDetailSearch();
  const navigate = useNavigate();
  const nextUp = work.series?.nextUp;
  const nextPosition = nextUp?.userState?.positionMs;
  const open = openSeason(seasons, search.season, nextUp?.episode?.seasonId);
  const [confirmSeason, setConfirmSeason] = useState(false);
  const years = work.series?.lastAirYear && work.year !== work.series.lastAirYear ? work.series.lastAirYear : undefined;
  const openSeasonId = (id: string) => setSearch({ ...search, season: id });

  const several = seasons.length > 1;
  const watched = open?.userState?.played === true;
  const heading = open && (
    <div className="flex min-w-0 items-center gap-2 tv:gap-4">
      {!several ? (
        <h2 className="text-lg font-semibold">
          <Trans>Episodes</Trans>
        </h2>
      ) : isTv ? (
        <SeasonStrip seasons={seasons} open={open} onOpen={openSeasonId} />
      ) : (
        <h2 className="-ml-4">
          <Menu
            onAction={(id) => openSeasonId(String(id))}
            trigger={
              <Button variant="ghost">
                <span data-part="season-menu" className="flex items-center gap-1 text-lg">
                  {open.title}
                  <Icon name="chevronDown" className="size-5 text-text-muted" />
                </span>
              </Button>
            }
          >
            {seasons.map((s) => (
              <MenuItem key={s.id} id={s.id} textValue={s.title}>
                <span className="flex-1">{s.title}</span>
                {s.userState?.played ? (
                  <span className="text-text-muted">
                    <Trans>Watched</Trans>
                  </span>
                ) : (s.season?.unplayedCount ?? 0) > 0 ? (
                  <span className="text-text-muted">{s.season?.unplayedCount}</span>
                ) : null}
                {s.id === open.id && <Icon name="check" className="size-4 text-accent" />}
              </MenuItem>
            ))}
          </Menu>
        </h2>
      )}
      {isTv && open.season?.episodeCount !== undefined && (
        <span data-part="episode-count" className="text-sm text-text-muted">
          <Plural value={open.season.episodeCount} one="# episode" other="# episodes" />
        </span>
      )}
    </div>
  );

  return (
    <div data-part="detail" data-kind="series">
      <DetailHeader
        work={work}
        cascadeCount={work.series?.unplayedCount ?? 0}
        meta={
          <p className="text-sm text-text-muted">
            {work.year && years ? (
              <Trans>
                {work.year} to {years}
              </Trans>
            ) : (
              work.year
            )}
            {work.year ? " · " : ""}
            <Plural value={work.series?.seasonCount ?? seasons.length} one="# season" other="# seasons" />
            {work.communityRating !== undefined ? ` · ${communityRating(work)}` : ""}
            {work.contentRating ? ` · ${work.contentRating}` : ""}
          </p>
        }
        primary={nextUp && <PlayButton work={nextUp} positionMs={nextPosition} />}
        playing={
          nextUp &&
          [nextUp.episode && formatEpisodeCode(nextUp.episode, "compact"), nextUp.title].filter(Boolean).join(" · ")
        }
        season={
          open && several
            ? {
                title: open.title,
                played: watched,
                toggle: () => {
                  if (!watched && (open.season?.unplayedCount ?? 0) > 1) setConfirmSeason(true);
                  else setPlayed(open.id, !watched);
                },
              }
            : undefined
        }
        onRestart={
          nextUp && nextPosition
            ? () => void navigate({ to: "/watch/$workId", params: { workId: nextUp.id }, search: { from: "start" } })
            : undefined
        }
      />
      <section className="flex flex-col gap-5 px-4 pb-10 sm:px-8 tv:relative tv:gap-4 max-sm:border-t max-sm:border-border max-sm:pt-4">
        {!read.data &&
          (read.isError ? (
            <LoadError error={read.error} onRetry={() => void read.refetch()} />
          ) : phone ? (
            <EpisodesSkeleton count={3} />
          ) : (
            <EpisodeShelfSkeleton />
          ))}
        {open && (
          <SeasonEpisodes seasonId={open.id} entry={nextUp?.id} count={open.season?.episodeCount} heading={heading} />
        )}
        {open && (
          <ConfirmDialog
            isOpen={confirmSeason}
            title={t`Mark ${open.season?.unplayedCount ?? 0} episodes as watched?`}
            confirmLabel={t`Mark as watched`}
            onConfirm={() => {
              setConfirmSeason(false);
              setPlayed(open.id, true);
            }}
            onCancel={() => setConfirmSeason(false)}
          />
        )}
      </section>
      <WorkRows work={work} />
    </div>
  );
}

/** The seasons as pills, the open one outlined in the accent, each with its unwatched count or a check once watched. */
function SeasonStrip({
  seasons,
  open,
  onOpen,
}: {
  seasons: readonly WorkSummary[];
  open: WorkSummary | undefined;
  onOpen: (id: string) => void;
}) {
  const { t } = useLingui();
  return (
    <TvFocusGroup focusKey="seasons" enterOn={open && `season:${open.id}`}>
      <nav data-part="season-strip" aria-label={t`Seasons`} className="flex flex-wrap gap-2">
        {seasons.map((s) => {
          const unplayed = s.season?.unplayedCount ?? 0;
          const active = s.id === open?.id;
          return (
            <TvFocusable key={s.id} focusKey={`season:${s.id}`}>
              <AriaButton
                aria-current={active}
                data-current={active || undefined}
                onPress={() => onOpen(s.id)}
                className="inline-flex h-9 cursor-pointer items-center gap-2 rounded-full border border-border px-4 touch-target text-sm font-semibold text-text hover:bg-surface-hover data-current:border-accent data-current:bg-surface-raised"
              >
                {active ? s.title : seasonLabel(s, t`Specials`)}
                {s.userState?.played ? (
                  <Icon name="check" className="size-4 text-accent" />
                ) : unplayed > 0 ? (
                  <span className="text-xs text-text-muted">{unplayed}</span>
                ) : null}
              </AriaButton>
            </TvFocusable>
          );
        })}
      </nav>
    </TvFocusGroup>
  );
}

/**
 * The season a series' page opens on. A season asked for opens when it's
 * among them; with none asked, Next Up's season does. Otherwise the first
 * season that isn't Specials does.
 */
function openSeason<S extends { id: string; season?: { number?: number } }>(
  seasons: readonly S[],
  asked: string | undefined,
  nextUp: string | undefined,
): S | undefined {
  const wanted = asked ?? nextUp;
  return seasons.find((s) => s.id === wanted) ?? seasons.find((s) => s.season?.number !== 0) ?? seasons[0];
}
