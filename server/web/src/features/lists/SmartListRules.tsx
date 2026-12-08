import { Trans, useLingui } from "@lingui/react/macro";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Fragment, type ReactNode, useEffect, useState } from "react";
import {
  Button as AriaButton,
  Checkbox,
  CheckboxGroup,
  Dialog,
  DialogTrigger,
  Input,
  SearchField,
} from "react-aria-components";
import type { WorkField } from "@/api/schemas";
import { workQueryQueries } from "@/api/workQuery";
import { Button } from "@/components/Button";
import { CheckBox } from "@/components/CheckBox";
import { Icon } from "@/components/Icon";
import { Popover } from "@/components/Popover";
import { Select } from "@/components/Select";
import { settingsCardClass } from "@/components/SettingsLayout";
import { TextField } from "@/components/TextField";
import { type SmartLabels, useSmartLabels } from "./smartLabels";
import { blankRule, type Draft, type DraftRule, isDurationOp, storedValue, typedValue } from "./smartQuery";

// The smart list dialog's rules: a rule's card and the pickers for its values.

export const debounceMs = 350;

/** A list of rules, its match, Add Rule, and whatever ends the card. The match is a picker when it has `onMatch`. */
export function RuleCard({
  labels,
  match,
  onMatch,
  rules,
  onRules,
  available,
  newRule,
  children,
}: {
  labels: SmartLabels;
  match: Draft["match"];
  onMatch?: (match: Draft["match"]) => void;
  rules: DraftRule[];
  onRules: (rules: DraftRule[]) => void;
  available: (current?: string) => WorkField[];
  newRule: () => DraftRule | undefined;
  children?: ReactNode;
}) {
  const { t } = useLingui();
  return (
    <section className="flex flex-col gap-1.5">
      <h3 className="flex items-center gap-1 pl-4 text-sm font-semibold text-text-muted">
        {!onMatch ? (
          match === "any" ? (
            <Trans>Match Any of These</Trans>
          ) : (
            <Trans>Match All of These</Trans>
          )
        ) : (
          <Trans>
            Match{" "}
            <Select
              variant="compact"
              label={t`Match`}
              options={[
                { id: "all", label: t`All` },
                { id: "any", label: t`Any` },
              ]}
              selected={match}
              onChange={onMatch}
            />{" "}
            of These
          </Trans>
        )}
      </h3>
      <div className={settingsCardClass}>
        {rules.map((rule) => (
          <RuleRow
            key={rule.key}
            rule={rule}
            labels={labels}
            available={available}
            onChange={(next) => onRules(rules.map((r) => (r.key === rule.key ? next : r)))}
            onRemove={() => onRules(rules.filter((r) => r.key !== rule.key))}
          />
        ))}
        <button
          type="button"
          onClick={() => {
            const rule = newRule();
            if (rule) onRules([...rules, rule]);
          }}
          className="flex min-h-12 w-full cursor-pointer items-center px-4 text-left font-medium text-accent hover:bg-surface-hover"
        >
          <Trans>Add Rule</Trans>
        </button>
        {children}
      </div>
    </section>
  );
}

function RuleRow({
  rule,
  labels,
  available,
  onChange,
  onRemove,
}: {
  rule: DraftRule;
  labels: SmartLabels;
  available: (current?: string) => WorkField[];
  onChange: (rule: DraftRule) => void;
  onRemove: () => void;
}) {
  const { t } = useLingui();
  const fields = available(rule.field);
  const field = fields.find((f) => f.field === rule.field);
  if (!field && rule.field !== "") return null;
  const arity = field?.ops.find((o) => o.op === rule.op)?.arity ?? 0;
  const setOp = (op: string) => {
    const nextArity = field?.ops.find((o) => o.op === op)?.arity;
    const keep = nextArity === arity && isDurationOp(op) === isDurationOp(rule.op);
    onChange({ ...rule, op, values: keep ? rule.values : [] });
  };
  return (
    <div data-part="rule" className="flex min-h-12 flex-wrap items-center gap-x-2 gap-y-1 px-4 py-2">
      <Select
        variant="compact"
        label={t`Field`}
        options={fields.map((f) => ({ id: f.field, label: labels.field(f) }))}
        selected={rule.field}
        {...(field ? {} : { value: t`Choose` })}
        onChange={(key) => {
          const next = fields.find((f) => f.field === key);
          if (next) onChange({ ...blankRule(next), key: rule.key });
        }}
      />
      {field && (
        <Select
          variant="compact"
          label={t`Condition`}
          options={field.ops.map((o) => ({ id: o.op, label: labels.op(o.op, field.type) }))}
          selected={rule.op}
          onChange={setOp}
        />
      )}
      {field &&
        arity !== 0 &&
        (field.valueSource ? (
          <ValuePicker
            label={labels.field(field)}
            field={field}
            selected={rule.values}
            onChange={(values) => onChange({ ...rule, values })}
          />
        ) : (
          <TypedValues rule={rule} field={field} arity={arity} onChange={(values) => onChange({ ...rule, values })} />
        ))}
      <Button variant="ghost" size="icon" aria-label={t`Remove rule`} className="ml-auto" onPress={onRemove}>
        <Icon name="close" className="size-4" />
      </Button>
    </div>
  );
}

/** A typed value, or two for between. */
function TypedValues({
  rule,
  field,
  arity,
  onChange,
}: {
  rule: DraftRule;
  field: WorkField;
  arity: number;
  onChange: (values: string[]) => void;
}) {
  const { t } = useLingui();
  const labels = useSmartLabels();
  const placeholder = field.type === "date" ? "YYYY-MM-DD" : undefined;
  if (isDurationOp(rule.op)) return <DurationValue value={rule.values[0] ?? ""} onChange={onChange} />;
  return (
    <>
      {Array.from({ length: arity }, (_, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: the inputs are positional and never reorder.
        <Fragment key={i}>
          {i === 1 && (
            <span className="text-sm text-text-muted">
              <Trans>and</Trans>
            </span>
          )}
          <div className={field.type === "text" ? "w-48" : "w-28"}>
            <RuleTextField
              field={field}
              label={labels.field(field)}
              placeholder={placeholder}
              stored={rule.values[i] ?? ""}
              onChange={(stored) =>
                onChange(Array.from({ length: arity }, (_, k) => (k === i ? stored : (rule.values[k] ?? ""))))
              }
            />
          </div>
        </Fragment>
      ))}
      {field.unit === "ms" && <span className="text-sm text-text-muted">{t`min`}</span>}
    </>
  );
}

function RuleTextField({
  field,
  label,
  placeholder,
  stored,
  onChange,
}: {
  field: WorkField;
  label: string;
  placeholder: string | undefined;
  stored: string;
  onChange: (stored: string) => void;
}) {
  const formatted = typedValue(field, stored);
  const [draft, setDraft] = useState<string>();
  const value = field.unit === "ms" && draft !== undefined && storedValue(field, draft) === stored ? draft : formatted;
  return (
    <TextField
      aria-label={label}
      placeholder={placeholder}
      inputMode={field.type === "number" ? "decimal" : undefined}
      value={value}
      onChange={(text) => {
        const next = storedValue(field, text);
        setDraft(field.unit === "ms" ? text : undefined);
        onChange(next);
      }}
      onBlur={() => setDraft(undefined)}
    />
  );
}

/** How far back a relative date looks: a number and a unit, saved as P30D. */
function DurationValue({ value, onChange }: { value: string; onChange: (values: string[]) => void }) {
  const { t } = useLingui();
  const [, amount = "", unit = "D"] = /^P(\d*)([DWMY])$/.exec(value) ?? [];
  return (
    <>
      <div className="w-20">
        <TextField
          aria-label={t`How many`}
          inputMode="numeric"
          value={amount}
          onChange={(text) => onChange([`P${text}${unit}`])}
        />
      </div>
      <Select
        variant="compact"
        label={t`Unit`}
        options={[
          { id: "D", label: t`days` },
          { id: "W", label: t`weeks` },
          { id: "M", label: t`months` },
          { id: "Y", label: t`years` },
        ]}
        selected={unit}
        onChange={(next) => onChange([`P${amount}${next}`])}
      />
    </>
  );
}

/**
 * The values of a field with values to choose: the field's list, or a
 * search of it for a field with many. A value picked keeps its name
 * whatever the search shows.
 */
export function ValuePicker({
  label,
  field,
  selected,
  emptyLabel,
  onChange,
}: {
  label: string;
  field: WorkField;
  selected: string[];
  /** What the picker says with nothing chosen, when that means something. */
  emptyLabel?: string;
  onChange: (values: string[]) => void;
}) {
  const { t } = useLingui();
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const [q, setQ] = useState("");
  useEffect(() => {
    if (text === q) return;
    const timer = setTimeout(() => setQ(text), debounceMs);
    return () => clearTimeout(timer);
  }, [text, q]);
  const searches = field.valueSource === "search";
  const results = useQuery({
    ...workQueryQueries.values(field.field, searches ? q : ""),
    enabled: open,
    placeholderData: keepPreviousData,
  });
  const named = useQuery({
    ...workQueryQueries.names(field.field, selected),
    enabled: selected.length > 0,
    placeholderData: keepPreviousData,
  });
  const shown = results.data?.items ?? [];
  const names = new Map([...(named.data?.items ?? []), ...shown].map((v) => [v.value, v.name]));
  const nameOf = (value: string) => names.get(value) ?? (named.isFetched ? value : "");
  const options = [
    ...selected.filter((v) => !shown.some((r) => r.value === v)).map((v) => ({ id: v, label: nameOf(v) })),
    ...shown.map((r) => ({ id: r.value, label: r.name })),
  ];
  return (
    <Picker
      label={label}
      summary={selected.length > 0 ? selected.map(nameOf).join(", ") : (emptyLabel ?? t`Choose`)}
      options={options}
      selected={selected}
      onChange={onChange}
      onOpenChange={setOpen}
      search={
        searches ? (
          <SearchField aria-label={t`Search`} value={text} onChange={setText} autoFocus>
            <Input
              placeholder={t`Search`}
              className="h-9 w-full rounded-md border border-border bg-surface px-3 text-sm text-text outline-none focus:border-accent"
            />
          </SearchField>
        ) : undefined
      }
    />
  );
}

/** A button naming what's chosen, opening a list to choose any number of. */
export function Picker({
  label,
  summary,
  options,
  selected,
  onChange,
  onOpenChange,
  search,
}: {
  label: string;
  summary: string;
  options: readonly { id: string; label: string }[];
  selected: readonly string[];
  onChange: (values: string[]) => void;
  onOpenChange?: (open: boolean) => void;
  search?: ReactNode;
}) {
  return (
    <DialogTrigger onOpenChange={onOpenChange}>
      <AriaButton
        aria-label={`${label}: ${summary}`}
        className="-mx-1 inline-flex max-w-full min-w-0 cursor-pointer items-center gap-0.5 rounded-sm px-1 font-semibold touch-target text-text hover:text-accent"
      >
        <span className="truncate">{summary}</span>
        <Icon name="chevronDown" className="size-4 shrink-0" />
      </AriaButton>
      <Popover placement="bottom end" className="w-72">
        <Dialog aria-label={label} className="flex flex-col gap-1 p-1 outline-none">
          {search}
          <CheckboxGroup
            aria-label={label}
            value={[...selected]}
            onChange={onChange}
            className="flex max-h-72 flex-col overflow-auto"
          >
            {options.map((o) => (
              <Checkbox
                key={o.id}
                value={o.id}
                className="group flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm text-text hover:bg-surface-hover"
              >
                <CheckBox />
                <span className="truncate">{o.label}</span>
              </Checkbox>
            ))}
          </CheckboxGroup>
        </Dialog>
      </Popover>
    </DialogTrigger>
  );
}
