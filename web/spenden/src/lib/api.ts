import type {
  CancelReason,
  CreatedDonor,
  Donation,
  DonationInput,
  Donor,
  DonorAddress,
  Address,
  Exemption,
  ExemptionInput,
  ExemptionStatus,
  ImportAnswers,
  ImportLineError,
  ImportPreview,
  ImportResult,
  MailCounts,
  Me,
  IssuedPage,
  IssueInput,
  Member,
  NumberList,
  Receipt,
  RunPreview,
  RunResult,
  Settings,
  SettingsInput,
  SetupInfo,
  SetupState,
  SimpleProof,
} from '@/types';
import { signIn } from './session';

/**
 * A failed call: the HTTP status, 0 without an answer (no network), the
 * code of {"error":"<code>"} and what some codes carry besides. The UI
 * picks its own text by status and code, never the server's.
 */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code?: string,
    readonly detail: ErrorDetail = {},
  ) {
    super(`HTTP ${status}${code ? ` ${code}` : ''}`);
  }
}

/** What an error of the import carries besides its code. */
export interface ErrorDetail {
  /** invalid_file: the code of the file and its line, if there is one. */
  fileCode?: string;
  line?: number;
  /** import_invalid: the row errors. */
  errors?: ImportLineError[];
  errorCount?: number;
  /** already_imported: the import and when it was taken. */
  importId?: string;
  createdAt?: string;
  /** The field a 400 of a donation names (amount_cents, in_kind.age, …). */
  field?: string;
}

async function failure(resp: Response): Promise<ApiError> {
  if (!(resp.headers.get('Content-Type') ?? '').includes('json')) return new ApiError(resp.status);
  try {
    const body = (await resp.json()) as Record<string, unknown>;
    const str = (v: unknown) => (typeof v === 'string' ? v : undefined);
    const num = (v: unknown) => (typeof v === 'number' ? v : undefined);
    return new ApiError(resp.status, str(body.error), {
      fileCode: str(body.code),
      line: num(body.line),
      errors: Array.isArray(body.errors) ? (body.errors as ImportLineError[]) : undefined,
      errorCount: num(body.error_count),
      importId: str(body.import_id),
      createdAt: str(body.created_at),
      field: str(body.field),
    });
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

/**
 * The one fetch of the UI, same origin, so writes carry the Origin of the
 * module the server checks. A 401 starts the sign-in.
 */
export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const resp = await send(method, path, body, 'application/json');
  if (resp.status === 204 || !(resp.headers.get('Content-Type') ?? '').includes('json')) return undefined as T;
  return (await resp.json()) as T;
}

/**
 * A call whose answer is a page to print (a receipt, a proof, the list of
 * numbers): the body as Blob, never parsed, never in the query cache, with
 * the headers X-Receipt-Id (or X-Proof-Id), X-Receipt-Number and
 * X-Receipt-Hints (comma-separated). A POST unless method says GET.
 */
export async function requestBlob(path: string, body: unknown, method: 'POST' | 'GET' = 'POST'): Promise<IssuedPage> {
  const resp = await send(method, path, method === 'GET' ? undefined : body, 'text/html');
  let blob: Blob;
  try {
    blob = await resp.blob();
  } catch {
    throw new ApiError(0);
  }
  const hints = (resp.headers.get('X-Receipt-Hints') ?? '')
    .split(',')
    .map((h) => h.trim())
    .filter(Boolean);
  return { blob, id: resp.headers.get('X-Receipt-Id') ?? resp.headers.get('X-Proof-Id'), number: resp.headers.get('X-Receipt-Number'), hints };
}

/** The answer of a revocation. */
export interface Revoked {
  receipt: Receipt;
  hints: string[];
}

/** The body of a preview or an issue for the server: the subject flat, recipient and replaces_id only if set. */
function issueBody(input: IssueInput, confirm: boolean): Record<string, unknown> {
  return {
    ...input.subject,
    ...(input.kind ? { kind: input.kind } : {}),
    ...(input.recipient ? { recipient: input.recipient } : {}),
    ...(input.replaces_id ? { replaces_id: input.replaces_id } : {}),
    ...(confirm ? { confirm: true, liability_ack: true } : {}),
  };
}

const receiptPath = (input: IssueInput) => ('donation_id' in input.subject ? '/api/receipts' : '/api/receipts/collective');

/** A created donor and whether it was new (201) or there already (200, a member). */
export interface DonorCreated {
  donor: CreatedDonor;
  created: boolean;
}

async function createDonor(body: { member: string } | { name: string; address: Address | null }): Promise<DonorCreated> {
  const resp = await send('POST', '/api/donors', body, 'application/json');
  return { donor: (await resp.json()) as CreatedDonor, created: resp.status === 201 };
}

const id = (s: string) => encodeURIComponent(s);

export const api = {
  me: () => request<Me>('GET', '/api/me'),
  settings: () => request<Settings>('GET', '/api/settings'),
  putSettings: (s: SettingsInput) => request<Settings>('PUT', '/api/settings', s),
  mailCounts: () => request<MailCounts>('GET', '/api/settings/mail'),
  /** The name of the club at the core; null when it has none or does not answer. */
  coreClub: () => request<{ name: string | null }>('GET', '/api/settings/core-club'),
  confirmBackup: () => request<Settings>('POST', '/api/settings/backup-confirmed', { confirm: true }),
  setup: () => request<SetupInfo>('GET', '/api/setup'),
  putSetup: (state: Exclude<SetupState, 'open'>) => request<SetupInfo>('PUT', '/api/setup', { state }),
  exemptions: () => request<Exemption[]>('GET', '/api/exemptions'),
  exemptionStatus: () => request<ExemptionStatus>('GET', '/api/exemptions/status'),
  createExemption: (e: ExemptionInput) => request<Exemption>('POST', '/api/exemptions', e),
  deleteExemption: (eid: string) => request<void>('DELETE', `/api/exemptions/${id(eid)}`),
  members: () => request<Member[]>('GET', '/api/members'),
  donors: () => request<Donor[]>('GET', '/api/donors'),
  donor: (did: string) => request<Donor>('GET', `/api/donors/${id(did)}`),
  createMemberDonor: (member: string) => createDonor({ member }),
  createExternalDonor: (name: string, address: Address | null) => createDonor({ name, address }),
  updateDonor: (did: string, name: string, address: Address | null) => request<Donor>('PUT', `/api/donors/${id(did)}`, { name, address }),
  deleteDonor: (did: string) => request<void>('DELETE', `/api/donors/${id(did)}`),
  /** The full address; the server writes ADDRESS_SHOWN. Never through the query cache. */
  donorAddress: (did: string) => request<DonorAddress>('GET', `/api/donors/${id(did)}/address`),
  /** The donations of a year, of a donor, or both. */
  donations: (year: number | null, donorId?: string) => {
    const q = new URLSearchParams();
    if (year !== null) q.set('year', String(year));
    if (donorId) q.set('donor_id', donorId);
    return request<Donation[]>('GET', `/api/donations?${q}`);
  },
  createDonation: (d: DonationInput) => request<Donation>('POST', '/api/donations', d),
  cancelDonation: (did: string, reason: CancelReason) => request<Donation>('POST', `/api/donations/${id(did)}/cancel`, { reason }),
  previewImport: (file: string) => request<ImportPreview>('POST', '/api/imports/preview', { file }),
  runImport: (file: string, digest: string, answers: ImportAnswers) => request<ImportResult>('POST', '/api/imports', { file, digest, answers }),
  /** The receipts of a year, of a donor, or both. */
  receipts: (year: number | null, donorId?: string) => {
    const q = new URLSearchParams();
    if (year !== null) q.set('year', String(year));
    if (donorId) q.set('donor_id', donorId);
    return request<Receipt[]>('GET', `/api/receipts?${q}`);
  },
  /** The page without a number; saves nothing. */
  previewReceipt: (input: IssueInput) => requestBlob(`${receiptPath(input)}/preview`, issueBody(input, false)),
  /** Issues the receipt; only after both boxes (confirm, liability_ack). */
  issueReceipt: (input: IssueInput) => requestBlob(receiptPath(input), issueBody(input, true)),
  /** Prints valid receipts; one printed before comes as duplicate ("Zweitschrift"). */
  printReceipts: (ids: readonly string[]) => requestBlob('/api/receipts/print', { ids, confirm: true }),
  /** The reason is only sent, never shown. */
  revokeReceipt: (rid: string, reason: string) => request<Revoked>('POST', `/api/receipts/${id(rid)}/revoke`, { reason, confirm: true }),
  /** Who a run of a year would reach; the names of missing[] stay in the state of the page. */
  runPreview: (year: number) => request<RunPreview>('POST', '/api/receipts/runs/preview', { year }),
  /** One part of a run: at most 500 donors; manual only for donors whose address was entered by hand. */
  run: (year: number, manual: Record<string, Address>) =>
    request<RunResult>('POST', '/api/receipts/runs', { year, confirm: true, liability_ack: true, manual }),
  /** The simplified proof of a donation without number; saves nothing. */
  previewProof: (donationId: string) => requestBlob('/api/simple-proofs/preview', { donation_id: donationId }),
  /** Issues the simplified proof; its id comes as X-Proof-Id. */
  issueProof: (donationId: string) => requestBlob('/api/simple-proofs', { donation_id: donationId, confirm: true }),
  /** The duplicate ("Zweitschrift") of a simplified proof. */
  printProof: (pid: string) => requestBlob(`/api/simple-proofs/${id(pid)}/print`, { confirm: true }),
  proofs: (year: number) => request<SimpleProof[]>('GET', `/api/simple-proofs?year=${year}`),
  numbers: (year: number) => request<NumberList>('GET', `/api/receipts/numbers?year=${year}`),
  printNumbers: (year: number) => requestBlob(`/api/receipts/numbers/print?year=${year}`, undefined, 'GET'),
  restoreAck: (restoredAt: string, nextNumbers: Record<string, number>) =>
    request<Settings>('POST', '/api/receipts/restore-ack', { restored_at: restoredAt, next_numbers: nextNumbers, confirm: true }),
};
