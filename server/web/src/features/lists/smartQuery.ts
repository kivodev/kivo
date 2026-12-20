import type { Rule, RuleGroup, SortKey, WorkField, WorkKind, WorkQuery } from "@/api/schemas";

/** The newest query format this client reads. */
const supportedVersion = 2;

type Match = RuleGroup["match"];

export type DraftRule = { key: number; field: string; op: string; values: string[] };
export type DraftGroup = { key: number; match: Match; rules: DraftRule[] };

/**
 * A query as the builder edits it. A root matching all has its `anyOf`
 * library rule as the Libraries row; a root matching any keeps it among its
 * rules, since a row would AND it. Each rule and group has a key for its row.
 * maxWorks and further sort keys aren't edited and are saved as they were.
 */
export type Draft = {
  name: string;
  kinds: WorkKind[];
  libraries: string[];
  match: Match;
  rules: DraftRule[];
  groups: DraftGroup[];
  sort: SortKey[];
  maxWorks?: number;
};

let lastKey = 0;
const newKey = () => ++lastKey;

const libraryField = "library";

function draftRule(rule: Rule): DraftRule {
  const values = rule.values ?? [];
  return {
    ...rule,
    key: newKey(),
    values: rule.field === "tag" ? [...new Set(values.map((v) => v.toLowerCase()))] : values,
  };
}

/** The rule a new row starts with: no field until one is chosen. */
export function emptyRule(): DraftRule {
  return { key: newKey(), field: "", op: "", values: [] };
}

/** A rule on a chosen field: its first operator and no values. */
export function blankRule(field: WorkField): DraftRule {
  return { key: newKey(), field: field.field, op: field.ops[0]?.op ?? "", values: [] };
}

/** A group holding one blank rule. */
export function blankGroup(): DraftGroup {
  return { key: newKey(), match: "any", rules: [emptyRule()] };
}

/** Why a saved query can't be edited here, if it can't. */
export function refusal(query: WorkQuery, fields: readonly WorkField[]): "newerVersion" | "unknownField" | undefined {
  if ((query.version ?? 0) > supportedVersion) return "newerVersion";
  const known = (rule: Rule) => fields.some((f) => f.field === rule.field && f.ops.some((o) => o.op === rule.op));
  const sortable = (key: SortKey) => key.field === "random" || fields.some((f) => f.field === key.field && f.sortable);
  return rulesOf(query).every(known) && (query.sort ?? []).every(sortable) ? undefined : "unknownField";
}

/** Every rule of a query, the root's and its groups'. */
export function rulesOf(query: WorkQuery): Rule[] {
  return [query.where, ...(query.where?.groups ?? [])].flatMap((g) => g?.rules ?? []);
}

export function draftOf(name: string, query: WorkQuery): Draft {
  const rules = query.where?.rules ?? [];
  const match = query.where?.match ?? "all";
  const libraries =
    !query.libraryIds?.length && match === "all"
      ? rules.find((r) => r.field === libraryField && r.op === "anyOf")
      : undefined;
  return {
    name,
    kinds: query.kinds,
    libraries: libraries?.values ?? query.libraryIds ?? [],
    match,
    rules: rules.filter((r) => r !== libraries).map(draftRule),
    groups: (query.where?.groups ?? []).map((g) => ({
      key: newKey(),
      match: g.match,
      rules: (g.rules ?? []).map(draftRule),
    })),
    sort: query.sort ?? [],
    maxWorks: query.maxWorks,
  };
}

const wireRule = ({ field, op, values }: DraftRule): Rule => ({ field, op, ...(values.length > 0 ? { values } : {}) });

/** The query a draft saves. The server stamps its version. */
export function queryOf(draft: Draft): WorkQuery {
  const rules = [
    ...(draft.match === "all" && draft.libraries.length > 0
      ? [{ field: libraryField, op: "anyOf", values: draft.libraries }]
      : []),
    ...draft.rules.map(wireRule),
  ];
  const groups = draft.groups.map((g) => ({ match: g.match, rules: g.rules.map(wireRule) }));
  const where = {
    match: draft.match,
    ...(rules.length > 0 ? { rules } : {}),
    ...(groups.length > 0 ? { groups } : {}),
  };
  return {
    kinds: draft.kinds,
    ...(draft.match === "any" && draft.libraries.length ? { libraryIds: draft.libraries } : {}),
    ...(rules.length > 0 || groups.length > 0 ? { where } : {}),
    ...(draft.sort.length > 0 ? { sort: draft.sort } : {}),
    ...(draft.maxWorks !== undefined ? { maxWorks: draft.maxWorks } : {}),
  };
}

/** Whether an operator's value is a relative duration. */
export const isDurationOp = (op: string) => op === "within" || op === "notWithin";

const msPerMinute = 60_000;

/** A number value as typed: a field in milliseconds takes minutes. */
export function typedValue(field: WorkField, value: string): string {
  return field.unit === "ms" && value !== "" && Number.isFinite(Number(value))
    ? String(Number(value) / msPerMinute)
    : value;
}

/** The value saved for what was typed. */
export function storedValue(field: WorkField, typed: string): string {
  return field.unit === "ms" && typed.trim() !== "" && Number.isFinite(Number(typed))
    ? String(Math.round(Number(typed) * msPerMinute))
    : typed;
}

const durationForm = /^P[1-9][0-9]{0,3}[DWMY]$/;
const dateForm = /^\d{4}-\d{2}-\d{2}$/;

function validValue(field: WorkField, op: string, value: string): boolean {
  if (isDurationOp(op)) return durationForm.test(value);
  switch (field.type) {
    case "number":
      return value.trim() !== "" && Number.isFinite(Number(value));
    case "date":
      return dateForm.test(value);
    default:
      return value.trim() !== "";
  }
}

/** Whether a rule has every value its operator takes, each well formed. */
export function ruleComplete(rule: DraftRule, field: WorkField): boolean {
  const arity = field.ops.find((o) => o.op === rule.op)?.arity ?? 0;
  if (arity === 0) return true;
  if (arity === -1 ? rule.values.length === 0 : rule.values.length !== arity) return false;
  return rule.values.every((v) => validValue(field, rule.op, v));
}
