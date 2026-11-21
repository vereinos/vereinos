import { vi } from 'vitest';
import type { Attachment } from '@/api/attachments';
import { ACCOUNT_HEADER } from '@/lib/api';
import { queenColor } from '@/lib/queens';
import { taskRoute } from './tasks-server';
import { daysBetween, varroaValue } from '@/lib/varroa';
import type { VarroaCount, VarroaCountInput, VarroaMonth, VarroaStatus, VarroaThresholds } from '@/types/varroa';
import {
  type Action,
  type ActionDetails,
  type ActionInput,
  type Apiary,
  type ApiaryMember,
  type ApiaryRole,
  type Box,
  type Batch,
  type BatchCurrent,
  type BatchHive,
  type BoxInput,
  type DirectoryEntry,
  type HelperEntry,
  type FrameSize,
  type Harvest,
  type HarvestHive,
  type HarvestListItem,
  type Hive,
  type HiveMove,
  type YearReport,
  type HoneyFilling,
  type HoneyLot,
  CONTAINER_KINDS,
  type ContainerKind,
  type JarType,
  type LotTrace,
  type StockWarning,
  type Task,
  type HiveStatus,
  type Inspection,
  type KeeperProfile,
  type Me,
  type Observations,
  type Place,
  type QueenDetail,
  type QueenEvent,
  type QueenInput,
  type QuickCheck,
  RIGHT_HELP,
  RIGHT_PRINT,
  RIGHT_READ,
  RIGHT_WRITE,
  type Round,
  type Score,
  type SplitConflictReason,
  CREATABLE_CATEGORIES,
  type StockItem,
  type StockLot,
  type KeeperLots,
  type StockMovement,
  type TreatmentProduct,
  type UserFeedType,
  type VeterinaryMedicineCatalog,
  type WaterRating,
  type WithdrawalConflict,
} from '@/types';

/** A UUID v4 as lib/save.ts makes them. */
export const UUID_V4 = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

/** The X-Imkerei-Account of a call, undefined without one. */
export function accountHeader(init?: RequestInit): string | undefined {
  return new Headers(init?.headers).get(ACCOUNT_HEADER) ?? undefined;
}

export const ME: Me = {
  name: 'Anna Imkerin',
  rights: [RIGHT_READ, RIGHT_WRITE],
  coreUrl: 'https://verein.example',
  account: 'kV2pQm7xR1sT9uW3yZ5aBc',
};

export function json(body: unknown, status = 200): Response {
  return new Response(status === 204 ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

export const EMPTY_OBSERVATIONS: Observations = {
  strength: null,
  uncappedBrood: null,
  cappedBrood: null,
  honeyStores: null,
  pollenStores: null,
  queenCells: null,
  swarmCells: null,
  supersedureCells: null,
  queenSeen: null,
  totalFrames: null,
  eggsFrames: null,
  uncappedBroodFrames: null,
  cappedBroodFrames: null,
  droneBroodFrames: null,
  pollenFrames: null,
  nectarFrames: null,
  honeyFrames: null,
  emptyFrames: null,
  broodPattern: null,
};

export const NO_SCORE: Score = {
  overallScore: null,
  populationScore: null,
  storesScore: null,
  queenScore: null,
  warnings: [],
  confidence: 0,
};

export function apiary(over: Partial<Apiary> = {}): Apiary {
  return {
    id: 'a1',
    name: 'Garten am Bach',
    location: 'Chemnitz',
    latitude: 50.8333,
    longitude: 12.9167,
    settings: { inspectionType: 'data_driven' },
    hiveCount: 0,
    role: 'OWNER',
    isShared: false,
    ...over,
  };
}

/** As hiveJSON (omitempty): a null place is left out of the answers. */
function omitNullPlace(h: Hive) {
  const raw = h as unknown as Record<string, unknown>;
  for (const k of ['positionRow', 'positionCol']) if (raw[k] === null) delete raw[k];
}

export function hive(over: Partial<Hive> = {}): Hive {
  return {
    id: 'h1',
    name: 'Volk 1',
    apiaryId: 'a1',
    status: 'ACTIVE',
    inspectionType: 'data_driven',
    boxes: [],
    hiveScore: NO_SCORE,
    lastInspectionWarnings: [],
    ...over,
  };
}

export function inspection(over: Partial<Inspection> = {}): Inspection {
  return {
    id: 'i1',
    hiveId: 'h1',
    date: '2026-10-25T12:00:00.000Z',
    isAllDay: false,
    notes: null,
    observations: EMPTY_OBSERVATIONS,
    status: 'COMPLETED',
    score: NO_SCORE,
    actions: [],
    createdByUserName: 'Anna Imkerin',
    updatedAt: '2026-10-25T12:00:00.000Z',
    ...over,
  };
}

function frameSize(n: string, name: string): FrameSize {
  return { id: `f5a1e000-0000-4000-8000-0000000000${n}`, name, width: 370, height: 223, depth: 35, isBuiltIn: true, status: 'APPROVED' };
}

/** A few of the 31 built-in frame sizes of the module, with its ids. */
export const FRAME_SIZES: FrameSize[] = [
  frameSize('11', 'Deutsch Normalmaß'),
  frameSize('13', 'Deutsch Normalmaß flach'),
  frameSize('15', 'Zander'),
  frameSize('17', 'Zander flach'),
  frameSize('01', 'Langstroth Deep'),
];

export function box(over: Partial<Box> = {}): Box {
  return {
    id: 'b1',
    position: 0,
    frameCount: 10,
    maxFrameCount: 10,
    hasExcluder: false,
    addedAt: '2026-04-15T00:00:00.000Z',
    type: 'BROOD',
    winterized: false,
    ...over,
  };
}

export function action(over: Partial<Action> & Pick<Action, 'type'>): Action {
  return {
    id: 'x1',
    hiveId: 'h1',
    inspectionId: null,
    date: '2026-10-25T12:00:00.000Z',
    details: { type: over.type },
    createdByUserName: 'Bernd Helfer',
    ...over,
  };
}

export function harvest(over: Partial<Harvest> = {}): Harvest {
  return {
    id: 'hv1',
    apiaryId: 'a1',
    date: '2026-07-15T10:00:00.000Z',
    status: 'DRAFT',
    totalWeightUnit: 'kg',
    honeyType: null,
    waterContent: null,
    waterContentRating: null,
    honeyLotId: null,
    honeyLotNumber: null,
    inLot: false,
    harvestHives: [{ id: 'hh1', hiveId: 'h1', hiveName: 'Volk 1', framesTaken: 8, honeyAmountUnit: 'kg' }],
    withdrawalConflicts: [],
    createdAt: '2026-07-15T10:00:00.000Z',
    updatedAt: '2026-07-15T10:00:00.000Z',
    ...over,
  };
}

/** rateWaterContent of the module, for the fake answers only. */
function rateWater(w: number | null, honeyType: string | null): WaterRating | null {
  if (w === null) return null;
  const heather = /heide|heather/i.test(honeyType ?? '');
  if (w > (heather ? 23 : 20)) return 'aboveLimit';
  if (w > (heather ? 21.4 : 18)) return 'aboveQualityMark';
  return 'ok';
}

export function feedType(over: Partial<UserFeedType> = {}): UserFeedType {
  return {
    id: '11111111-2222-4333-8444-555555555555',
    label: 'Mein Sirup',
    form: 'INVERT_SYRUP',
    density: 1.3,
    sugarContent: 70,
    archived: false,
    ...over,
  };
}

/** The subject of ME, as userId of own treatment products. */
export const ME_SUB = 'sub-anna';

export function treatmentProduct(over: Partial<TreatmentProduct> = {}): TreatmentProduct {
  return {
    id: '33333333-2222-4333-8444-555555555555',
    userId: ME_SUB,
    name: 'Oxalsäure 3,5 %',
    physicalForm: 'LIQUID',
    applicationMethod: 'TRICKLE',
    defaultUnit: 'ml',
    density: null,
    withdrawalPeriodDays: 0,
    isBuiltIn: false,
    ingredients: [],
    createdAt: '2026-10-01T10:00:00.000Z',
    updatedAt: '2026-10-01T10:00:00.000Z',
    ...over,
  };
}

const builtinProduct = (id: string, name: string, over: Partial<TreatmentProduct>) =>
  treatmentProduct({ id, name, userId: null, isBuiltIn: true, createdAt: '2026-07-22T09:40:20.000Z', updatedAt: '2026-07-22T09:40:20.000Z', ...over });

/** Some of the 12 built-in products of the module, with their IDs and values. */
export const BUILTIN_PRODUCTS: TreatmentProduct[] = [
  builtinProduct('17e18600-883a-47d4-9ffa-8d332a17b552', 'VarroMed', { physicalForm: 'LIQUID', applicationMethod: 'TRICKLE', defaultUnit: 'ml', withdrawalPeriodDays: 0 }),
  builtinProduct('f48ea8f8-80e1-4cf4-ac7b-ce075470d073', 'Oxalic Acid', { physicalForm: 'POWDER', applicationMethod: 'SUBLIMATE', defaultUnit: 'g', withdrawalPeriodDays: 0 }),
  builtinProduct('586904d9-da9e-475b-acfe-120d66ad0946', 'Apivar', { physicalForm: 'STRIP', applicationMethod: 'INSERT', defaultUnit: 'pcs', withdrawalPeriodDays: null }),
  builtinProduct('0b521af0-c637-44f0-be5d-f6842bf46f75', 'CheckMite+', { physicalForm: 'STRIP', applicationMethod: 'INSERT', defaultUnit: 'pcs', withdrawalPeriodDays: 42 }),
];

/** A part of the catalog of the module (store/catalog.go), with its source. */
export const VETERINARY_MEDICINES: VeterinaryMedicineCatalog = {
  source: {
    country: 'DE',
    title: 'Zugelassene Varroazide für Bienen in Deutschland',
    publisher: 'Universität Leipzig, Veterinärmedizinische Fakultät / VETIDATA',
    asOf: '2023-10-05',
  },
  medicines: [
    { id: 'formivar-60', name: 'Formivar 60 % ad us. vet.', activeIngredient: 'Ameisensäure', unit: 'ml', physicalForm: 'LIQUID', applicationMethod: 'EVAPORATE', dispensing: 'OTC', marketingHolder: 'Andermatt BioVet', marketableUntil: '2027-01-29' },
    { id: 'varroxal', name: 'Varroxal 0,71 g/g', activeIngredient: 'Oxalsäure', unit: 'g', physicalForm: 'POWDER', applicationMethod: 'SUBLIMATE', dispensing: 'OTC', marketingHolder: 'Andermatt BioVet' },
    { id: 'apivar', name: 'Apivar 500 mg', activeIngredient: 'Amitraz', unit: 'pcs', physicalForm: 'STRIP', applicationMethod: 'INSERT', dispensing: 'PRESCRIPTION', marketingHolder: 'Véto-pharma' },
  ],
};

export function stockItem(over: Partial<StockItem> = {}): StockItem {
  return {
    id: '44444444-2222-4333-8444-555555555555',
    name: 'Oxalsäure 3,5 %',
    category: 'TREATMENT',
    unit: 'ml',
    feedTypeId: null,
    treatmentProductId: '33333333-2222-4333-8444-555555555555',
    catalogId: null,
    withdrawalPeriodDays: 0,
    minQuantity: null,
    notes: null,
    archived: false,
    honeyType: null,
    jarTypeId: null,
    salePriceGross: null,
    vatRate: null,
    quantity: 0,
    lastMovementAt: null,
    createdAt: '2026-10-01T10:00:00.000Z',
    ...over,
  };
}

export function stockMovement(over: Partial<StockMovement> & Pick<StockMovement, 'itemId' | 'type' | 'quantity'>): StockMovement {
  return {
    id: 'm1',
    date: '2026-10-20T10:00:00.000Z',
    supplier: null,
    lotNumber: null,
    expiryDate: null,
    totalPrice: null,
    note: null,
    actionId: null,
    fillingId: null,
    saleId: null,
    hiveId: null,
    hiveName: null,
    createdAt: '2026-10-20T10:00:00.000Z',
    ...over,
  };
}

/** The score the fake server calculates: strength out of 20 frames, as a stand-in. */
function scoreOf(o: Observations): Score {
  if (o.strength === null) return NO_SCORE;
  const v = Math.min(10, o.strength / 2);
  return { overallScore: v, populationScore: v, storesScore: null, queenScore: null, warnings: o.supersedureCells ? ['supersedure'] : [], confidence: 0.5 };
}

type Body = Record<string, unknown>;

/** The answer to a new inspection: the record in short. */
const created = (i: Inspection) => ({ id: i.id, hiveId: i.hiveId, status: i.status, date: i.date });

/**
 * An in-memory module behind a fetch mock, with the paths and JSON shapes
 * of the Go server. `fail` answers a "METHOD path" with a status instead.
 */
/** ShownTreatmentQuantity of the module (store/treatments.go): L and ml from 1 L in L to a hundredth, below in whole ml; g to a tenth. */
export function shownTreatmentQuantity(q: number, unit: string): { quantity: number; unit: string } {
  let shown = q;
  let shownUnit = unit;
  if (unit === 'L' || unit === 'l' || unit === 'ml') {
    const litres = unit === 'ml' ? q / 1000 : q;
    if (litres < 1) [shown, shownUnit] = [Math.round(litres * 1000), 'ml'];
    else [shown, shownUnit] = [Math.round(litres * 100) / 100, 'L'];
  } else if (unit === 'g') shown = Math.round(q * 10) / 10;
  return shown === 0 && q > 0 ? { quantity: q, unit } : { quantity: shown, unit: shownUnit };
}

const DEFAULT_FALL = [null, null, null, null, 3, 5, 10, 10, 5, 3, 1, 1];
const DEFAULT_SAMPLE = [null, null, null, null, null, 3, 3, 3, 3, null, null, null];

/** The defaults of store/varroa_defaults.go, not yet checked. */
export function defaultVarroaThresholds(): VarroaThresholds {
  const months: VarroaMonth[] = DEFAULT_FALL.map((fall, i) => ({
    month: i + 1,
    fallPerDay: fall,
    per10g: DEFAULT_SAMPLE[i]!,
    defaultFallPerDay: fall,
    defaultPer10g: DEFAULT_SAMPLE[i]!,
    custom: false,
  }));
  return { months, confirmedAt: null };
}

export class FakeServer {
  me: Me = { ...ME };
  apiaries: Apiary[] = [];
  hives: Hive[] = [];
  inspections: Inspection[] = [];
  /** Actions of their own; those of an inspection live in its actions. */
  actions: Action[] = [];
  /** Answers of GET /api/today/round/{apiaryId}; without one, the active hives of the apiary with nothing seen yet. */
  rounds: Record<string, Round> = {};
  quickChecks: QuickCheck[] = [];
  /** Varroa counts as stored; GET /api/varroa/status answers varroaStatus as set by the test. */
  varroaCounts: VarroaCount[] = [];
  varroaStatus: VarroaStatus[] = [];
  /** The own thresholds, checked already; a test sets confirmedAt null for the defaults to check. */
  varroaThresholds: VarroaThresholds = { ...defaultVarroaThresholds(), confirmedAt: '2026-10-01T10:00:00.000Z' };
  /** Batch inspections; the hive of an entry is resolved when answering (null once it stands elsewhere). */
  batches: Batch[] = [];
  /** The last action id of a skip per entry (last_skip_id of the module). */
  skipActions = new Map<string, { batch: string; hive: string }>();
  /** The own feed types; GET …?apiaryId= answers them too, from EDITOR on. */
  feedTypes: UserFeedType[] = [];
  /** The place index of GET /api/places: the hits are those whose name starts with q. */
  places: Place[] = [];
  /** The own treatment products (userId ME_SUB); the built-in ones come on top. */
  treatmentProducts: TreatmentProduct[] = [];
  /** The products of the keeper of every apiary of someone else; answered from EDITOR on, with userId null. */
  keeperProducts: TreatmentProduct[] = [];
  /** The own stock; quantity and lastMovementAt come from stockMovements when answering. */
  stockItems: StockItem[] = [];
  stockMovements: StockMovement[] = [];
  /** Answers of GET …/lots per item; without one, the lots of its movements. */
  stockLots: Record<string, StockLot[]> = {};
  /** Answers of GET /api/apiaries/{id}/treatment-lots per product; without one, no item of the keeper. */
  keeperLots: Record<string, KeeperLots> = {};
  /** The shares per apiary (GET/POST/PATCH/DELETE …/members). */
  members: Record<string, ApiaryMember[]> = {};
  /** GET /api/directory without the caller, as the module answers it. */
  directory: DirectoryEntry[] = [
    { userId: 'sub-bernd', name: 'Bernd Bienenfreund' },
    { userId: 'sub-clara', name: 'Clara Wabenfee' },
  ];
  /** The caller's own helpers in GET /api/directory, as the module answers them (none of them in directory). */
  helpers: HelperEntry[] = [];
  fail: Record<string, number> = {};
  /** "METHOD path": how often the module does the call but the answer gets lost (no network on the way back). */
  lose: Record<string, number> = {};
  /**
   * Splits by splitId: mother, daughter, the frames per box of the mother
   * and when the daughter was changed after it (here only by a new date of
   * the split).
   */
  splits: Record<string, { motherId: string; daughterId: string; frames: { boxId: string; count: number }[]; changedAt?: string }> = {};
  /** Moves of hives (GET/POST/DELETE …/moves), oldest first. */
  moves: HiveMove[] = [];
  /** The answer of GET /api/reports/year; the period of the query is filled in. */
  yearReport: YearReport | undefined = undefined;
  /** The keeper of an apiary; without an entry an own apiary (OWNER) is "me", any other one of someone else. */
  keepers: Record<string, string> = {};
  /** The tombstones of inspections deleted with a command id: inspection id to command id. */
  deletions = new Map<string, string>();
  /** The keeper data of the session (GET/PUT /api/users/keeper-profile); all null without a row. */
  keeperProfile: KeeperProfile = { name: null, address: null, registrationNumber: null, updatedAt: null };
  /** POST /logout ended the session of the module. */
  loggedOut = false;
  /** Harvests; their conflicts come from withdrawalConflicts per hive below. */
  harvests: Harvest[] = [];
  /** The withdrawal conflicts the module would find, per hive of a harvest. */
  withdrawalConflicts: Record<string, Omit<WithdrawalConflict, 'harvestDate'>[]> = {};
  /** Honey lots as stored: their conflicts and sums come when answering. */
  honeyLots: (Omit<HoneyLot, 'filledKg' | 'remainingKg' | 'withdrawalConflicts' | 'needsWithdrawalAck' | 'harvests' | 'hives'> & {
    harvestIds: string[];
  })[] = [];
  jarTypes: JarType[] = [];
  /** Answer of GET /api/honey/lot-number. */
  lotNumberSuggestion = { lotNumber: '2026-FT-01', bestBefore: '2028-10-26T12:00:00.000Z' };
  /** Receipts per "kind:id" of their movement or lot, with the file sent. */
  attachments: Record<string, (Attachment & { file?: File })[]> = {};
  /** The answer of the next uploads instead of 201, as {status, message}. */
  uploadFail: { status: number; message: string } | undefined = undefined;
  /** Uploads wait for this before they answer (progress shows meanwhile). */
  uploadGate: Promise<void> | undefined = undefined;
  /** Queens with all their events, newest event first; activeQueen of the hives follows them (syncQueens). */
  queens: QueenDetail[] = [];
  /** Tasks of every apiary (test/tasks-server.ts); taskNotify the setting of the session. */
  tasks: Task[] = [];
  taskNotify = false;
  /** "kind:scope:clientId" of new actions (scope the author) and harvests (scope the apiary): the record and the body it came with. */
  clientIds = new Map<string, { id: string; body: string }>();
  /** Bodies of the writing calls, as sent. */
  sent: { method: string; path: string; body: Body | undefined }[] = [];
  private next = 1;
  private headers = new Headers();
  private clock = 0;

  /** updated_at of a change: rises at least 1 ms per change, as the clock may stand in a test. */
  private stamp(): string {
    this.clock = Math.max(Date.now(), this.clock + 1);
    return new Date(this.clock).toISOString();
  }

  readonly fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), 'https://imkerei.example');
    const method = init?.method ?? 'GET';
    const form = init?.body instanceof FormData ? init.body : undefined;
    const body = init?.body && !form ? (JSON.parse(String(init.body)) as Body) : undefined;
    if (method !== 'GET') this.sent.push({ method, path: url.pathname, body });
    // As apiWith: a command of the offline queue for another account than the session's.
    const account = accountHeader(init);
    if (account !== undefined && account !== this.me.account) {
      return json({ statusCode: 412, message: 'offline_account_mismatch', error: 'Precondition Failed' }, 412);
    }
    const failure = this.fail[`${method} ${url.pathname}`] ?? this.fail[`* ${url.pathname}`] ?? this.fail['*'];
    if (failure !== undefined) {
      if (failure === 0) throw new TypeError('Failed to fetch');
      return json({ statusCode: failure, message: 'server text that must not show', error: 'x' }, failure);
    }
    this.headers = new Headers(init?.headers);
    if (form && this.uploadGate) await this.uploadGate;
    const answer = form ? this.upload(url, form) : this.route(method, url, body);
    const lost = `${method} ${url.pathname}`;
    if ((this.lose[lost] ?? 0) > 0) {
      this.lose[lost]!--;
      throw new TypeError('Failed to fetch');
    }
    return answer;
  });

  install(): this {
    vi.stubGlobal('fetch', this.fetch);
    vi.stubGlobal('XMLHttpRequest', fakeXHR(this));
    return this;
  }

  /** "kind:id" of a receipt path, undefined for any other path. */
  private attachmentTarget(p: string[]): string | undefined {
    if (p[0] !== 'api' || p[4] !== 'attachments' || !p[3]) return undefined;
    if (p[1] === 'inventory' && p[2] === 'movements') return this.stockMovements.some((m) => m.id === p[3]) ? `movement:${p[3]}` : '';
    if (p[1] === 'honey' && p[2] === 'lots') return this.honeyLots.some((l) => l.id === p[3]) ? `lot:${p[3]}` : '';
    return undefined;
  }

  /** POST …/attachments as internal/api/attachments.go answers, without its checks of the content. */
  private upload(url: URL, form: FormData): Response {
    const target = this.attachmentTarget(url.pathname.split('/').filter(Boolean));
    if (!target) return json({ statusCode: 404, message: 'Not Found' }, 404);
    if (this.uploadFail) return json({ statusCode: this.uploadFail.status, message: this.uploadFail.message }, this.uploadFail.status);
    const file = form.get('file') as File;
    const [kind, id] = target.split(':');
    const m = kind === 'movement' ? this.stockMovements.find((x) => x.id === id) : undefined;
    const item = m && this.stockItems.find((x) => x.id === m.itemId);
    const a = {
      id: this.id('att'),
      name: file.name,
      type: file.type || 'application/pdf',
      size: file.size,
      protected: item?.category === 'TREATMENT' && (m?.type === 'PURCHASE' || m?.type === 'ADJUSTMENT'),
      createdAt: this.stamp(),
      file,
    };
    (this.attachments[target] ??= []).push(a);
    const { file: _, ...out } = a;
    return json(out, 201);
  }

  /** GET and DELETE of receipts. */
  private attachmentRoute(method: string, target: string, attachmentId: string | undefined): Response {
    const notFound = json({ statusCode: 404, message: 'Not Found' }, 404);
    if (!target) return notFound;
    const list = this.attachments[target] ?? [];
    if (!attachmentId && method === 'GET') return json(list.map(({ file: _, ...a }) => a));
    const a = list.find((x) => x.id === attachmentId);
    if (!a) return notFound;
    if (method === 'DELETE') {
      if (a.protected) return json({ statusCode: 409, message: 'attachment_protected', error: 'Conflict' }, 409);
      this.attachments[target] = list.filter((x) => x !== a);
      return new Response(null, { status: 204 });
    }
    return new Response(a.file ?? '', { status: 200, headers: { 'Content-Type': a.type } });
  }

  /** The X-Imkerei-Account of each writing call, undefined where there was none. */
  accounts(): (string | undefined)[] {
    return this.fetch.mock.calls.filter(([, init]) => (init?.method ?? 'GET') !== 'GET').map(([, init]) => accountHeader(init));
  }

  /** Calls as "METHOD path?query". */
  calls(): string[] {
    return this.fetch.mock.calls.map(([input, init]) => `${init?.method ?? 'GET'} ${String(input)}`);
  }

  lastBody(method: string, path: string): Body {
    const hit = this.sent.filter((s) => s.method === method && s.path === path).at(-1);
    if (!hit?.body) throw new Error(`no ${method} ${path}`);
    return hit.body;
  }

  private varroaCountRoute(method: string, url: URL, id: string | undefined, body: Body | undefined): Response | undefined {
    if (!id && method === 'GET') {
      const hiveId = url.searchParams.get('hiveId');
      return json(
        this.varroaCounts.filter((c) => hiveId === null || c.hiveId === hiveId).sort((a, b) => b.date.localeCompare(a.date)),
      );
    }
    if (!id && method === 'POST') {
      const b = body as unknown as VarroaCountInput;
      const taken = this.varroaCounts.find((c) => c.id === b.id);
      if (taken && taken.hiveId !== b.hiveId) return json({ statusCode: 409, message: 'taken' }, 409);
      if (taken) return json(taken);
      const h = this.hives.find((x) => x.id === b.hiveId);
      if (!h) return json({ statusCode: 404, message: 'Not Found' }, 404);
      const days = b.boardInsertedAt ? daysBetween(b.boardInsertedAt, b.date) : null;
      const at = this.stamp();
      const c: VarroaCount = {
        id: b.id,
        hiveId: b.hiveId,
        apiaryId: h.apiaryId,
        method: b.method,
        date: b.date,
        boardInsertedAt: b.boardInsertedAt ?? null,
        days,
        mites: b.mites,
        beeGrams: b.beeGrams ?? null,
        value: varroaValue(b.method, b.mites, days ?? 0, b.beeGrams ?? 0),
        note: b.note ?? null,
        createdAt: at,
        updatedAt: at,
        createdByUserName: this.me.name,
        canDelete: true,
      };
      this.varroaCounts.push(c);
      return json(c, 201);
    }
    const c = this.varroaCounts.find((x) => x.id === id);
    if (c && method === 'DELETE') {
      this.varroaCounts = this.varroaCounts.filter((x) => x !== c);
      return json(null, 204);
    }
    return undefined;
  }

  private varroaRoute(method: string, p: string[], body: Body | undefined): Response | undefined {
    if (p[2] === 'status' && method === 'GET') return json(this.varroaStatus);
    if (p[2] !== 'thresholds') return undefined;
    if (p[3] === 'reset' && method === 'POST') {
      this.varroaThresholds = defaultVarroaThresholds();
      return json(this.varroaThresholds);
    }
    if (method === 'GET') return json(this.varroaThresholds);
    if (method === 'PUT') {
      const months = (body as unknown as { months: { month: number; fallPerDay: number | null; per10g: number | null }[] }).months;
      this.varroaThresholds = {
        confirmedAt: this.stamp(),
        months: this.varroaThresholds.months.map((m) => {
          const n = months.find((x) => x.month === m.month)!;
          return { ...m, fallPerDay: n.fallPerDay, per10g: n.per10g, custom: true };
        }),
      };
      return json(this.varroaThresholds);
    }
    return undefined;
  }

  private id(prefix: string) {
    return `${prefix}${this.next++}`;
  }

  private role(apiaryId: string): ApiaryRole | undefined {
    return this.apiaries.find((a) => a.id === apiaryId)?.role;
  }

  /** The query apiaryId as the module reads it: none or "all" is every apiary the person reaches. */
  private inApiary(apiaryId: string | null, hiveId: string): boolean {
    const at = this.hives.find((h) => h.id === hiveId)?.apiaryId;
    if (apiaryId === null || apiaryId === 'all') return at !== undefined && !!this.role(at);
    return at === apiaryId;
  }

  /** An action as the module stores and answers it; feedings get what it derives. */
  /**
   * As repeatOf of the module: a clientId seen before with the same body is
   * the record written then (200), with another 409 client_id_reused;
   * undefined when it is new or there is none.
   */
  private repeat(key: string | undefined, body: Body | undefined, answer: (id: string) => unknown): Response | undefined {
    if (key === undefined) return undefined;
    const seen = this.clientIds.get(key);
    if (!seen) return undefined;
    if (seen.body !== JSON.stringify(body)) return json({ statusCode: 409, message: 'client_id_reused', error: 'Conflict' }, 409);
    return json(answer(seen.id), 200);
  }

  private stored(input: ActionInput, hive: Hive, at: { inspectionId: string | null; date: string }): Action {
    let details: ActionDetails = { ...input.details };
    if (input.type === 'FEEDING') {
      // The answer shows litres as L (the module converts) and adds what it derives.
      details = {
        ...details,
        unit: details.unit === 'l' ? 'L' : details.unit,
        amountG: 1000,
        density: 1.3,
        sugarContent: 61.5,
        sugarG: 615,
      };
    }
    if (input.type === 'TREATMENT') {
      // The module copies name and withdrawal period of the product; productId null is left out.
      const { productId, ...rest } = details;
      const p = [...BUILTIN_PRODUCTS, ...this.treatmentProducts, ...this.keeperProducts].find((x) => x.id === productId);
      details = p
        ? { ...rest, productId: p.id, product: p.name, ...(p.withdrawalPeriodDays === null ? {} : { withdrawalPeriodDays: p.withdrawalPeriodDays }) }
        : rest;
      // It stores the quantity as entered and shows it as ShownTreatmentQuantity rounds it.
      const { enteredQuantity, enteredUnit, ...shown } = details;
      details = shown;
      const q = typeof enteredQuantity === 'number' ? enteredQuantity : details.quantity;
      const unit = typeof enteredQuantity === 'number' ? String(enteredUnit) : String(details.unit);
      if (typeof q === 'number') {
        details = { ...details, ...shownTreatmentQuantity(q, unit), enteredQuantity: q, enteredUnit: unit };
      }
    }
    if (input.type === 'STATUS_CHANGE') details = { fromStatus: hive.status, ...details };
    const notes = input.type === 'NOTE' ? String(details.content) : input.notes;
    return {
      id: this.id('x'),
      hiveId: hive.id,
      inspectionId: at.inspectionId,
      date: at.date,
      type: input.type,
      ...(notes ? { notes } : {}),
      details,
      createdByUserName: this.me.name,
    };
  }

  /** Frames go on the top brood box, from 0 to 1000 (the module spreads them). */
  private applyFrames(hive: Hive | undefined, delta: number) {
    const brood = (hive?.boxes ?? []).filter((b) => b.type === 'BROOD').sort((a, b) => b.position - a.position)[0];
    if (brood && delta) brood.frameCount = Math.max(0, Math.min(1000, brood.frameCount + delta));
  }

  private frames(actions: Action[]) {
    return actions.reduce((n, a) => n + (a.type === 'FRAME' ? Number(a.details?.quantity ?? 0) : 0), 0);
  }

  /** All actions of a hive, those of inspections too. */
  private actionsOf(hiveId: string): Action[] {
    return [
      ...this.actions.filter((a) => a.hiveId === hiveId),
      ...this.inspections.filter((i) => i.hiveId === hiveId).flatMap((i) => i.actions.map((a) => ({ ...a, hiveId, inspectionId: i.id }))),
    ];
  }

  /** The status of a hive is the target of its newest status change. */
  private recomputeStatus(hive: Hive) {
    const last = this.actionsOf(hive.id)
      .filter((a) => a.type === 'STATUS_CHANGE')
      .sort((a, b) => a.date.localeCompare(b.date))
      .at(-1);
    if (last) hive.status = last.details?.toStatus as HiveStatus;
  }

  private findAction(id: string): { action: Action; list: Action[]; inspection?: Inspection } | undefined {
    const own = this.actions.find((a) => a.id === id);
    if (own) return { action: own, list: this.actions };
    for (const ins of this.inspections) {
      const a = ins.actions.find((x) => x.id === id);
      if (a) return { action: { ...a, hiveId: ins.hiveId, inspectionId: ins.id }, list: ins.actions, inspection: ins };
    }
    return undefined;
  }

  /** POST /api/inspections without the check of the id: the new inspection. */
  private createInspection(body: Body | undefined): Inspection {
    const b = body as unknown as Omit<Inspection, 'actions'> & { actions?: ActionInput[] };
    const h = this.hives.find((x) => x.id === b.hiveId)!;
    // newInspection: all day without isAllDay; a planned one has no observations.
    const observations = b.observations ?? EMPTY_OBSERVATIONS;
    const ins = inspection({
      ...b,
      isAllDay: b.isAllDay ?? true,
      observations,
      actions: [],
      id: b.id ?? this.id('i'),
      notes: b.notes || null,
      score: scoreOf(observations),
      updatedAt: this.stamp(),
    });
    ins.actions = (b.actions ?? []).map((a) => this.stored(a, h, { inspectionId: ins.id, date: ins.date }));
    this.inspections.unshift(ins);
    this.applyFrames(h, this.frames(ins.actions));
    this.recomputeStatus(h);
    return ins;
  }

  /** A batch as the module answers it: entries by order, hives resolved, progress now. */
  batchOut(b: Batch): Batch {
    const hives = [...b.hives]
      .sort((x, y) => x.order - y.order || x.id.localeCompare(y.id))
      .map((e): BatchHive => {
        const h = this.hives.find((x) => x.id === e.hiveId);
        return { ...e, hive: h && h.apiaryId === b.apiaryId ? { id: h.id, name: h.name, status: h.status, apiaryId: h.apiaryId } : null };
      });
    const count = (status: BatchHive['status']) => hives.filter((e) => e.status === status).length;
    const completed = count('COMPLETED');
    const pending = count('PENDING');
    const elapsed = b.startedAt === null ? null : Math.floor((Date.now() - Date.parse(b.startedAt)) / 60_000);
    const average = elapsed !== null && completed > 0 ? elapsed / completed : null;
    return {
      ...b,
      hives,
      progress: {
        total: hives.length,
        completed,
        pending,
        cancelled: count('CANCELLED'),
        elapsedMinutes: elapsed,
        averageMinutesPerHive: average,
        estimatedRemainingMinutes: average === null ? null : Math.ceil(average * pending),
      },
    };
  }

  private batchCurrent(b: Batch): BatchCurrent | null {
    const { hives } = this.batchOut(b);
    const i = hives.findIndex((e) => e.status === 'PENDING');
    if (i < 0) return null;
    return { batchInspectionHive: hives[i]!, position: i + 1, hasNext: i + 1 < hives.length, hasPrevious: i > 0 };
  }

  private completeIfDone(b: Batch) {
    if (b.status !== 'COMPLETED' && !b.hives.some((e) => e.status === 'PENDING')) {
      b.status = 'COMPLETED';
      b.completedAt = new Date().toISOString();
    }
  }

  /** /api/batch-inspections, as api/batches.go with the replay of inspect (2c-ii). */
  private batchRoute(method: string, url: URL, p: string[], body: Body | undefined): Response {
    const [, , id, sub, hiveId] = p;
    const bad = (message: string) => json({ statusCode: 400, message }, 400);
    if (!id && method === 'GET') {
      const apiaryId = url.searchParams.get('apiaryId');
      return json(
        this.batches
          .filter((b) => (apiaryId === null ? !!this.role(b.apiaryId) : b.apiaryId === apiaryId))
          .sort((a, b) => b.createdAt.localeCompare(a.createdAt))
          .map((b) => this.batchOut(b)),
      );
    }
    if (!id && method === 'POST') {
      const { id: given, name, apiaryId, hiveIds } = body as { id?: string; name: string; apiaryId: string; hiveIds: string[] };
      const taken = given ? this.batches.find((x) => x.id === given) : undefined;
      if (taken) {
        const same = taken.apiaryId === apiaryId && [...taken.hives.map((e) => e.hiveId)].sort().join() === [...hiveIds].sort().join();
        return same ? json(this.batchOut(taken)) : json({ statusCode: 409, message: 'This id is taken already' }, 409);
      }
      const now = new Date().toISOString();
      const b: Batch = {
        id: given ?? this.id('bi'),
        name,
        apiaryId,
        status: 'DRAFT',
        startedAt: null,
        completedAt: null,
        createdAt: now,
        updatedAt: now,
        hives: hiveIds.map((hive, order) => ({
          id: this.id('be'),
          hiveId: hive,
          order,
          status: 'PENDING',
          inspectionId: null,
          completedAt: null,
          skippedCount: 0,
          hive: null,
        })),
        progress: { total: 0, completed: 0, pending: 0, cancelled: 0, elapsedMinutes: null, averageMinutesPerHive: null, estimatedRemainingMinutes: null },
      };
      this.batches.push(b);
      return json(this.batchOut(b), 201);
    }
    const b = this.batches.find((x) => x.id === id);
    if (!b || !this.role(b.apiaryId)) return json({ statusCode: 404, message: 'Batch inspection not found' }, 404);
    const writable = this.role(b.apiaryId) !== 'VIEWER';
    if (method !== 'GET' && !writable) return json({ statusCode: 403, message: 'Forbidden' }, 403);
    if (!sub && method === 'GET') return json(this.batchOut(b));
    if (!sub && method === 'DELETE') {
      this.batches = this.batches.filter((x) => x !== b);
      return json({ message: 'Batch inspection deleted successfully' });
    }
    if (sub === 'start' && method === 'POST') {
      if (b.status === 'IN_PROGRESS') return json(this.batchOut(b));
      if (b.status !== 'DRAFT') return bad('Can only start batch inspection from DRAFT status');
      b.status = 'IN_PROGRESS';
      b.startedAt = new Date().toISOString();
      return json(this.batchOut(b), 201);
    }
    if (sub === 'current' && method === 'GET') {
      if (b.status !== 'DRAFT' && b.status !== 'IN_PROGRESS') return bad('Batch inspection is not active or in draft status');
      const c = this.batchCurrent(b);
      return c ? json(c) : json({ statusCode: 404, message: 'No pending hives in this batch' }, 404);
    }
    if (sub === 'skip' && method === 'POST') {
      const { hiveId: skipped, actionId } = (body ?? {}) as { hiveId?: string; actionId?: string };
      if (actionId) {
        const owner = this.skipActions.get(actionId);
        if (owner && (owner.batch !== b.id || owner.hive !== skipped)) return json({ statusCode: 409, message: 'This id is taken already' }, 409);
        if (owner) return json(b.status === 'IN_PROGRESS' ? this.batchCurrent(b) : null);
      }
      if (b.status !== 'IN_PROGRESS') return bad('Batch inspection is not in progress');
      const c = this.batchCurrent(b)!;
      if (skipped && skipped !== c.batchInspectionHive.hiveId) return bad('Skipped hive is not the current hive in batch');
      const e = b.hives.find((x) => x.id === c.batchInspectionHive.id)!;
      e.order = Math.max(...b.hives.map((x) => x.order)) + 1;
      e.skippedCount++;
      if (actionId) this.skipActions.set(actionId, { batch: b.id, hive: e.hiveId });
      return json(this.batchCurrent(b), 201);
    }
    if (sub === 'hives' && hiveId && method === 'DELETE') {
      const e = b.hives.find((x) => x.hiveId === hiveId);
      if (!e) return json({ statusCode: 404, message: 'Hive not in this batch' }, 404);
      if (e.status === 'CANCELLED') return json(this.batchOut(b));
      if (b.status === 'COMPLETED') return bad('Cannot cancel hives in completed batch');
      if (e.status === 'PENDING') e.status = 'CANCELLED';
      this.completeIfDone(b);
      return json(this.batchOut(b));
    }
    if (sub === 'inspect' && method === 'POST') {
      const given = body?.id as string | undefined;
      const taken = given ? this.inspections.find((x) => x.id === given) : undefined;
      if (taken) {
        const ours = b.hives.some((e) => e.inspectionId === given && e.hiveId === body?.hiveId);
        if (!ours) return json({ statusCode: 409, message: 'taken' }, 409);
        return json({ inspection: created(taken), next: b.status === 'IN_PROGRESS' ? this.batchCurrent(b) : null });
      }
      if (b.status !== 'IN_PROGRESS') return bad('Batch inspection is not in progress');
      const c = this.batchCurrent(b)!;
      if (body?.hiveId !== c.batchInspectionHive.hiveId) return bad('Inspection hive does not match current hive in batch');
      const ins = this.createInspection(body);
      const e = b.hives.find((x) => x.id === c.batchInspectionHive.id)!;
      Object.assign(e, { status: 'COMPLETED', inspectionId: ins.id, completedAt: new Date().toISOString() });
      this.completeIfDone(b);
      return json({ inspection: created(ins), next: b.status === 'IN_PROGRESS' ? this.batchCurrent(b) : null }, 201);
    }
    return json({ statusCode: 404, message: 'Not Found' }, 404);
  }

  private keeper(apiaryId: string): string {
    return this.keepers[apiaryId] ?? (this.role(apiaryId) === 'OWNER' ? 'me' : `keeper-of-${apiaryId}`);
  }

  private currentQueen(hiveId: string): QueenDetail | undefined {
    return this.queens.find((q) => q.hiveId === hiveId && (q.status === 'ACTIVE' || q.status === 'VIRGIN'));
  }

  private queenEvent(q: QueenDetail, from: string | null, to: string | null, date: string, kind: QueenEvent['kind']) {
    const name = (id: string | null) => (id ? (this.hives.find((h) => h.id === id)?.name ?? null) : null);
    q.movements.unshift({
      id: this.id('qe'),
      queenId: q.id,
      fromHiveId: from,
      fromHiveName: name(from),
      toHiveId: to,
      toHiveName: name(to),
      movedAt: date,
      kind,
      notes: null,
    });
  }

  /** activeQueen of every hive from the queens, as fillHives in store/hives.go. */
  syncQueens() {
    for (const h of this.hives) {
      const q = this.currentQueen(h.id);
      h.activeQueen = q
        ? { id: q.id, hiveId: h.id, year: q.year, color: q.color, marked: q.marked, clipped: q.clipped, status: q.status, source: q.source, installedAt: q.installedAt }
        : null;
    }
  }

  /** Adds a queen in hiveId as the module stores one (INSTALL); for the set-up of tests. */
  addQueen(hiveId: string, over: Partial<QueenDetail> = {}): QueenDetail {
    const at = over.installedAt ?? '2025-05-01T12:00:00.000Z';
    const year = over.year === undefined ? 2025 : over.year;
    const q: QueenDetail = {
      id: this.id('q'),
      hiveId,
      hiveName: null,
      apiaryId: null,
      apiaryName: null,
      year,
      color: queenColor(year),
      marked: true,
      clipped: false,
      source: null,
      status: 'ACTIVE',
      line: null,
      notes: null,
      installedAt: at,
      replacedAt: null,
      statusChangedAt: at,
      createdAt: at,
      updatedAt: at,
      movements: [],
      ...over,
    };
    this.queens.push(q);
    this.queenEvent(q, null, hiveId, at, 'INSTALL');
    this.syncQueens();
    return q;
  }

  /** /api/queens as internal/api/queens.go, for the calls of this UI. */
  private queenRoute(method: string, p: string[], body: Body | undefined): Response {
    const notFound = json({ statusCode: 404, message: 'Not Found' }, 404);
    const forbidden = json({ statusCode: 403, message: 'You have view-only access to this apiary' }, 403);
    const roleOf = (hiveId: string | null) => {
      const h = hiveId ? this.hives.find((x) => x.id === hiveId) : undefined;
      return h ? this.role(h.apiaryId) : undefined;
    };
    const out = ({ movements: _, ...q }: QueenDetail) => q;
    if (p[2] === 'hive' && p[4] === 'history' && method === 'GET') {
      if (!roleOf(p[3]!)) return notFound;
      const list = this.queens
        .filter((q) => q.hiveId === p[3] || q.movements.some((m) => m.fromHiveId === p[3] || m.toHiveId === p[3]))
        .map((q) => ({ ...q, movements: q.movements.filter((m) => m.fromHiveId === p[3] || m.toHiveId === p[3]) }));
      return json(list.sort((a, b) => Date.parse(b.movements[0]?.movedAt ?? '') - Date.parse(a.movements[0]?.movedAt ?? '')));
    }
    const b = (body ?? {}) as unknown as Partial<QueenInput> & { toHiveId?: string | null; status?: 'DEAD' | 'UNKNOWN' };
    if (!p[2] && method === 'POST') {
      const role = roleOf(b.hiveId ?? null);
      if (!role) return notFound;
      if (role === 'VIEWER') return forbidden;
      const at = b.installedAt ?? new Date().toISOString();
      const old = this.currentQueen(b.hiveId!);
      if (old) Object.assign(old, { status: 'REPLACED', replacedAt: at, statusChangedAt: at });
      const q: QueenDetail = {
        id: this.id('q'),
        hiveId: b.hiveId!,
        hiveName: null,
        apiaryId: null,
        apiaryName: null,
        year: b.year ?? null,
        color: queenColor(b.year ?? null),
        marked: b.marked ?? false,
        clipped: b.clipped ?? false,
        source: b.source ?? null,
        status: 'ACTIVE',
        line: b.line ?? null,
        notes: b.notes ?? null,
        installedAt: at,
        replacedAt: null,
        statusChangedAt: at,
        createdAt: at,
        updatedAt: at,
        movements: [],
      };
      this.queens.push(q);
      this.queenEvent(q, null, q.hiveId, at, old ? 'REQUEEN' : 'INSTALL');
      this.syncQueens();
      return json(out(q), 201);
    }
    const q = this.queens.find((x) => x.id === p[2]);
    const role = q && roleOf(q.hiveId);
    if (!q || !role) return notFound;
    if (method === 'GET') return json(p[3] === 'history' ? q : out(q));
    if (role === 'VIEWER') return forbidden;
    if (method === 'PATCH') {
      Object.assign(q, b, { color: queenColor(b.year === undefined ? q.year : b.year) });
      this.syncQueens();
      return json(out(q));
    }
    if (p[3] === 'transfer' && method === 'POST' && b.toHiveId === null) {
      if (b.status !== 'DEAD' && b.status !== 'UNKNOWN') return json({ statusCode: 400, message: 'status' }, 400);
      const from = q.hiveId;
      Object.assign(q, { hiveId: null, status: b.status });
      this.queenEvent(q, from, null, new Date().toISOString(), 'REMOVED');
      this.syncQueens();
      return json(q);
    }
    return notFound;
  }

  /** POST /api/hives/{id}/split, as SplitHive in store/split.go. */
  private split(mother: Hive, body: Body | undefined): Response {
    const bad = (message: string) => json({ statusCode: 400, message }, 400);
    const b = body as unknown as {
      date: string;
      newHiveName: string;
      apiaryId?: string;
      framesMoved: { boxId: string; count: number }[];
      queenDisposition: string;
      notes?: string;
      queenId?: string;
    };
    if (b.queenId !== undefined) return bad('this UI sends no queenId');
    if (!b.date || !b.newHiveName?.trim() || !b.queenDisposition) return bad('missing field');
    if (!['STAYED_WITH_SOURCE', 'MOVED_TO_NEW', 'NEW_IS_QUEENLESS'].includes(b.queenDisposition)) return bad('queenDisposition');
    if (!Array.isArray(b.framesMoved) || b.framesMoved.length === 0) return bad('framesMoved');
    const boxes = mother.boxes ?? [];
    for (const m of b.framesMoved) {
      const box = boxes.find((x) => x.id === m.boxId);
      if (!box) return bad('Box does not belong to the source hive');
      if (box.type !== 'BROOD') return bad('Frames can only be moved from brood boxes');
      if (!Number.isInteger(m.count) || m.count < 1 || m.count > box.frameCount) return bad('Cannot move more frames from a box than it has');
    }
    const sum = b.framesMoved.reduce((n, m) => n + m.count, 0);
    if (sum > 1000) return bad('too many frames');
    const apiaryId = b.apiaryId ?? mother.apiaryId;
    const role = this.role(apiaryId);
    if (!role) return json({ statusCode: 404, message: 'Not Found' }, 404);
    if (role === 'VIEWER' || this.keeper(apiaryId) !== this.keeper(mother.apiaryId)) {
      return json({ statusCode: 403, message: 'A split can only go to an apiary of the same owner' }, 403);
    }
    for (const m of b.framesMoved) boxes.find((x) => x.id === m.boxId)!.frameCount -= m.count;
    const lowest = boxes.filter((x) => x.type === 'BROOD').sort((x, y) => x.position - y.position)[0]!;
    const daughter = hive({
      id: this.id('h'),
      name: b.newHiveName.trim(),
      apiaryId,
      installationDate: b.date,
      inspectionType: mother.inspectionType,
      boxes: [
        box({ id: this.id('b'), position: 0, frameCount: sum, maxFrameCount: lowest.maxFrameCount, variant: lowest.variant, frameSizeId: lowest.frameSizeId, frameSize: lowest.frameSize }),
      ],
      parentHive: { id: mother.id, name: mother.name, status: mother.status },
      offspring: [],
    });
    this.hives.push(daughter);
    mother.offspring = [...(mother.offspring ?? []), { id: daughter.id, name: daughter.name, status: daughter.status }];
    const splitId = this.id('s');
    this.splits[splitId] = { motherId: mother.id, daughterId: daughter.id, frames: b.framesMoved };
    const half = (h: Hive, role: 'SOURCE' | 'NEW', other: Hive): Action => ({
      id: this.id('x'),
      hiveId: h.id,
      inspectionId: null,
      date: b.date,
      type: 'SPLIT',
      ...(b.notes ? { notes: b.notes } : {}),
      details: { type: 'SPLIT', splitId, role, counterpartHiveId: other.id, framesMoved: sum, queenDisposition: b.queenDisposition },
      createdByUserName: this.me.name,
    });
    this.actions.push(half(mother, 'SOURCE', daughter), half(daughter, 'NEW', mother));
    const q = this.currentQueen(mother.id);
    if (b.queenDisposition === 'MOVED_TO_NEW' && q) {
      q.hiveId = daughter.id;
      q.installedAt = b.date;
      this.queenEvent(q, mother.id, daughter.id, b.date, 'SPLIT');
      this.syncQueens();
    }
    return json({ splitId, sourceHiveId: mother.id, newHiveId: daughter.id }, 201);
  }

  /** POST /api/hives/moves as api/moves.go: role EDITOR at both apiaries, no future day, 409 in an unfinished harvest. */
  private moveHives(body: Body | undefined): Response {
    const b = body as { hiveIds: string[]; toApiaryId: string; date: string; notes?: string };
    const to = this.apiaries.find((a) => a.id === b.toApiaryId);
    if (!to) return json({ statusCode: 404, message: 'Not Found' }, 404);
    if (to.role === 'VIEWER') return json({ statusCode: 403, message: 'Forbidden' }, 403);
    const today = new Date();
    const day = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, '0')}-${String(today.getDate()).padStart(2, '0')}`;
    if (!/^\d{4}-\d{2}-\d{2}$/.test(b.date) || b.date > day) return json({ statusCode: 400, message: 'date must not be in the future' }, 400);
    const group = this.id('g');
    const out: HiveMove[] = [];
    for (const hiveId of b.hiveIds) {
      const h = this.hives.find((x) => x.id === hiveId);
      if (!h || !this.role(h.apiaryId)) return json({ statusCode: 404, message: 'Not Found' }, 404);
      if (this.role(h.apiaryId) === 'VIEWER') return json({ statusCode: 403, message: 'Forbidden' }, 403);
      const open = this.openHarvestOf(h);
      if (open) return json({ statusCode: 409, message: 'the hive is part of an unfinished harvest at its apiary', reason: 'openHarvest', harvestId: open.id }, 409);
      const from = this.apiaries.find((a) => a.id === h.apiaryId)!;
      const m: HiveMove = {
        id: this.id('m'),
        hiveId: h.id,
        groupId: group,
        date: `${b.date}T00:00:00.000Z`,
        fromApiaryId: from.id,
        fromApiaryName: from.name,
        toApiaryId: to.id,
        toApiaryName: to.name,
        notes: b.notes ?? null,
        latest: true,
        createdAt: this.stamp(),
      };
      this.moves.push(m);
      this.relocate(h, to.id);
      out.push(m);
    }
    return json(out, 201);
  }

  /** The unfinished harvest at the apiary of hive h that holds it, as notInOpenHarvest. */
  private openHarvestOf(h: Hive): Harvest | undefined {
    return this.harvests.find((x) => x.apiaryId === h.apiaryId && x.status !== 'COMPLETED' && x.harvestHives.some((hh) => hh.hiveId === h.id));
  }

  /** DELETE /api/hives/{id}/moves/{moveId}: only the latest, back to an apiary that exists, not in an open harvest; 409 with the reason otherwise. */
  private undoMove(h: Hive, moveId: string): Response {
    const mine = this.moves.filter((m) => m.hiveId === h.id);
    const m = mine.find((x) => x.id === moveId);
    if (!m) return json({ statusCode: 404, message: 'Not Found' }, 404);
    if (this.role(h.apiaryId) === 'VIEWER') return json({ statusCode: 403, message: 'Forbidden' }, 403);
    if (mine[mine.length - 1] !== m) return json({ statusCode: 409, message: 'only the latest move of a hive can be undone', reason: 'notLatest' }, 409);
    if (!m.fromApiaryId) return json({ statusCode: 409, message: 'the apiary the hive came from no longer exists', reason: 'sourceGone' }, 409);
    const open = this.openHarvestOf(h);
    if (open) return json({ statusCode: 409, message: 'the hive is part of an unfinished harvest at its apiary', reason: 'openHarvest', harvestId: open.id }, 409);
    this.moves = this.moves.filter((x) => x !== m);
    this.relocate(h, m.fromApiaryId!);
    return json(h);
  }

  /** Hive h goes to apiary; its tasks follow as by the trigger tasks_follow_hive. */
  private relocate(h: Hive, apiaryId: string) {
    h.apiaryId = apiaryId;
    for (const t of this.tasks) if (t.hiveId === h.id) t.apiaryId = apiaryId;
  }

  /** GET /api/reports/year as apiRight(RightRead): the report of the test with the period of the query. */
  private yearReportRoute(url: URL): Response {
    if (!this.me.rights.includes(RIGHT_READ)) return json({ statusCode: 403, message: 'Forbidden resource' }, 403);
    const q = url.searchParams;
    const basis = (q.get('basis') ?? 'calendar') as YearReport['basis'];
    const year = Number(q.get('year'));
    const from = basis === 'beeyear' ? `${year}-08-01` : `${year}-01-01`;
    const to = basis === 'beeyear' ? `${year + 1}-07-31` : `${year}-12-31`;
    const winter = basis === 'beeyear' ? year : year - 1;
    const zero = { honeyKg: 0, feedKg: 0, feedUnweighed: 0, treatments: 0, inspections: 0, wintered: 0, overwintered: 0, losses: 0, active: 0 };
    return json({
      total: zero,
      honeyByApiary: [],
      activeByApiary: [],
      hives: [],
      ...this.yearReport,
      basis,
      year,
      from,
      to,
      winterStart: `${winter}-11-01`,
      winterEnd: `${winter + 1}-05-01`,
      cutoff: q.get('cutoff') ?? `${year}-01-01`,
    });
  }

  /** DELETE /api/hives/{id}/splits/{splitId}: 409 when the daughter has records, force with them only for owners. */
  private undoSplit(mother: Hive, splitId: string, force: boolean): Response {
    const s = this.splits[splitId];
    if (!s) return json({ statusCode: 404, message: 'Split not found' }, 404);
    if (s.motherId !== mother.id) return json({ statusCode: 400, message: 'Split does not belong to this hive' }, 400);
    const daughter = this.hives.find((h) => h.id === s.daughterId);
    const reasons: SplitConflictReason[] = [];
    if (daughter) {
      if (this.inspections.some((i) => i.hiveId === daughter.id)) reasons.push('inspections');
      if (this.actions.some((a) => a.hiveId === daughter.id && a.details?.splitId !== splitId)) reasons.push('actions');
      if (this.quickChecks.some((q) => q.hiveId === daughter.id)) reasons.push('quickChecks');
      if (this.varroaCounts.some((c) => c.hiveId === daughter.id)) reasons.push('varroaCounts');
      if ((daughter.offspring ?? []).length > 0) reasons.push('offspring');
      // As store/split.go: the queen the split moved does not count, she goes back.
      const moved = (q: QueenDetail) => q.movements.some((m) => m.kind === 'SPLIT' && m.fromHiveId === mother.id && m.toHiveId === daughter.id);
      if (this.queens.some((q) => q.hiveId === daughter.id && !moved(q))) reasons.push('queens');
      if (s.changedAt) reasons.push('daughterChanged');
    }
    const records = reasons.length > 0;
    if (records && !force) {
      return json(
        {
          statusCode: 409,
          message: 'The new hive already has records; pass force=true to undo anyway.',
          error: 'Conflict',
          reasons,
          ...(s.changedAt ? { daughterChangedAt: s.changedAt } : {}),
        },
        409,
      );
    }
    if (records && this.role(mother.apiaryId) !== 'OWNER') return json({ statusCode: 403, message: 'Forbidden' }, 403);
    const lowest = (mother.boxes ?? []).filter((x) => x.type === 'BROOD').sort((x, y) => x.position - y.position)[0];
    if (lowest) lowest.frameCount = Math.min(1000, lowest.frameCount + s.frames.reduce((n, m) => n + m.count, 0));
    this.actions = this.actions.filter((a) => a.details?.splitId !== splitId && a.hiveId !== s.daughterId);
    this.inspections = this.inspections.filter((i) => i.hiveId !== s.daughterId);
    this.hives = this.hives.filter((h) => h.id !== s.daughterId);
    mother.offspring = (mother.offspring ?? []).filter((o) => o.id !== s.daughterId);
    delete this.splits[splitId];
    return json({ success: true });
  }

  /** /api/users/feed-types: the label is unique per person (409), like the module. */
  private feedTypeRoute(method: string, url: URL, id: string | undefined, body: Body | undefined): Response {
    const taken = (label: unknown, except?: string) =>
      this.feedTypes.some((f) => f.id !== except && f.label.toLowerCase() === String(label).trim().toLowerCase());
    const conflict = json({ statusCode: 409, message: 'A feed type with this label already exists' }, 409);
    if (!id && method === 'GET') {
      const apiaryId = url.searchParams.get('apiaryId');
      if (apiaryId === null) {
        // As helperRoute: the help right alone opens this route only for one apiary.
        if (!this.me.rights.includes(RIGHT_READ) && this.me.rights.includes(RIGHT_HELP)) return json({ statusCode: 403, message: 'Forbidden' }, 403);
        return json([...this.feedTypes].sort((a, b) => a.label.localeCompare(b.label)));
      }
      const role = this.role(apiaryId);
      if (!role) return json({ statusCode: 404, message: 'Not Found' }, 404);
      return json(role === 'VIEWER' ? [] : this.feedTypes);
    }
    if (!id && method === 'POST') {
      if (body && 'archived' in body) return json({ statusCode: 400, message: 'archived cannot be set when creating' }, 400);
      if (taken(body?.label)) return conflict;
      const t = { ...(body as unknown as UserFeedType), label: String(body?.label).trim(), id: this.id('ft'), archived: false };
      this.feedTypes.push(t);
      return json(t, 201);
    }
    const t = this.feedTypes.find((f) => f.id === id);
    if (!t) return json({ statusCode: 404, message: 'Not Found' }, 404);
    if (method === 'PUT') {
      if (body && 'label' in body && taken(body.label, t.id)) return conflict;
      Object.assign(t, body);
      return json(t);
    }
    if (method === 'DELETE') {
      this.feedTypes = this.feedTypes.filter((f) => f !== t);
      return new Response(null, { status: 204 });
    }
    return json({ statusCode: 404, message: 'Not Found' }, 404);
  }

  /** /api/treatment-products: the name is unique per person (409); built-in ones are 403. */
  private productRoute(method: string, url: URL, id: string | undefined, body: Body | undefined): Response {
    const taken = (name: unknown, except?: string) =>
      this.treatmentProducts.some((p) => p.id !== except && p.name.toLowerCase() === String(name).trim().toLowerCase());
    const conflict = json({ statusCode: 409, message: 'A treatment product with this name already exists' }, 409);
    const byName = (a: TreatmentProduct, b: TreatmentProduct) => a.name.localeCompare(b.name);
    if (!id && method === 'GET') {
      const own = [...this.treatmentProducts];
      const apiaryId = url.searchParams.get('apiaryId');
      if (apiaryId !== null) {
        const role = this.role(apiaryId);
        if (!role) return json({ statusCode: 404, message: 'Not Found' }, 404);
        if (role === 'EDITOR') own.push(...this.keeperProducts.map((p) => ({ ...p, userId: null })));
      }
      return json([...BUILTIN_PRODUCTS, ...own.sort(byName)]);
    }
    if (!id && method === 'POST') {
      if (taken(body?.name)) return conflict;
      const p = treatmentProduct({ ...(body as Partial<TreatmentProduct>), id: this.id('tp'), userId: ME_SUB });
      this.treatmentProducts.push(p);
      return json(p, 201);
    }
    if (BUILTIN_PRODUCTS.some((p) => p.id === id)) return json({ statusCode: 403, message: 'Forbidden' }, 403);
    const p = this.treatmentProducts.find((x) => x.id === id);
    if (!p) return json({ statusCode: 404, message: 'Not Found' }, 404);
    if (method === 'PUT') {
      if (body && 'name' in body && taken(body.name, p.id)) return conflict;
      Object.assign(p, body);
      return json(p);
    }
    if (method === 'DELETE') {
      this.treatmentProducts = this.treatmentProducts.filter((x) => x !== p);
      return new Response(null, { status: 204 });
    }
    return json({ statusCode: 404, message: 'Not Found' }, 404);
  }

  /** /api/users/keeper-profile as apiRight(RightRecords): 403 without the right; PUT replaces, all null deletes. */
  private keeperRoute(method: string, body: Body | undefined): Response {
    if (!this.me.rights.includes(RIGHT_PRINT)) return json({ statusCode: 403, message: 'Forbidden' }, 403);
    if (method === 'GET') return json(this.keeperProfile);
    if (method !== 'PUT') return json({ statusCode: 405, message: 'Method Not Allowed' }, 405);
    const value = (k: string) => {
      const v = body?.[k];
      return typeof v === 'string' && v.trim() !== '' ? v.trim() : null;
    };
    const p = { name: value('name'), address: value('address'), registrationNumber: value('registrationNumber') };
    const empty = p.name === null && p.address === null && p.registrationNumber === null;
    this.keeperProfile = { ...p, updatedAt: empty ? null : this.stamp() };
    return json(this.keeperProfile);
  }

  /** An item as the module answers it: the sum and the last day of its movements. */
  private itemOut(it: StockItem): StockItem {
    const own = this.stockMovements.filter((m) => m.itemId === it.id);
    const last = own.map((m) => m.date).sort().at(-1) ?? null;
    return { ...it, quantity: own.reduce((n, m) => n + m.quantity, 0), lastMovementAt: last };
  }

  /**
   * /api/inventory/items: name, product and feed type once per person (409);
   * working material without product, consumption by hand only for it.
   */
  private inventoryRoute(method: string, url: URL, p: string[], body: Body | undefined): Response {
    const [, , , id, sub] = p;
    const notFound = json({ statusCode: 404, message: 'Not Found' }, 404);
    const bad = (message: string) => json({ statusCode: 400, message, error: 'Bad Request' }, 400);
    const conflict = json({ statusCode: 409, message: 'An item with this name, feed type or treatment product already exists' }, 409);
    const feedTaken = (feedTypeId: unknown, except?: string) =>
      typeof feedTypeId === 'string' && this.stockItems.some((x) => x.id !== except && x.feedTypeId === feedTypeId);
    const taken = (name: unknown, except?: string) =>
      this.stockItems.some((x) => x.id !== except && x.name.toLowerCase() === String(name).trim().toLowerCase());
    if (!id && method === 'GET') {
      const all = url.searchParams.get('includeArchived') === 'true';
      const category = url.searchParams.get('category');
      return json(
        this.stockItems.filter((x) => (all || !x.archived) && (category === null || x.category === category)).map((x) => this.itemOut(x)),
      );
    }
    if (!id && method === 'POST') {
      const b = body as Record<string, unknown>;
      if (!(CREATABLE_CATEGORIES as readonly unknown[]).includes(b.category)) return bad(`${String(b.category)} items are not supported yet`);
      if (taken(b.name)) return conflict;
      if (b.category !== 'TREATMENT') {
        if ('treatmentProductId' in b || 'catalogId' in b || 'withdrawalPeriodDays' in b) {
          return bad('treatmentProductId, catalogId and withdrawalPeriodDays need the category TREATMENT');
        }
        if ('feedTypeId' in b && b.category !== 'FEED') return bad('feedTypeId needs the category FEED');
        if (feedTaken(b.feedTypeId)) return conflict;
        const it = stockItem({
          id: this.id('si'),
          name: String(b.name).trim(),
          category: b.category as StockItem['category'],
          unit: b.unit as StockItem['unit'],
          feedTypeId: typeof b.feedTypeId === 'string' ? b.feedTypeId : null,
          treatmentProductId: null,
          withdrawalPeriodDays: null,
          minQuantity: typeof b.minQuantity === 'number' ? b.minQuantity : null,
          notes: typeof b.notes === 'string' ? b.notes : null,
          createdAt: this.stamp(),
        });
        this.stockItems.push(it);
        return json(this.itemOut(it), 201);
      }
      let productId = typeof b.treatmentProductId === 'string' ? b.treatmentProductId : null;
      let days: number | null = null;
      if (typeof b.catalogId === 'string') {
        const m = VETERINARY_MEDICINES.medicines.find((x) => x.id === b.catalogId);
        if (!m) return bad('unknown catalogId');
        let product = this.treatmentProducts.find((x) => x.name === m.name);
        if (!product) {
          product = treatmentProduct({ id: this.id('tp'), name: m.name, defaultUnit: m.unit, withdrawalPeriodDays: null });
          this.treatmentProducts.push(product);
        }
        if (typeof b.withdrawalPeriodDays === 'number') product.withdrawalPeriodDays = b.withdrawalPeriodDays;
        productId = product.id;
        days = product.withdrawalPeriodDays;
      } else {
        if ('withdrawalPeriodDays' in b) return bad('withdrawalPeriodDays needs catalogId');
        const product = [...BUILTIN_PRODUCTS, ...this.treatmentProducts].find((x) => x.id === productId);
        if (!product) return bad('unknown treatmentProductId');
        days = product.withdrawalPeriodDays;
      }
      if (this.stockItems.some((x) => x.treatmentProductId === productId)) return conflict;
      const it = stockItem({
        id: this.id('si'),
        name: String(b.name).trim(),
        unit: b.unit as StockItem['unit'],
        treatmentProductId: productId,
        catalogId: typeof b.catalogId === 'string' ? b.catalogId : null,
        withdrawalPeriodDays: days,
        minQuantity: typeof b.minQuantity === 'number' ? b.minQuantity : null,
        notes: typeof b.notes === 'string' ? b.notes : null,
        createdAt: this.stamp(),
      });
      this.stockItems.push(it);
      return json(this.itemOut(it), 201);
    }
    const it = this.stockItems.find((x) => x.id === id);
    if (!it) return notFound;
    if (!sub && method === 'PATCH') {
      const b = body as Record<string, unknown>;
      if ('name' in b && taken(b.name, it.id)) return conflict;
      if (typeof b.name === 'string') it.name = b.name.trim();
      if ('minQuantity' in b) it.minQuantity = b.minQuantity as number | null;
      if ('notes' in b) it.notes = b.notes as string | null;
      if ('treatmentProductId' in b && it.catalogId !== null) return bad('The product of a catalog medicine cannot be changed');
      if (typeof b.category === 'string' && (b.category === 'TREATMENT') !== (it.category === 'TREATMENT')) {
        return bad('The category cannot change from or to TREATMENT');
      }
      if (feedTaken(b.feedTypeId, it.id)) return conflict;
      if (typeof b.category === 'string') it.category = b.category as StockItem['category'];
      if ('feedTypeId' in b) it.feedTypeId = b.feedTypeId as string | null;
      if (it.category !== 'FEED') it.feedTypeId = null;
      if (b.archived === false && it.archived) {
        // As the module: a catalog item links the product named after its medicine again.
        const name = VETERINARY_MEDICINES.medicines.find((x) => x.id === it.catalogId)?.name;
        const productId =
          it.catalogId !== null
            ? (this.treatmentProducts.find((x) => x.name === name)?.id ?? null)
            : typeof b.treatmentProductId === 'string'
              ? b.treatmentProductId
              : null;
        if (productId !== null && this.stockItems.some((x) => x !== it && x.treatmentProductId === productId)) return conflict;
        it.archived = false;
        it.treatmentProductId = productId;
      }
      if (b.archived === true) {
        it.archived = true;
        it.treatmentProductId = null;
        it.feedTypeId = null;
      }
      return json(this.itemOut(it));
    }
    if (!sub && method === 'DELETE') {
      if (this.stockMovements.some((m) => m.itemId === it.id)) return json({ statusCode: 409, message: 'archive it instead' }, 409);
      this.stockItems = this.stockItems.filter((x) => x !== it);
      return new Response(null, { status: 204 });
    }
    if (sub === 'movements' && method === 'GET') {
      const list = this.stockMovements.filter((m) => m.itemId === it.id);
      const sorted = list.sort((a, b) => b.date.localeCompare(a.date) || b.createdAt.localeCompare(a.createdAt));
      return json(sorted.map((m) => ({ ...m, attachments: this.attachments[`movement:${m.id}`]?.length ?? 0 })));
    }
    if (sub === 'movements' && method === 'POST') {
      const b = body as Record<string, unknown>;
      if (it.archived) return bad('the item is archived');
      if (b.type !== 'PURCHASE' && b.type !== 'CONSUMPTION' && b.type !== 'ADJUSTMENT') {
        return bad('type must be one of PURCHASE, CONSUMPTION, ADJUSTMENT');
      }
      const medicine = it.category === 'TREATMENT';
      if (b.type === 'CONSUMPTION' && medicine) return bad('Consumption of a veterinary medicine comes from treatments only');
      if (b.type === 'PURCHASE' && medicine && (!b.supplier || !b.lotNumber)) {
        return bad('A treatment purchase needs a supplier and a lot number');
      }
      const str = (v: unknown) => (typeof v === 'string' ? v : null);
      const m = stockMovement({
        id: this.id('sm'),
        itemId: it.id,
        type: b.type,
        // As the module: a consumption comes positive and is kept negative.
        quantity: b.type === 'CONSUMPTION' ? -(b.quantity as number) : (b.quantity as number),
        date: String(b.date),
        supplier: str(b.supplier),
        lotNumber: str(b.lotNumber),
        expiryDate: str(b.expiryDate),
        totalPrice: typeof b.totalPrice === 'number' ? b.totalPrice : null,
        note: str(b.note),
        createdAt: this.stamp(),
      });
      this.stockMovements.push(m);
      return json(m, 201);
    }
    if (sub === 'lots' && method === 'GET') {
      const given = this.stockLots[it.id];
      if (given) return json(given);
      const lots = new Map<string, StockLot>();
      for (const m of this.stockMovements.filter((x) => x.itemId === it.id && x.lotNumber)) {
        const l = lots.get(m.lotNumber!) ?? { lotNumber: m.lotNumber!, expiryDate: null, quantity: 0 };
        l.quantity += m.quantity;
        l.expiryDate = m.expiryDate ?? l.expiryDate;
        lots.set(m.lotNumber!, l);
      }
      const order = (l: StockLot) => l.expiryDate ?? '9999';
      return json([...lots.values()].filter((l) => l.quantity > 1e-6).sort((a, b) => order(a).localeCompare(order(b))));
    }
    return notFound;
  }

  /** …/members of an apiary as in api/members.go; undefined for what the module answers 404. */
  private memberRoute(a: Apiary, method: string, memberId: string | undefined, body: Body | undefined): Response | undefined {
    const list = (this.members[a.id] ??= []);
    if (!memberId && method === 'GET') return json(list);
    if (!memberId && method === 'POST') {
      const userId = String(body?.userId);
      if (list.some((m) => m.userId === userId)) return json({ statusCode: 409, message: 'already shared' }, 409);
      const name = [...this.helpers, ...this.directory].find((d) => d.userId === userId)?.name ?? null;
      const m: ApiaryMember = { id: this.id('m'), userId, userName: name, role: body?.role as ApiaryMember['role'], status: 'ACTIVE', joinedAt: new Date().toISOString() };
      list.push(m);
      return json(m, 201);
    }
    if (memberId === 'me' && method === 'DELETE') {
      if (!a.isShared) return undefined;
      this.apiaries = this.apiaries.filter((x) => x !== a);
      return json(null, 204);
    }
    const m = list.find((x) => x.id === memberId);
    if (!m) return undefined;
    if (method === 'PATCH') {
      m.role = body?.role as ApiaryMember['role'];
      return json(m);
    }
    if (method === 'DELETE') {
      this.members[a.id] = list.filter((x) => x !== m);
      return json(null, 204);
    }
    return undefined;
  }

  /** A harvest as the module answers it: rating and conflicts computed when read. */
  private harvestOut(h: Harvest): Harvest {
    const conflicts = h.harvestHives.flatMap((hh) =>
      (hh.hiveId ? (this.withdrawalConflicts[hh.hiveId] ?? []) : []).map((c) => ({ ...c, harvestDate: h.date })),
    );
    // A rating seeded on the harvest stands for one the module computed otherwise (until the next PUT).
    // As the module: the lot only for the keeper, inLot for everyone.
    const owner = this.role(h.apiaryId) === 'OWNER';
    return {
      ...structuredClone(h),
      honeyLotId: owner ? h.honeyLotId : null,
      honeyLotNumber: owner ? h.honeyLotNumber : null,
      inLot: h.honeyLotId !== null,
      waterContentRating: h.waterContentRating ?? rateWater(h.waterContent, h.honeyType),
      withdrawalConflicts: conflicts,
    };
  }

  private harvestListOut(h: Harvest): HarvestListItem {
    const { harvestHives, notes: _notes, updatedAt: _updated, ...rest } = this.harvestOut(h);
    return { ...rest, hiveCount: harvestHives.length, totalFrames: harvestHives.reduce((n, hh) => n + hh.framesTaken, 0) };
  }

  /** Shares the weight by frames, each rounded to 0.1, as the module does. */
  private share(h: Harvest) {
    const frames = h.harvestHives.reduce((n, hh) => n + hh.framesTaken, 0);
    for (const hh of h.harvestHives) {
      hh.honeyAmountUnit = h.totalWeightUnit;
      if (h.totalWeight === undefined) {
        delete hh.honeyAmount;
        delete hh.honeyPercentage;
        continue;
      }
      hh.honeyAmount = Math.round(((h.totalWeight * hh.framesTaken) / frames) * 10) / 10;
      hh.honeyPercentage = Math.round(((hh.framesTaken * 100) / frames) * 10) / 10;
    }
  }

  private lotOut(l: FakeServer['honeyLots'][number]): HoneyLot {
    const hs = this.harvests.filter((h) => l.harvestIds.includes(h.id));
    const conflicts = hs.flatMap((h) => this.harvestOut(h).withdrawalConflicts);
    const filled = l.fillings.reduce((n, f) => n + f.honeyKg, 0);
    const hives = new Map<string, string>();
    for (const h of hs) for (const hh of h.harvestHives) if (hh.hiveId) hives.set(hh.hiveId, hh.hiveName);
    const { harvestIds: _ids, ...rest } = structuredClone(l);
    return {
      ...rest,
      filledKg: Math.round(filled * 1000) / 1000,
      remainingKg: Math.round((l.quantityKg - filled) * 1000) / 1000,
      waterContentRating: rateWater(l.waterContent, l.honeyType),
      harvests: hs.map((h) => ({
        id: h.id,
        date: h.date,
        apiaryId: h.apiaryId,
        apiaryName: this.apiaries.find((a) => a.id === h.apiaryId)?.name ?? '',
        totalWeight: h.totalWeight ?? null,
        totalWeightUnit: h.totalWeightUnit,
      })),
      hives: [...hives].map(([id, name]) => ({ id, name })),
      withdrawalConflicts: conflicts,
      needsWithdrawalAck: conflicts.length > 0 && l.withdrawalAck === null,
    };
  }

  /** /api/honey/*, as internal/api/honey.go answers, without the checks the tests do not need. */
  private honeyRoute(method: string, url: URL, p: string[], body: Body | undefined): Response {
    const [, , kind, id, sub] = p;
    const notFound = json({ statusCode: 404, message: 'Not Found' }, 404);
    const bad = (message: string) => json({ statusCode: 400, message, error: 'Bad Request' }, 400);
    const b = (body ?? {}) as Record<string, unknown>;
    if (kind === 'lot-number' && method === 'GET') return json(this.lotNumberSuggestion);
    if (kind === 'jar-types') {
      const parts = (list: unknown) =>
        ((list ?? []) as { itemId: string; quantity: number }[]).map((c) => {
          const it = this.stockItems.find((x) => x.id === c.itemId)!;
          return { itemId: c.itemId, itemName: it.name, unit: it.unit, quantity: c.quantity, itemArchived: it.archived };
        });
      if (!id && method === 'GET') return json(structuredClone(this.jarTypes));
      const kindOk = (k: unknown) => (CONTAINER_KINDS as readonly unknown[]).includes(k);
      const weightOk = (g: unknown) => typeof g === 'number' && Number.isInteger(g) && g >= 10 && g <= 40000;
      if (!id && method === 'POST') {
        if ('kind' in b && !kindOk(b.kind)) return bad('kind must be one of jar, bucket, hobbock, bottle, other');
        if (!weightOk(b.fillWeightG)) return bad('fillWeightG must be a whole number from 10 to 40000');
        const now = this.stamp();
        const j: JarType = {
          id: this.id('jt'),
          kind: 'kind' in b ? (b.kind as ContainerKind) : 'jar',
          name: String(b.name),
          fillWeightG: b.fillWeightG as number,
          archived: false,
          components: parts(b.components),
          inUse: false,
          createdAt: now,
          updatedAt: now,
        };
        this.jarTypes.push(j);
        return json(j, 201);
      }
      const j = this.jarTypes.find((x) => x.id === id);
      if (!j) return notFound;
      if (method === 'PATCH') {
        if ('kind' in b && !kindOk(b.kind)) return bad('kind must be one of jar, bucket, hobbock, bottle, other');
        if ('fillWeightG' in b && !weightOk(b.fillWeightG)) return bad('fillWeightG must be a whole number from 10 to 40000');
        if ('fillWeightG' in b && j.inUse && b.fillWeightG !== j.fillWeightG) return bad('The fill weight cannot be changed once honey was filled into the container');
        if ('kind' in b) j.kind = b.kind as ContainerKind;
        if (typeof b.name === 'string') j.name = b.name;
        if (typeof b.fillWeightG === 'number') j.fillWeightG = b.fillWeightG;
        if (typeof b.archived === 'boolean') j.archived = b.archived;
        if ('components' in b) j.components = parts(b.components);
        j.updatedAt = this.stamp();
        return json(j);
      }
      if (method === 'DELETE') {
        if (j.inUse) return json({ statusCode: 409, message: 'Honey was filled into this container; archive it instead of deleting it' }, 409);
        this.jarTypes = this.jarTypes.filter((x) => x !== j);
        return new Response(null, { status: 204 });
      }
      return notFound;
    }
    if (kind === 'fillings' && id && method === 'DELETE') {
      const l = this.honeyLots.find((x) => x.fillings.some((f) => f.id === id));
      if (!l) return notFound;
      const f = l.fillings.find((x) => x.id === id)!;
      l.fillings = l.fillings.filter((x) => x !== f);
      this.stockMovements = this.stockMovements.filter((m) => m.fillingId !== f.id);
      return json(this.lotOut(l));
    }
    if (kind !== 'lots') return notFound;
    if (!id && method === 'GET') {
      const all = url.searchParams.get('includeClosed') === 'true';
      return json(this.honeyLots.filter((l) => all || !l.closed).map((l) => this.lotOut(l)));
    }
    if (!id && method === 'POST') {
      const ids = (b.harvestIds ?? []) as string[];
      const hs = ids.map((x) => this.harvests.find((h) => h.id === x));
      if (hs.some((h) => !h || h.status !== 'COMPLETED' || h.honeyLotId !== null || this.role(h.apiaryId) !== 'OWNER')) {
        return bad('Harvests must be completed, from your own apiaries and in no other lot');
      }
      if (this.honeyLots.some((l) => l.lotNumber === b.lotNumber)) return json({ statusCode: 409, message: 'A lot with this number already exists' }, 409);
      const now = this.stamp();
      const l = {
        id: this.id('lot'),
        lotNumber: String(b.lotNumber),
        honeyType: String(b.honeyType),
        harvestDate: String(b.harvestDate),
        quantityKg: b.quantityKg as number,
        container: (b.container as string | undefined) ?? null,
        waterContent: (b.waterContent as number | undefined) ?? null,
        waterContentRating: null,
        notes: (b.notes as string | undefined) ?? null,
        closed: false,
        withdrawalAck: null,
        fillings: [],
        harvestIds: ids,
        createdAt: now,
        updatedAt: now,
      };
      this.honeyLots.push(l);
      for (const h of hs) {
        h!.honeyLotId = l.id;
        h!.honeyLotNumber = l.lotNumber;
      }
      return json(this.lotOut(l), 201);
    }
    const l = this.honeyLots.find((x) => x.id === id);
    if (!l) return notFound;
    if (!sub && method === 'GET') return json(this.lotOut(l));
    if (!sub && method === 'PATCH') {
      for (const k of ['lotNumber', 'honeyType', 'harvestDate', 'quantityKg', 'container', 'waterContent', 'notes', 'closed'] as const) {
        if (k in b) (l as Record<string, unknown>)[k] = b[k];
      }
      l.updatedAt = this.stamp();
      return json(this.lotOut(l));
    }
    if (!sub && method === 'DELETE') {
      if (l.fillings.length > 0) return json({ statusCode: 409, message: 'Jars were filled from this lot; close it instead of deleting it' }, 409);
      for (const h of this.harvests.filter((x) => x.honeyLotId === l.id)) {
        h.honeyLotId = null;
        h.honeyLotNumber = null;
      }
      this.honeyLots = this.honeyLots.filter((x) => x !== l);
      return new Response(null, { status: 204 });
    }
    if (sub === 'withdrawal-ack' && method === 'POST') {
      if (this.lotOut(l).withdrawalConflicts.length === 0) return bad('The lot has no withdrawal conflicts to confirm');
      l.withdrawalAck = { confirmedAt: this.stamp(), note: String(b.note), confirmedBySelf: true };
      return json(this.lotOut(l));
    }
    if (sub === 'trace' && method === 'GET') {
      const out = this.lotOut(l);
      const trace: LotTrace = {
        lot: out,
        windowDays: 365,
        harvests: out.harvests.map((h) => ({
          ...h,
          hives: this.harvests
            .find((x) => x.id === h.id)!
            .harvestHives.map((hh) => ({
              hiveId: hh.hiveId,
              hiveName: hh.hiveName,
              deleted: hh.hiveId === null,
              framesTaken: hh.framesTaken,
              honeyAmount: hh.honeyAmount ?? null,
              honeyAmountUnit: hh.honeyAmountUnit,
              treatments: (hh.hiveId ? (this.withdrawalConflicts[hh.hiveId] ?? []) : []).map((c, i) => ({
                actionId: `t${i}`,
                date: c.treatmentDate,
                product: c.product,
                withdrawalPeriodDays: 7,
                withdrawalUntil: c.until,
                conflict: true,
              })),
            })),
        })),
        fillings: out.fillings.map((f) => ({ ...f, stockLeft: f.jarCount })),
      };
      return json(trace);
    }
    if (sub === 'fillings' && method === 'POST') {
      if (this.lotOut(l).needsWithdrawalAck) return json({ statusCode: 409, message: 'withdrawal_unconfirmed' }, 409);
      if (l.closed) return bad('The lot is closed');
      const warnings = new Map<string, StockWarning>();
      for (const line of b.lines as { jarTypeId: string; jarCount: number }[]) {
        const jt = this.jarTypes.find((x) => x.id === line.jarTypeId && !x.archived);
        if (!jt) return bad('Unknown or archived container');
        let product = this.stockItems.find((x) => x.category === 'HONEY' && x.jarTypeId === jt.id && x.honeyType === l.honeyType);
        if (!product) {
          product = stockItem({
            id: this.id('si'),
            name: `${jt.name} ${l.honeyType}`,
            category: 'HONEY',
            unit: 'pcs',
            treatmentProductId: null,
            withdrawalPeriodDays: null,
            honeyType: l.honeyType,
            jarTypeId: jt.id,
            createdAt: this.stamp(),
          });
          this.stockItems.push(product);
        }
        const f: HoneyFilling = {
          id: this.id('f'),
          lotId: l.id,
          jarTypeId: jt.id,
          jarTypeName: jt.name,
          fillWeightG: jt.fillWeightG,
          productItemId: product.id,
          date: String(b.date),
          jarCount: line.jarCount,
          honeyKg: (line.jarCount * jt.fillWeightG) / 1000,
          bestBefore: String(b.bestBefore),
          note: (b.note as string | undefined) ?? null,
          createdAt: this.stamp(),
        };
        l.fillings.push(f);
        jt.inUse = true;
        this.stockMovements.push(
          stockMovement({
            id: this.id('sm'),
            itemId: product.id,
            type: 'ADJUSTMENT',
            quantity: line.jarCount,
            date: f.date,
            lotNumber: l.lotNumber,
            expiryDate: f.bestBefore,
            fillingId: f.id,
            createdAt: this.stamp(),
          }),
        );
        for (const c of jt.components) {
          const it = this.stockItems.find((x) => x.id === c.itemId)!;
          const needed = c.quantity * line.jarCount;
          const available = this.itemOut(it).quantity;
          if (needed > available) {
            const w = warnings.get(it.id) ?? { itemId: it.id, itemName: it.name, unit: it.unit, needed: 0, available };
            w.needed += needed;
            warnings.set(it.id, w);
          }
          this.stockMovements.push(
            stockMovement({ id: this.id('sm'), itemId: it.id, type: 'CONSUMPTION', quantity: -needed, date: f.date, fillingId: f.id, createdAt: this.stamp() }),
          );
        }
      }
      return json({ ...this.lotOut(l), stockWarnings: [...warnings.values()] }, 201);
    }
    return notFound;
  }

  private harvestRoute(method: string, url: URL, p: string[], body: Body | undefined): Response {
    const bad = (message: string) => json({ statusCode: 400, message, error: 'Bad Request' }, 400);
    const id = p[2];
    const sub = p[3];
    const hivesOf = (apiaryId: string, list: unknown): HarvestHive[] | Response => {
      const out: HarvestHive[] = [];
      for (const e of (list ?? []) as { hiveId: string; framesTaken: number }[]) {
        const h = this.hives.find((x) => x.id === e.hiveId && x.apiaryId === apiaryId);
        if (!h) return bad('harvestHives: unknown hive');
        out.push({ id: this.id('hh'), hiveId: h.id, hiveName: h.name, framesTaken: e.framesTaken, honeyAmountUnit: 'kg' });
      }
      return out;
    };
    if (!id && method === 'GET') {
      const apiaryId = this.headers.get('x-apiary-id');
      const from = url.searchParams.get('startDate');
      const to = url.searchParams.get('endDate');
      const list = this.harvests
        .filter((h) => !!this.role(h.apiaryId) && (!apiaryId || h.apiaryId === apiaryId))
        .filter((h) => (from === null || h.date >= from) && (to === null || h.date <= to))
        .sort((a, b) => b.date.localeCompare(a.date) || a.id.localeCompare(b.id));
      return json(list.map((h) => this.harvestListOut(h)));
    }
    if (!id && method === 'POST') {
      const b = body as { apiaryId: string; date: string; harvestHives: unknown; honeyType?: string; notes?: string; clientId?: string };
      const role = this.role(b.apiaryId);
      if (!role) return json({ statusCode: 404, message: 'Not Found' }, 404);
      if (role === 'VIEWER') return json({ statusCode: 403, message: 'Forbidden' }, 403);
      const key = b.clientId === undefined ? undefined : `harvest:${b.apiaryId}:${b.clientId}`;
      const again = this.repeat(key, body, (id) => this.harvestOut(this.harvests.find((x) => x.id === id)!));
      if (again) return again;
      const hives = hivesOf(b.apiaryId, b.harvestHives);
      if (hives instanceof Response) return hives;
      const now = this.stamp();
      const h = harvest({
        id: this.id('hv'),
        apiaryId: b.apiaryId,
        date: b.date,
        honeyType: b.honeyType ?? null,
        notes: b.notes,
        harvestHives: hives,
        createdAt: now,
        updatedAt: now,
      });
      this.harvests.push(h);
      if (key !== undefined) this.clientIds.set(key, { id: h.id, body: JSON.stringify(body) });
      return json(this.harvestOut(h), 201);
    }
    const h = this.harvests.find((x) => x.id === id);
    if (!h || !this.role(h.apiaryId)) return json({ statusCode: 404, message: 'Not Found' }, 404);
    if (method === 'GET' && !sub) return json(this.harvestOut(h));
    if (this.role(h.apiaryId) === 'VIEWER') return json({ statusCode: 403, message: 'Forbidden' }, 403);
    const completed = h.status === 'COMPLETED';
    if (method === 'PUT' && !sub) {
      if (completed) return bad('Cannot edit completed harvest. Reopen it first.');
      const b = body ?? {};
      if ('harvestHives' in b) {
        const hives = hivesOf(h.apiaryId, b.harvestHives);
        if (hives instanceof Response) return hives;
        h.harvestHives = hives;
      }
      if ('honeyType' in b) h.honeyType = (b.honeyType as string | null) ?? null;
      if ('waterContent' in b) h.waterContent = (b.waterContent as number | null) ?? null;
      if ('notes' in b) {
        if (b.notes === null) delete h.notes;
        else h.notes = b.notes as string;
      }
      h.waterContentRating = null;
      this.share(h);
      h.updatedAt = this.stamp();
      return json(this.harvestOut(h));
    }
    if (method === 'PUT' && sub === 'weight') {
      if (completed) return bad('Cannot edit completed harvest. Reopen it first.');
      const b = body as { totalWeight: number; totalWeightUnit?: string };
      h.totalWeight = Math.round(b.totalWeight * 10) / 10;
      h.totalWeightUnit = b.totalWeightUnit ?? 'kg';
      h.status = 'IN_PROGRESS';
      this.share(h);
      h.updatedAt = this.stamp();
      return json(this.harvestOut(h));
    }
    if (method === 'POST' && sub === 'finalize') {
      if (completed) return bad('Harvest is already completed');
      if (h.totalWeight === undefined) return bad('Cannot finalize harvest without total weight');
      h.status = 'COMPLETED';
      for (const hh of h.harvestHives) {
        if (!hh.hiveId || !hh.honeyAmount) continue;
        this.actions.push(
          action({
            id: this.id('x'),
            hiveId: hh.hiveId,
            harvestId: h.id,
            type: 'HARVEST',
            date: h.date,
            details: { type: 'HARVEST', amount: hh.honeyAmount, unit: hh.honeyAmountUnit },
            createdByUserName: this.me.name,
          }),
        );
      }
      h.updatedAt = this.stamp();
      return json(this.harvestOut(h));
    }
    if (method === 'POST' && sub === 'reopen') {
      if (!completed) return bad('Only completed harvests can be reopened');
      this.actions = this.actions.filter((a) => a.harvestId !== h.id);
      h.status = 'IN_PROGRESS';
      h.updatedAt = this.stamp();
      return json(this.harvestOut(h));
    }
    if (method === 'DELETE' && !sub) {
      if (completed) return json({ statusCode: 409, message: 'Cannot delete completed harvest. Reopen it first.' }, 409);
      this.harvests = this.harvests.filter((x) => x !== h);
      return json({ message: 'Harvest deleted successfully' });
    }
    return json({ statusCode: 404, message: 'Not Found' }, 404);
  }

  private route(method: string, url: URL, body: Body | undefined): Response {
    // Decoded per segment, as the module reads path values: an encoded ID finds its record.
    const p = url.pathname.split('/').filter(Boolean).map(decodeURIComponent);
    const notFound = json({ statusCode: 404, message: 'Not Found' }, 404);
    // As the module: the session ends and a page (not JSON) answers.
    if (url.pathname === '/logout' && method === 'POST') {
      this.loggedOut = true;
      return new Response('<!doctype html>', { status: 200, headers: { 'Content-Type': 'text/html; charset=utf-8' } });
    }
    if (p[0] !== 'api') return notFound;
    const [, kind, id] = p;
    if (kind === 'me' && method === 'GET') return json(this.me);

    if (kind === 'apiaries') {
      if (!id && method === 'GET') {
        const list = this.apiaries.map((a) => ({
          ...a,
          hiveCount: this.hives.filter((h) => h.apiaryId === a.id && h.status !== 'ARCHIVED').length,
        }));
        return json({ apiaries: list, pendingMemberships: 0 });
      }
      if (!id && method === 'POST') {
        const a = apiary({ ...(body as Partial<Apiary>), id: this.id('a'), role: 'OWNER', hiveCount: 0 });
        this.apiaries.push(a);
        return json(a, 201);
      }
      const a = this.apiaries.find((x) => x.id === id);
      if (!a) return notFound;
      if (p[3] === 'members') return this.memberRoute(a, method, p[4], body) ?? notFound;
      if (p[3] === 'treatment-lots' && method === 'GET') {
        // As keeperLots in api/inventory.go: EDITOR and OWNER, a productId of at most 256 bytes.
        if (a.role === 'VIEWER') return json({ statusCode: 403, message: 'You have view-only access to this apiary' }, 403);
        const product = url.searchParams.get('productId') ?? '';
        if (!product || product.length > 256) return json({ statusCode: 400, message: 'productId is required' }, 400);
        return json(this.keeperLots[product] ?? { unit: null, lots: [] });
      }
      if (method === 'GET') return json(a);
      if (method === 'PATCH') {
        Object.assign(a, body);
        return json(a);
      }
      if (method === 'DELETE') {
        this.apiaries = this.apiaries.filter((x) => x !== a);
        const gone = new Set(this.hives.filter((h) => h.apiaryId === a.id).map((h) => h.id));
        this.hives = this.hives.filter((h) => !gone.has(h.id));
        this.inspections = this.inspections.filter((i) => !gone.has(i.hiveId));
        return json(a);
      }
    }

    if (kind === 'reports' && id === 'year' && !p[3] && method === 'GET') return this.yearReportRoute(url);

    if (kind === 'directory' && method === 'GET') return json({ helpers: this.helpers, members: this.directory });
    if (kind === 'tasks') return taskRoute(this, method, url, body, (a) => this.role(a));

    if (kind === 'queens') return this.queenRoute(method, p, body);
    if (kind === 'hives') {
      if (!id && method === 'GET') {
        const apiaryId = url.searchParams.get('apiaryId');
        const all = url.searchParams.get('includeInactive') === 'true';
        const archived = url.searchParams.get('includeArchived') !== 'false';
        // Without apiaryId: every apiary the person reaches, as listHives in api/hives.go.
        const at = (h: Hive) => (apiaryId ? h.apiaryId === apiaryId : !!this.role(h.apiaryId));
        const shown = (h: Hive) => (all ? archived || h.status !== 'ARCHIVED' : h.status === 'ACTIVE');
        return json(this.hives.filter((h) => at(h) && shown(h)));
      }
      if (!id && method === 'POST') {
        const h = hive({ ...(body as Partial<Hive>), id: this.id('h') });
        h.inspectionType = this.apiaries.find((a) => a.id === h.apiaryId)?.settings.inspectionType ?? 'data_driven';
        omitNullPlace(h);
        this.hives.push(h);
        return json({ id: h.id, status: h.status }, 201);
      }
      if (id === 'moves' && method === 'POST') return this.moveHives(body);
      const h = this.hives.find((x) => x.id === id);
      if (!h || !this.role(h.apiaryId)) return notFound;
      if (p[3] === 'moves' && !p[4] && method === 'GET') {
        const list = this.moves.filter((m) => m.hiveId === h.id).reverse();
        return json(list.map((m, i) => ({ ...m, latest: i === 0 })));
      }
      if (p[3] === 'moves' && p[4] && method === 'DELETE') return this.undoMove(h, p[4]);
      if (p[3] === 'boxes' && method === 'PUT') {
        const old = h.boxes ?? [];
        h.boxes = (body as unknown as { boxes: BoxInput[] }).boxes.map((b) => ({
          ...b,
          id: b.id ?? this.id('b'),
          addedAt: old.find((o) => o.id === b.id)?.addedAt ?? '2026-10-30T12:00:00.000Z',
          frameSize: FRAME_SIZES.find((f) => f.id === b.frameSizeId),
        }));
        const sum = (l: { frameCount: number }[]) => l.reduce((n, b) => n + b.frameCount, 0);
        if (old.length !== h.boxes.length || sum(old) !== sum(h.boxes)) {
          this.actions.push(
            action({
              id: this.id('x'),
              hiveId: h.id,
              type: 'BOX_CONFIGURATION',
              date: '2026-10-30T12:00:00.000Z',
              notes: 'Box configuration updated',
              details: { type: 'BOX_CONFIGURATION', totalBoxes: h.boxes.length, totalFrames: sum(h.boxes) },
              createdByUserName: null,
            }),
          );
        }
        return json(h);
      }
      if (p[3] === 'split' && method === 'POST') return this.split(h, body);
      if (p[3] === 'splits' && p[4] && method === 'DELETE') {
        return this.undoSplit(h, p[4], url.searchParams.get('force') === 'true');
      }
      if (p[3] === 'permanent' && method === 'DELETE') {
        if (this.role(h.apiaryId) !== 'OWNER') return json({ statusCode: 403, message: 'Forbidden' }, 403);
        this.hives = this.hives.filter((x) => x !== h);
        this.inspections = this.inspections.filter((i) => i.hiveId !== h.id);
        this.actions = this.actions.filter((a) => a.hiveId !== h.id);
        return new Response(null, { status: 204 });
      }
      if (method === 'GET') return json(h);
      if (method === 'PATCH') {
        // settings replace all of them (hiveSettingsInput.settings).
        const days = (body?.settings as Hive['settings'])?.inspection?.frequencyDays;
        if (days !== undefined && !(Number.isInteger(days) && days >= 1 && days <= 365)) {
          return json({ statusCode: 400, message: 'settings.inspection.frequencyDays must be between 1 and 365' }, 400);
        }
        Object.assign(h, body);
        omitNullPlace(h);
        return json(h);
      }
      if (method === 'DELETE') {
        h.status = 'ARCHIVED';
        return json(h);
      }
    }

    if (kind === 'inspections') {
      if (!id && method === 'GET') {
        // listInspections: hiveId, apiaryId, status, startDate and endDate as instants.
        const q = url.searchParams;
        const at = (name: string) => (q.get(name) === null ? undefined : Date.parse(q.get(name)!));
        const [from, to] = [at('startDate'), at('endDate')];
        return json(
          this.inspections.filter(
            (i) =>
              (q.get('hiveId') === null || i.hiveId === q.get('hiveId')) &&
              (q.get('apiaryId') === null || this.inApiary(q.get('apiaryId'), i.hiveId)) &&
              (q.get('status') === null || i.status === q.get('status')) &&
              (from === undefined || Date.parse(i.date) >= from) &&
              (to === undefined || Date.parse(i.date) <= to),
          ),
        );
      }
      if (id === 'status' && p[3] === 'overdue' && method === 'GET') {
        const apiaryId = url.searchParams.get('apiaryId');
        return json(
          this.inspections
            .filter((i) => i.status === 'OVERDUE' && (apiaryId === null || this.inApiary(apiaryId, i.hiveId)))
            .sort((a, b) => a.date.localeCompare(b.date)),
        );
      }
      if (!id && method === 'POST') {
        const b = body as unknown as Omit<Inspection, 'actions'> & { actions?: ActionInput[] };
        // An id of the client: a repeat for the same hive is 200 and changes nothing, else 409.
        const taken = b.id ? this.inspections.find((x) => x.id === b.id) : undefined;
        if (taken && taken.hiveId !== b.hiveId) return json({ statusCode: 409, message: 'taken' }, 409);
        if (taken) return json(created(taken));
        return json(created(this.createInspection(body)), 201);
      }
      const ins = this.inspections.find((x) => x.id === id);
      // The repeat of a delete with its command id (2g-ii-c-ii-b-iii): the tombstone of the module answers it.
      const command = url.searchParams.get('commandId');
      if (!ins && id && method === 'DELETE' && command !== null && this.deletions.get(id) === command) {
        return new Response(`Inspection #${id} has been successfully removed`, { status: 200, headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
      }
      if (!ins) return notFound;
      if (method === 'GET') return json(ins);
      if (method === 'PATCH') {
        const { actions, ifOpen, ifUpdatedAt, ...b } = body as unknown as Partial<Omit<Inspection, 'actions'>> & {
          actions?: ActionInput[];
          ifOpen?: boolean;
          ifUpdatedAt?: string;
        };
        const answer = () => json({ id: ins.id, hiveId: ins.hiveId, status: ins.status, date: ins.date, isAllDay: ins.isAllDay, updatedAt: ins.updatedAt });
        // ifUpdatedAt (2g-ii-c-ii-a): changed since, a repeat of the same is 200, any other change 409.
        if (ifUpdatedAt !== undefined && ifUpdatedAt !== ins.updatedAt) {
          const same =
            actions === undefined &&
            (b.notes === undefined || (b.notes || null) === ins.notes) &&
            (b.date === undefined || Date.parse(b.date) === Date.parse(ins.date)) &&
            (b.status === undefined || b.status === ins.status) &&
            (b.observations === undefined || JSON.stringify({ ...ins.observations, ...b.observations }) === JSON.stringify(ins.observations));
          if (!same) return json({ statusCode: 409, message: 'inspection has changed' }, 409);
          return answer();
        }
        // ifOpen (2g-ii-d): an inspection no longer planned stays; a repeat of the same content is 200, any other change 409.
        if (ifOpen && ins.status !== 'SCHEDULED' && ins.status !== 'OVERDUE') {
          const same =
            (b.status === undefined || b.status === ins.status) &&
            (b.date === undefined || Date.parse(b.date) === Date.parse(ins.date)) &&
            (b.isAllDay === undefined || b.isAllDay === ins.isAllDay) &&
            (b.notes === undefined || (b.notes || null) === ins.notes) &&
            (b.observations === undefined || JSON.stringify({ ...ins.observations, ...b.observations }) === JSON.stringify(ins.observations));
          if (!same) return json({ statusCode: 409, message: 'inspection is no longer planned' }, 409);
          return answer();
        }
        Object.assign(ins, b, { notes: b.notes === undefined ? ins.notes : b.notes || null });
        if (b.observations) ins.score = scoreOf(b.observations);
        if (actions) {
          const h = this.hives.find((x) => x.id === ins.hiveId)!;
          const before = this.frames(ins.actions);
          ins.actions = actions.map((a) => this.stored(a, h, { inspectionId: ins.id, date: ins.date }));
          this.applyFrames(h, this.frames(ins.actions) - before);
          this.recomputeStatus(h);
        }
        ins.updatedAt = this.stamp();
        return answer();
      }
      if (method === 'DELETE') {
        const ifUpdatedAt = url.searchParams.get('ifUpdatedAt');
        if (ifUpdatedAt !== null && ifUpdatedAt !== ins.updatedAt) return json({ statusCode: 409, message: 'inspection has changed' }, 409);
        if (command !== null) this.deletions.set(ins.id, command);
        if (url.searchParams.get('revertFrames') === 'true') {
          this.applyFrames(
            this.hives.find((x) => x.id === ins.hiveId),
            -this.frames(ins.actions),
          );
        }
        this.inspections = this.inspections.filter((x) => x !== ins);
        return new Response(`Inspection #${ins.id} has been successfully removed`, {
          status: 200,
          headers: { 'Content-Type': 'text/plain; charset=utf-8' },
        });
      }
    }

    if (kind === 'today' && id === 'round' && p[3] && method === 'GET') {
      const apiaryId = p[3];
      const a = this.apiaries.find((x) => x.id === apiaryId);
      if (!a) return notFound;
      return json(
        this.rounds[apiaryId] ?? {
          apiary: { id: a.id, name: a.name },
          hives: this.hives
            .filter((h) => h.apiaryId === apiaryId && h.status === 'ACTIVE')
            .map((h) => ({
              id: h.id,
              name: h.name,
              status: 'ok',
              alerts: [],
              last: null,
              lastFeeding: null,
              lastTreatment: null,
              openInspectionId: null,
              doneInspectionId: null,
            })),
        },
      );
    }

    if (kind === 'batch-inspections') return this.batchRoute(method, url, p, body);
    if (kind === 'harvests') return this.harvestRoute(method, url, p, body);

    if (kind === 'quick-checks') {
      if (!id && method === 'GET') {
        const hiveId = url.searchParams.get('hiveId');
        return json(this.quickChecks.filter((q) => hiveId === null || q.hiveId === hiveId).sort((a, b) => b.date.localeCompare(a.date)));
      }
      if (!id && method === 'POST') {
        const b = body as unknown as Omit<QuickCheck, 'createdByUserName'>;
        const taken = b.id ? this.quickChecks.find((q) => q.id === b.id) : undefined;
        if (taken && taken.hiveId !== b.hiveId) return json({ statusCode: 409, message: 'taken' }, 409);
        if (taken) return json(taken);
        const q: QuickCheck = {
          id: b.id ?? this.id('q'),
          hiveId: b.hiveId ?? null,
          apiaryId: b.apiaryId,
          date: b.date,
          note: b.note ?? null,
          tags: b.tags ?? [],
          createdByUserName: this.me.name,
        };
        this.quickChecks.push(q);
        return json(q, 201);
      }
      const q = this.quickChecks.find((x) => x.id === id);
      if (!q) return notFound;
      if (method === 'DELETE') {
        this.quickChecks = this.quickChecks.filter((x) => x !== q);
        return json(null, 204);
      }
    }

    if (kind === 'varroa-counts') return this.varroaCountRoute(method, url, id, body) ?? notFound;
    if (kind === 'varroa') return this.varroaRoute(method, p, body) ?? notFound;

    if (kind === 'frame-sizes' && method === 'GET') return json(FRAME_SIZES);
    if (kind === 'places' && method === 'GET') {
      const q = (url.searchParams.get('q') ?? '').trim().toLowerCase();
      if (q.length < 2 || q.length > 64) return json({ statusCode: 400, message: 'q must be 2 to 64 characters' }, 400);
      return json({ places: this.places.filter((p) => p.name.toLowerCase().startsWith(q)), attribution: 'GeoNames (CC BY 4.0)' });
    }

    if (kind === 'users' && id === 'feed-types') return this.feedTypeRoute(method, url, p[3], body);
    if (kind === 'users' && id === 'keeper-profile' && !p[3]) return this.keeperRoute(method, body);
    if (kind === 'treatment-products') return this.productRoute(method, url, id, body);
    if (kind === 'veterinary-medicines' && method === 'GET') return json(VETERINARY_MEDICINES);
    const receipts = this.attachmentTarget(p);
    if (receipts !== undefined) return this.attachmentRoute(method, receipts, p[5]);
    if (kind === 'inventory' && id === 'items') return this.inventoryRoute(method, url, p, body);
    if (kind === 'honey') return this.honeyRoute(method, url, p, body);

    if (kind === 'actions') {
      if (!id && method === 'GET') {
        // listActions: hiveId, or the apiary as for inspections; type and startDate.
        const q = url.searchParams;
        const hiveIds = q.get('hiveId') !== null ? [q.get('hiveId')!] : this.hives.filter((h) => this.inApiary(q.get('apiaryId'), h.id)).map((h) => h.id);
        const from = q.get('startDate') === null ? undefined : Date.parse(q.get('startDate')!);
        const list = hiveIds
          .flatMap((h) => this.actionsOf(h))
          .filter((a) => (q.get('type') === null || a.type === q.get('type')) && (from === undefined || Date.parse(a.date) >= from));
        return json(list.sort((a, b) => b.date.localeCompare(a.date) || b.id.localeCompare(a.id)));
      }
      if (!id && method === 'POST') {
        const { hiveId, date, clientId, ...input } = body as unknown as ActionInput & { hiveId: string; date?: string; clientId?: string };
        const h = this.hives.find((x) => x.id === hiveId);
        const role = h && this.role(h.apiaryId);
        if (!h || !role) return notFound;
        if (role === 'VIEWER') return json({ statusCode: 403, message: 'You have view-only access to this apiary' }, 403);
        const key = clientId === undefined ? undefined : `action:${this.me.account}:${clientId}`;
        const again = this.repeat(key, body, (id) => this.actions.find((x) => x.id === id));
        if (again) return again;
        if (input.type === 'TREATMENT' && typeof input.details.productId === 'string') {
          const known = [...BUILTIN_PRODUCTS, ...this.treatmentProducts, ...this.keeperProducts].some((x) => x.id === input.details.productId);
          if (!known) return json({ statusCode: 400, message: 'Unknown treatment product', error: 'Bad Request' }, 400);
        }
        const a = this.stored(input, h, { inspectionId: null, date: date ?? '2026-10-30T12:00:00.000Z' });
        this.actions.push(a);
        if (key !== undefined) this.clientIds.set(key, { id: a.id, body: JSON.stringify(body) });
        this.recomputeStatus(h);
        return json(a, 201);
      }
      const hit = this.findAction(id ?? '');
      if (!hit) return notFound;
      const h = this.hives.find((x) => x.id === hit.action.hiveId)!;
      const at = hit.list.findIndex((x) => x.id === hit.action.id);
      if (method === 'PUT' && hit.action.type === 'SPLIT') {
        // updateSplitActionPair: only date and notes; the date goes to the other half and the daughter.
        if (body?.type !== undefined && body.type !== 'SPLIT') return json({ statusCode: 400, message: 'type of a SPLIT action cannot change' }, 400);
        const splitId = hit.action.details?.splitId;
        for (const a of this.actions.filter((x) => x.details?.splitId === splitId)) {
          if (typeof body?.notes === 'string') {
            if (body.notes) a.notes = body.notes;
            else delete a.notes;
          }
          if (typeof body?.date === 'string') a.date = body.date;
        }
        const s = this.splits[String(splitId)];
        const daughter = s && this.hives.find((x) => x.id === s.daughterId);
        if (daughter && typeof body?.date === 'string') {
          daughter.installationDate = body.date;
          s.changedAt = this.stamp();
        }
        return json(this.actions.find((x) => x.id === hit.action.id));
      }
      if (method === 'PUT') {
        const { date, ...input } = body as unknown as ActionInput & { date?: string };
        const next = {
          ...this.stored(input, h, { inspectionId: hit.action.inspectionId ?? null, date: date ?? hit.action.date }),
          id: hit.action.id,
        };
        if (hit.inspection) {
          this.applyFrames(h, this.frames([next]) - this.frames([hit.action]));
          hit.inspection.updatedAt = this.stamp();
        }
        hit.list.splice(at, 1, next);
        this.recomputeStatus(h);
        return json(next);
      }
      if (method === 'DELETE') {
        // DeleteAction: a HARVEST goes only with its harvest while that exists.
        if (hit.action.type === 'HARVEST' && hit.action.harvestId) {
          return json({ statusCode: 409, message: 'A HARVEST action changes only with its harvest' }, 409);
        }
        if (hit.inspection) {
          this.applyFrames(h, -this.frames([hit.action]));
          hit.inspection.updatedAt = this.stamp();
        }
        hit.list.splice(at, 1);
        this.recomputeStatus(h);
        return json({ message: 'Action deleted successfully' });
      }
    }
    return notFound;
  }
}

/**
 * XMLHttpRequest for the upload of receipts (api/attachments.ts): it goes
 * through the fetch of server, reports full progress before the answer
 * and fails like a lost connection where fetch would.
 */
function fakeXHR(server: FakeServer) {
  return class {
    status = 0;
    responseText = '';
    withCredentials = false;
    upload: { onprogress: ((e: { lengthComputable: boolean; loaded: number; total: number }) => void) | null } = { onprogress: null };
    onload: (() => void) | null = null;
    onerror: (() => void) | null = null;
    onabort: (() => void) | null = null;
    private method = 'GET';
    private url = '';
    open(method: string, url: string) {
      this.method = method;
      this.url = url;
    }
    setRequestHeader() {}
    send(body?: FormData) {
      this.upload.onprogress?.({ lengthComputable: true, loaded: 1, total: 2 });
      server.fetch(this.url, { method: this.method, body }).then(
        async (r) => {
          this.upload.onprogress?.({ lengthComputable: true, loaded: 2, total: 2 });
          this.status = r.status;
          this.responseText = await r.text();
          this.onload?.();
        },
        () => this.onerror?.(),
      );
    }
  };
}
