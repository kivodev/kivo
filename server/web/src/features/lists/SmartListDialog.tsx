import { plural } from "@lingui/core/macro";
import { Trans, useLingui } from "@lingui/react/macro";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { type ReactNode, useEffect, useState } from "react";
import { useCreateList, useUpdateList } from "@/api/lists";
import { errorCode } from "@/api/problem";
import type { SortKey, WorkField, WorkKind, WorkQuery } from "@/api/schemas";
import { workQueryQueries } from "@/api/workQuery";
import { workQueries } from "@/api/works";
import { Artwork } from "@/components/Artwork";
import { Button } from "@/components/Button";
import { LoadError } from "@/components/LoadError";
import { ModalDialog, useDismissal } from "@/components/ModalDialog";
import { Select } from "@/components/Select";
import { settingsCardClass } from "@/components/SettingsLayout";
import { SubmitForm } from "@/components/SubmitForm";
import { TextField } from "@/components/TextField";
import { workShape } from "@/components/WorkBadges";
import { debounceMs, Picker, RuleCard, ValuePicker } from "./SmartListRules";
import { countOfKinds, useSmartLabels } from "./smartLabels";
import { blankGroup, draftOf, emptyRule, queryOf, refusal, ruleComplete } from "./smartQuery";

type Props = {
  /** The list being edited. Without one, Save makes a new list and opens it. */
  listId?: string;
  name?: string;
  /** The query to start from. Without one, a blank list of the catalog's first kind. */
  query?: WorkQuery;
  onClose: () => void;
};

/** The builder of a smart list's query, driven by the field catalog. */
export function SmartListDialog({ listId, name, query, onClose }: Props) {
  const { t } = useLingui();
  const fields = useQuery(workQueryQueries.fields());
  const catalog = fields.data?.items;
  const refused = catalog && query && refusal(query, catalog);
  return (
    <ModalDialog
      isOpen
      onClose={onClose}
      title={listId ? <Trans>Edit Smart List</Trans> : <Trans>New Smart List</Trans>}
      width="prose"
      part="smart-list"
    >
      {fields.isError && <LoadError error={fields.error} onRetry={() => void fields.refetch()} />}
      {refused && (
        <div className="flex flex-col gap-5">
          <p className="text-text-muted">
            {refused === "newerVersion"
              ? t`This list was made by a newer version of Kivo, so it can't be edited here.`
              : t`This list uses a rule this version of Kivo doesn't know, so it can't be edited here.`}
          </p>
          <div className="flex justify-end">
            <Button variant="primary" onPress={onClose}>
              <Trans>Close</Trans>
            </Button>
          </div>
        </div>
      )}
      {catalog && !refused && <Builder fields={catalog} listId={listId} name={name} query={query} onClose={onClose} />}
    </ModalDialog>
  );
}

/** The kinds the catalog offers, in its order. */
const kindsOf = (fields: readonly WorkField[]) => [...new Set(fields.flatMap((f) => f.kinds))];

function Builder({ fields, listId, name = "", query, onClose }: Props & { fields: readonly WorkField[] }) {
  const { t } = useLingui();
  const labels = useSmartLabels();
  const navigate = useNavigate();
  const create = useCreateList();
  const update = useUpdateList();
  const offered = kindsOf(fields);
  const [start] = useState(() => draftOf(name, query ?? { kinds: offered.slice(0, 1) }));
  const [preview, setPreview] = useState(false);
  const [draft, setDraft] = useState(start);
  useDismissal(draft !== start ? "ask" : "close");
  const [sentName, setSentName] = useState<string>();

  // The fields a rule can use with these kinds. The Libraries row is the
  // library rule, unless a saved query holds one it can't show.
  const available = (current?: string) =>
    fields.filter(
      (f) => f.field === current || (f.field !== "library" && f.kinds.some((k) => draft.kinds.includes(k))),
    );
  const newRule = () => (available().length > 0 ? emptyRule() : undefined);
  const fieldOf = (key: string) => fields.find((f) => f.field === key);
  const allRules = [...draft.rules, ...draft.groups.flatMap((g) => g.rules)];
  const complete = allRules.every((rule) => {
    const field = fieldOf(rule.field);
    return field !== undefined && ruleComplete(rule, field);
  });

  const body = JSON.stringify(queryOf(draft));
  const [counted, setCounted] = useState(body);
  useEffect(() => {
    if (body === counted) return;
    const timer = setTimeout(() => setCounted(body), debounceMs);
    return () => clearTimeout(timer);
  }, [body, counted]);
  const count = useQuery({
    ...workQueryQueries.count(JSON.parse(counted) as WorkQuery),
    enabled: complete && counted === body,
  });

  const error = create.error ?? update.error;
  const code = errorCode(error);
  const trimmed = draft.name.trim();
  const taken = Boolean(error) && code === "nameTaken" && trimmed === sentName;
  const save = () => {
    setSentName(trimmed);
    const smart = { query: queryOf(draft) };
    if (listId) {
      update.mutate({ params: { path: { id: listId } }, body: { name: trimmed, smart } }, { onSuccess: onClose });
    } else {
      create.mutate(
        { body: { name: trimmed, smart } },
        {
          onSuccess: (list) => {
            onClose();
            void navigate({ to: "/lists/$listId", params: { listId: list.id } });
          },
        },
      );
    }
  };
  const librariesField = fieldOf("library");
  const firstSort = draft.sort[0] ?? { field: "title" };
  const defaultDirection = (field?: WorkField) => field?.defaultDirection ?? "asc";
  const chosenSort =
    firstSort.field === "random"
      ? "random"
      : `${firstSort.field}:${firstSort.direction ?? defaultDirection(fieldOf(firstSort.field))}`;
  const sortOptions = [
    ...fields
      .filter((f) => f.sortable && (f.field === firstSort.field || f.kinds.some((k) => draft.kinds.includes(k))))
      .flatMap((f) => {
        const usual = defaultDirection(f);
        return [usual, usual === "asc" ? ("desc" as const) : ("asc" as const)].map((direction) => ({
          id: `${f.field}:${direction}`,
          label: labels.sort(f, direction),
          key: { field: f.field, direction },
        }));
      }),
    { id: "random", label: t`Random`, key: { field: "random" } },
  ];
  const total = count.data?.total ?? 0;
  const noun = countOfKinds(total, draft.kinds);

  return (
    <SubmitForm
      className="flex flex-col gap-5"
      onSubmit={save}
      submitLabel={<Trans>Save</Trans>}
      isPending={create.isPending || update.isPending}
      isSubmitDisabled={trimmed === "" || !complete}
      onCancel={onClose}
      error={code !== "nameTaken" ? error : null}
    >
      <TextField
        label={t`Name`}
        value={draft.name}
        onChange={(value) => setDraft((d) => ({ ...d, name: value }))}
        autoComplete="off"
        isRequired
        autoFocus
        errorMessage={taken ? t`You already have a list with that name.` : undefined}
      />
      <div className={settingsCardClass}>
        <PickerRow label={t`Show`}>
          <Picker
            label={t`Show`}
            summary={draft.kinds.map(labels.kind).join(", ")}
            options={offered.map((k) => ({ id: k, label: labels.kind(k) }))}
            selected={draft.kinds}
            onChange={(next) => {
              if (next.length === 0) return;
              const kinds = next as WorkKind[];
              const fits = (key: SortKey) =>
                key.field === "random" || fieldOf(key.field)?.kinds.some((k) => kinds.includes(k));
              setDraft((d) => ({ ...d, kinds, sort: d.sort.filter(fits) }));
            }}
          />
        </PickerRow>
        {librariesField && (
          <PickerRow label={t`Libraries`}>
            <ValuePicker
              label={t`Libraries`}
              field={librariesField}
              kinds={draft.kinds}
              selected={draft.libraries}
              emptyLabel={t`All`}
              onChange={(next) => setDraft((d) => ({ ...d, libraries: next }))}
            />
          </PickerRow>
        )}
      </div>
      <RuleCard
        labels={labels}
        kinds={draft.kinds}
        onAddGroup={() => {
          if (available().length > 0) setDraft((d) => ({ ...d, groups: [...d.groups, blankGroup()] }));
        }}
        match={draft.match}
        onMatch={(match) => setDraft((d) => ({ ...d, match }))}
        rules={draft.rules}
        onRules={(rules) => setDraft((d) => ({ ...d, rules }))}
        available={available}
        newRule={newRule}
      >
        {draft.groups.map((group) => (
          <RuleCard
            key={group.key}
            kinds={draft.kinds}
            onRemoveGroup={() => setDraft((d) => ({ ...d, groups: d.groups.filter((g) => g.key !== group.key) }))}
            labels={labels}
            match={group.match}
            onMatch={(match) =>
              setDraft((d) => ({ ...d, groups: d.groups.map((g) => (g.key === group.key ? { ...g, match } : g)) }))
            }
            rules={group.rules}
            onRules={(rules) =>
              setDraft((d) => ({
                ...d,
                groups: d.groups.flatMap((g) =>
                  g.key !== group.key ? [g] : rules.length > 0 ? [{ ...g, rules }] : [],
                ),
              }))
            }
            available={available}
            newRule={newRule}
          />
        ))}
      </RuleCard>
      <div className={settingsCardClass}>
        <PickerRow label={t`Sort`}>
          <Select
            variant="compact"
            label={t`Sort`}
            options={sortOptions}
            selected={chosenSort}
            onChange={(id) => {
              const chosen = sortOptions.find((o) => o.id === id);
              if (chosen) setDraft((d) => ({ ...d, sort: [chosen.key] }));
            }}
          />
        </PickerRow>
      </div>
      {complete && counted === body && count.data && (
        <div className="flex items-center justify-between gap-2">
          <p data-part="smart-count" className="text-sm text-text-muted tabular-nums">
            {plural(total, { one: `${noun} matches`, other: `${noun} match` })}
          </p>
          <Button variant="ghost" isDisabled={total === 0} onPress={() => setPreview(true)}>
            <Trans>Preview</Trans>
          </Button>
        </div>
      )}
      {preview && <Preview query={queryOf(draft)} onClose={() => setPreview(false)} />}
    </SubmitForm>
  );
}

function PickerRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-h-12 items-center justify-between gap-4 px-4 py-2">
      <span>{label}</span>
      {children}
    </div>
  );
}

function Preview({ query, onClose }: { query: WorkQuery; onClose: () => void }) {
  const result = useInfiniteQuery(workQueries.preview(query));
  return (
    <ModalDialog isOpen onClose={onClose} title={<Trans>Preview</Trans>} width="prose" placement="side">
      {result.isPending && <Trans>Loading…</Trans>}
      {result.isError && <LoadError error={result.error} onRetry={() => void result.refetch()} />}
      <div className="grid grid-cols-3 gap-3 sm:grid-cols-4">
        {result.data?.pages
          .flatMap((page) => page.items)
          .map((work) => (
            <div key={work.id} className="min-w-0">
              <Artwork
                image={work.images.poster ?? work.images.still ?? work.images.backdrop}
                title={work.title}
                shape={workShape(work.kind)}
                width={240}
              />
              <p className="mt-1 line-clamp-2 text-sm">{work.title}</p>
            </div>
          ))}
      </div>
      {result.hasNextPage && (
        <Button isPending={result.isFetchingNextPage} onPress={() => void result.fetchNextPage()}>
          <Trans>Load more</Trans>
        </Button>
      )}
    </ModalDialog>
  );
}
