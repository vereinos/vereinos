import type {
  AuditReport,
  ChargeHistory,
  DepartmentReport,
  FeeRate,
  FeeRateInput,
  FeeType,
  Me,
  ItemKey,
  ManualMethod,
  Member,
  MemberReduction,
  MemberReductionInput,
  OpenItemPage,
  OpenItemState,
  Payer,
  PayMethod,
  Preview,
  Reduction,
  ReductionInput,
  RunResult,
  Settings,
  SettingsInput,
  SetupInfo,
  SetupState,
  CoreClub,
  Creditor,
  CreditorInput,
  Collection,
  CollectionItem,
  CollectionPreview,
  Mandate,
  MandateChange,
  NewMandate,
  Prenotice,
  PrintLang,
  RestoreStatus,
  ReturnInput,
} from '@/types';
import { signIn } from './session';

/**
 * A failed call: the HTTP status, 0 without an answer (no network), and
 * the code of {"error":"<code>"} if there was one. The UI picks its own
 * text by status and code, never the server's.
 */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code?: string,
    /** The reference of the mandate that has the IBAN already (409 iban_exists). */
    readonly reference?: string,
  ) {
    super(`HTTP ${status}${code ? ` ${code}` : ''}`);
  }
}

async function failure(resp: Response): Promise<ApiError> {
  if (!(resp.headers.get('Content-Type') ?? '').includes('json')) return new ApiError(resp.status);
  try {
    const body = (await resp.json()) as { error?: unknown; reference?: unknown };
    return new ApiError(
      resp.status,
      typeof body.error === 'string' ? body.error : undefined,
      typeof body.reference === 'string' ? body.reference : undefined,
    );
  } catch {
    return new ApiError(resp.status);
  }
}

async function send(method: string, path: string, body: unknown, accept: string): Promise<Response> {
  let resp: Response;
  try {
    resp = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: body === undefined ? { Accept: accept } : { Accept: accept, 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0);
  }
  if (resp.status === 401) {
    signIn();
    throw new ApiError(401, 'unauthorized');
  }
  if (!resp.ok) throw await failure(resp);
  return resp;
}

/** The one fetch of the UI. A 401 starts the sign-in. */
export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const resp = await send(method, path, body, 'application/json');
  if (resp.status === 204 || !(resp.headers.get('Content-Type') ?? '').includes('json')) return undefined as T;
  return (await resp.json()) as T;
}

export interface OpenItemQuery {
  within?: string;
  state: OpenItemState;
  department?: string;
  feeType?: string;
  member?: string;
  after?: string;
  limit?: number;
}

/**
 * A POST whose answer is a file (a page to print, the file for the bank):
 * the body as Blob, never parsed, never cached by the query client.
 */
export async function requestBlob(path: string, body: unknown): Promise<Blob> {
  return (await fileOf(await send('POST', path, body, '*/*'))).blob;
}

/** A file from the server with the name its Content-Disposition gives (null without). */
export interface Download {
  blob: Blob;
  name: string | null;
}

/** A GET whose answer is a file to save; handled as requestBlob. */
export async function getBlob(path: string): Promise<Download> {
  return fileOf(await send('GET', path, undefined, '*/*'));
}

/** A POST whose answer is a file to save, with its name. */
export async function requestFile(path: string, body: unknown): Promise<Download> {
  return fileOf(await send('POST', path, body, '*/*'));
}

async function fileOf(resp: Response): Promise<Download> {
  let blob: Blob;
  try {
    blob = await resp.blob();
  } catch {
    throw new ApiError(0);
  }
  return { blob, name: dispositionName(resp.headers.get('Content-Disposition')) };
}

/**
 * The file name of a Content-Disposition as Go's mime.FormatMediaType
 * writes it (filename=token, filename="…" or filename*=utf-8''…),
 * without any path; null without one.
 */
export function dispositionName(header: string | null): string | null {
  if (!header) return null;
  let name: string | null = null;
  const ext = /filename\*\s*=\s*utf-8''([^;]+)/i.exec(header);
  if (ext) {
    try {
      name = decodeURIComponent(ext[1]!.trim());
    } catch {
      name = null;
    }
  }
  if (name === null) {
    const plain = /filename\s*=\s*(?:"((?:[^"\\]|\\.)*)"|([^;\s]+))/i.exec(header);
    if (plain) name = plain[1] !== undefined ? plain[1].replace(/\\(.)/g, '$1') : plain[2]!;
  }
  const base = name?.split(/[\\/]/).pop()?.trim() ?? '';
  return base === '' || base === '.' || base === '..' ? null : base;
}

const q = (params: Record<string, string | number | readonly string[] | undefined>) => {
  const s = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (Array.isArray(v)) for (const x of v) s.append(k, x);
    else if (v !== undefined && v !== '') s.set(k, String(v));
  }
  return s.toString();
};

export const api = {
  me: () => request<Me>('GET', '/api/me'),
  feeTypes: () => request<FeeType[]>('GET', '/api/fee-types'),
  members: () => request<Member[]>('GET', '/api/members'),
  feeRates: () => request<FeeRate[]>('GET', '/api/fee-rates'),
  createFeeRate: (r: FeeRateInput) => request<FeeRate>('POST', '/api/fee-rates', r),
  updateFeeRate: (id: string, r: FeeRateInput) => request<FeeRate>('PUT', `/api/fee-rates/${encodeURIComponent(id)}`, r),
  deleteFeeRate: (id: string) => request<void>('DELETE', `/api/fee-rates/${encodeURIComponent(id)}`),
  reductions: () => request<Reduction[]>('GET', '/api/reductions'),
  createReduction: (r: ReductionInput) => request<Reduction>('POST', '/api/reductions', r),
  updateReduction: (id: string, r: ReductionInput) => request<Reduction>('PUT', `/api/reductions/${encodeURIComponent(id)}`, r),
  deleteReduction: (id: string) => request<void>('DELETE', `/api/reductions/${encodeURIComponent(id)}`),
  memberReductions: () => request<MemberReduction[]>('GET', '/api/member-reductions'),
  createMemberReduction: (m: MemberReductionInput) => request<MemberReduction>('POST', '/api/member-reductions', m),
  updateMemberReduction: (id: string, m: MemberReductionInput) =>
    request<MemberReduction>('PUT', `/api/member-reductions/${encodeURIComponent(id)}`, m),
  deleteMemberReduction: (id: string) => request<void>('DELETE', `/api/member-reductions/${encodeURIComponent(id)}`),
  payers: () => request<Payer[]>('GET', '/api/payers'),
  putPayer: (member: string, p: { payer_member: string | null; method: PayMethod }) =>
    request<Payer>('PUT', `/api/payers/${encodeURIComponent(member)}`, p),
  deletePayer: (member: string) => request<void>('DELETE', `/api/payers/${encodeURIComponent(member)}`),
  openItems: (o: OpenItemQuery) =>
    request<OpenItemPage>(
      'GET',
      `/api/open-items?${q({ state: o.state, within: o.within, department: o.department, fee_type_id: o.feeType, member: o.member, after: o.after, limit: o.limit })}`,
    ),
  chargeHistory: (k: ItemKey) =>
    request<ChargeHistory>('GET', `/api/charge-history?${q({ member: k.member, fee_type_id: k.feeType, period: k.period })}`),
  createPayment: (p: { charge_id: string; amount_cents: number; paid_on: string; method: ManualMethod; note: string | null }) =>
    request<unknown>('POST', '/api/payments', p),
  cancelCharge: (id: string) => request<unknown>('POST', `/api/charges/${encodeURIComponent(id)}/cancel`, {}),
  correctCharge: (id: string, c: { amount_cents: number; due_on?: string }) =>
    request<unknown>('POST', `/api/charges/${encodeURIComponent(id)}/correct`, c),
  offset: (o: { from_charge_id: string; to_charge_id: string; amount_cents: number }) => request<unknown>('POST', '/api/offsets', o),
  refund: (r: { charge_id: string; amount_cents: number; paid_on: string }) => request<unknown>('POST', '/api/refunds', r),
  settings: () => request<Settings>('GET', '/api/settings'),
  putSettings: (s: SettingsInput) => request<SettingsInput>('PUT', '/api/settings', s),
  putCreditor: (c: CreditorInput) => request<Creditor>('PUT', '/api/settings/creditor', c),
  /** The name of the club at the core; null when it has none or does not answer. */
  coreClub: () => request<CoreClub>('GET', '/api/settings/core-club'),
  setup: () => request<SetupInfo>('GET', '/api/setup'),
  putSetup: (state: Exclude<SetupState, 'open'>) => request<SetupInfo>('PUT', '/api/setup', { state }),
  preview: (period: string) => request<Preview>('POST', '/api/charge-runs/preview', { period }),
  run: (period: string, expect: { count: number; total_cents: number }) =>
    request<RunResult>('POST', '/api/charge-runs', { period, expect }),
  mandates: () => request<Mandate[]>('GET', '/api/mandates'),
  mandate: (id: string) => request<Mandate>('GET', `/api/mandates/${encodeURIComponent(id)}`),
  createMandate: (m: NewMandate) => request<Mandate>('POST', '/api/mandates', m),
  changeMandate: (id: string, c: MandateChange) => request<Mandate>('PATCH', `/api/mandates/${encodeURIComponent(id)}`, c),
  putMandatePayers: (id: string, members: string[]) => request<Mandate>('PUT', `/api/mandates/${encodeURIComponent(id)}/payers`, { members }),
  revokeMandate: (id: string, on: string) => request<Mandate>('POST', `/api/mandates/${encodeURIComponent(id)}/revoke`, { on }),
  /** The full IBAN; the server writes IBAN_SHOWN first. */
  showIBAN: (id: string) => request<{ iban: string }>('POST', `/api/mandates/${encodeURIComponent(id)}/iban`, {}),
  prenotices: (id: string) => request<Prenotice[]>('GET', `/api/mandates/${encodeURIComponent(id)}/prenotices`),
  mandateForm: (id: string, lang: PrintLang) => requestBlob(`/api/mandates/${encodeURIComponent(id)}/form`, { lang }),
  holderReport: (id: string, lang: PrintLang) => requestBlob(`/api/mandates/${encodeURIComponent(id)}/holder-report`, { lang }),
  /** recollect: the returned items to take again, each as recollect=<id>. */
  collectionPreview: (date: string, recollect: readonly string[] = []) => {
    const query = q({ date, recollect });
    return request<CollectionPreview>('GET', query ? `/api/collections/preview?${query}` : '/api/collections/preview');
  },
  createCollection: (c: { collection_date: string; creditor_confirmed_at?: string; recollect_item_ids?: string[] }) =>
    request<Collection>('POST', '/api/collections', c),
  collections: () => request<Collection[]>('GET', '/api/collections'),
  collection: (id: string) => request<Collection>('GET', `/api/collections/${encodeURIComponent(id)}`),
  collectionFile: (id: string) => requestBlob(`/api/collections/${encodeURIComponent(id)}/file`, { confirm: true }),
  collectionState: (id: string, to: 'SUBMITTED' | 'DISCARDED' | 'BOOKED') =>
    request<Collection>('POST', `/api/collections/${encodeURIComponent(id)}/state`, { to }),
  /** REJECTED only with the bank statement checked: nothing was debited. */
  rejectCollection: (id: string) =>
    request<Collection>('POST', `/api/collections/${encodeURIComponent(id)}/state`, { to: 'REJECTED', statement_checked: true }),
  returnItem: (id: string, r: ReturnInput) =>
    request<{ item: CollectionItem; fee_charge_id: string | null }>('POST', `/api/collection-items/${encodeURIComponent(id)}/return`, r),
  /** The list of pre-notifications of the collection on collection_date; recollect_item_ids only when ticked. */
  prenoticeList: (l: { collection_date: string; format: 'html' | 'csv'; lang: PrintLang; recollect_item_ids?: string[] }) =>
    requestFile('/api/prenotices/list', l),
  /** since: RFC 3339; without, since the latest collection. */
  auditReport: (since?: string) => {
    const query = q({ since });
    return request<AuditReport>('GET', query ? `/api/audit-report?${query}` : '/api/audit-report');
  },
  auditReportCSV: (since: string | undefined, lang: PrintLang) => getBlob(`/api/audit-report/csv?${q({ since, lang })}`),
  departmentReport: (within: string) => request<DepartmentReport>('GET', `/api/department-report?${q({ within })}`),
  departmentReportCSV: (within: string, lang: PrintLang) => getBlob(`/api/department-report/csv?${q({ within, lang })}`),
  departmentReportPrint: (within: string, lang: PrintLang) => getBlob(`/api/department-report/print?${q({ within, lang })}`),
  restoreAck: (restoredAt: string) => request<RestoreStatus>('POST', '/api/collections/restore-ack', { restored_at: restoredAt }),
};
