import { onlineManager, QueryClient, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useMemo } from 'react';
import { api, ApiError, type OpenItemQuery } from '@/lib/api';
import { signedIn } from '@/lib/session';
import type { CoreClub, ItemKey, Member } from '@/types';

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
  // Not under settings: saving the creditor does not ask the core again.
  coreClub: ['coreClub'] as const,
  setup: ['setup'] as const,
  mandates: ['mandates'] as const,
  mandate: (id: string) => ['mandates', id] as const,
  prenotices: (id: string) => ['mandates', id, 'prenotices'] as const,
  collections: ['collections'] as const,
  collection: (id: string) => ['collections', id] as const,
  collectionPreview: (date: string, recollect: readonly string[]) => ['collection-preview', date, recollect] as const,
  auditReport: (since: string) => ['audit-report', since] as const,
  departmentReport: (within: string) => ['department-report', within] as const,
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

/**
 * The name of the club at the core (trimmed) and whether it fits a direct
 * debit file, for filling the empty creditor name of the wizard and for
 * the hint at a different saved name; only with beitraege.einrichten. A
 * failure counts as no name and is not retried: the name is a
 * suggestion, never a reason for an error.
 */
export function useCoreClub(enabled: boolean) {
  return useQuery({
    queryKey: keys.coreClub,
    queryFn: async (): Promise<CoreClub> => {
      try {
        const c = await api.coreClub();
        const name = c.name?.trim() || null;
        return { name, fits: name !== null && c.fits === true };
      } catch {
        return { name: null, fits: false };
      }
    },
    enabled,
    retry: false,
    staleTime: 60_000,
  });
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

// Mandates and collections hold names of account holders and masked IBANs:
// gcTime 0, they leave the cache with the page. The full IBAN never goes
// into the cache (see the dialog "IBAN anzeigen").

export function useMandates() {
  return useQuery({ queryKey: keys.mandates, queryFn: api.mandates, gcTime: 0 });
}

export function useMandate(id: string) {
  return useQuery({ queryKey: keys.mandate(id), queryFn: () => api.mandate(id), gcTime: 0 });
}

export function usePrenotices(id: string) {
  return useQuery({ queryKey: keys.prenotices(id), queryFn: () => api.prenotices(id), gcTime: 0 });
}

export function useCollections() {
  return useQuery({ queryKey: keys.collections, queryFn: api.collections, gcTime: 0 });
}

export function useCollection(id: string) {
  return useQuery({ queryKey: keys.collection(id), queryFn: () => api.collection(id), gcTime: 0 });
}

/**
 * The preview of a collection on date ('' the earliest day) with the
 * returned items recollect taken again; never older than the page. While
 * only the ticked items change, the last preview of the same day stays
 * (isPlaceholderData), so the boxes keep their place and focus.
 */
export function useCollectionPreview(date: string, recollect: readonly string[], enabled: boolean) {
  return useQuery({
    queryKey: keys.collectionPreview(date, recollect),
    queryFn: () => api.collectionPreview(date, recollect),
    gcTime: 0,
    staleTime: 0,
    enabled,
    placeholderData: (previous, query) => (query?.queryKey[1] === date ? previous : undefined),
  });
}

/** The account by department of the charges of within (2027, 2027-H1, 2027-Q2, 2027-03). */
export function useDepartmentReport(within: string) {
  return useQuery({
    queryKey: keys.departmentReport(within),
    queryFn: () => api.departmentReport(within),
  });
}

/** The report for the auditors since since (RFC 3339; "" the default of the server). */
export function useAuditReport(since: string) {
  return useQuery({
    queryKey: keys.auditReport(since),
    queryFn: () => api.auditReport(since || undefined),
  });
}
