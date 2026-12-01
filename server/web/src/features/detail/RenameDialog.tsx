import { Trans, useLingui } from "@lingui/react/macro";
import { useState } from "react";
import { useIsAdmin } from "@/api/users";
import { Button } from "@/components/Button";
import { ModalDialog } from "@/components/ModalDialog";
import { SubmitForm } from "@/components/SubmitForm";
import { TextField } from "@/components/TextField";
import { isTv } from "@/tv/flag";

type DialogProps = {
  isOpen: boolean;
  name: string;
  isPending: boolean;
  error: unknown;
  onRename: (name: string) => void;
  onClose: () => void;
};

/**
 * Renames an author, narrator or series. If another one already has the
 * name, the two are merged, and the dialog says so.
 */
function RenameDialog({ isOpen, name, isPending, error, onRename, onClose }: DialogProps) {
  const { t } = useLingui();
  return (
    <ModalDialog isOpen={isOpen} onClose={onClose} title={<Trans>Rename {name}</Trans>} width="form">
      <SubmitForm
        onSubmit={(data) => {
          const next = String(data.get("name") ?? "").trim();
          if (next === "" || next === name) onClose();
          else onRename(next);
        }}
        submitLabel={<Trans>Rename</Trans>}
        isPending={isPending}
        onCancel={onClose}
        error={error}
      >
        <TextField
          variant="form"
          label={t`Name`}
          name="name"
          defaultValue={name}
          isRequired
          maxLength={500}
          description={t`Using an existing name merges the two. The new name is kept through rescans.`}
        />
      </SubmitForm>
    </ModalDialog>
  );
}

type ActionProps = {
  id: string;
  name: string;
  /** Whether the Rename button is offered (e.g. a person with books). Defaults to true. */
  enabled?: boolean;
  className?: string;
  mutation: {
    isPending: boolean;
    error: unknown;
    mutate: (
      variables: { params: { path: { id: string } }; body: { name: string } },
      options: { onSuccess: (result: { id: string }) => void },
    ) => void;
  };
  /** Called when renaming merged into another ID, so the caller can replace the route. */
  onMerged: (mergedId: string) => void;
};

/**
 * Admin-only Rename button and dialog for an author, narrator or series.
 * Hidden on TV or when `enabled` is false.
 */
export function RenameAction({ id, name, enabled = true, className, mutation, onMerged }: ActionProps) {
  const isAdmin = useIsAdmin();
  const [open, setOpen] = useState(false);
  if (!isAdmin || !enabled || isTv) return null;
  return (
    <>
      <Button size="sm" variant="ghost" className={className} onPress={() => setOpen(true)}>
        <Trans>Rename</Trans>
      </Button>
      <RenameDialog
        isOpen={open}
        name={name}
        isPending={mutation.isPending}
        error={mutation.error}
        onClose={() => setOpen(false)}
        onRename={(next) =>
          mutation.mutate(
            { params: { path: { id } }, body: { name: next } },
            {
              onSuccess: (result) => {
                setOpen(false);
                if (result.id !== id) onMerged(result.id);
              },
            },
          )
        }
      />
    </>
  );
}
