import { onlineManager, QueryClient, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, ApiError } from '@/lib/api';
import { signedIn } from '@/lib/session';

// Everything stays in the query cache of the page, nothing on the device
// (no persister). Booking texts may hold names: entries and drafts leave
// the cache with the last page that shows them (gcTime 0).
export const keys = {
  me: ['me'] as const,
  settings: ['settings'] as const,
  setup: ['setup'] as const,
  restore: ['restore'] as const,
  years: ['years'] as const,
  accounts: ['accounts'] as const,
  accountsOf: (year: number | null) => ['accounts', year] as const,
  categories: ['categories'] as const,
  costCenters: ['cost-centers'] as const,
  departments: ['departments'] as const,
  // Names of the roles of the core: no holders (gcTime 0, never kept).
  roles: ['roles'] as const,
  subCash: ['sub-cash'] as const,
  entries: ['entries'] as const,
  // Sums of the year: no booking texts, no persons.
  overview: ['overview'] as const,
  overviewOf: (year: number) => ['overview', year] as const,
  // The checklist of a year: reasons to reopen may hold names (gcTime 0).
  closing: ['closing'] as const,
  closingOf: (year: number) => ['closing', year] as const,
  // The audit page: findings and the names of the auditors (gcTime 0).
  audit: ['audit'] as const,
  auditOf: (year: number) => ['audit', year] as const,
  // The budgets: the reference of a decision is free text (gcTime 0).
  budgets: ['budgets'] as const,
  budgetsOf: (year: number) => ['budgets', 'year', year] as const,
  budget: (id: string) => ['budgets', 'one', id] as const,
  entriesOf: (accountId: string, year: number) => ['entries', accountId, year] as const,
  // One entry, for an approval; below entries, so a reversal loads it anew.
  entry: (id: string) => ['entries', 'one', id] as const,
  // The approvals: the reason of a reversal is free text (gcTime 0).
  approvals: ['approvals'] as const,
  approvalsAll: ['approvals', 'all'] as const,
  approvalsPending: ['approvals', 'PENDING'] as const,
  approvalsWaiting: ['approvals', 'waiting'] as const,
  drafts: ['drafts'] as const,
  // Counts: sums, pieces and the reason of a difference (no names, the field says so).
  counts: ['counts'] as const,
  countsOf: (accountId: string, year: number) => ['counts', 'list', accountId, year] as const,
  countPreview: (accountId: string, day: string) => ['counts', 'preview', accountId, day] as const,
  // Not below drafts: refreshing the list must not load a draft just booked.
  draft: (id: string) => ['draft', id] as const,
  // The reserves: name, purpose, reference and reason are free text (gcTime 0).
  reserves: ['reserves'] as const,
  reservesOf: (year: number) => ['reserves', year] as const,
  reserve: (id: string) => ['reserves', 'detail', id] as const,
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

/** The settings, only with finanzen.lesen (enabled): a sub cash box alone may not read them. */
export function useSettings(enabled = true) {
  return useQuery({ queryKey: keys.settings, queryFn: api.settings, enabled });
}

/** The state of the setup wizard; only the page /setup asks, with finanzen.einrichten. */
export function useSetup() {
  return useQuery({ queryKey: keys.setup, queryFn: api.setup });
}

export function useRestore() {
  return useQuery({ queryKey: keys.restore, queryFn: api.restore });
}

export function useYears() {
  return useQuery({ queryKey: keys.years, queryFn: async () => (await api.years()) ?? [] });
}

export function useAccounts(year: number | null, enabled = true) {
  return useQuery({ queryKey: keys.accountsOf(year), queryFn: () => api.accounts(year), enabled });
}

export function useCategories() {
  return useQuery({ queryKey: keys.categories, queryFn: async () => (await api.categories()) ?? [] });
}

export function useCostCenters() {
  return useQuery({ queryKey: keys.costCenters, queryFn: async () => (await api.costCenters()) ?? [] });
}

/**
 * The departments of the core for the cost centres, only with
 * finanzen.einrichten (enabled). Not retried: without the core the form
 * says so at once and offers "keine".
 */
export function useDepartments(enabled: boolean) {
  return useQuery({ queryKey: keys.departments, queryFn: api.departments, enabled, retry: false, gcTime: 0 });
}

/**
 * The roles of the core for the sub cash boxes, only with
 * finanzen.einrichten (enabled). Not retried: without the core the
 * dialog says so at once.
 */
export function useRoles(enabled: boolean) {
  return useQuery({ queryKey: keys.roles, queryFn: api.roles, enabled, retry: false, gcTime: 0 });
}

/** Which roles keep which account as a sub cash box, only with finanzen.einrichten (enabled). */
export function useSubCash(enabled: boolean) {
  return useQuery({ queryKey: keys.subCash, queryFn: api.subCash, enabled });
}

/** The cash book of an account and year, page by page ("Weitere laden" sends the last number as after). */
export function useEntries(accountId: string | null, year: number | null) {
  return useInfiniteQuery({
    queryKey: keys.entriesOf(accountId ?? '', year ?? 0),
    queryFn: ({ pageParam }) => api.entries(accountId!, year!, pageParam),
    initialPageParam: undefined as number | undefined,
    getNextPageParam: (last) => (last.more && last.entries.length > 0 ? last.entries[last.entries.length - 1]!.number : undefined),
    enabled: accountId !== null && year !== null,
    gcTime: 0,
  });
}

/** The overview of a fiscal year (sums, balances, lights); off without a year. */
export function useOverview(year: number | null) {
  return useQuery({ queryKey: keys.overviewOf(year ?? 0), queryFn: () => api.overview(year!), enabled: year !== null });
}

/** The checklist, preview, closings and requests to reopen of a year; off without a year. Reasons may hold names: gone with the page. */
export function useClosing(year: number | null) {
  return useQuery({ queryKey: keys.closingOf(year ?? 0), queryFn: () => api.closing(year!), enabled: year !== null, gcTime: 0, staleTime: 0 });
}

/** The audit page of a year; only the page of finanzen.pruefen asks. Findings and names: gone with the page. */
export function useAudit(year: number) {
  return useQuery({ queryKey: keys.auditOf(year), queryFn: () => api.audit(year), gcTime: 0, staleTime: 0 });
}

/** Every version of the budget of a year; off without a year. */
export function useBudgets(year: number | null) {
  return useQuery({ queryKey: keys.budgetsOf(year ?? 0), queryFn: () => api.budgets(year!), enabled: year !== null, gcTime: 0, staleTime: 0 });
}

/** A version with its lines; off without one. */
export function useBudget(id: string | null) {
  return useQuery({ queryKey: keys.budget(id ?? ''), queryFn: () => api.budget(id!), enabled: id !== null, gcTime: 0, staleTime: 0 });
}

/** The open drafts, only with finanzen.buchen (enabled). */
export function useDrafts(enabled: boolean) {
  return useQuery({ queryKey: keys.drafts, queryFn: api.drafts, enabled, gcTime: 0 });
}

/** The balance of a cash box at the end of day to count against; off without both. */
export function useCountPreview(accountId: string | null, day: string | null) {
  return useQuery({
    queryKey: keys.countPreview(accountId ?? '', day ?? ''),
    queryFn: () => api.countPreview(accountId!, day!),
    enabled: accountId !== null && day !== null,
    staleTime: 0,
    gcTime: 0,
  });
}

/** The counts of a cash box in a year, newest first. */
export function useCounts(accountId: string | null, year: number | null) {
  return useQuery({
    queryKey: keys.countsOf(accountId ?? '', year ?? 0),
    queryFn: () => api.counts(accountId!, year!),
    enabled: accountId !== null && year !== null,
    gcTime: 0,
  });
}

/** A change that loads the given lists again once it worked. */
export function useChange<V, R>(fn: (v: V) => Promise<R>, refresh: readonly (readonly unknown[])[]) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    gcTime: 0,
    onSuccess: async () => {
      await Promise.all(refresh.map((key) => qc.invalidateQueries({ queryKey: key })));
    },
  });
}

/** The reserves of a year with their moves and hints; off without a year. Free texts: gone with the page. */
export function useReserves(year: number | null) {
  return useQuery({ queryKey: keys.reservesOf(year ?? 0), queryFn: () => api.reserves(year!), enabled: year !== null, gcTime: 0, staleTime: 0 });
}

/** A reserve with every move and the figures of every year (F6-iii). Free texts: gone with the page. */
export function useReserve(id: string) {
  return useQuery({ queryKey: keys.reserve(id), queryFn: () => api.reserve(id), gcTime: 0, staleTime: 0 });
}

/**
 * Every approval (enabled: with finanzen.buchen, finanzen.bestaetigen or a
 * sub cash box). Reasons may hold names: gone with the page.
 */
export function useApprovals(enabled = true) {
  return useQuery({ queryKey: keys.approvalsAll, queryFn: () => api.approvals(), enabled, gcTime: 0, staleTime: 0 });
}

/** The approvals waiting for a second person, for the cash book; off without the right (enabled). */
export function usePendingApprovals(enabled: boolean) {
  return useQuery({ queryKey: keys.approvalsPending, queryFn: () => api.approvals('PENDING'), enabled, gcTime: 0 });
}

/** How many approvals wait for the session (MissingReadPage): counts only. */
export function useWaiting() {
  return useQuery({ queryKey: keys.approvalsWaiting, queryFn: () => api.waitingApprovals() });
}

/** One entry (the booking an approval reverses), shared by every card and the cash book; off without an ID. Texts: gone with the page. */
export function useEntry(id: string | null) {
  return useQuery({ queryKey: keys.entry(id ?? ''), queryFn: () => api.entry(id!), enabled: id !== null, gcTime: 0 });
}
