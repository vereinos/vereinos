import type {
  Action,
  ActionInput,
  Apiary,
  ApiaryInput,
  ApiaryList,
  ApiaryMember,
  Batch,
  Customer,
  CustomerDeleted,
  CustomerInput,
  DatevSettings,
  DatevSettingsInput,
  Sale,
  SaleList,
  SaleProduct,
  SaleProductInput,
  SalesSummary,
  SaleTrace,
  BatchCurrent,
  BoxInput,
  Directory,
  FrameSize,
  Harvest,
  HarvestFilter,
  HarvestListItem,
  HarvestUpdate,
  HarvestWeight,
  FillingInput,
  FillingResult,
  Hive,
  HoneyLot,
  HoneyLotChange,
  HoneyLotCreate,
  JarType,
  JarTypeInput,
  LotNumberSuggestion,
  LotTrace,
  HiveInput,
  HiveSettings,
  Inspection,
  KeeperProfile,
  KeeperProfileInput,
  Me,
  PlaceList,
  QuickCheck,
  Round,
  SplitInput,
  SplitResult,
  StockItem,
  StockItemChange,
  StockItemInput,
  StockLot,
  KeeperLots,
  StockMovement,
  StockMovementInput,
  TreatmentProduct,
  TreatmentProductInput,
  UserFeedType,
  UserFeedTypeInput,
  VeterinaryMedicineCatalog,
  HiveMove,
  HiveMoveInput,
  YearReport,
  YearReportQuery,
} from '@/types';
import { endOfLocalDay } from './schedule';
import { signIn } from './session';

/**
 * A failed call: the HTTP status, 0 without an answer (no network), and the
 * JSON body if there was one. The server's text is never shown; the UI
 * picks its own message by status and fixed fields of the body (such as
 * the reasons of a split that cannot be undone).
 */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly body?: unknown,
  ) {
    super(`HTTP ${status}`);
  }
}

/** The JSON body of a failed answer, undefined without one. */
async function errorBody(resp: Response): Promise<unknown> {
  if (!(resp.headers.get('Content-Type') ?? '').includes('json')) return undefined;
  try {
    return await resp.json();
  } catch {
    return undefined;
  }
}

/**
 * The one fetch of the UI; lib/save.ts sends its commands through it. A 401
 * starts the sign-in, unless signIn is false (the offline sync stops then
 * and leaves the sign-in to the page). headers come on top of the usual ones.
 */
export async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  options: { signIn?: boolean; headers?: Record<string, string> } = {},
): Promise<T> {
  return (await requestWithHeaders<T>(method, path, body, options)).data;
}

/** request with the headers of the answer, for the few that carry more than the body (X-Imkerei-Truncated). */
export async function requestWithHeaders<T>(
  method: string,
  path: string,
  body?: unknown,
  options: { signIn?: boolean; headers?: Record<string, string> } = {},
): Promise<{ data: T; headers: Headers }> {
  let resp: Response;
  try {
    resp = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: { ...(body === undefined ? { Accept: 'application/json' } : { 'Content-Type': 'application/json' }), ...options.headers },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0);
  }
  if (resp.status === 401) {
    if (options.signIn !== false) signIn();
    throw new ApiError(401);
  }
  if (!resp.ok) throw new ApiError(resp.status, await errorBody(resp));
  if (resp.status === 204 || !(resp.headers.get('Content-Type') ?? '').includes('json')) {
    return { data: undefined as T, headers: resp.headers };
  }
  return { data: (await resp.json()) as T, headers: resp.headers };
}

/** A file the module sends for download, with the headers of the answer. */
export interface ServerFile {
  blob: Blob;
  /** The name from Content-Disposition, fallback when there is none. */
  fileName: string;
  headers: Headers;
}

/**
 * GET of a file for download (not JSON): errors as with request, so the
 * page can say what went wrong instead of the browser showing the raw answer.
 */
export async function requestFile(path: string, fallback: string): Promise<ServerFile> {
  let resp: Response;
  try {
    resp = await fetch(path, { method: 'GET', credentials: 'same-origin' });
  } catch {
    throw new ApiError(0);
  }
  if (resp.status === 401) {
    signIn();
    throw new ApiError(401);
  }
  if (!resp.ok) throw new ApiError(resp.status, await errorBody(resp));
  const name = /filename="([^"]+)"/.exec(resp.headers.get('Content-Disposition') ?? '')?.[1];
  return { blob: await resp.blob(), fileName: name ?? fallback, headers: resp.headers };
}

/** Hands blob to the browser as a download named fileName. */
export function saveFile(blob: Blob, fileName: string): void {
  const url = URL.createObjectURL(blob);
  try {
    const a = document.createElement('a');
    a.href = url;
    a.download = fileName;
    a.hidden = true;
    document.body.append(a);
    a.click();
    a.remove();
  } finally {
    // Revoked after the click has started the download.
    setTimeout(() => URL.revokeObjectURL(url), 0);
  }
}

const id = encodeURIComponent;

/** Names the account the offline store was bound to; the module answers 412 to another one. */
export const ACCOUNT_HEADER = 'X-Imkerei-Account';

/**
 * For the reads that become snapshots: with the account the tab bound, the
 * module answers 412 when the session is of another person by now, so
 * their data never lands in the store of the previous one.
 */
const as = (account?: string) => (account === undefined ? {} : { headers: { [ACCOUNT_HEADER]: account } });

export const api = {
  me: () => request<Me>('GET', '/api/me'),
  /** Ends the session of the module (not the core's); answers a page, not JSON. */
  logout: () => request<void>('POST', '/logout', undefined, { signIn: false }),
  apiaries: (account?: string) => request<ApiaryList>('GET', '/api/apiaries', undefined, as(account)),
  apiary: (apiaryId: string) => request<Apiary>('GET', `/api/apiaries/${id(apiaryId)}`),
  createApiary: (input: ApiaryInput) => request<Apiary>('POST', '/api/apiaries', input),
  updateApiary: (apiaryId: string, input: ApiaryInput) =>
    request<Apiary>('PATCH', `/api/apiaries/${id(apiaryId)}`, input),
  deleteApiary: (apiaryId: string) => request<void>('DELETE', `/api/apiaries/${id(apiaryId)}`),

  /** The valid shares of the apiary (read right; the owner sees them all). */
  members: (apiaryId: string) => request<ApiaryMember[]>('GET', `/api/apiaries/${id(apiaryId)}/members`),
  /** Owners only; 409 when the person has a share already, 503 without a fresh directory. */
  addMember: (apiaryId: string, input: { userId: string; role: ApiaryMember['role'] }) =>
    request<ApiaryMember>('POST', `/api/apiaries/${id(apiaryId)}/members`, input),
  updateMember: (apiaryId: string, memberId: string, role: ApiaryMember['role']) =>
    request<ApiaryMember>('PATCH', `/api/apiaries/${id(apiaryId)}/members/${id(memberId)}`, { role }),
  removeMember: (apiaryId: string, memberId: string) =>
    request<void>('DELETE', `/api/apiaries/${id(apiaryId)}/members/${id(memberId)}`),
  /** A helper leaves an apiary of someone else; the read right is enough. */
  leaveApiary: (apiaryId: string) => request<void>('DELETE', `/api/apiaries/${id(apiaryId)}/members/me`),
  /** Whom the owner may choose as a helper: own helpers, then other members, by name, without the caller; 503 without a fresh directory. */
  directory: () => request<Directory>('GET', '/api/directory'),

  /** All hives of the apiary, archived, dead and sold ones too; the page splits them. */
  hives: (apiaryId: string) => request<Hive[]>('GET', `/api/hives?apiaryId=${id(apiaryId)}&includeInactive=true`),
  /** Only the active hives of the apiary, for the snapshot of the batch inspection without network. */
  activeHives: (apiaryId: string, account?: string) => request<Hive[]>('GET', `/api/hives?apiaryId=${id(apiaryId)}`, undefined, as(account)),
  /** All hives of every apiary the person may read, archived ones too (the server filters only ACTIVE otherwise). */
  allHives: () => request<Hive[]>('GET', '/api/hives?includeInactive=true'),
  /** All hives of every apiary the person may read that are not archived (dead and sold ones too). */
  currentHives: () => request<Hive[]>('GET', '/api/hives?includeInactive=true&includeArchived=false'),
  hive: (hiveId: string) => request<Hive>('GET', `/api/hives/${id(hiveId)}`),
  createHive: (input: HiveInput) => request<{ id: string }>('POST', '/api/hives', input),
  updateHive: (hiveId: string, input: HiveInput) => request<Hive>('PATCH', `/api/hives/${id(hiveId)}`, input),
  /** settings replace all settings of the hive, so they go whole. */
  updateHiveSettings: (hiveId: string, settings: HiveSettings) =>
    request<Hive>('PATCH', `/api/hives/${id(hiveId)}`, { settings }),
  /** DELETE keeps the hive as ARCHIVED. */
  archiveHive: (hiveId: string) => request<Hive>('DELETE', `/api/hives/${id(hiveId)}`),
  /** The server does not know the status before archiving: back to ACTIVE. */
  restoreHive: (hiveId: string) => request<Hive>('PATCH', `/api/hives/${id(hiveId)}`, { status: 'ACTIVE' }),
  /** Owners only; with boxes, inspections, actions and quick checks. Treatments stay held for the medicine record. */
  deleteHivePermanently: (hiveId: string) => request<void>('DELETE', `/api/hives/${id(hiveId)}/permanent`),

  inspections: (hiveId: string) => request<Inspection[]>('GET', `/api/inspections?hiveId=${id(hiveId)}`),
  inspection: (inspectionId: string, account?: string) =>
    request<Inspection>('GET', `/api/inspections/${id(inspectionId)}`, undefined, as(account)),
  /** The completed inspections of an apiary since since, newest first, for the snapshot insp:<apiaryId>. */
  completedOfApiary: (apiaryId: string, since: Date, account?: string) =>
    request<Inspection[]>(
      'GET',
      `/api/inspections?apiaryId=${id(apiaryId)}&status=COMPLETED&startDate=${id(since.toISOString())}`,
      undefined,
      as(account),
    ),
  // Creating, changing and deleting inspections goes through lib/save.ts.

  /**
   * What is due at an apiary up to the end of the local day: OVERDUE, and
   * SCHEDULED up to endDate (yesterday's too, which the server marks only
   * after midnight UTC). Oldest first; the page splits by the local day.
   */
  dueOfApiary: async (apiaryId: string, now: Date = new Date()) => {
    const [overdue, scheduled] = await Promise.all([
      request<Inspection[]>('GET', `/api/inspections/status/overdue?apiaryId=${id(apiaryId)}`),
      request<Inspection[]>(
        'GET',
        `/api/inspections?apiaryId=${id(apiaryId)}&status=SCHEDULED&endDate=${id(endOfLocalDay(now))}`,
      ),
    ]);
    const seen = new Set<string>();
    return [...overdue, ...scheduled]
      .filter((i) => !seen.has(i.id) && !!seen.add(i.id))
      .sort((a, b) => a.date.localeCompare(b.date));
  },

  /**
   * Every planned inspection of an apiary, for the snapshot plan:<apiaryId>:
   * OVERDUE and SCHEDULED of any day, each once, oldest first.
   */
  openOfApiary: async (apiaryId: string, account?: string) => {
    const [overdue, scheduled] = await Promise.all([
      request<Inspection[]>('GET', `/api/inspections/status/overdue?apiaryId=${id(apiaryId)}`, undefined, as(account)),
      request<Inspection[]>('GET', `/api/inspections?apiaryId=${id(apiaryId)}&status=SCHEDULED`, undefined, as(account)),
    ]);
    const seen = new Set<string>();
    return [...overdue, ...scheduled]
      .filter((i) => !seen.has(i.id) && !!seen.add(i.id))
      .sort((a, b) => a.date.localeCompare(b.date));
  },

  /** The active hives of an apiary for the round, with what was seen last and what is open today (UTC day). */
  round: (apiaryId: string, account?: string) => request<Round>('GET', `/api/today/round/${id(apiaryId)}`, undefined, as(account)),
  /** Batch inspections of an apiary, newest first; every step but deleting goes through lib/save.ts. */
  batches: (apiaryId: string, account?: string) =>
    request<Batch[]>('GET', `/api/batch-inspections?apiaryId=${id(apiaryId)}`, undefined, as(account)),
  batch: (batchId: string, account?: string) => request<Batch>('GET', `/api/batch-inspections/${id(batchId)}`, undefined, as(account)),
  deleteBatch: (batchId: string) => request<void>('DELETE', `/api/batch-inspections/${id(batchId)}`),
  currentBatchHive: (batchId: string) => request<BatchCurrent>('GET', `/api/batch-inspections/${id(batchId)}/current`),

  /** The quick checks of a hive, newest first. Creating them goes through lib/save.ts. */
  quickChecks: (hiveId: string) => request<QuickCheck[]>('GET', `/api/quick-checks?hiveId=${id(hiveId)}`),
  deleteQuickCheck: (quickCheckId: string) => request<void>('DELETE', `/api/quick-checks/${id(quickCheckId)}`),

  frameSizes: () => request<FrameSize[]>('GET', '/api/frame-sizes'),
  /** The place index of the module (no service of others); q is 2 to 64 characters. */
  places: (q: string) => request<PlaceList>('GET', `/api/places?q=${id(q)}`),
  /** Replaces all boxes; the answer is the hive. */
  replaceBoxes: (hiveId: string, boxes: BoxInput[]) => request<Hive>('PUT', `/api/hives/${id(hiveId)}/boxes`, { boxes }),

  actions: (hiveId: string) => request<Action[]>('GET', `/api/actions?hiveId=${id(hiveId)}`),
  /** The treatments at every apiary the person reaches since since, newest first; each with withdrawalUntil when it has a withdrawal period. */
  treatmentsSince: (since: Date) =>
    request<Action[]>('GET', `/api/actions?apiaryId=all&type=TREATMENT&startDate=${id(since.toISOString())}`),
  updateAction: (actionId: string, input: ActionInput & { date?: string }) =>
    request<Action>('PUT', `/api/actions/${id(actionId)}`, input),
  deleteAction: (actionId: string) => request<void>('DELETE', `/api/actions/${id(actionId)}`),
  /** A SPLIT changes only date and notes, on both halves; details never go (updateSplitActionPair). */
  updateSplitAction: (actionId: string, input: { date: string; notes: string }) =>
    request<unknown>('PUT', `/api/actions/${id(actionId)}`, { type: 'SPLIT', date: input.date, notes: input.notes }),

  /** A split (Ableger): frames of brood boxes go into a new hive. */
  splitHive: (hiveId: string, input: SplitInput) => request<SplitResult>('POST', `/api/hives/${id(hiveId)}/split`, input),
  /** Undo at the mother; force also deletes a daughter with records of its own (owners only). */
  undoSplit: (motherId: string, splitId: string, force = false) =>
    request<unknown>('DELETE', `/api/hives/${id(motherId)}/splits/${id(splitId)}${force ? '?force=true' : ''}`),

  /** Hives moved together to another apiary of their keeper. */
  moveHives: (input: HiveMoveInput) => request<HiveMove[]>('POST', '/api/hives/moves', input),
  /** The moves of a hive, newest first. */
  hiveMoves: (hiveId: string) => request<HiveMove[]>('GET', `/api/hives/${id(hiveId)}/moves`),
  /** Only the latest move of a hive goes; the answer is the hive back at its apiary before. */
  undoMove: (hiveId: string, moveId: string) => request<Hive>('DELETE', `/api/hives/${id(hiveId)}/moves/${id(moveId)}`),
  /** The year report of the own apiaries. */
  yearReport: (q: YearReportQuery) => request<YearReport>('GET', `/api/reports/year?${yearReportParams(q)}`),

  /** At an apiary of someone else: the feed types of its keeper (from EDITOR on, else []). */
  feedTypes: (apiaryId: string, account?: string) =>
    request<UserFeedType[]>('GET', `/api/users/feed-types?apiaryId=${id(apiaryId)}`, undefined, as(account)),
  /** The own feed types by label, archived ones too (no apiaryId). */
  ownFeedTypes: () => request<UserFeedType[]>('GET', '/api/users/feed-types'),
  /** POST never sends archived: the server refuses it there. */
  createFeedType: (input: UserFeedTypeInput) => request<UserFeedType>('POST', '/api/users/feed-types', input),
  updateFeedType: (feedTypeId: string, input: UserFeedTypeInput | { archived: boolean }) =>
    request<UserFeedType>('PUT', `/api/users/feed-types/${id(feedTypeId)}`, input),
  /** Feedings keep name, density and sugar; only the link goes. */
  deleteFeedType: (feedTypeId: string) => request<void>('DELETE', `/api/users/feed-types/${id(feedTypeId)}`),

  /** Built-in and own products; at someone else's apiary from EDITOR on those of its keeper too. */
  treatmentProducts: (apiaryId: string, account?: string) =>
    request<TreatmentProduct[]>('GET', `/api/treatment-products?apiaryId=${id(apiaryId)}`, undefined, as(account)),
  /** Built-in and own products only (no apiaryId). */
  ownTreatmentProducts: () => request<TreatmentProduct[]>('GET', '/api/treatment-products'),
  createTreatmentProduct: (input: TreatmentProductInput) =>
    request<TreatmentProduct>('POST', '/api/treatment-products', input),
  updateTreatmentProduct: (productId: string, input: TreatmentProductInput) =>
    request<TreatmentProduct>('PUT', `/api/treatment-products/${id(productId)}`, input),
  /** Treatments keep name and withdrawal period; only the link goes. */
  deleteTreatmentProduct: (productId: string) => request<void>('DELETE', `/api/treatment-products/${id(productId)}`),

  /** The catalog of approved varroa treatments, fixed in the module. */
  veterinaryMedicines: () => request<VeterinaryMedicineCatalog>('GET', '/api/veterinary-medicines'),
  /** The own stock only; archived items too with includeArchived. */
  stockItems: (includeArchived: boolean) =>
    request<StockItem[]>('GET', `/api/inventory/items${includeArchived ? '?includeArchived=true' : ''}`),
  createStockItem: (input: StockItemInput) => request<StockItem>('POST', '/api/inventory/items', input),
  /** archived:true unlinks product and feed type; archived:false brings the item back. */
  updateStockItem: (itemId: string, change: StockItemChange) =>
    request<StockItem>('PATCH', `/api/inventory/items/${id(itemId)}`, change),
  /** Only without movements, else 409. */
  deleteStockItem: (itemId: string) => request<void>('DELETE', `/api/inventory/items/${id(itemId)}`),
  /** Newest first. */
  stockMovements: (itemId: string) => request<StockMovement[]>('GET', `/api/inventory/items/${id(itemId)}/movements`),
  createStockMovement: (itemId: string, input: StockMovementInput) =>
    request<StockMovement>('POST', `/api/inventory/items/${id(itemId)}/movements`, input),
  /** Lots with stock left, the one to expire first first. */
  stockLots: (itemId: string) => request<StockLot[]>('GET', `/api/inventory/items/${id(itemId)}/lots`),
  /** The open lots of the keeper of the apiary for a product: for the keeper and helpers with EDITOR. */
  keeperLots: (apiaryId: string, productId: string) =>
    request<KeeperLots>('GET', `/api/apiaries/${id(apiaryId)}/treatment-lots?productId=${id(productId)}`),
  /** Always the session's own keeper data; there is no parameter for another person. */
  keeperProfile: () => request<KeeperProfile>('GET', '/api/users/keeper-profile'),
  saveKeeperProfile: (input: KeeperProfileInput) => request<KeeperProfile>('PUT', '/api/users/keeper-profile', input),

  /** The active hives of an apiary with their boxes, for the honey boxes of a new harvest. */
  hivesWithBoxes: (apiaryId: string) => request<Hive[]>('GET', `/api/hives?apiaryId=${id(apiaryId)}&includeBoxes=true`),
  /**
   * Harvests, newest first; the apiary goes as x-apiary-id (without one all
   * apiaries the person reaches). Only with network: nothing of a harvest
   * goes on the device.
   */
  harvests: (filter: HarvestFilter = {}) => {
    const q = new URLSearchParams();
    if (filter.startDate) q.set('startDate', filter.startDate);
    if (filter.endDate) q.set('endDate', filter.endDate);
    const query = q.toString();
    return request<HarvestListItem[]>(
      'GET',
      `/api/harvests${query ? `?${query}` : ''}`,
      undefined,
      filter.apiaryId ? { headers: { 'x-apiary-id': filter.apiaryId } } : {},
    );
  },
  harvest: (harvestId: string) => request<Harvest>('GET', `/api/harvests/${id(harvestId)}`),
  /** No client id: a repeat would make a second harvest, so this never goes through the offline queue. */
  updateHarvest: (harvestId: string, input: HarvestUpdate) => request<Harvest>('PUT', `/api/harvests/${id(harvestId)}`, input),
  /** Shares the weight among the hives by frames; the harvest is IN_PROGRESS then. */
  setHarvestWeight: (harvestId: string, input: HarvestWeight) =>
    request<Harvest>('PUT', `/api/harvests/${id(harvestId)}/weight`, input),
  /** COMPLETED, with a HARVEST action per hive with honey; withdrawal conflicts do not stop it. */
  finalizeHarvest: (harvestId: string) => request<Harvest>('POST', `/api/harvests/${id(harvestId)}/finalize`),
  /** IN_PROGRESS again; the HARVEST actions of the finish go. */
  reopenHarvest: (harvestId: string) => request<Harvest>('POST', `/api/harvests/${id(harvestId)}/reopen`),
  /** Not for a completed harvest (409). */
  deleteHarvest: (harvestId: string) => request<void>('DELETE', `/api/harvests/${id(harvestId)}`),

  /** The own lots, open ones only unless includeClosed. Only with network, like everything of honey. */
  honeyLots: (includeClosed: boolean) => request<HoneyLot[]>('GET', `/api/honey/lots${includeClosed ? '?includeClosed=true' : ''}`),
  honeyLot: (lotId: string) => request<HoneyLot>('GET', `/api/honey/lots/${id(lotId)}`),
  /** No client id: never through the offline queue. */
  createHoneyLot: (input: HoneyLotCreate) => request<HoneyLot>('POST', '/api/honey/lots', input),
  updateHoneyLot: (lotId: string, change: HoneyLotChange) => request<HoneyLot>('PATCH', `/api/honey/lots/${id(lotId)}`, change),
  /** 409 once jars were filled from it. */
  deleteHoneyLot: (lotId: string) => request<void>('DELETE', `/api/honey/lots/${id(lotId)}`),
  confirmWithdrawal: (lotId: string, note: string) => request<HoneyLot>('POST', `/api/honey/lots/${id(lotId)}/withdrawal-ack`, { note }),
  lotTrace: (lotId: string) => request<LotTrace>('GET', `/api/honey/lots/${id(lotId)}/trace`),
  suggestLotNumber: (honeyType: string, harvestDate: string) =>
    request<LotNumberSuggestion>(
      'GET',
      `/api/honey/lot-number?${new URLSearchParams({ honeyType, harvestDate }).toString()}`,
    ),
  /** Online only: filled items in, parts out, in one go; never through lib/save.ts or the offline queue. */
  createFillings: (lotId: string, input: FillingInput) => request<FillingResult>('POST', `/api/honey/lots/${id(lotId)}/fillings`, input),
  /** The answer is the lot. */
  deleteFilling: (fillingId: string) => request<HoneyLot>('DELETE', `/api/honey/fillings/${id(fillingId)}`),
  jarTypes: () => request<JarType[]>('GET', '/api/honey/jar-types'),
  createJarType: (input: JarTypeInput) => request<JarType>('POST', '/api/honey/jar-types', input),
  updateJarType: (jarTypeId: string, input: JarTypeInput) => request<JarType>('PATCH', `/api/honey/jar-types/${id(jarTypeId)}`, input),
  /** 409 once honey was filled into the container. */
  deleteJarType: (jarTypeId: string) => request<void>('DELETE', `/api/honey/jar-types/${id(jarTypeId)}`),

  // Sales, online only but the quick sale (lib/save.ts saleCreateCommand).
  saleProducts: (account?: string) => request<SaleProduct[]>('GET', '/api/sales/products', undefined, as(account)),
  setSalePrice: (itemId: string, input: SaleProductInput) => request<SaleProduct>('PUT', `/api/sales/products/${id(itemId)}`, input),
  salesSettings: () => request<{ commercial: boolean }>('GET', '/api/sales/settings'),
  putSalesSettings: (commercial: boolean) => request<{ commercial: boolean }>('PUT', '/api/sales/settings', { commercial }),
  datevSettings: () => request<DatevSettings>('GET', '/api/sales/datev/settings'),
  putDatevSettings: (input: DatevSettingsInput) => request<DatevSettings>('PUT', '/api/sales/datev/settings', input),
  /** The sales of the period (query of lib/sales.ts periodQuery), newest first, at most 1000. */
  sales: async (query: string): Promise<SaleList> => {
    const { data, headers } = await requestWithHeaders<Sale[]>('GET', `/api/sales?${query}`);
    return { sales: data, truncated: headers.get('X-Imkerei-Truncated') === '1' };
  },
  sale: (saleId: string) => request<Sale>('GET', `/api/sales/${id(saleId)}`),
  reverseSale: (saleId: string) => request<Sale>('POST', `/api/sales/${id(saleId)}/reverse`),
  salesSummary: (year: number) => request<SalesSummary>('GET', `/api/sales/summary?year=${year}`),
  saleTrace: (lotNumber: string) => request<SaleTrace>('GET', `/api/sales/trace?lot=${id(lotNumber)}`),
  customers: () => request<Customer[]>('GET', '/api/customers'),
  customer: (customerId: string) => request<Customer>('GET', `/api/customers/${id(customerId)}`),
  createCustomer: (input: CustomerInput) => request<Customer>('POST', '/api/customers', input),
  updateCustomer: (customerId: string, input: CustomerInput) => request<Customer>('PATCH', `/api/customers/${id(customerId)}`, input),
  deleteCustomer: (customerId: string) => request<CustomerDeleted>('DELETE', `/api/customers/${id(customerId)}`),
};

/** The query of the year report, for the JSON and the links to print and CSV. */
export function yearReportParams(q: YearReportQuery): string {
  const p = new URLSearchParams({ basis: q.basis, year: String(q.year) });
  if (q.cutoff) p.set('cutoff', q.cutoff);
  return p.toString();
}
