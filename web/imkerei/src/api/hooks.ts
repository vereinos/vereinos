// Query hooks after Stockkarte (fork of Hive-Pal, MIT, see
// modules/imkerei/NOTICE): apps/frontend/src/api/hooks/useApiaries.ts,
// useHives.ts, useInspections.ts, useActions.ts, useFrameSizes.ts and
// useFeedTypes.ts, on the fetch client instead of axios,
// without persistence and without the parts later stages bring.
import {
  keepPreviousData,
  type MutateOptions,
  onlineManager,
  QueryClient,
  type QueryKey,
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useCallback, useEffect, useMemo, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { geocode } from "@/lib/geocoder";
import { applyStep, currentOf, type StoredBatch } from "@/lib/batch-local";
import {
  bindAccount,
  discardForeign,
  forgetApiary,
  inspectionsSince,
  localBatch,
  localBatches,
  offlineApiaries,
  offlineApiary,
  offlineFeedTypes,
  offlineHive,
  offlineHiveById,
  offlineHives,
  offlineMe,
  offlineRound,
  refreshInspection,
  refreshRounds,
  saveApiaries,
  saveBatch,
  saveBatches,
  saveFeedTypes,
  saveHives,
  saveInspections,
  savePlans,
  saveRound,
} from "@/lib/offline";
import {
  deleteMarks,
  followDelete,
  followUpdate,
  inspectionOf,
  isCreateOf,
  localInspection,
  localInspections,
  unsentInspection,
} from "@/lib/insp-local";
import { followPlan, isPlanStep, localPlans, planOf } from "@/lib/plan-local";
import { useOnline } from "@/lib/online";
import { usePermissions } from "@/lib/permissions";
import {
  batchGroup,
  batchKey,
  type DeleteOutcome,
  editGroup,
  enqueue,
  ForeignQueueError,
  groupWaits,
  listCommands,
  ownEntries,
  queueable,
  queueDelete,
  type QueueEntry,
  type QueueLabel,
  queueState,
  type QueueState,
  replaceCreate,
  replaceOrAdd,
  undoDelete,
  updateSnapshot,
  useOwnEntries,
  useQueue,
} from "@/lib/queue";
import {
  batchOf,
  Commands,
  deleteInspectionCommand,
  isEdit,
  recordId,
  type Saved,
  type SaveCommand,
  submit,
} from "@/lib/save";
import { signedIn } from "@/lib/session";
import {
  accountBound,
  accountUnbound,
  boundAccount,
  discard,
  syncNow,
} from "@/lib/sync";
import type {
  ActionInput,
  Apiary,
  ApiaryInput,
  ApiaryList,
  ApiaryMember,
  Batch,
  BatchCurrent,
  BoxInput,
  Harvest,
  HarvestCreate,
  HarvestFilter,
  HarvestUpdate,
  HarvestWeight,
  FillingInput,
  Hive,
  HoneyLot,
  HoneyLotChange,
  HoneyLotCreate,
  JarTypeInput,
  HiveInput,
  HiveSettings,
  Inspection,
  KeeperProfileInput,
  Me,
  Round,
  SplitInput,
  StockItemChange,
  StockItemInput,
  StockMovementInput,
  TreatmentProductInput,
  UserFeedTypeInput,
  HiveMoveInput,
  YearReportQuery,
} from "@/types";

export const keys = {
  me: ["me"] as const,
  apiaries: ["apiaries"] as const,
  apiary: (id: string) => ["apiaries", id] as const,
  /** The apiaries of the snapshot only (the overview without network); 'stored' is no UUID. */
  storedApiaries: ["apiaries", "stored"] as const,
  hives: ["hives"] as const,
  hivesOf: (apiaryId: string) => ["hives", "list", apiaryId] as const,
  /** Hive IDs are UUIDs, so 'all' never clashes with hive. */
  allHives: ["hives", "all"] as const,
  /** Like allHives without the archived ones; 'current' is no UUID either. */
  currentHives: ["hives", "current"] as const,
  hive: (id: string) => ["hives", id] as const,
  /**
   * The hive for its page and the inspection forms: offline a minimal one
   * from the snapshot, so not keys.hive (edit, boxes and split read that).
   */
  formHive: (id: string) => ["hives", id, "form"] as const,
  /** The hives of an apiary from the snapshot only (the apiary page without network). */
  offlineHivesOf: (apiaryId: string) => ["hives", "offline", apiaryId] as const,
  inspections: ["inspections"] as const,
  inspectionsOf: (hiveId: string) => ["inspections", "list", hiveId] as const,
  inspection: (id: string) => ["inspections", id] as const,
  /**
   * The inspection for its page and the edit form: offline from the device
   * (lib/insp-local.ts), with the state of its waiting edit.
   */
  localInspection: (id: string, queue: string) =>
    ["inspections", id, "local", queue] as const,
  /** The inspections of a hive on the device, for its page without network. */
  localInspectionsOf: (hiveId: string, queue: string) =>
    ["inspections", "local", hiveId, queue] as const,
  /** Below keys.inspections, so every change of an inspection reaches it. */
  dueOf: (apiaryId: string) => ["inspections", "due", apiaryId] as const,
  /** The planned inspections of an apiary on the device (lib/plan-local.ts), with the state of the queue. */
  localPlans: ["local-plans"] as const,
  localPlansOf: (apiaryId: string, queue: string) =>
    ["local-plans", apiaryId, queue] as const,
  actions: ["actions"] as const,
  actionsOf: (hiveId: string) => ["actions", "list", hiveId] as const,
  /** Under actions: what changes actions reloads them too. */
  movesOf: (hiveId: string) => ["actions", "moves", hiveId] as const,
  yearReport: (q: YearReportQuery) =>
    ["reports", "year", q.basis, q.year, q.cutoff] as const,
  /** The treatments of the last year at every apiary, for the withdrawal periods on the overview. */
  recentTreatments: ["actions", "treatments"] as const,
  rounds: ["round"] as const,
  /** Whether round:<apiaryId> and hives:<apiaryId> are fresh on the device (useOfflineBatchReady). */
  batchReady: (apiaryId: string) => ["batch-ready", apiaryId] as const,
  round: (apiaryId: string) => ["round", apiaryId] as const,
  quickChecks: ["quick-checks"] as const,
  batches: ["batch-inspections"] as const,
  batchesOf: (apiaryId: string) =>
    ["batch-inspections", "list", apiaryId] as const,
  batch: (id: string) => ["batch-inspections", id] as const,
  /**
   * Not below keys.batches: the page sets it from the answers of inspect
   * and skip, and a refetch after the last hive would only fail (400).
   */
  batchCurrent: (id: string) => ["batch-current", id] as const,
  batchCurrents: ["batch-current"] as const,
  quickChecksOf: (hiveId: string) => ["quick-checks", "list", hiveId] as const,
  frameSizes: ["frame-sizes"] as const,
  feedTypes: ["feed-types"] as const,
  feedTypesAt: (apiaryId: string) => ["feed-types", apiaryId] as const,
  /** Apiary IDs are UUIDs, so 'own' never clashes with feedTypesAt. */
  ownFeedTypes: ["feed-types", "own"] as const,
  places: (q: string) => ["places", q] as const,
  treatmentProducts: ["treatment-products"] as const,
  treatmentProductsAt: (apiaryId: string) =>
    ["treatment-products", apiaryId] as const,
  /** Apiary IDs are UUIDs, so 'own' never clashes with treatmentProductsAt. */
  ownTreatmentProducts: ["treatment-products", "own"] as const,
  /** The own stock: items, their movements and lots, only in the query cache. */
  inventory: ["inventory"] as const,
  stockItems: (includeArchived: boolean) =>
    ["inventory", "items", includeArchived] as const,
  stockMovements: (itemId: string) =>
    ["inventory", "movements", itemId] as const,
  stockLots: (itemId: string) => ["inventory", "lots", itemId] as const,
  /** The lots of the keeper of an apiary for a product (helpers): only in memory while shown. */
  keeperLots: (apiaryId: string, productId: string) =>
    ["keeper-lots", apiaryId, productId] as const,
  veterinaryMedicines: ["veterinary-medicines"] as const,
  keeperProfile: ["keeper-profile"] as const,
  /** The shares of an apiary and the member directory: only in memory, never on the device. */
  members: (apiaryId: string) => ["apiary-members", apiaryId] as const,
  directory: ["directory"] as const,
  /** Harvests: only in the query cache, never on the device (only with network). */
  harvests: ["harvests"] as const,
  harvestList: (f: HarvestFilter) =>
    [
      "harvests",
      "list",
      f.apiaryId ?? "all",
      f.startDate ?? "",
      f.endDate ?? "",
    ] as const,
  harvest: (id: string) => ["harvests", id] as const,
  /** The active hives of an apiary with their boxes, for the harvest; below keys.hives. */
  hivesWithBoxes: (apiaryId: string) => ["hives", "boxes", apiaryId] as const,
  /** Honey: lots, jar types and traces, only in the query cache, never on the device. */
  honey: ["honey"] as const,
  honeyLots: (includeClosed: boolean) =>
    ["honey", "lots", includeClosed] as const,
  honeyLot: (id: string) => ["honey", "lot", id] as const,
  lotTrace: (id: string) => ["honey", "trace", id] as const,
  jarTypes: ["honey", "jar-types"] as const,
  /** Sales, customers, prices and the summary (api/sales-hooks.ts); only the items of the quick sale go on the device. */
  sales: ["sales"] as const,
};

/**
 * Retries only what may pass on its own: a server error, or no answer while
 * the browser thinks it is online. Offline the page says so at once; the
 * queries load again when the network is back.
 */
export function retry(count: number, error: unknown): boolean {
  if (error instanceof ApiError && error.status >= 400 && error.status < 500)
    return false;
  if (error instanceof ApiError && error.status === 0 && !navigator.onLine)
    return false;
  return count < 2;
}

export function createQueryClient(
  options: { retry?: boolean } = {},
): QueryClient {
  // React Query takes itself as online at the start; started offline, the
  // "online" event would then change nothing and nothing would load again.
  onlineManager.setOnline(navigator.onLine);
  return new QueryClient({
    defaultOptions: {
      // 'always': without network a call fails at once (status 0) and the
      // UI says so, instead of waiting paused.
      // With 'always' React Query would not load again on "online" by itself.
      queries: {
        retry: options.retry === false ? false : retry,
        networkMode: "always",
        refetchOnReconnect: true,
        staleTime: 10_000,
      },
      mutations: { retry: false, networkMode: "always" },
    },
  });
}

/** Data from the offline store: it counts as stale at once, so the network replaces it as soon as it can. */
function fromStore(data: unknown): boolean {
  if (typeof data !== "object" || data === null) return false;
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
 * offline store, else the error as before; with storeFirst the store before
 * what the page loaded.
 */
async function orOffline<T>(
  qc: QueryClient,
  key: QueryKey,
  load: () => Promise<T>,
  stored: () => Promise<T | null>,
  { storeFirst = false }: { storeFirst?: boolean } = {},
): Promise<T> {
  try {
    return await load();
  } catch (e) {
    if (!(e instanceof ApiError && e.status === 0)) throw e;
    // storeFirst: the store holds what waits in the queue, the page only what the module sent.
    const kept = storeFirst ? await stored().catch(() => null) : null;
    if (kept) return kept;
    const before = qc.getQueryData<T>(key);
    if (before !== undefined) return before;
    const later = storeFirst ? null : await stored().catch(() => null);
    if (later) return later;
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
          const binding = await bindAccount(me);
          if (binding.state === "bound") {
            accountBound(me.account ?? "");
            return me;
          }
          accountUnbound();
          return binding.state === "foreign"
            ? { ...me, foreignEntries: binding.count }
            : me;
        },
        offlineMe,
      ),
    staleTime: fresh(5 * 60_000),
  });
}

/**
 * "Einträge verwerfen und fortfahren": the entries of the previous account
 * go, this account is bound and sending starts; everything loads anew.
 */
export function useDiscardForeign() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (me: Me) => {
      await discardForeign(me);
      accountBound(me.account ?? "");
    },
    // keys.me among them: bound now, it brings the routes back.
    onSuccess: () => qc.invalidateQueries(),
  });
}

/**
 * Snapshots only of what was read with the account the tab still binds
 * (the module answered 412 otherwise); lib/offline.ts checks the store too.
 */
function keepAs(
  account: string | undefined,
  save: () => Promise<void>,
): Promise<void> {
  return account !== undefined && boundAccount() === account
    ? save()
    : Promise.resolve();
}

/** The account to read snapshots with, undefined while the tab binds none. */
const readAs = () => boundAccount() ?? undefined;

export function useApiaries() {
  const qc = useQueryClient();
  return useQuery({
    queryKey: keys.apiaries,
    queryFn: () =>
      orOffline<ApiaryList>(
        qc,
        keys.apiaries,
        async () => {
          const account = readAs();
          const list = await api.apiaries(account);
          // The snapshots are kept on the side; the page does not wait for them.
          void keepAs(account, () => saveApiaries(list))
            .catch(() => undefined)
            .then(() =>
              keepAs(account, () =>
                refreshRounds(
                  list,
                  (id) => api.round(id, account),
                  new Date(),
                  {
                    hives: (id) => api.activeHives(id, account),
                    plans: (id) => api.openOfApiary(id, account),
                    inspections: (id, since) =>
                      api.completedOfApiary(id, since, account),
                    feedTypes: (id) => api.feedTypes(id, account),
                  },
                ),
              ),
            );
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
    queryKey: keys.apiary(id ?? ""),
    queryFn: () =>
      orOffline<Apiary>(
        qc,
        keys.apiary(id!),
        () => api.apiary(id!).catch(forgetGone(id!)),
        () => offlineApiary(id!),
      ),
    enabled: !!id,
    staleTime: fresh(10_000),
  });
}

/** A 404 of the apiary: out of reach now (share removed, left, deleted), so its copies leave the device at once. */
function forgetGone(apiaryId: string) {
  return async (e: unknown): Promise<never> => {
    if (e instanceof ApiError && e.status === 404)
      await forgetApiary(apiaryId).catch(() => undefined);
    throw e;
  };
}

/** The shares of an apiary, for its owner; gcTime 0: names stay in memory only while shown. */
export function useMembers(apiaryId: string) {
  return useQuery({
    queryKey: keys.members(apiaryId),
    queryFn: () => api.members(apiaryId),
    gcTime: 0,
  });
}

/**
 * The member directory, loaded only while the dialog is open (enabled);
 * gcTime 0 as useMembers. 503 (no fresh directory) is no reason to retry.
 */
export function useDirectory(enabled: boolean) {
  return useQuery({
    queryKey: keys.directory,
    queryFn: api.directory,
    enabled,
    gcTime: 0,
    retry: (count, error) =>
      !(error instanceof ApiError && error.status === 503) &&
      retry(count, error),
  });
}

function useMemberMutation<V>(
  apiaryId: string,
  fn: (v: V) => Promise<unknown>,
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: keys.members(apiaryId) }),
        qc.invalidateQueries({ queryKey: keys.apiaries }),
      ]),
  });
}

export function useAddMember(apiaryId: string) {
  return useMemberMutation(
    apiaryId,
    (input: { userId: string; role: ApiaryMember["role"] }) =>
      api.addMember(apiaryId, input),
  );
}

export function useUpdateMember(apiaryId: string) {
  return useMemberMutation(
    apiaryId,
    ({ memberId, role }: { memberId: string; role: ApiaryMember["role"] }) =>
      api.updateMember(apiaryId, memberId, role),
  );
}

export function useRemoveMember(apiaryId: string) {
  return useMemberMutation(apiaryId, (memberId: string) =>
    api.removeMember(apiaryId, memberId),
  );
}

/** A helper leaves: the copies of the apiary leave the device and the query cache. */
export function useLeaveApiary(apiaryId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.leaveApiary(apiaryId),
    onSuccess: async () => {
      await forgetApiary(apiaryId).catch(() => undefined);
      const gone = [
        keys.apiary(apiaryId),
        keys.hivesOf(apiaryId),
        keys.offlineHivesOf(apiaryId),
        keys.round(apiaryId),
        keys.members(apiaryId),
      ];
      for (const key of gone) qc.removeQueries({ queryKey: key });
      await qc.invalidateQueries({ queryKey: keys.apiaries, exact: true });
    },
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
    queryKey: keys.hivesOf(apiaryId ?? ""),
    queryFn: () => api.hives(apiaryId!),
    enabled: !!apiaryId,
  });
}

/** The hives of all apiaries the person may read. */
export function useAllHives() {
  return useQuery({ queryKey: keys.allHives, queryFn: api.allHives });
}

export function useCurrentHives() {
  return useQuery({ queryKey: keys.currentHives, queryFn: api.currentHives });
}

export function useHive(id: string | undefined) {
  return useQuery({
    queryKey: keys.hive(id ?? ""),
    queryFn: () => api.hive(id!),
    enabled: !!id,
  });
}

/**
 * The hive for its page and the inspection forms. Without an answer a
 * minimal one from the snapshot (offlineAt set): from hives:<apiaryId> when
 * the apiary is known (batch inspection), else from any hives:*.
 */
export function useFormHive(id: string | undefined, apiaryId?: string) {
  const qc = useQueryClient();
  return useQuery({
    queryKey: keys.formHive(id ?? ""),
    queryFn: () =>
      orOffline<Hive>(
        qc,
        keys.formHive(id!),
        () => api.hive(id!),
        () =>
          apiaryId === undefined
            ? offlineHiveById(id!)
            : offlineHive(apiaryId, id!),
      ),
    enabled: !!id,
    staleTime: fresh(10_000),
  });
}

/** The active hives of an apiary as the device keeps them; enabled false skips reading. */
export function useOfflineHives(
  apiaryId: string | undefined,
  enabled: boolean,
) {
  return useQuery({
    queryKey: keys.offlineHivesOf(apiaryId ?? ""),
    queryFn: async () =>
      (await offlineHives(apiaryId!).catch(() => null)) ?? {
        at: "",
        hives: [],
      },
    enabled: enabled && !!apiaryId,
    staleTime: 0,
  });
}

/**
 * Whether a batch inspection of the apiary can be created here: with
 * network always; without, only with fresh snapshots round:<apiaryId> and
 * hives:<apiaryId> on the device, the rule of "Sammel-Durchsicht" on the
 * apiary page without network. fromDevice: the caller shows data of the
 * device although the browser has network (the module does not answer),
 * so the snapshots decide as without network. Reads IndexedDB only when
 * they decide and only when enabled; false when not enabled.
 */
export function useOfflineBatchReady(
  apiaryId: string | undefined,
  enabled: boolean,
  fromDevice = false,
): boolean {
  const network = useOnline();
  const snapshots = !network || fromDevice;
  const stored = useQuery({
    queryKey: keys.batchReady(apiaryId ?? ""),
    queryFn: async () => {
      const [round, hives] = await Promise.all([
        offlineRound(apiaryId!).catch(() => null),
        offlineHives(apiaryId!).catch(() => null),
      ]);
      return round !== null && hives !== null;
    },
    enabled: enabled && snapshots && !!apiaryId,
    staleTime: 0,
  });
  return enabled && (snapshots ? stored.data === true : true);
}

/**
 * The apiary id once its answer from the module says the person may edit
 * its hives, else undefined: only they get its hives, notes and plans on
 * the device, whichever page (or direct link) asks first.
 */
function useKeepable(apiaryId: string | undefined): string | undefined {
  const apiary = useApiary(apiaryId);
  const { editHives } = usePermissions();
  const a = apiary.data;
  return a && !a.offline && editHives(a.role) ? apiaryId : undefined;
}

/**
 * With network: keeps the active hives of the apiary for the batch
 * inspection without network, and its latest inspections and feed types
 * to edit them without network. Only for those who may edit its hives.
 */
export function useKeepHives(id: string | undefined) {
  const apiaryId = useKeepable(id);
  useEffect(() => {
    if (!apiaryId || !navigator.onLine) return;
    const account = readAs();
    const keep = <T>(
      load: () => Promise<T>,
      save: (data: T) => Promise<void>,
    ) =>
      void load()
        .then((data) => keepAs(account, () => save(data)))
        .catch(() => undefined);
    keep(
      () => api.activeHives(apiaryId, account),
      (hives) => saveHives(apiaryId, hives),
    );
    keep(
      () =>
        api.completedOfApiary(apiaryId, inspectionsSince(new Date()), account),
      (list) => saveInspections(apiaryId, list),
    );
    keep(
      () => api.feedTypes(apiaryId, account),
      (list) => saveFeedTypes(apiaryId, list),
    );
  }, [apiaryId]);
}

/** Reads the planned inspections of an apiary anew into plan:<apiaryId>; failures leave the old snapshot. */
export async function keepPlans(apiaryId: string): Promise<void> {
  const account = readAs();
  try {
    const plans = await api.openOfApiary(apiaryId, account);
    await keepAs(account, () => savePlans(apiaryId, plans));
  } catch {
    // the old snapshot stays
  }
}

/** With network: keeps the planned inspections of the apiary for its page without network; as useKeepHives only for those who may edit its hives. */
export function useKeepPlans(id: string | undefined) {
  const qc = useQueryClient();
  const apiaryId = useKeepable(id);
  useEffect(() => {
    if (!apiaryId || !navigator.onLine) return;
    void keepPlans(apiaryId).then(() =>
      qc.invalidateQueries({ queryKey: keys.localPlans }),
    );
  }, [apiaryId, qc]);
}

/**
 * The planned inspections of an apiary on the device: the snapshot with
 * what waits in the queue, read anew whenever the queue changes. null
 * without either (lib/plan-local.ts).
 */
export function useLocalPlans(apiaryId: string | undefined, enabled = true) {
  const { entries } = useQueue();
  const queue = entries.map((e) => `${e.id}:${e.state}`).join(",");
  return useQuery({
    queryKey: keys.localPlansOf(apiaryId ?? "", queue),
    queryFn: async () =>
      (await localPlans(apiaryId!).catch(() => null)) ?? null,
    enabled: enabled && !!apiaryId,
    staleTime: 0,
    // The list stays while the queue changes, so an open dialog is not unmounted before it says what it saved.
    placeholderData: keepPreviousData,
  });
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
  return useMutation({
    mutationFn: (input: HiveInput) => api.createHive(input),
    onSuccess: () => invalidateHives(qc),
  });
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
  return useMutation({
    mutationFn: () => api.archiveHive(id),
    onSuccess: () => invalidateHives(qc),
  });
}

export function useRestoreHive(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.restoreHive(id),
    onSuccess: () => invalidateHives(qc),
  });
}

/** settings go whole: the PATCH replaces all of them. */
export function useUpdateHiveSettings(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (settings: HiveSettings) =>
      api.updateHiveSettings(id, settings),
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

/**
 * The deletes that wait in the queue as a stable function for select: the
 * marks deleting and conflict lie over what the module sent, as the pages
 * on the device have them (lib/insp-local.ts). Only of this tab's entries
 * (useOwnEntries): another person's delete marks nothing.
 */
function useDeleteMarks(): <T extends Inspection>(i: T) => T {
  const deletes = useOwnEntries().filter((e) => e.kind === "inspection.delete");
  // The same function while the deletes stay the same: select runs again only then.
  const state = deletes.map((e) => `${e.path}:${e.state}`).join(",");
  return useMemo(
    () =>
      <T extends Inspection>(i: T): T =>
        deletes.length === 0 ? i : { ...i, ...deleteMarks(deletes, i.id) },
    [state],
  );
}

export function useInspections(hiveId: string | undefined) {
  const mark = useDeleteMarks();
  const select = useCallback((list: Inspection[]) => list.map(mark), [mark]);
  return useQuery({
    queryKey: keys.inspectionsOf(hiveId ?? ""),
    queryFn: () => api.inspections(hiveId!),
    enabled: !!hiveId,
    select,
  });
}

/**
 * Whose the entries of the queue are, for query keys: '!' after a 412,
 * else the account bound to the store ('-' for none).
 */
const entriesOwner = (wrongAccount: boolean) =>
  wrongAccount ? "!" : (boundAccount() ?? "-");

/**
 * What of the queue concerns the edits of inspection id and its waiting
 * creation (or of all, without id): read anew when it changes.
 */
function editState(
  { entries, wrongAccount }: Pick<QueueState, "entries" | "wrongAccount">,
  id?: string,
): string {
  // Whose the entries are counts too: the waiting new ones show only while they are this tab's (ownEntries).
  return `${entriesOwner(wrongAccount)}|${entries
    .filter((e) =>
      e.kind === "inspection.create"
        ? id === undefined || isCreateOf(e, id)
        : isPlanStep(e)
          ? id === undefined || planOf(e) === id
          : (isEdit(e) || e.kind === "inspection.delete") &&
            (id === undefined || inspectionOf(e.path) === id),
    )
    .map((e) => `${e.id}:${e.state}:${e.createdAt}`)
    .join(",")}`;
}

/**
 * enabled false hangs the page off the query, e.g. once the inspection is
 * deleted. A new inspection whose inspection.create waits comes from the
 * device without a request, with network too: the module does not know it
 * yet. Without an answer (status 0) the inspection from the device with
 * its waiting edit (offlineAt set), before what the page loaded earlier.
 */
export function useInspection(id: string | undefined, enabled = true) {
  const qc = useQueryClient();
  const queue = useQueue();
  const key = keys.localInspection(id ?? "", editState(queue, id));
  // With network too a waiting delete marks it.
  const select = useDeleteMarks();
  return useQuery({
    queryKey: key,
    select,
    queryFn: async () =>
      (await unsentInspection(id!).catch(() => null)) ??
      orOffline<Inspection>(
        qc,
        key,
        () => api.inspection(id!),
        () => localInspection(id!),
        { storeFirst: true },
      ),
    enabled: enabled && !!id,
    // Without network it reads again on every visit: the device knows the edits that wait, the cache does not.
    staleTime: (q) => (navigator.onLine ? fresh(10_000)(q) : 0),
    // The page stays while the queue changes.
    placeholderData: keepPreviousData,
  });
}

/**
 * Saves an edit of a new inspection that waits into its inspection.create
 * (lib/queue.ts replaceCreate), never as a PATCH, with network too; with
 * network the run sends it right away.
 */
export function useReplaceCreate() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({
      id,
      body,
      label,
    }: {
      id: string;
      body: Record<string, unknown>;
      label: QueueLabel;
    }) => replaceCreate(id, body, label),
    onSuccess: (outcome) => {
      if (outcome === "replaced") void syncNow({ added: true });
      // Nothing changed; the page says why instead of reading the inspection anew.
      if (outcome === "foreign") return;
      return qc.invalidateQueries({ queryKey: keys.inspections });
    },
  });
}

/**
 * A refused plan.record as the create "Neu erfassen" starts from: its
 * content for a new inspection of its hive (a new ID comes with the new
 * command), without the preconditions.
 */
function asCreate(e: QueueEntry): QueueEntry {
  if (e.kind !== "plan.record") return e;
  const body = Object.fromEntries(
    Object.entries(e.body).filter(
      ([k]) => k !== "ifOpen" && k !== "ifUpdatedAt",
    ),
  );
  return { ...e, body: { ...body, id: e.id, hiveId: e.hiveId } };
}

/**
 * The refused inspection.create or plan.record "Neu erfassen" starts from
 * (id of the entry), read once from the queue: discarding it after saving
 * does not empty the form. null when it is gone, of another kind or not
 * this tab's (ownEntries).
 */
export function useQueuedCreate(entryId: string | undefined) {
  const { wrongAccount } = useQueue();
  return useQuery({
    // Whose the entries are counts as in editState: after a 412 the form is read anew, empty.
    queryKey: ["queue-entry", entryId ?? "", entriesOwner(wrongAccount)],
    queryFn: async () => {
      if (!(await ownEntries().catch(() => false))) return null;
      const e = (await listCommands().catch(() => [])).find(
        (x) =>
          x.id === entryId &&
          (x.kind === "inspection.create" || x.kind === "plan.record"),
      );
      return e ? asCreate(e) : null;
    },
    enabled: entryId !== undefined,
    staleTime: Infinity,
    gcTime: 0,
  });
}

/**
 * "Server-Stand übernehmen": the refused edit goes; with network the
 * inspection on the device is read anew (and goes when it is gone).
 */
export function useTakeServer() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (entry: QueueEntry) => {
      await discard(entry.id);
      if (!navigator.onLine) return;
      const id = inspectionOf(entry.path);
      const account = readAs();
      try {
        const current = await api.inspection(id, account);
        await keepAs(account, () => refreshInspection(id, current));
      } catch (e) {
        if (e instanceof ApiError && e.status === 404)
          await keepAs(account, () => refreshInspection(id, null));
      }
    },
    onSettled: () => qc.invalidateQueries({ queryKey: keys.inspections }),
  });
}

/** The inspections of a hive on the device, newest first, read anew whenever an edit or a new inspection in the queue changes. */
export function useLocalInspections(
  hiveId: string | undefined,
  enabled = true,
) {
  const queue = useQueue();
  return useQuery({
    queryKey: keys.localInspectionsOf(hiveId ?? "", editState(queue)),
    queryFn: () => localInspections(hiveId!).catch(() => []),
    enabled: enabled && !!hiveId,
    staleTime: 0,
    placeholderData: keepPreviousData,
  });
}

/**
 * An inspection changes the score and warnings of its hive, and with its
 * actions the boxes, the status and the list of actions too; a treatment
 * books on the stock.
 */
function invalidateInspections(qc: QueryClient, except?: string) {
  const gone = except === undefined ? undefined : keys.inspection(except);
  return Promise.all([
    qc.invalidateQueries({
      queryKey: keys.inspections,
      // The prefix also reaches the deleted inspection itself; it stays gone.
      predicate: gone
        ? (q) => !gone.every((k, i) => q.queryKey[i] === k)
        : undefined,
    }),
    qc.invalidateQueries({ queryKey: keys.hives }),
    qc.invalidateQueries({ queryKey: keys.actions }),
    qc.invalidateQueries({ queryKey: keys.inventory }),
  ]);
}

/**
 * The deleted inspection leaves the cache, the rest of inspections, hives
 * and actions loads anew. The page must let go of it first (navigate,
 * unhook its query): a page still watching would fetch it again (404).
 */
export async function forgetInspection(
  qc: QueryClient,
  id: string,
): Promise<void> {
  await qc.cancelQueries({ queryKey: keys.inspection(id) });
  qc.removeQueries({ queryKey: keys.inspection(id) });
  await invalidateInspections(qc, id);
}

export interface DeleteVars {
  revertFrames: boolean;
  /** The updatedAt the delete is based on: the module answers 409 when it changed since. */
  updatedAt?: string;
  /** From the device (offline, or a new one that waits): it goes through the queue. */
  local: boolean;
  /** It has a treatment: never through the queue (the medicine record changes with it). */
  treatment: boolean;
  hiveId: string;
  label: QueueLabel;
}

/** What useDeleteInspection did: 'deleted' with network, else what lib/queue.ts queueDelete did. */
export type DeleteResult = "deleted" | DeleteOutcome;

/**
 * Deletes an inspection (2g-ii-c-ii-b-iii). With network directly, with
 * ifUpdatedAt and the id of its command (a repeat after a lost answer is
 * 200 again); without network, without an answer (status 0), for one from
 * the device or while edits of it of this tab wait, through the offline queue
 * (queueDelete). onDeleted runs first on 'deleted' and 'discarded', before
 * the cache lets go of the inspection: the page leaves it there.
 */
export function useDeleteInspection(
  id: string,
  onDeleted?: (result: DeleteResult) => void,
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({
      revertFrames,
      updatedAt,
      local,
      treatment,
      hiveId,
      label,
    }: DeleteVars): Promise<DeleteResult> => {
      const queue = (commandId?: string) => {
        if (queueState().available !== true || treatment) throw new ApiError(0);
        return queueDelete(id, {
          updatedAt,
          revertFrames,
          label,
          hiveId,
          commandId,
        });
      };
      // Only this tab's entries count: another person's waiting edit neither holds back nor is dropped by this delete.
      const own = await ownEntries().catch(() => false);
      if (
        local ||
        !navigator.onLine ||
        (own && (await groupWaits(editGroup(id)).catch(() => false)))
      )
        return queue();
      const cmd = deleteInspectionCommand(id, {
        revertFrames,
        ifUpdatedAt: updatedAt,
      });
      try {
        await submit<void>(cmd);
      } catch (e) {
        if (e instanceof ApiError && e.status === 0) return queue(cmd.id);
        throw e;
      }
      await followDelete(cmd).catch(() => undefined);
      return "deleted";
    },
    onSuccess: async (result) => {
      if (result === "blocked" || result === "foreign") return;
      if (result === "queued") {
        // With network the run sends it right away, after what waits before it.
        void syncNow({ added: true });
        return qc.invalidateQueries({ queryKey: keys.inspections });
      }
      onDeleted?.(result);
      await forgetInspection(qc, id);
    },
  });
}

/** "Nicht löschen": the waiting delete goes (lib/queue.ts undoDelete); the inspection reads anew. */
export function useUndoDelete(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => undoDelete(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.inspections }),
  });
}

/** Overdue and due today at an apiary, split by the local day of the device. */
export function useDueInspections(apiaryId: string | undefined) {
  return useQuery({
    queryKey: keys.dueOf(apiaryId ?? ""),
    queryFn: () => api.dueOfApiary(apiaryId!, new Date()),
    enabled: !!apiaryId,
  });
}

/**
 * After a run of the offline queue: as invalidateSaved, and the current
 * hive of a batch inspection too (its steps may have gone).
 */
export function invalidateSynced(qc: QueryClient) {
  return Promise.all([
    invalidateSaved(qc),
    qc.invalidateQueries({ queryKey: keys.batchCurrents }),
    qc.invalidateQueries({ queryKey: keys.localPlans }),
    // A sale of the queue went through: numbers, stock and the list.
    qc.invalidateQueries({ queryKey: keys.sales }),
  ]);
}

/**
 * Everything a saved inspection or quick check may change: score, boxes and
 * status of the hive, the actions, the round, the quick checks, the batch
 * inspections and (treatments book consumption) the stock.
 */
export function invalidateSaved(qc: QueryClient) {
  return Promise.all(
    [
      keys.inspections,
      keys.hives,
      keys.actions,
      keys.rounds,
      keys.quickChecks,
      keys.batches,
      keys.inventory,
    ].map((queryKey) => qc.invalidateQueries({ queryKey })),
  );
}

/** Where a command of the round or a batch inspection belongs, so it may wait in the offline queue. */
export interface OfflineTarget {
  /** The hive of the step; '' for create and start of a batch inspection. */
  hiveId: string;
  hiveName: string;
  apiaryName: string;
  /** The group, when it is not the hive or the batch of the command (the planned inspection of a batch). */
  group?: string;
  /** For a plan: the apiary whose snapshot plan:<apiaryId> follows a plan that went through. */
  apiaryId?: string;
  batchName?: string;
  /** The base the steps of a batch inspection build on (OfflineTarget of lib/queue.ts enqueue). */
  base?: StoredBatch | ((cmd: SaveCommand) => StoredBatch);
}

type SubmitVars = { scope: string; cmd: SaveCommand; offline?: OfflineTarget };
export type SubmitOptions<T = Saved> = MutateOptions<T, unknown, SubmitVars>;

const groupFor = (
  cmd: SaveCommand,
  target: OfflineTarget,
): string | undefined => {
  const batch = batchOf(cmd);
  return batch === null ? target.group : batchGroup(batch);
};

/** Puts cmd into the queue; a step of a batch inspection answers with the batch on the device. */
async function queued<T>(
  qc: QueryClient,
  cmd: SaveCommand,
  target: OfflineTarget,
): Promise<T> {
  if (!queueable(cmd.kind)) throw new ApiError(0);
  const group = groupFor(cmd, target);
  const batchId = group?.startsWith("batch:")
    ? group.slice("batch:".length)
    : null;
  const data =
    typeof target.base === "function" ? target.base(cmd) : target.base;
  const base =
    batchId !== null && data
      ? { key: batchKey(batchId), at: new Date().toISOString(), data }
      : undefined;
  const label = {
    hiveName: target.hiveName,
    apiaryName: target.apiaryName,
    ...(target.batchName === undefined ? {} : { batchName: target.batchName }),
  };
  if (isEdit(cmd) || cmd.kind === "plan.record") {
    // A second edit (or recording) replaces the waiting one; one the module refused locks the form (409).
    const outcome = await replaceOrAdd(
      { ...cmd, kind: cmd.kind },
      label,
      target.hiveId,
      { group },
    );
    if (outcome === "conflict") throw new ApiError(409);
    if (outcome === "foreign") throw new ForeignQueueError();
    return { id: recordId(cmd), queued: true } as T;
  }
  await enqueue({ ...cmd, kind: cmd.kind }, label, target.hiveId, {
    group,
    base,
  });
  let batch: Batch | undefined;
  if (batchId !== null) {
    batch = (await localBatch(batchId).catch(() => null))?.batch;
    if (batch) {
      qc.setQueryData(keys.batch(batchId), batch);
      qc.setQueryData(keys.batchCurrent(batchId), currentOf(batch));
    }
  }
  return { id: recordId(cmd), queued: true, batch } as T;
}

/**
 * Saves inspections, quick checks and the steps of a batch inspection
 * through lib/save.ts. send keeps the command of an input per scope:
 * trying again after a failure sends the same command with the same ID, a
 * new input makes a new one (Commands).
 *
 * With an offline target (the round, its quick check, the batch
 * inspection) and a working IndexedDB, a command without network or
 * without an answer (status 0) goes into the offline queue as it is, with
 * its ID, and counts as saved ({queued: true}); lib/sync.ts sends it later.
 * It is never built anew. While its group has entries it queues with
 * network too, so it cannot overtake them.
 */
export function useSubmit<T = Saved>() {
  const qc = useQueryClient();
  const [commands] = useState(() => new Commands());
  const mutation = useMutation({
    mutationFn: async ({ cmd, offline }: SubmitVars) => {
      if (!offline || !queueable(cmd.kind) || queueState().available !== true)
        return submit<T>(cmd);
      const group = groupFor(cmd, offline);
      if (!navigator.onLine) return queued<T>(qc, cmd, offline);
      if (group !== undefined && (await groupWaits(group).catch(() => false))) {
        const r = await queued<T>(qc, cmd, offline);
        // With network the run sends it right away, after what waits before it.
        void syncNow({ added: true });
        return r;
      }
      let answer: T;
      try {
        answer = await submit<T>(cmd);
      } catch (e) {
        if (e instanceof ApiError && e.status === 0)
          return queued<T>(qc, cmd, offline);
        throw e;
      }
      // The step lands in the base too, should the next one go offline before the batch loads again.
      const batch = batchOf(cmd);
      if (batch !== null)
        await updateSnapshot<StoredBatch>(batchKey(batch), (b) =>
          applyStep(b, cmd),
        ).catch(() => undefined);
      // A plan that went through: the plans on the device follow at once, then as the module has them, should the network go next.
      await followPlan(cmd, answer).catch(() => undefined);
      if (cmd.kind.startsWith("plan.") && offline.apiaryId)
        await keepPlans(offline.apiaryId);
      // An edit that went through: so does the inspection on the device.
      await followUpdate(cmd, answer).catch(() => undefined);
      return answer;
    },
    onSuccess: (data, { cmd }) => {
      if (cmd.kind.startsWith("plan."))
        void qc.invalidateQueries({ queryKey: keys.localPlans });
      // The inspections of the device show what waits: an edit, a new inspection.
      if (
        (cmd.kind === "inspection.update" ||
          cmd.kind === "inspection.create" ||
          cmd.kind === "plan.record") &&
        (data as Saved | undefined)?.queued
      ) {
        void qc.invalidateQueries({ queryKey: keys.inspections });
      }
      return (data as Saved | undefined)?.queued
        ? qc.invalidateQueries({
            queryKey: keys.batchesOf((data as Saved).batch?.apiaryId ?? ""),
          })
        : invalidateSaved(qc);
    },
    onSettled: (_data, error, { scope }) =>
      commands.settle(scope, error ?? undefined),
  });
  return {
    ...mutation,
    send: (
      scope: string,
      input: unknown,
      build: () => SaveCommand,
      options?: SubmitOptions<T>,
      offline?: OfflineTarget,
    ) =>
      mutation.mutate(
        { scope, cmd: commands.for(scope, input, build), offline },
        options,
      ),
  };
}

/** The round from the module, kept as snapshot for the round without network. */
async function fetchRound(apiaryId: string): Promise<Round> {
  const account = readAs();
  const round = await api.round(apiaryId, account);
  void keepAs(account, () => saveRound(round)).catch(() => undefined);
  return round;
}

export function useRound(apiaryId: string | undefined) {
  const qc = useQueryClient();
  return useQuery({
    queryKey: keys.round(apiaryId ?? ""),
    queryFn: () =>
      orOffline<Round>(
        qc,
        keys.round(apiaryId!),
        () => fetchRound(apiaryId!),
        () => offlineRound(apiaryId!),
      ),
    enabled: !!apiaryId,
    staleTime: fresh(10_000),
  });
}

const byNewest = (a: Batch, b: Batch) =>
  b.createdAt.localeCompare(a.createdAt) || b.id.localeCompare(a.id);

/**
 * The batch inspections of an apiary; enabled false skips the call (no
 * right to use them). One whose steps wait in the queue shows as it stands
 * on the device; without network all come from the device.
 */
export function useBatches(apiaryId: string | undefined, enabled = true) {
  return useQuery({
    queryKey: keys.batchesOf(apiaryId ?? ""),
    queryFn: async () => {
      let list: Batch[];
      const account = readAs();
      try {
        list = await api.batches(apiaryId!, account);
      } catch (e) {
        if (
          !(e instanceof ApiError && e.status === 0) ||
          queueState().available !== true
        )
          throw e;
        return (await localBatches(apiaryId!)).map((l) => l.batch);
      }
      await keepAs(account, () => saveBatches(apiaryId!, list)).catch(
        () => undefined,
      );
      const waiting = (await localBatches(apiaryId!).catch(() => []))
        .filter((l) => l.pending)
        .map((l) => l.batch);
      const local = new Map(waiting.map((b) => [b.id, b]));
      return [...list.filter((b) => !local.has(b.id)), ...waiting].sort(
        byNewest,
      );
    },
    enabled: enabled && !!apiaryId,
    staleTime: 0,
  });
}

/** The batch: while its steps wait in the queue as it stands on the device, else from the module. */
export function useBatch(id: string | undefined) {
  const qc = useQueryClient();
  return useQuery({
    queryKey: keys.batch(id ?? ""),
    queryFn: async () => {
      const local = await localBatch(id!).catch(() => null);
      if (local?.pending) return local.batch;
      return orOffline<Batch>(
        qc,
        keys.batch(id!),
        async () => {
          const account = readAs();
          const b = await api.batch(id!, account);
          await keepAs(account, () => saveBatch(b)).catch(() => undefined);
          return b;
        },
        async () => (await localBatch(id!))?.batch ?? null,
      );
    },
    enabled: !!id,
    staleTime: 0,
  });
}

/** The hive to inspect now; while steps wait, from the batch on the device. */
export function useBatchCurrent(id: string | undefined, enabled: boolean) {
  const qc = useQueryClient();
  return useQuery({
    queryKey: keys.batchCurrent(id ?? ""),
    queryFn: async () => {
      const local = await localBatch(id!).catch(() => null);
      if (local?.pending) {
        const c = currentOf(local.batch);
        if (c) return c;
        throw new ApiError(404);
      }
      return orOffline<BatchCurrent>(
        qc,
        keys.batchCurrent(id!),
        () => api.currentBatchHive(id!),
        async () => {
          const l = await localBatch(id!);
          return l ? currentOf(l.batch) : null;
        },
      );
    },
    enabled: enabled && !!id,
    staleTime: 0,
  });
}

/** Deleting stays online only (not while steps of the batch wait). */
export function useDeleteBatch() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.deleteBatch(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.batches }),
  });
}

export function useQuickChecks(hiveId: string | undefined) {
  return useQuery({
    queryKey: keys.quickChecksOf(hiveId ?? ""),
    queryFn: () => api.quickChecks(hiveId!),
    enabled: !!hiveId,
  });
}

export function useDeleteQuickCheck() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.deleteQuickCheck(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.quickChecks }),
  });
}

/**
 * The place search of the map: one request per submitted query, none while
 * typing (null searches nothing). The index does not change while the app
 * runs; the query goes from the cache as soon as no one shows it.
 */
export function usePlaceSearch(q: string | null) {
  return useQuery({
    queryKey: keys.places(q ?? ""),
    queryFn: () => api.places(q!),
    enabled: q !== null,
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  });
}

/**
 * The address search online on a click: a mutation, so nothing is fetched
 * again or retried and nothing is kept beyond the cache of lib/geocoder;
 * networkMode "always", so a search without network fails at once instead
 * of going out later by itself.
 */
export function useGeocoderSearch(base: string, language: "de" | "en") {
  return useMutation({
    mutationFn: (q: string) => geocode(base, q, language),
    retry: false,
    networkMode: "always",
  });
}

export function useFrameSizes() {
  // The built-in sizes do not change while the app runs.
  return useQuery({
    queryKey: keys.frameSizes,
    queryFn: api.frameSizes,
    staleTime: Infinity,
  });
}

/** The answer is the hive: it goes straight into the cache, the log of the boxes loads anew. */
export function useReplaceBoxes(hiveId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (boxes: BoxInput[]) => api.replaceBoxes(hiveId, boxes),
    onSuccess: async (hive) => {
      qc.setQueryData(keys.hive(hiveId), hive);
      await Promise.all([
        qc.invalidateQueries({ queryKey: keys.formHive(hiveId) }),
        qc.invalidateQueries({ queryKey: keys.hivesOf(hive.apiaryId) }),
        qc.invalidateQueries({ queryKey: keys.actions }),
      ]);
    },
  });
}

export function useActions(hiveId: string | undefined) {
  return useQuery({
    queryKey: keys.actionsOf(hiveId ?? ""),
    queryFn: () => api.actions(hiveId!),
    enabled: !!hiveId,
  });
}

/**
 * An action may change the boxes (frames at an inspection), the status of
 * the hive (status change), what its inspection shows and (a treatment)
 * the stock.
 */
function invalidateActions(qc: QueryClient) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: keys.actions }),
    qc.invalidateQueries({ queryKey: keys.inventory }),
    qc.invalidateQueries({ queryKey: keys.hives }),
    qc.invalidateQueries({ queryKey: keys.inspections }),
    qc.invalidateQueries({ queryKey: keys.apiaries }),
  ]);
}

export function useCreateAction(hiveId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ActionInput & { date?: string }) =>
      api.createAction({ ...input, hiveId }),
    onSuccess: () => invalidateActions(qc),
  });
}

export function useUpdateAction() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({
      id,
      input,
    }: {
      id: string;
      input: ActionInput & { date?: string };
    }) => api.updateAction(id, input),
    onSuccess: () => invalidateActions(qc),
  });
}

/** The new date also goes to the other half and the installation date of the daughter. */
export function useUpdateSplitAction() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({
      id,
      input,
    }: {
      id: string;
      input: { date: string; notes: string };
    }) => api.updateSplitAction(id, input),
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
export function useUndoSplit({
  onUndone,
}: { onUndone?: (v: UndoSplit) => void } = {}) {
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

export function useHiveMoves(hiveId: string | undefined) {
  return useQuery({
    queryKey: keys.movesOf(hiveId ?? ""),
    queryFn: () => api.hiveMoves(hiveId!),
    enabled: !!hiveId,
  });
}

function invalidateMoved(qc: QueryClient) {
  return Promise.all([
    invalidateActions(qc),
    qc.invalidateQueries({ queryKey: keys.quickChecks }),
    qc.invalidateQueries({ queryKey: keys.batches }),
    qc.invalidateQueries({ queryKey: keys.harvests }),
  ]);
}

/** Online only: a move changes apiaries, quick checks and batches, so everything of hives loads anew. */
export function useMoveHives() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: HiveMoveInput) => api.moveHives(input),
    onSuccess: () => invalidateMoved(qc),
  });
}

export function useUndoMove(hiveId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (moveId: string) => api.undoMove(hiveId, moveId),
    onSuccess: () => invalidateMoved(qc),
  });
}

/** The year report; never kept: gcTime 0, as the keeper data. */
export function useYearReport(q: YearReportQuery, enabled = true) {
  return useQuery({
    queryKey: keys.yearReport(q),
    queryFn: () => api.yearReport(q),
    gcTime: 0,
    enabled,
    placeholderData: keepPreviousData,
  });
}

export function useDeleteAction() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.deleteAction(id),
    onSuccess: () => invalidateActions(qc),
  });
}

/**
 * The feed types usable at an apiary: at one's own the own ones, at
 * someone else's those of its keeper. Kept in feed:<apiaryId> for editing without network (lib/offline.ts).
 */
export function useFeedTypes(apiaryId: string | undefined) {
  const qc = useQueryClient();
  return useQuery({
    queryKey: keys.feedTypesAt(apiaryId ?? ""),
    // Without an answer those of feed:<apiaryId>, kept for editing an inspection without network.
    queryFn: () =>
      orOffline(
        qc,
        keys.feedTypesAt(apiaryId!),
        () => api.feedTypes(apiaryId!),
        () => offlineFeedTypes(apiaryId!),
      ),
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
    mutationFn: ({
      id,
      input,
    }: {
      id: string;
      input: UserFeedTypeInput | { archived: boolean };
    }) => api.updateFeedType(id, input),
    onSuccess: () => invalidateFeedTypes(qc),
  });
}

export function useDeleteFeedType() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.deleteFeedType(id),
    onSuccess: () => invalidateFeedTypes(qc),
  });
}

/**
 * The treatment products for a treatment at an apiary (see keeperProducts).
 * Only in the query cache, never on the device: treatments need the network.
 */
export function useTreatmentProducts(apiaryId: string | undefined) {
  return useQuery({
    queryKey: keys.treatmentProductsAt(apiaryId ?? ""),
    queryFn: () => api.treatmentProducts(apiaryId!),
    enabled: !!apiaryId,
    staleTime: 60_000,
  });
}

/** The built-in and own products, for their page. */
export function useOwnTreatmentProducts(enabled = true) {
  return useQuery({
    queryKey: keys.ownTreatmentProducts,
    queryFn: api.ownTreatmentProducts,
    enabled,
  });
}

/** Every change reaches the lists per apiary of the treatment dialog too. */
function invalidateTreatmentProducts(qc: QueryClient) {
  return qc.invalidateQueries({ queryKey: keys.treatmentProducts });
}

export function useCreateTreatmentProduct() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: TreatmentProductInput) =>
      api.createTreatmentProduct(input),
    onSuccess: () => invalidateTreatmentProducts(qc),
  });
}

export function useUpdateTreatmentProduct() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: TreatmentProductInput }) =>
      api.updateTreatmentProduct(id, input),
    onSuccess: () => invalidateTreatmentProducts(qc),
  });
}

export function useDeleteTreatmentProduct() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.deleteTreatmentProduct(id),
    onSuccess: () => invalidateTreatmentProducts(qc),
  });
}

/** The catalog of approved varroa treatments; it changes only with the module. */
export function useVeterinaryMedicines(enabled = true) {
  return useQuery({
    queryKey: keys.veterinaryMedicines,
    queryFn: api.veterinaryMedicines,
    enabled,
    staleTime: 3_600_000,
  });
}

/**
 * The own stock. Only in the query cache, never on the device: the stock
 * needs the network (no SaveKind, no snapshot). Without enabled it loads
 * nothing (the lot field of a helper or without network).
 */
export function useStockItems(includeArchived: boolean, enabled = true) {
  // The page keeps the list while the other one loads after the switch.
  return useQuery({
    queryKey: keys.stockItems(includeArchived),
    queryFn: () => api.stockItems(includeArchived),
    placeholderData: keepPreviousData,
    enabled,
  });
}

/** The movements of an item, newest first; undefined loads nothing (the detail is closed). */
export function useStockMovements(itemId: string | undefined) {
  return useQuery({
    queryKey: keys.stockMovements(itemId ?? ""),
    queryFn: () => api.stockMovements(itemId!),
    enabled: !!itemId,
  });
}

/** The lots of an item with stock left; undefined loads nothing. */
export function useStockLots(itemId: string | undefined) {
  return useQuery({
    queryKey: keys.stockLots(itemId ?? ""),
    queryFn: () => api.stockLots(itemId!),
    enabled: !!itemId,
  });
}

/**
 * The open lots of the keeper of apiary apiaryId for product productId, for
 * a helper with EDITOR; undefined for either loads nothing. gcTime 0 and no
 * snapshot: they never stay on the device or in memory once not shown.
 */
export function useKeeperLots(
  apiaryId: string | undefined,
  productId: string | undefined,
) {
  return useQuery({
    queryKey: keys.keeperLots(apiaryId ?? "", productId ?? ""),
    queryFn: () => api.keeperLots(apiaryId!, productId!),
    enabled: !!apiaryId && !!productId,
    gcTime: 0,
  });
}

/**
 * After every change: the lists, movements and lots. An item from the
 * catalog makes a product, archiving unlinks one: the products too.
 */
function invalidateStock(qc: QueryClient) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: keys.inventory }),
    qc.invalidateQueries({ queryKey: keys.treatmentProducts }),
  ]);
}

export function useCreateStockItem() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: StockItemInput) => api.createStockItem(input),
    onSuccess: () => invalidateStock(qc),
  });
}

export function useUpdateStockItem() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, change }: { id: string; change: StockItemChange }) =>
      api.updateStockItem(id, change),
    onSuccess: () => invalidateStock(qc),
  });
}

/**
 * Brings an archived item back; a catalog item gets its product from the
 * module, another medicine the product chosen, feed the feed type chosen.
 * The lists and products load again also after a 409: another item may
 * hold the product or feed type.
 */
export function useRestoreStockItem() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({
      id,
      treatmentProductId,
      feedTypeId,
    }: {
      id: string;
      treatmentProductId?: string;
      feedTypeId?: string;
    }) =>
      api.updateStockItem(id, {
        archived: false,
        ...(treatmentProductId ? { treatmentProductId } : {}),
        ...(feedTypeId ? { feedTypeId } : {}),
      }),
    onSettled: () => invalidateStock(qc),
  });
}

export function useDeleteStockItem() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.deleteStockItem(id),
    onSuccess: (_, id) => {
      qc.removeQueries({ queryKey: keys.stockMovements(id) });
      qc.removeQueries({ queryKey: keys.stockLots(id) });
      return invalidateStock(qc);
    },
  });
}

export function useCreateStockMovement() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({
      itemId,
      input,
    }: {
      itemId: string;
      input: StockMovementInput;
    }) => api.createStockMovement(itemId, input),
    onSuccess: () => invalidateStock(qc),
  });
}

/**
 * The keeper data for the head of the medicine record. Name and address are
 * personal: gcTime 0 keeps them in memory only while a page shows them,
 * and nothing writes them to the offline store. Offline it does not load.
 */
export function useKeeperProfile({
  enabled = true,
}: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: keys.keeperProfile,
    queryFn: api.keeperProfile,
    gcTime: 0,
    enabled,
  });
}

/** Online only, never through the offline queue. */
export function useSaveKeeperProfile() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: KeeperProfileInput) => api.saveKeeperProfile(input),
    onSuccess: (saved) => {
      qc.setQueryData(keys.keeperProfile, saved);
      return qc.invalidateQueries({ queryKey: keys.keeperProfile });
    },
  });
}

/** The lots of these items, each its own query (keys.stockLots), as the history dialog has them. */
export function useStockLotsOf(itemIds: readonly string[]) {
  return useQueries({
    queries: itemIds.map((id) => ({
      queryKey: keys.stockLots(id),
      queryFn: () => api.stockLots(id),
    })),
  });
}

/** Days a withdrawal period may have at most (maxWithdrawalDays of the module). */
const MAX_WITHDRAWAL_DAYS = 365;

/** The treatments of the last 365 days at every apiary: any withdrawal period still running is among them. */
export function useRecentTreatments(enabled = true) {
  return useQuery({
    queryKey: keys.recentTreatments,
    queryFn: () =>
      api.treatmentsSince(
        new Date(Date.now() - MAX_WITHDRAWAL_DAYS * 24 * 60 * 60_000),
      ),
    enabled,
  });
}

/** The apiaries of the snapshot, null without one; enabled false skips reading. */
export function useStoredApiaries(enabled: boolean) {
  return useQuery({
    queryKey: keys.storedApiaries,
    queryFn: async () =>
      (await offlineApiaries().catch(() => null))?.offline ?? null,
    enabled,
    staleTime: 0,
  });
}

/**
 * The plans and hives on the device of these apiaries, as useLocalPlans
 * and useOfflineHives have them (same keys); undefined while one loads.
 */
export function useDeviceDue(apiaryIds: readonly string[], enabled: boolean) {
  const { entries } = useQueue();
  const queue = entries.map((e) => `${e.id}:${e.state}`).join(",");
  const plans = useQueries({
    queries: apiaryIds.map((id) => ({
      queryKey: keys.localPlansOf(id, queue),
      queryFn: async () => (await localPlans(id).catch(() => null)) ?? null,
      enabled,
      staleTime: 0,
      placeholderData: keepPreviousData,
    })),
  });
  const hives = useQueries({
    queries: apiaryIds.map((id) => ({
      queryKey: keys.offlineHivesOf(id),
      queryFn: async () =>
        (await offlineHives(id).catch(() => null)) ?? { at: "", hives: [] },
      enabled,
      staleTime: 0,
    })),
  });
  if (
    plans.some((q) => q.data === undefined) ||
    hives.some((q) => q.data === undefined)
  )
    return undefined;
  return apiaryIds.map((id, i) => ({
    apiaryId: id,
    plans: plans[i]!.data ?? null,
    hives: hives[i]!.data!.hives,
  }));
}

export function useHarvests(filter: HarvestFilter, enabled = true) {
  return useQuery({
    queryKey: keys.harvestList(filter),
    queryFn: () => api.harvests(filter),
    enabled,
  });
}

/**
 * The hives in an unfinished harvest at apiary: hive ID → harvest ID. A
 * move of such a hive is refused (409), its honey belongs to the apiary.
 */
export function useOpenHarvestHives(apiaryId: string): Map<string, string> {
  const list = useHarvests({ apiaryId });
  const open = (list.data ?? []).filter((h) => h.status !== "COMPLETED");
  const details = useQueries({
    queries: open.map((h) => ({
      queryKey: keys.harvest(h.id),
      queryFn: () => api.harvest(h.id),
    })),
  });
  const out = new Map<string, string>();
  for (const d of details) {
    for (const hh of d.data?.harvestHives ?? [])
      if (hh.hiveId && !out.has(hh.hiveId)) out.set(hh.hiveId, d.data!.id);
  }
  return out;
}

export function useHarvest(id: string | undefined) {
  return useQuery({
    queryKey: keys.harvest(id ?? ""),
    queryFn: () => api.harvest(id!),
    enabled: !!id,
  });
}

export function useHivesWithBoxes(
  apiaryId: string | undefined,
  enabled = true,
) {
  return useQuery({
    queryKey: keys.hivesWithBoxes(apiaryId ?? ""),
    queryFn: () => api.hivesWithBoxes(apiaryId!),
    enabled: enabled && !!apiaryId,
  });
}

/** A harvest changes its list, and finish or reopen the HARVEST actions of its hives. */
function invalidateHarvests(qc: QueryClient) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: keys.harvests }),
    qc.invalidateQueries({ queryKey: keys.actions }),
    qc.invalidateQueries({ queryKey: keys.hives }),
  ]);
}

/** A write whose answer is the harvest: the page shows it at once, the rest loads anew. */
function useHarvestWrite<V>(fn: (v: V) => Promise<Harvest>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (h) => {
      qc.setQueryData(keys.harvest(h.id), h);
      return invalidateHarvests(qc);
    },
  });
}

export function useCreateHarvest() {
  return useHarvestWrite((input: HarvestCreate) => api.createHarvest(input));
}

export function useUpdateHarvest(id: string) {
  return useHarvestWrite((input: HarvestUpdate) =>
    api.updateHarvest(id, input),
  );
}

export function useSetHarvestWeight(id: string) {
  return useHarvestWrite((input: HarvestWeight) =>
    api.setHarvestWeight(id, input),
  );
}

export function useFinalizeHarvest(id: string) {
  return useHarvestWrite(() => api.finalizeHarvest(id));
}

export function useReopenHarvest(id: string) {
  return useHarvestWrite(() => api.reopenHarvest(id));
}

/** The harvest's own query goes first, so its page does not load it again into a 404. */
export function useDeleteHarvest(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.deleteHarvest(id),
    onSuccess: () => {
      qc.removeQueries({ queryKey: keys.harvest(id), exact: true });
      return invalidateHarvests(qc);
    },
  });
}

export function useHoneyLots(includeClosed: boolean, enabled = true) {
  return useQuery({
    queryKey: keys.honeyLots(includeClosed),
    queryFn: () => api.honeyLots(includeClosed),
    enabled,
  });
}

export function useHoneyLot(id: string | undefined) {
  return useQuery({
    queryKey: keys.honeyLot(id ?? ""),
    queryFn: () => api.honeyLot(id!),
    enabled: !!id,
  });
}

export function useLotTrace(id: string | undefined, enabled = true) {
  return useQuery({
    queryKey: keys.lotTrace(id ?? ""),
    queryFn: () => api.lotTrace(id!),
    enabled: enabled && !!id,
  });
}

export function useJarTypes(enabled = true) {
  return useQuery({ queryKey: keys.jarTypes, queryFn: api.jarTypes, enabled });
}

/** The next free lot number for honey type and harvest date; none while either is missing. */
export function useLotNumberSuggestion(
  honeyType: string,
  harvestDate: string | null,
) {
  return useQuery({
    queryKey: ["honey", "lot-number", honeyType, harvestDate ?? ""],
    queryFn: () => api.suggestLotNumber(honeyType, harvestDate!),
    enabled: honeyType.trim() !== "" && harvestDate !== null,
    staleTime: 0,
  });
}

/**
 * A lot, its harvests (in a lot or not) and the stock (fillings book jars
 * and parts) change together; the jar types know whether they are in use.
 */
function invalidateHoney(qc: QueryClient) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: keys.honey }),
    qc.invalidateQueries({ queryKey: keys.harvests }),
    qc.invalidateQueries({ queryKey: keys.inventory }),
  ]);
}

/** A write whose answer is the lot: its page shows it at once, the rest loads anew. */
function useLotWrite<V, R extends HoneyLot = HoneyLot>(
  fn: (v: V) => Promise<R>,
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (l) => {
      qc.setQueryData(keys.honeyLot(l.id), l);
      return invalidateHoney(qc);
    },
  });
}

export function useCreateHoneyLot() {
  return useLotWrite((input: HoneyLotCreate) => api.createHoneyLot(input));
}

export function useUpdateHoneyLot(id: string) {
  return useLotWrite((change: HoneyLotChange) =>
    api.updateHoneyLot(id, change),
  );
}

export function useConfirmWithdrawal(id: string) {
  return useLotWrite((note: string) => api.confirmWithdrawal(id, note));
}

/** Online only, never through lib/save.ts or the offline queue: stock and lots need the server. */
export function useCreateFillings(id: string) {
  return useLotWrite((input: FillingInput) => api.createFillings(id, input));
}

export function useDeleteFilling() {
  return useLotWrite((fillingId: string) => api.deleteFilling(fillingId));
}

/** The lot's own query goes first, so its page does not load it again into a 404. */
export function useDeleteHoneyLot(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.deleteHoneyLot(id),
    onSuccess: () => {
      qc.removeQueries({ queryKey: keys.honeyLot(id), exact: true });
      qc.removeQueries({ queryKey: keys.lotTrace(id), exact: true });
      return invalidateHoney(qc);
    },
  });
}

export function useCreateJarType() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: JarTypeInput) => api.createJarType(input),
    onSuccess: () => invalidateHoney(qc),
  });
}

export function useUpdateJarType() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: JarTypeInput }) =>
      api.updateJarType(id, input),
    onSuccess: () => invalidateHoney(qc),
  });
}

export function useDeleteJarType() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.deleteJarType(id),
    onSuccess: () => invalidateHoney(qc),
  });
}
