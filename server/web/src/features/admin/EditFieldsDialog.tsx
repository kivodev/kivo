import { Trans, useLingui } from "@lingui/react/macro";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { WorkDetail, WorkUpdate } from "@/api/schemas";
import { workQueries } from "@/api/works";
import { ModalDialog } from "@/components/ModalDialog";
import { NumberField } from "@/components/NumberField";
import { Select } from "@/components/Select";
import { fieldText, listOf } from "@/components/SubmitForm";
import { TextField } from "@/components/TextField";
import { changes } from "@/lib/draft";
import { EditBookForm } from "./EditBookForm";
import { WorkEditForm } from "./WorkEditForm";

type Props = { work: WorkDetail; isOpen: boolean; onClose: () => void };

/**
 * Edit fields. An edited field is locked, so refreshes keep it, and it
 * shows a lock. Only the fields that changed are sent.
 */
export function EditFieldsDialog({ work, isOpen, onClose }: Props) {
  const title = work.title;
  return (
    <ModalDialog isOpen={isOpen} onClose={onClose} title={<Trans>Edit {title}</Trans>}>
      {work.kind === "book" ? (
        <EditBookForm work={work} onDone={onClose} />
      ) : (
        <EditFieldsForm work={work} onDone={onClose} />
      )}
    </ModalDialog>
  );
}

/** The content rating option for none. */
const unrated = "unrated";

/** The video-specific fields that differ from the work, which a save sends and locks. */
function videoChanges(work: WorkDetail, data: FormData, contentRating: string): WorkUpdate {
  const text = (name: string) => fieldText(data, name);
  const year = text("year") === "" ? undefined : Number(text("year"));
  return changes(
    {
      sortTitle: work.sortTitle ?? work.title,
      originalTitle: work.originalTitle ?? "",
      year: work.year,
      contentRating: work.contentRating ?? "",
      studios: work.studios,
    },
    {
      sortTitle: text("sortTitle"),
      originalTitle: text("originalTitle"),
      // A cleared year keeps the work's current year.
      year: year ?? work.year,
      contentRating: contentRating === unrated ? "" : contentRating,
      studios: listOf(text("studios")),
    },
  );
}

function EditFieldsForm({ work, onDone }: { work: WorkDetail; onDone: () => void }) {
  const { t } = useLingui();
  const [contentRating, setContentRating] = useState(work.contentRating || unrated);
  const ratings = useQuery(workQueries.contentRatings(work.id)).data?.items ?? [];
  // The work's own rating stays a choice even when the list lacks it, as
  // with a rating from an NFO.
  const names = ratings.map((r) => r.name);
  if (work.contentRating && !names.includes(work.contentRating)) names.push(work.contentRating);
  const ratingOptions = [{ id: unrated, label: t`Unrated` }, ...names.map((n) => ({ id: n, label: n }))];

  return (
    <WorkEditForm
      work={work}
      onDone={onDone}
      overviewLabel={t`Overview`}
      extraChanges={(data) => videoChanges(work, data, contentRating)}
      afterGenres={(lock) => (
        <TextField
          variant="form"
          label={t`Studios`}
          name="studios"
          defaultValue={work.studios.join(", ")}
          description={t`Separated by commas.`}
          locked={lock("studios")}
        />
      )}
    >
      {(lock) => (
        <>
          <TextField
            variant="form"
            label={t`Sort title`}
            name="sortTitle"
            defaultValue={work.sortTitle ?? work.title}
            isRequired
            locked={lock("sortTitle")}
          />
          <TextField
            variant="form"
            label={t`Original title`}
            name="originalTitle"
            defaultValue={work.originalTitle ?? ""}
            locked={lock("originalTitle")}
          />
          <div className="grid grid-cols-2 gap-4">
            <NumberField
              variant="form"
              label={t`Year`}
              name="year"
              defaultValue={work.year}
              formatOptions={{ useGrouping: false }}
              locked={lock("year")}
            />
            <Select
              variant="form"
              label={t`Content rating`}
              options={ratingOptions}
              selected={contentRating}
              onChange={setContentRating}
              locked={lock("contentRating")}
            />
          </div>
        </>
      )}
    </WorkEditForm>
  );
}
