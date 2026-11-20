// Queries and writes of queens (W4). Online only: no queue, no snapshot.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { request } from '@/lib/api';
import type { QueenDetail, QueenInput, QueenRemoval, Queen } from '@/types';
import { keys } from './hooks';

const id = encodeURIComponent;

export const queenKeys = {
  all: ['queens'] as const,
  ofHive: (hiveId: string) => ['queens', 'hive', hiveId] as const,
};

export const queenApi = {
  hiveHistory: (hiveId: string) => request<QueenDetail[]>('GET', `/api/queens/hive/${id(hiveId)}/history`),
  create: (input: QueenInput) => request<Queen>('POST', '/api/queens', input),
  update: (queenId: string, input: QueenInput) => request<Queen>('PATCH', `/api/queens/${id(queenId)}`, input),
  remove: (queenId: string, input: QueenRemoval) => request<QueenDetail>('POST', `/api/queens/${id(queenId)}/transfer`, input),
};

/** The queens that are or were in the hive, the latest first, each with her events there. */
export function useHiveQueens(hiveId: string, enabled = true) {
  return useQuery({ queryKey: queenKeys.ofHive(hiveId), queryFn: () => queenApi.hiveHistory(hiveId), enabled: enabled && !!hiveId });
}

/** A queen changes the hive (activeQueen) and the history of queens. */
function invalidateQueens(qc: ReturnType<typeof useQueryClient>) {
  return Promise.all([qc.invalidateQueries({ queryKey: queenKeys.all }), qc.invalidateQueries({ queryKey: keys.hives })]);
}

/** Enters a queen (INSTALL, or REQUEEN in place of the current one) or edits one (queenId). */
export function useSaveQueen(queenId?: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: QueenInput) => (queenId ? queenApi.update(queenId, input) : queenApi.create(input)),
    onSuccess: () => invalidateQueens(qc),
  });
}

/** Takes the queen out of her hive as dead or unknown (REMOVED). */
export function useRemoveQueen(queenId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (status: QueenRemoval['status']) => queenApi.remove(queenId, { toHiveId: null, status }),
    onSuccess: () => invalidateQueens(qc),
  });
}
