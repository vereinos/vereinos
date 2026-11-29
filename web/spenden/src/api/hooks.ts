import { onlineManager, QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useMemo } from 'react';
import { api, ApiError } from '@/lib/api';
import { signedIn } from '@/lib/session';
import type { Member } from '@/types';

// Everything stays in the query cache of the page, nothing on the device
// (no persister): names and amounts are personal data. The full address
// of a donor never goes into the cache (see the dialog "Anschrift anzeigen"),
// nor does a page of a receipt (a Blob straight into its window).
export const keys = {
  me: ['me'] as const,
  settings: ['settings'] as const,
  mailCounts: ['settings', 'mail'] as const,
  // Not under settings: saving the club data does not ask the core again.
  coreClub: ['coreClub'] as const,
  setup: ['setup'] as const,
  exemptions: ['exemptions'] as const,
  exemptionStatus: ['exemptions', 'status'] as const,
  members: ['members'] as const,
  donors: ['donors'] as const,
  donor: (id: string) => ['donors', id] as const,
  donations: ['donations'] as const,
  donationsOf: (year: number | null, donorId?: string) => ['donations', year, donorId ?? null] as const,
  receipts: ['receipts'] as const,
  receiptsOf: (year: number | null, donorId?: string) => ['receipts', year, donorId ?? null] as const,
  proofs: ['proofs'] as const,
  proofsOf: (year: number) => ['proofs', year] as const,
  numbers: ['numbers'] as const,
  numbersOf: (year: number) => ['numbers', year] as const,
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

export function useSettings() {
  return useQuery({ queryKey: keys.settings, queryFn: api.settings });
}

/** The mails "receipt ready" per state; only with spenden.einrichten. */
export function useMailCounts() {
  return useQuery({ queryKey: keys.mailCounts, queryFn: api.mailCounts });
}

/**
 * The name of the club at the core (trimmed), for filling the empty field
 * of the wizard and for the hint at a different name; only with
 * spenden.einrichten. A failure counts as no name and is not retried: the
 * name is a suggestion, never a reason for an error.
 */
export function useCoreClub(enabled: boolean) {
  return useQuery({
    queryKey: keys.coreClub,
    queryFn: async () => {
      try {
        return (await api.coreClub()).name?.trim() || null;
      } catch {
        return null;
      }
    },
    enabled,
    retry: false,
    staleTime: 60_000,
  });
}

/** The state of the setup wizard; only the page /setup asks, with spenden.einrichten. */
export function useSetup() {
  return useQuery({ queryKey: keys.setup, queryFn: api.setup });
}

export function useExemptions() {
  return useQuery({ queryKey: keys.exemptions, queryFn: api.exemptions });
}

export function useExemptionStatus() {
  return useQuery({ queryKey: keys.exemptionStatus, queryFn: api.exemptionStatus });
}

/**
 * The register, live from the core, only with spenden.verwalten (enabled);
 * gcTime 0: the names leave the cache with the last page that shows them.
 */
export function useMembers(enabled: boolean) {
  const query = useQuery({ queryKey: keys.members, queryFn: api.members, gcTime: 0, enabled });
  const byId = useMemo(() => new Map<string, Member>((query.data ?? []).map((m) => [m.member, m])), [query.data]);
  return { ...query, byId };
}

// Donors hold names of externals, donations amounts: gcTime 0, they leave
// the cache with the page.

export function useDonors() {
  return useQuery({ queryKey: keys.donors, queryFn: api.donors, gcTime: 0 });
}

export function useDonor(id: string) {
  return useQuery({ queryKey: keys.donor(id), queryFn: () => api.donor(id), gcTime: 0 });
}

export function useDonations(year: number | null, donorId?: string) {
  return useQuery({ queryKey: keys.donationsOf(year, donorId), queryFn: () => api.donations(year, donorId), gcTime: 0 });
}

export function useReceipts(year: number | null, donorId?: string) {
  return useQuery({ queryKey: keys.receiptsOf(year, donorId), queryFn: () => api.receipts(year, donorId), gcTime: 0 });
}

/**
 * A change that loads the given lists again once it worked. forget: the
 * mutation leaves the cache as soon as nothing watches it (gcTime 0), for
 * variables that hold a full address.
 *
 * The callbacks given to mutate(v, { onSuccess }) are lost when the
 * invalidation unmounts the calling component first (a form keyed by
 * updated_at): then use mutateAsync and chain on its promise.
 */
export function useChange<V, R>(fn: (v: V) => Promise<R>, refresh: readonly (readonly unknown[])[], { forget = false }: { forget?: boolean } = {}) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    ...(forget ? { gcTime: 0 } : {}),
    onSuccess: async () => {
      await Promise.all(refresh.map((key) => qc.invalidateQueries({ queryKey: key })));
    },
  });
}

export function useProofs(year: number) {
  return useQuery({ queryKey: keys.proofsOf(year), queryFn: () => api.proofs(year), gcTime: 0 });
}

export function useNumbers(year: number) {
  return useQuery({ queryKey: keys.numbersOf(year), queryFn: () => api.numbers(year), gcTime: 0 });
}
