// Queries and writes of the varroa counts (W1). Counts are written through
// lib/save.ts (useSubmit) and wait in the offline queue as
// varroaCount.create; the lists show the waiting ones too. The status and
// the thresholds are online only, kept in the query cache.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { request } from '@/lib/api';
import { useOwnEntries } from '@/lib/queue';
import { mergeCounts } from '@/lib/varroa';
import type { VarroaCount, VarroaStatus, VarroaThresholds } from '@/types/varroa';

const enc = encodeURIComponent;

export const varroaKeys = {
  all: ['varroa'] as const,
  counts: (hiveId: string, waiting: string) => ['varroa', 'counts', hiveId, waiting] as const,
  status: (waiting: string) => ['varroa', 'status', waiting] as const,
  /** '' is the own thresholds, else those of the keeper of the apiary. */
  thresholds: (apiaryId: string) => ['varroa', 'thresholds', apiaryId] as const,
};

/** The ids of the varroa counts waiting on the device: a change (one went out) loads the lists again. */
function useWaiting(hiveId?: string) {
  const entries = useOwnEntries().filter((e) => e.kind === 'varroaCount.create' && (hiveId === undefined || e.body.hiveId === hiveId));
  return { entries, key: entries.map((e) => e.id).join(',') };
}

/** The counts of a hive, those waiting on the device among them (unsent), newest first. */
export function useVarroaCounts(hiveId: string) {
  const waiting = useWaiting(hiveId);
  const query = useQuery({
    queryKey: varroaKeys.counts(hiveId, waiting.key),
    queryFn: () => request<VarroaCount[]>('GET', `/api/varroa-counts?hiveId=${enc(hiveId)}`),
    // Keeps the list while a sent count makes a new key.
    placeholderData: (before) => before,
  });
  return { ...query, shown: query.data ? mergeCounts(query.data, waiting.entries, hiveId) : mergeCounts([], waiting.entries, hiveId) };
}

/** store.VarroaStatus of every hive the person sees; enabled false skips it. */
export function useVarroaStatus(enabled = true) {
  const waiting = useWaiting();
  return useQuery({
    queryKey: varroaKeys.status(waiting.key),
    queryFn: () => request<VarroaStatus[]>('GET', '/api/varroa/status'),
    enabled,
    placeholderData: (before) => before,
    staleTime: 60_000,
  });
}

/** The hives that need a treatment, by id. */
export function useTreatmentNeeded(enabled = true): Map<string, VarroaStatus> {
  const status = useVarroaStatus(enabled);
  return new Map((status.data ?? []).filter((s) => s.treatmentNeeded).map((s) => [s.hiveId, s]));
}

/** The thresholds of the keeper of apiaryId; without one the own (the right to write). */
export function useVarroaThresholds(apiaryId?: string, enabled = true) {
  return useQuery({
    queryKey: varroaKeys.thresholds(apiaryId ?? ''),
    queryFn: () => request<VarroaThresholds>('GET', `/api/varroa/thresholds${apiaryId ? `?apiaryId=${enc(apiaryId)}` : ''}`),
    enabled,
    staleTime: 5 * 60_000,
  });
}

/** Saves the twelve months: they count as checked. Every assessment may change. */
export function useSaveVarroaThresholds() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (months: { month: number; fallPerDay: number | null; per10g: number | null }[]) =>
      request<VarroaThresholds>('PUT', '/api/varroa/thresholds', { months }),
    onSuccess: (data) => {
      qc.setQueryData(varroaKeys.thresholds(''), data);
      return qc.invalidateQueries({ queryKey: varroaKeys.all });
    },
  });
}

export function useResetVarroaThresholds() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => request<VarroaThresholds>('POST', '/api/varroa/thresholds/reset'),
    onSuccess: (data) => {
      qc.setQueryData(varroaKeys.thresholds(''), data);
      return qc.invalidateQueries({ queryKey: varroaKeys.all });
    },
  });
}

/** Deleting needs the network; a helper may delete only its own count (canDelete). */
export function useDeleteVarroaCount() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => request<void>('DELETE', `/api/varroa-counts/${enc(id)}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: varroaKeys.all }),
  });
}
