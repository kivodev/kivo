import { useLingui } from "@lingui/react/macro";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { listQueries, useSetInList } from "@/api/lists";
import type { WorkDetail } from "@/api/schemas";
import { useSetPlayed } from "@/api/works";
import { Button } from "@/components/Button";
import { ConfirmDialog } from "@/components/ConfirmDialog";
import { Icon } from "@/components/Icon";
import { useMarkLabel } from "@/components/workLabels";
import { TvFocusable } from "@/tv/focus";

type Props = {
  work: WorkDetail;
  /** How many episodes marking played covers, so a series or season can ask first. */
  cascadeCount?: number;
};

/** A detail page's My List and played toggles, for you. */
export function WatchToggles({ work, cascadeCount = 0 }: Props) {
  const { t } = useLingui();
  const update = useSetPlayed();
  const [confirming, setConfirming] = useState(false);
  const played = work.userState?.played ?? false;
  const markLabel = useMarkLabel(work.kind, played);
  const myList = useQuery(listQueries.all()).data?.items.find((list) => list.builtIn);
  const setInList = useSetInList();
  const onMyList = myList !== undefined && (work.listIds ?? []).includes(myList.id);
  const id = work.id;
  const setPlayed = (to: boolean) => update.mutate({ params: { path: { id } }, body: { played: to } });

  return (
    <>
      <TvFocusable focusKey="my-list">
        <Button
          variant="ghost"
          size="detail"
          aria-label={onMyList ? t`Remove from Watchlist` : t`Add to Watchlist`}
          aria-pressed={onMyList}
          isDisabled={myList === undefined}
          onPress={() => myList && setInList.mutate({ listId: myList.id, workId: id, inList: !onMyList })}
        >
          {onMyList ? <Icon name="bookmark" className="size-5 fill-current" /> : <Icon name="plus" />}
          {t`Watchlist`}
        </Button>
      </TvFocusable>
      <TvFocusable focusKey="played">
        <Button
          variant="ghost"
          size="detail"
          aria-label={markLabel}
          aria-pressed={played}
          onPress={() => (!played && cascadeCount > 1 ? setConfirming(true) : setPlayed(!played))}
        >
          <Icon name={played ? "checkCircleFill" : "checkCircle"} />
          {markLabel}
        </Button>
      </TvFocusable>
      <ConfirmDialog
        isOpen={confirming}
        title={t`Mark ${cascadeCount} episodes as watched?`}
        confirmLabel={t`Mark as watched`}
        onConfirm={() => {
          setConfirming(false);
          setPlayed(true);
        }}
        onCancel={() => setConfirming(false)}
      />
    </>
  );
}
