import { $api } from "./client";
import type { WorkKind, WorkQuery } from "./schemas";

export const workQueryQueries = {
  /** What rules and sorts can name. */
  fields: () => $api.queryOptions("get", "/api/v1/work-fields"),

  /** A field's values, those matching `q` when given. */
  values: (field: string, q: string, kinds?: WorkKind[]) =>
    $api.queryOptions("get", "/api/v1/work-fields/{field}/values", {
      params: { path: { field }, query: { q: q || undefined, kinds } },
    }),

  /** Every value a library's top-level works have for a field, which its grid's filters offer. */
  libraryValues: (field: string, library: string) =>
    $api.queryOptions("get", "/api/v1/work-fields/{field}/values", {
      params: { path: { field }, query: { libraryId: library } },
    }),

  /** The names of a field's values. */
  names: (field: string, ids: string[], kinds?: WorkKind[]) =>
    $api.queryOptions("get", "/api/v1/work-fields/{field}/values", {
      params: { path: { field }, query: { ids, kinds } },
    }),

  /** How many works a query matches, as the page's `total`. */
  count: (query: WorkQuery) => $api.queryOptions("post", "/api/v1/works/query", { body: { query, limit: 1 } }),
};
