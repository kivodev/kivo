import { Trans, useLingui } from "@lingui/react/macro";
import type { ReactNode } from "react";
import type { WorkDetail, WorkUpdate } from "@/api/schemas";
import { useUpdateWork } from "@/api/works";
import { fieldText, listOf, SubmitForm } from "@/components/SubmitForm";
import { TextField } from "@/components/TextField";
import { changes } from "@/lib/draft";

type Props = {
  work: WorkDetail;
  onDone: () => void;
  /** Additional work changes beyond title, overview and genres. */
  extraChanges: (data: FormData) => WorkUpdate;
  /** Label for the overview field ("Description" for books, "Overview" for video). */
  overviewLabel: string;
  /** Fields between Title and Overview/Genres. */
  children: (lock: (field: string) => boolean) => ReactNode;
  /** Optional fields after Genres (e.g. Studios for video works). */
  afterGenres?: (lock: (field: string) => boolean) => ReactNode;
};

/**
 * Shared form shell for editing a work's metadata. Handles submission,
 * locked-field lookup, Title, and the trailing Overview/Description and Genres
 * fields; each work kind supplies its own middle (and optional trailing) fields.
 */
export function WorkEditForm({ work, onDone, extraChanges, overviewLabel, children, afterGenres }: Props) {
  const { t } = useLingui();
  const update = useUpdateWork();
  const locked = new Set(work.lockedFields ?? []);
  const lock = (field: string) => locked.has(field);

  return (
    <SubmitForm
      onSubmit={(data) => {
        const common = changes(
          { title: work.title, overview: work.overview ?? "", genres: work.genres },
          {
            title: fieldText(data, "title"),
            overview: fieldText(data, "overview"),
            genres: listOf(fieldText(data, "genres")),
          },
        );
        const body: WorkUpdate = { ...common, ...extraChanges(data) };
        if (Object.keys(body).length === 0) onDone();
        else update.mutate({ params: { path: { id: work.id } }, body }, { onSuccess: onDone });
      }}
      submitLabel={<Trans>Save</Trans>}
      isPending={update.isPending}
      onCancel={onDone}
      error={update.error}
    >
      <TextField
        variant="form"
        label={t`Title`}
        name="title"
        defaultValue={work.title}
        isRequired
        locked={lock("title")}
      />
      {children(lock)}
      <TextField
        variant="form"
        label={overviewLabel}
        name="overview"
        defaultValue={work.overview ?? ""}
        multiline
        locked={lock("overview")}
      />
      <TextField
        variant="form"
        label={t`Genres`}
        name="genres"
        defaultValue={work.genres.join(", ")}
        description={t`Separated by commas.`}
        locked={lock("genres")}
      />
      {afterGenres?.(lock)}
    </SubmitForm>
  );
}
