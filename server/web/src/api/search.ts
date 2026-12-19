import { infiniteQueryOptions } from "@tanstack/react-query";
import { client } from "./client";
import { apiPaths } from "./paths";
import type { SearchKind } from "./schemas";

export const searchQueries = {
  results: (q: string, kind: SearchKind | undefined, limit: number) =>
    infiniteQueryOptions({
      queryKey: ["get", apiPaths.search, { q, kind, limit }],
      initialPageParam: 0,
      queryFn: async ({ pageParam, signal }) => {
        const { data, error } = await client.GET("/api/v1/search", {
          signal,
          params: { query: { q, kind, limit, offset: pageParam } },
        });
        if (error) throw error;
        return { ...data, q, kind };
      },
      getNextPageParam: (last, _, offset) => (kind && last.sections[0]?.hasMore ? offset + limit : undefined),
    }),
};
