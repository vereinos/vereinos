import { onlineManager, QueryClient, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useMemo } from 'react';
import { api, ApiError, type OpenItemQuery } from '@/lib/api';
import { signedIn } from '@/lib/session';
import type { ItemKey, Member } from '@/types';

// Everything stays in the query cache of the page, nothing on the device
// (no persister): names and amounts are personal data.
export const keys = {
  me: ['me'] as const,
  feeTypes: ['fee-types'] as const,
  members: ['members'] as const,
  feeRates: ['fee-rates'] as const,
  reductions: ['reductions'] as const,
  memberReductions: ['member-reductions'] as const,
  payers: ['payers'] as const,
  openItems: ['open-items'] as const,
  openItemsOf: (q: OpenItemQuery) => ['open-items', q] as const,
  history: ['charge-history'] as const,
  historyOf: (k: ItemKey) => ['charge-history', k] as const,
  settings: ['settings'] as const,
  setup: ['setup'] as const,
};

/** Retries only what may pass on its own: a server error, or no answer while online. */
export function retry(count: number, error: unknown): boolean {
  if (error instanceof ApiError && error.status >= 400 && error.status < 500) return false;
  if (error instanceof ApiError && error.status === 0 && !navigator.onLine) return false;
  return count < 2;
}

export function createQueryClient(options: { retry?: boolean } = {}): QueryClient {
  onlineManager.setOnline(navigator.onLine);
  return new QueryClient({
    defaultOptions: {
      // 'always': without network a call fails at once (status 0) and the
      // page says so, instead of waiting paused.
      queries: { retry: options.retry === false ? false : retry, networkMode: 'always', refetchOnReconnect: true, staleTime: 10_000 },
      mutations: { retry: false, networkMode: 'always' },
    },
  });
}

export function useMe() {
  return useQuery({
    queryKey: keys.me,
    queryFn: async () => {
      const me = await api.me();
      signedIn();
      return me;
    },
    staleTime: 60_000,
  });
}

export function useFeeTypes() {
  return useQuery({ queryKey: keys.feeTypes, queryFn: api.feeTypes });
}

/** The register, live from the core; gcTime 0: the names leave the cache with the last page that shows them. */
export function useMembers() {
  const query = useQuery({ queryKey: keys.members, queryFn: api.members, gcTime: 0 });
  const byId = useMemo(() => new Map<string, Member>((query.data ?? []).map((m) => [m.member, m])), [query.data]);
  return { ...query, byId };
}

/** The settings with the creditor (IBAN masked); gcTime 0: the creditor leaves the cache with the page. */
export function useSettings() {
  return useQuery({ queryKey: keys.settings, queryFn: api.settings, gcTime: 0 });
}

export function useSetup() {
  return useQuery({ queryKey: keys.setup, queryFn: api.setup });
}

export function useFeeRates() {
  return useQuery({ queryKey: keys.feeRates, queryFn: api.feeRates });
}

export function useReductions() {
  return useQuery({ queryKey: keys.reductions, queryFn: api.reductions });
}

export function useMemberReductions() {
  return useQuery({ queryKey: keys.memberReductions, queryFn: api.memberReductions });
}

export function usePayers() {
  return useQuery({ queryKey: keys.payers, queryFn: api.payers });
}

/** The Sollliste, page by page ("Mehr laden"). */
export function useOpenItems(q: Omit<OpenItemQuery, 'after'>) {
  return useInfiniteQuery({
    queryKey: keys.openItemsOf(q),
    queryFn: ({ pageParam }) => api.openItems({ ...q, after: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next ?? undefined,
    gcTime: 0,
  });
}

/** One key with its balance and every charge with its payments; gcTime 0 as the Sollliste. */
export function useChargeHistory(k: ItemKey) {
  return useQuery({ queryKey: keys.historyOf(k), queryFn: () => api.chargeHistory(k), gcTime: 0 });
}

/** The open items of one member, for the target of an offset. */
export function useOpenItemsOfMember(member: string, enabled: boolean) {
  const q: OpenItemQuery = { member, state: 'open', limit: 500 };
  return useQuery({ queryKey: keys.openItemsOf(q), queryFn: () => api.openItems(q), gcTime: 0, enabled });
}

/** A change that loads the given lists again once it worked. */
export function useChange<V, R>(fn: (v: V) => Promise<R>, refresh: readonly (readonly unknown[])[]) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: async () => {
      await Promise.all(refresh.map((key) => qc.invalidateQueries({ queryKey: key })));
    },
  });
}
