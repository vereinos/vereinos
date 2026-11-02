// Query hooks after Stockkarte (fork of Hive-Pal, MIT, see
// modules/imkerei/NOTICE): apps/frontend/src/api/hooks/useApiaries.ts,
// useHives.ts, useInspections.ts, useActions.ts, useFrameSizes.ts and
// useFeedTypes.ts, on the fetch client instead of axios,
// without persistence and without the parts later stages bring.
import { type MutateOptions, onlineManager, QueryClient, type QueryKey, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, ApiError } from '@/lib/api';
import { bindAccount, offlineApiaries, offlineApiary, offlineMe, offlineRound, refreshRounds, saveApiaries, saveRound } from '@/lib/offline';
import { enqueue, queueable, queueState } from '@/lib/queue';
import { Commands, Held, newId, recordId, type Saved, type SaveCommand, submit } from '@/lib/save';
import { signedIn } from '@/lib/session';
import { accountBound, accountUnbound } from '@/lib/sync';
import type { ActionInput, Apiary, ApiaryInput, ApiaryList, BoxInput, HiveInput, HiveSettings, Me, Round, SplitInput, UserFeedTypeInput } from '@/types';

export const keys = {
  me: ['me'] as const,
  apiaries: ['apiaries'] as const,
  apiary: (id: string) => ['apiaries', id] as const,
  hives: ['hives'] as const,
  hivesOf: (apiaryId: string) => ['hives', 'list', apiaryId] as const,
  /** Hive IDs are UUIDs, so 'all' never clashes with hive. */
  allHives: ['hives', 'all'] as const,
  hive: (id: string) => ['hives', id] as const,
  inspections: ['inspections'] as const,
  inspectionsOf: (hiveId: string) => ['inspections', 'list', hiveId] as const,
  inspection: (id: string) => ['inspections', id] as const,
  /** Below keys.inspections, so every change of an inspection reaches it. */
  dueOf: (apiaryId: string) => ['inspections', 'due', apiaryId] as const,
  actions: ['actions'] as const,
  actionsOf: (hiveId: string) => ['actions', 'list', hiveId] as const,
  rounds: ['round'] as const,
  round: (apiaryId: string) => ['round', apiaryId] as const,
  quickChecks: ['quick-checks'] as const,
  batches: ['batch-inspections'] as const,
  batchesOf: (apiaryId: string) => ['batch-inspections', 'list', apiaryId] as const,
  batch: (id: string) => ['batch-inspections', id] as const,
  /**
   * Not below keys.batches: the page sets it from the answers of inspect
   * and skip, and a refetch after the last hive would only fail (400).
   */
  batchCurrent: (id: string) => ['batch-current', id] as const,
  quickChecksOf: (hiveId: string) => ['quick-checks', 'list', hiveId] as const,
  frameSizes: ['frame-sizes'] as const,
  feedTypes: ['feed-types'] as const,
  feedTypesAt: (apiaryId: string) => ['feed-types', apiaryId] as const,
  /** Apiary IDs are UUIDs, so 'own' never clashes with feedTypesAt. */
  ownFeedTypes: ['feed-types', 'own'] as const,
};

/**
 * Retries only what may pass on its own: a server error, or no answer while
 * the browser thinks it is online. Offline the page says so at once; the
 * queries load again when the network is back.
 */
export function retry(count: number, error: unknown): boolean {
  if (error instanceof ApiError && error.status >= 400 && error.status < 500) return false;
  if (error instanceof ApiError && error.status === 0 && !navigator.onLine) return false;
  return count < 2;
}

export function createQueryClient(options: { retry?: boolean } = {}): QueryClient {
  // React Query takes itself as online at the start; started offline, the
  // "online" event would then change nothing and nothing would load again.
  onlineManager.setOnline(navigator.onLine);
  return new QueryClient({
    defaultOptions: {
      // 'always': without network a call fails at once (status 0) and the
      // UI says so, instead of waiting paused.
      // With 'always' React Query would not load again on "online" by itself.
      queries: { retry: options.retry === false ? false : retry, networkMode: 'always', refetchOnReconnect: true, staleTime: 10_000 },
      mutations: { retry: false, networkMode: 'always' },
    },
  });
}

/** Data from the offline store: it counts as stale at once, so the network replaces it as soon as it can. */
function fromStore(data: unknown): boolean {
  if (typeof data !== 'object' || data === null) return false;
  const d = data as { offlineAt?: string; offline?: object };
  return !!d.offlineAt || !!d.offline;
}

/** staleTime that is 0 for data from the offline store. */
const fresh =
  (ms: number) =>
  ({ state }: { state: { data: unknown } }) =>
    fromStore(state.data) ? 0 : ms;

/**
 * Without an answer (status 0): what this page loaded before, else the
 * offline store, else the error as before.
 */
async function orOffline<T>(qc: QueryClient, key: QueryKey, load: () => Promise<T>, stored: () => Promise<T | null>): Promise<T> {
  try {
    return await load();
  } catch (e) {
    if (!(e instanceof ApiError && e.status === 0)) throw e;
    const before = qc.getQueryData<T>(key);
    if (before !== undefined) return before;
    const kept = await stored().catch(() => null);
    if (kept) return kept;
    throw e;
  }
}

/**
 * Who is signed in. Online the account binds the offline store first (a
 * different one empties it) before any page shows data; offline the rights
 * come from the store, without name and core address (no top bar, no menu).
 */
export function useMe() {
  const qc = useQueryClient();
  return useQuery({
    queryKey: keys.me,
    queryFn: () =>
      orOffline<Me>(
        qc,
        keys.me,
        async () => {
          const me = await api.me();
          signedIn();
          // Sending waits until the store holds this account only.
          if (await bindAccount(me)) accountBound(me.account ?? '');
          else accountUnbound();
          return me;
        },
        offlineMe,
      ),
    staleTime: fresh(5 * 60_000),
  });
}

export function useApiaries() {
  const qc = useQueryClient();
  return useQuery({
    queryKey: keys.apiaries,
    queryFn: () =>
      orOffline<ApiaryList>(
        qc,
        keys.apiaries,
        async () => {
          const list = await api.apiaries();
          // The snapshots are kept on the side; the page does not wait for them.
          void saveApiaries(list)
            .catch(() => undefined)
            .then(() => refreshRounds(list, (id) => fetchRound(id)));
          return list;
        },
        offlineApiaries,
      ),
    staleTime: fresh(10_000),
  });
}

export function useApiary(id: string | undefined) {
  const qc = useQueryClient();
  return useQuery({
    queryKey: keys.apiary(id ?? ''),
    queryFn: () => orOffline<Apiary>(qc, keys.apiary(id!), () => api.apiary(id!), () => offlineApiary(id!)),
    enabled: !!id,
    staleTime: fresh(10_000),
  });
}

export function useCreateApiary() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ApiaryInput) => api.createApiary(input),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.apiaries }),
  });
}

export function useUpdateApiary(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ApiaryInput) => api.updateApiary(id, input),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.apiaries }),
  });
}

export function useDeleteApiary(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.deleteApiary(id),
    onSuccess: async () => {
      qc.removeQueries({ queryKey: keys.apiary(id) });
      await Promise.all([
        qc.invalidateQueries({ queryKey: keys.apiaries }),
        qc.invalidateQueries({ queryKey: keys.hives }),
        qc.invalidateQueries({ queryKey: keys.inspections }),
      ]);
    },
  });
}

export function useHives(apiaryId: string | undefined) {
  return useQuery({
    queryKey: keys.hivesOf(apiaryId ?? ''),
    queryFn: () => api.hives(apiaryId!),
    enabled: !!apiaryId,
  });
}

/** The hives of all apiaries the person may read. */
export function useAllHives() {
  return useQuery({ queryKey: keys.allHives, queryFn: api.allHives });
}

export function useHive(id: string | undefined) {
  return useQuery({ queryKey: keys.hive(id ?? ''), queryFn: () => api.hive(id!), enabled: !!id });
}

/** Hives change the hive count of their apiary too. */
function invalidateHives(qc: QueryClient) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: keys.hives }),
    qc.invalidateQueries({ queryKey: keys.apiaries }),
  ]);
}

export function useCreateHive() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: (input: HiveInput) => api.createHive(input), onSuccess: () => invalidateHives(qc) });
}

export function useUpdateHive(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: HiveInput) => api.updateHive(id, input),
    onSuccess: () => invalidateHives(qc),
  });
}

export function useArchiveHive(id: string) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: () => api.archiveHive(id), onSuccess: () => invalidateHives(qc) });
}

export function useRestoreHive(id: string) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: () => api.restoreHive(id), onSuccess: () => invalidateHives(qc) });
}

/** settings go whole: the PATCH replaces all of them. */
export function useUpdateHiveSettings(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (settings: HiveSettings) => api.updateHiveSettings(id, settings),
    onSuccess: () => invalidateHives(qc),
  });
}

/** Gone for good: its queries go, mother and offspring (in ['hives']) load anew. */
export function useDeleteHivePermanently(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.deleteHivePermanently(id),
    onSuccess: async () => {
      qc.removeQueries({ queryKey: keys.hive(id) });
      qc.removeQueries({ queryKey: keys.inspectionsOf(id) });
      qc.removeQueries({ queryKey: keys.actionsOf(id) });
      await invalidateHives(qc);
    },
  });
}

export function useInspections(hiveId: string | undefined) {
  return useQuery({
    queryKey: keys.inspectionsOf(hiveId ?? ''),
    queryFn: () => api.inspections(hiveId!),
    enabled: !!hiveId,
  });
}

/** enabled false hangs the page off the query, e.g. once the inspection is deleted. */
export function useInspection(id: string | undefined, enabled = true) {
  return useQuery({ queryKey: keys.inspection(id ?? ''), queryFn: () => api.inspection(id!), enabled: enabled && !!id });
}

/**
 * An inspection changes the score and warnings of its hive, and with its
 * actions the boxes, the status and the list of actions too.
 */
function invalidateInspections(qc: QueryClient, except?: string) {
  const gone = except === undefined ? undefined : keys.inspection(except);
  return Promise.all([
    qc.invalidateQueries({
      queryKey: keys.inspections,
      // The prefix also reaches the deleted inspection itself; it stays gone.
      predicate: gone ? (q) => !(q.queryKey.length === gone.length && q.queryKey.every((k, i) => k === gone[i])) : undefined,
    }),
    qc.invalidateQueries({ queryKey: keys.hives }),
    qc.invalidateQueries({ queryKey: keys.actions }),
  ]);
}

/**
 * onDeleted runs first, before the cache lets go of the inspection: the page
 * leaves it there (navigates, unhooks its query). A page still watching the
 * query would otherwise create it again at once and fetch it (404).
 */
export function useDeleteInspection(id: string, onDeleted?: () => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (revertFrames: boolean = false) => api.deleteInspection(id, revertFrames),
    onSuccess: async () => {
      onDeleted?.();
      await qc.cancelQueries({ queryKey: keys.inspection(id), exact: true });
      qc.removeQueries({ queryKey: keys.inspection(id), exact: true });
      await invalidateInspections(qc, id);
    },
  });
}

/** Overdue and due today at an apiary, split by the local day of the device. */
export function useDueInspections(apiaryId: string | undefined) {
  return useQuery({
    queryKey: keys.dueOf(apiaryId ?? ''),
    queryFn: () => api.dueOfApiary(apiaryId!, new Date()),
    enabled: !!apiaryId,
  });
}

/**
 * Everything a saved inspection or quick check may change: score, boxes and
 * status of the hive, the actions, the round, the quick checks and the
 * batch inspections.
 */
export function invalidateSaved(qc: QueryClient) {
  return Promise.all(
    [keys.inspections, keys.hives, keys.actions, keys.rounds, keys.quickChecks, keys.batches].map((queryKey) =>
      qc.invalidateQueries({ queryKey }),
    ),
  );
}

/** Where a command of the round belongs, so it may wait in the offline queue. */
export interface OfflineTarget {
  hiveId: string;
  hiveName: string;
  apiaryName: string;
}

type SubmitVars = { scope: string; cmd: SaveCommand; offline?: OfflineTarget };
export type SubmitOptions<T = Saved> = MutateOptions<T, unknown, SubmitVars>;

async function queued<T>(cmd: SaveCommand, target: OfflineTarget): Promise<T> {
  if (!queueable(cmd.kind)) throw new ApiError(0);
  await enqueue({ ...cmd, kind: cmd.kind }, { hiveName: target.hiveName, apiaryName: target.apiaryName }, target.hiveId);
  return { id: recordId(cmd), queued: true } as T;
}

/**
 * Saves inspections and quick checks through lib/save.ts. send keeps the
 * command of an input per scope: trying again after a failure sends the same
 * command with the same ID, a new input makes a new one (Commands).
 *
 * With an offline target (the round and its quick check) and a working
 * IndexedDB, a command without network or without an answer (status 0) goes
 * into the offline queue as it is, with its ID, and counts as saved
 * ({queued: true}); lib/sync.ts sends it later. It is never built anew.
 */
export function useSubmit<T = Saved>() {
  const qc = useQueryClient();
  const [commands] = useState(() => new Commands());
  const mutation = useMutation({
    mutationFn: async ({ cmd, offline }: SubmitVars) => {
      if (!offline || !queueable(cmd.kind) || queueState().available !== true) return submit<T>(cmd);
      if (!navigator.onLine) return queued<T>(cmd, offline);
      try {
        return await submit<T>(cmd);
      } catch (e) {
        if (e instanceof ApiError && e.status === 0) return queued<T>(cmd, offline);
        throw e;
      }
    },
    onSuccess: (data) => ((data as Saved | undefined)?.queued ? undefined : invalidateSaved(qc)),
    onSettled: (_data, error, { scope }) => commands.settle(scope, error ?? undefined),
  });
  return {
    ...mutation,
    send: (scope: string, input: unknown, build: () => SaveCommand, options?: SubmitOptions<T>, offline?: OfflineTarget) =>
      mutation.mutate({ scope, cmd: commands.for(scope, input, build), offline }, options),
  };
}

/** The round from the module, kept as snapshot for the round without network. */
async function fetchRound(apiaryId: string): Promise<Round> {
  const round = await api.round(apiaryId);
  void saveRound(round).catch(() => undefined);
  return round;
}

export function useRound(apiaryId: string | undefined) {
  const qc = useQueryClient();
  return useQuery({
    queryKey: keys.round(apiaryId ?? ''),
    queryFn: () => orOffline<Round>(qc, keys.round(apiaryId!), () => fetchRound(apiaryId!), () => offlineRound(apiaryId!)),
    enabled: !!apiaryId,
    staleTime: fresh(10_000),
  });
}

/** The batch inspections of an apiary; enabled false skips the call (no right to use them). */
export function useBatches(apiaryId: string | undefined, enabled = true) {
  return useQuery({ queryKey: keys.batchesOf(apiaryId ?? ''), queryFn: () => api.batches(apiaryId!), enabled: enabled && !!apiaryId });
}

export function useBatch(id: string | undefined) {
  return useQuery({ queryKey: keys.batch(id ?? ''), queryFn: () => api.batch(id!), enabled: !!id });
}

export function useBatchCurrent(id: string | undefined, enabled: boolean) {
  return useQuery({ queryKey: keys.batchCurrent(id ?? ''), queryFn: () => api.currentBatchHive(id!), enabled: enabled && !!id });
}

/**
 * Creates a batch inspection as a draft and starts it; a failed start leaves the draft (startError). The
 * id is the client's, kept per input until the create went through (Held): trying again after a failure
 * sends the same id, and the module answers a repeat with the stored batch.
 */
export function useCreateBatch() {
  const qc = useQueryClient();
  const [ids] = useState(() => new Held<string>());
  return useMutation({
    mutationFn: async (input: { name: string; apiaryId: string; hiveIds: string[] }) => {
      const id = ids.for('create', input, newId);
      let created;
      try {
        created = await api.createBatch({ id, ...input });
      } catch (e) {
        ids.settle('create', e);
        throw e;
      }
      ids.settle('create');
      try {
        return { batch: await api.startBatch(created.id), startError: null };
      } catch (e) {
        return { batch: created, startError: e };
      }
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.batches }),
  });
}

export function useStartBatch() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: (id: string) => api.startBatch(id), onSuccess: () => qc.invalidateQueries({ queryKey: keys.batches }) });
}

export function useDeleteBatch() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.deleteBatch(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.batches }),
  });
}

/**
 * "Jetzt nicht" for hive hiveId: the answer is the new current hive, null once nothing is left. The action
 * id is kept per hive until the skip went through (Held), so trying again cannot skip twice.
 */
export function useSkipBatchHive(id: string) {
  const qc = useQueryClient();
  const [actions] = useState(() => new Held<string>());
  return useMutation({
    mutationFn: (hiveId: string) => api.skipBatchHive(id, { hiveId, actionId: actions.for(hiveId, hiveId, newId) }),
    onSettled: (_next, error, hiveId) => actions.settle(hiveId, error ?? undefined),
    onSuccess: async (next) => {
      if (next) qc.setQueryData(keys.batchCurrent(id), next);
      await qc.invalidateQueries({ queryKey: keys.batches });
    },
  });
}

/** "Volk auslassen": the answer is the batch, completed once nothing is pending. */
export function useCancelBatchHive(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (hiveId: string) => api.cancelBatchHive(id, hiveId),
    onSuccess: async (batch) => {
      qc.setQueryData(keys.batch(id), batch);
      await qc.invalidateQueries({ queryKey: keys.batches });
    },
  });
}

export function useQuickChecks(hiveId: string | undefined) {
  return useQuery({ queryKey: keys.quickChecksOf(hiveId ?? ''), queryFn: () => api.quickChecks(hiveId!), enabled: !!hiveId });
}

export function useDeleteQuickCheck() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.deleteQuickCheck(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.quickChecks }),
  });
}

export function useFrameSizes() {
  // The built-in sizes do not change while the app runs.
  return useQuery({ queryKey: keys.frameSizes, queryFn: api.frameSizes, staleTime: Infinity });
}

/** The answer is the hive: it goes straight into the cache, the log of the boxes loads anew. */
export function useReplaceBoxes(hiveId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (boxes: BoxInput[]) => api.replaceBoxes(hiveId, boxes),
    onSuccess: async (hive) => {
      qc.setQueryData(keys.hive(hiveId), hive);
      await Promise.all([
        qc.invalidateQueries({ queryKey: keys.hivesOf(hive.apiaryId) }),
        qc.invalidateQueries({ queryKey: keys.actions }),
      ]);
    },
  });
}

export function useActions(hiveId: string | undefined) {
  return useQuery({
    queryKey: keys.actionsOf(hiveId ?? ''),
    queryFn: () => api.actions(hiveId!),
    enabled: !!hiveId,
  });
}

/**
 * An action may change the boxes (frames at an inspection), the status of
 * the hive (status change) and what its inspection shows.
 */
function invalidateActions(qc: QueryClient) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: keys.actions }),
    qc.invalidateQueries({ queryKey: keys.hives }),
    qc.invalidateQueries({ queryKey: keys.inspections }),
    qc.invalidateQueries({ queryKey: keys.apiaries }),
  ]);
}

export function useCreateAction(hiveId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ActionInput & { date?: string }) => api.createAction({ ...input, hiveId }),
    onSuccess: () => invalidateActions(qc),
  });
}

export function useUpdateAction() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: ActionInput & { date?: string } }) => api.updateAction(id, input),
    onSuccess: () => invalidateActions(qc),
  });
}

/** The new date also goes to the other half and the installation date of the daughter. */
export function useUpdateSplitAction() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: { date: string; notes: string } }) => api.updateSplitAction(id, input),
    onSuccess: () => invalidateActions(qc),
  });
}

/** Mother loses frames, a hive is born: hives, apiaries, actions and inspections load anew. */
export function useSplitHive(hiveId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: SplitInput) => api.splitHive(hiveId, input),
    onSuccess: () => invalidateActions(qc),
  });
}

export interface UndoSplit {
  motherId: string;
  daughterId: string;
  splitId: string;
  force?: boolean;
}

/**
 * Undoing deletes the daughter: its queries go, the rest loads anew.
 * onUndone runs first, so a page of the daughter can leave before its
 * queries load again into a 404.
 */
export function useUndoSplit({ onUndone }: { onUndone?: (v: UndoSplit) => void } = {}) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: UndoSplit) => api.undoSplit(v.motherId, v.splitId, v.force),
    onSuccess: async (_, v) => {
      onUndone?.(v);
      qc.removeQueries({ queryKey: keys.hive(v.daughterId) });
      qc.removeQueries({ queryKey: keys.inspectionsOf(v.daughterId) });
      qc.removeQueries({ queryKey: keys.actionsOf(v.daughterId) });
      await invalidateActions(qc);
    },
  });
}

export function useDeleteAction() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: (id: string) => api.deleteAction(id), onSuccess: () => invalidateActions(qc) });
}

/**
 * The feed types usable at an apiary: at one's own the own ones, at
 * someone else's those of its keeper. Only in the query cache.
 */
export function useFeedTypes(apiaryId: string | undefined) {
  return useQuery({
    queryKey: keys.feedTypesAt(apiaryId ?? ''),
    queryFn: () => api.feedTypes(apiaryId!),
    enabled: !!apiaryId,
    staleTime: 60_000,
  });
}

/** The own feed types, archived ones too. Only in the query cache. */
export function useOwnFeedTypes() {
  return useQuery({ queryKey: keys.ownFeedTypes, queryFn: api.ownFeedTypes });
}

/** Every change reaches the lists per apiary of the feeding dialog too. */
function invalidateFeedTypes(qc: QueryClient) {
  return qc.invalidateQueries({ queryKey: keys.feedTypes });
}

export function useCreateFeedType() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: UserFeedTypeInput) => api.createFeedType(input),
    onSuccess: () => invalidateFeedTypes(qc),
  });
}

export function useUpdateFeedType() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: UserFeedTypeInput | { archived: boolean } }) => api.updateFeedType(id, input),
    onSuccess: () => invalidateFeedTypes(qc),
  });
}

export function useDeleteFeedType() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: (id: string) => api.deleteFeedType(id), onSuccess: () => invalidateFeedTypes(qc) });
}
