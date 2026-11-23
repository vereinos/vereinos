import type {
  ChargeHistory,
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
  Creditor,
  CreditorInput,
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
  ) {
    super(`HTTP ${status}${code ? ` ${code}` : ''}`);
  }
}

async function errorCode(resp: Response): Promise<string | undefined> {
  if (!(resp.headers.get('Content-Type') ?? '').includes('json')) return undefined;
  try {
    const body = (await resp.json()) as { error?: unknown };
    return typeof body.error === 'string' ? body.error : undefined;
  } catch {
    return undefined;
  }
}

/** The one fetch of the UI. A 401 starts the sign-in. */
export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  let resp: Response;
  try {
    resp = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: body === undefined ? { Accept: 'application/json' } : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0);
  }
  if (resp.status === 401) {
    signIn();
    throw new ApiError(401, 'unauthorized');
  }
  if (!resp.ok) throw new ApiError(resp.status, await errorCode(resp));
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

const q = (params: Record<string, string | number | undefined>) => {
  const s = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== '') s.set(k, String(v));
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
  setup: () => request<SetupInfo>('GET', '/api/setup'),
  putSetup: (state: Exclude<SetupState, 'open'>) => request<SetupInfo>('PUT', '/api/setup', { state }),
  preview: (period: string) => request<Preview>('POST', '/api/charge-runs/preview', { period }),
  run: (period: string, expect: { count: number; total_cents: number }) =>
    request<RunResult>('POST', '/api/charge-runs', { period, expect }),
};
