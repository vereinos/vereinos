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
  Me,
  Member,
  Settings,
  SettingsInput,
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
    });
  } catch {
    return new ApiError(resp.status);
  }
}

/**
 * The one fetch of the UI, same origin, so writes carry the Origin of the
 * module the server checks. A 401 starts the sign-in.
 */
export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  let resp: Response;
  try {
    resp = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: body === undefined ? { Accept: 'application/json' } : { Accept: 'application/json', 'Content-Type': 'application/json' },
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
  if (resp.status === 204 || !(resp.headers.get('Content-Type') ?? '').includes('json')) return undefined as T;
  return (await resp.json()) as T;
}

/** A created donor and whether it was new (201) or there already (200, a member). */
export interface DonorCreated {
  donor: CreatedDonor;
  created: boolean;
}

async function createDonor(body: { member: string } | { name: string; address: Address | null }): Promise<DonorCreated> {
  let resp: Response;
  try {
    resp = await fetch('/api/donors', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0);
  }
  if (resp.status === 401) {
    signIn();
    throw new ApiError(401, 'unauthorized');
  }
  if (!resp.ok) throw await failure(resp);
  return { donor: (await resp.json()) as CreatedDonor, created: resp.status === 201 };
}

const id = (s: string) => encodeURIComponent(s);

export const api = {
  me: () => request<Me>('GET', '/api/me'),
  settings: () => request<Settings>('GET', '/api/settings'),
  putSettings: (s: SettingsInput) => request<Settings>('PUT', '/api/settings', s),
  confirmBackup: () => request<Settings>('POST', '/api/settings/backup-confirmed', { confirm: true }),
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
};
