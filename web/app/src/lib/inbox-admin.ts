// The inbox for the board (/api/v1/inbox/admin, docs/postfach.md): print
// list, postal, documents with their protocol, delivering a PDF and the
// consent from a paper form. Every call needs core.inbox.manage in the core.
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError, parseRetryAfter } from './auth';
import type { ByLang } from './notifications';

const BASE = '/api/v1/inbox/admin';

export const RIGHT_INBOX_MANAGE = 'core.inbox.manage';

export const INBOX_ADMIN_PATH = `${ADMIN_PATH}/postfach`;
export const PRINT_LIST_PATH = `${INBOX_ADMIN_PATH}/druckliste`;
export const DELIVER_PATH = `${INBOX_ADMIN_PATH}/zustellen`;
/** ?mitglied=<id> preselects one member in the wizard. */
export const MEMBER_PARAM = 'mitglied';

/** The source of documents the board delivers in the UI ("Vom Vorstand"). */
export const BOARD_SOURCE = 'core.board';

export function protocolPath(documentId: string): string {
  return `${INBOX_ADMIN_PATH}/${encodeURIComponent(documentId)}`;
}

/** The PDF for the board; never counts as opened, goes into the audit log. */
export function documentFileUrl(documentId: string): string {
  return `${BASE}/documents/${encodeURIComponent(documentId)}/file`;
}

export type Reason = 'no_account' | 'no_consent' | 'unopened';

/** A delivery as the board sees it: on the print list or in a protocol. */
export interface AdminDelivery {
  id: string;
  documentId: string;
  memberId: string;
  /** Both empty once the member was erased. */
  givenName: string;
  familyName: string;
  title: ByLang;
  filename: string;
  way: 'digital' | 'print';
  reason?: Reason;
  deliveredAt: Date;
  hintAt?: Date;
  openedAt?: Date;
  listedAt?: Date;
  postalAt?: Date;
}

export interface DocumentSummary {
  id: string;
  source: string;
  kind: string;
  title: ByLang;
  createdAt: Date;
  recipients: number;
  digital: number;
  print: number;
  opened: number;
  postalOpen: number;
}

export interface DocumentInfo {
  id: string;
  source: string;
  kind: string;
  title: ByLang;
  filename: string;
  size: number;
  sha256: string;
  printAfterDays: number;
  createdAt: Date;
  /** YYYY-MM-DD */
  retainUntil: string;
}

export interface Protocol {
  document: DocumentInfo;
  deliveries: AdminDelivery[];
}

export interface Preview {
  digital: number;
  noAccount: number;
  noConsent: number;
}

export interface MemberConsent {
  given: boolean;
  since?: Date;
  by?: 'self' | 'admin';
}

/** Whom a delivery reaches: all active members or one member. */
export type Recipients = { members: 'active' } | { member: string };

export const KINDS = ['invitation', 'notice', 'confirmation', 'other'] as const;
export type Kind = (typeof KINDS)[number];
export const RETAIN_YEARS = [3, 6, 10] as const;
export const DEFAULT_PRINT_AFTER_DAYS = 7;
export const MAX_PRINT_AFTER_DAYS = 30;
export const MAX_TITLE_LENGTH = 120;
export const MAX_FILE_SIZE = 10 * 1024 * 1024;
const MAX_FILENAME_LENGTH = 100;

export interface DeliverMeta {
  to: Recipients;
  kind: Kind;
  /** One text in the language of the UI. */
  title: ByLang;
  filename: string;
  /** A UUID per run of the wizard: a repeat creates nothing twice. */
  key: string;
  retainYears: number;
  printAfterDays: number;
}

export interface Delivered {
  id: string;
  digital: number;
  print: number;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function date(v: unknown): Date | undefined {
  if (typeof v !== 'string') return undefined;
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? undefined : d;
}

function count(v: unknown): number {
  return typeof v === 'number' && Number.isFinite(v) && v >= 0 ? v : 0;
}

function byLang(v: unknown): ByLang | undefined {
  if (!isRecord(v)) return undefined;
  const out: ByLang = {};
  for (const [lang, s] of Object.entries(v)) {
    if (typeof s === 'string' && s !== '') out[lang] = s;
  }
  return Object.keys(out).length > 0 ? out : undefined;
}

const REASONS: Reason[] = ['no_account', 'no_consent', 'unopened'];

function toDelivery(v: unknown): AdminDelivery | undefined {
  if (!isRecord(v) || typeof v.id !== 'string' || typeof v.documentId !== 'string') return undefined;
  const deliveredAt = date(v.deliveredAt);
  if (!deliveredAt) return undefined;
  const d: AdminDelivery = {
    id: v.id,
    documentId: v.documentId,
    memberId: typeof v.memberId === 'string' ? v.memberId : '',
    givenName: typeof v.givenName === 'string' ? v.givenName : '',
    familyName: typeof v.familyName === 'string' ? v.familyName : '',
    title: byLang(v.title) ?? {},
    filename: typeof v.filename === 'string' ? v.filename : '',
    way: v.way === 'print' ? 'print' : 'digital',
    deliveredAt,
  };
  if (REASONS.includes(v.reason as Reason)) d.reason = v.reason as Reason;
  for (const k of ['hintAt', 'openedAt', 'listedAt', 'postalAt'] as const) {
    const at = date(v[k]);
    if (at) d[k] = at;
  }
  return d;
}

function items(body: unknown, key: string): unknown[] {
  if (!isRecord(body) || !Array.isArray(body[key])) throw new ApiError(200, 'invalid_response');
  return body[key];
}

/** Reads GET …/print-list; entries that do not fit are left out. */
export function parsePrintList(body: unknown): AdminDelivery[] {
  return items(body, 'items')
    .map(toDelivery)
    .filter((d): d is AdminDelivery => d !== undefined);
}

export async function getPrintList(signal?: AbortSignal): Promise<AdminDelivery[]> {
  return parsePrintList(await apiCall('GET', `${BASE}/print-list`, undefined, signal));
}

/** Records that the letter of a print list entry went out. */
export async function markPostal(deliveryId: string): Promise<void> {
  await apiCall('POST', `${BASE}/deliveries/${encodeURIComponent(deliveryId)}/postal`);
}

function toSummary(v: unknown): DocumentSummary | undefined {
  if (!isRecord(v) || typeof v.id !== 'string' || typeof v.source !== 'string') return undefined;
  const createdAt = date(v.createdAt);
  if (!createdAt) return undefined;
  return {
    id: v.id,
    source: v.source,
    kind: typeof v.kind === 'string' ? v.kind : '',
    title: byLang(v.title) ?? {},
    createdAt,
    recipients: count(v.recipients),
    digital: count(v.digital),
    print: count(v.print),
    opened: count(v.opened),
    postalOpen: count(v.postalOpen),
  };
}

export function parseDocuments(body: unknown): DocumentSummary[] {
  return items(body, 'items')
    .map(toSummary)
    .filter((d): d is DocumentSummary => d !== undefined);
}

export async function listDocuments(signal?: AbortSignal): Promise<DocumentSummary[]> {
  return parseDocuments(await apiCall('GET', `${BASE}/documents`, undefined, signal));
}

export function parseProtocol(body: unknown): Protocol {
  if (!isRecord(body) || !isRecord(body.document)) throw new ApiError(200, 'invalid_response');
  const d = body.document;
  const createdAt = date(d.createdAt);
  if (typeof d.id !== 'string' || !createdAt) throw new ApiError(200, 'invalid_response');
  return {
    document: {
      id: d.id,
      source: typeof d.source === 'string' ? d.source : '',
      kind: typeof d.kind === 'string' ? d.kind : '',
      title: byLang(d.title) ?? {},
      filename: typeof d.filename === 'string' ? d.filename : '',
      size: count(d.size),
      sha256: typeof d.sha256 === 'string' ? d.sha256 : '',
      printAfterDays: count(d.printAfterDays),
      createdAt,
      retainUntil: typeof d.retainUntil === 'string' ? d.retainUntil : '',
    },
    deliveries: items(body, 'deliveries')
      .map(toDelivery)
      .filter((x): x is AdminDelivery => x !== undefined),
  };
}

export async function getProtocol(documentId: string, signal?: AbortSignal): Promise<Protocol> {
  return parseProtocol(await apiCall('GET', `${BASE}/documents/${encodeURIComponent(documentId)}/protocol`, undefined, signal));
}

/** Counts only: who would get a delivery to `to` digitally, who by post and why. */
export async function previewRecipients(to: Recipients, signal?: AbortSignal): Promise<Preview> {
  const body = await apiCall('POST', `${BASE}/recipients`, to, signal);
  if (!isRecord(body)) throw new ApiError(200, 'invalid_response');
  return { digital: count(body.digital), noAccount: count(body.noAccount), noConsent: count(body.noConsent) };
}

export function parseMemberConsent(body: unknown): MemberConsent {
  if (!isRecord(body) || typeof body.given !== 'boolean') throw new ApiError(200, 'invalid_response');
  const c: MemberConsent = { given: body.given };
  const since = date(body.since);
  if (since) c.since = since;
  if (body.by === 'self' || body.by === 'admin') c.by = body.by;
  return c;
}

export async function getMemberConsent(memberId: string, signal?: AbortSignal): Promise<MemberConsent> {
  return parseMemberConsent(await apiCall('GET', `${BASE}/members/${encodeURIComponent(memberId)}/consent`, undefined, signal));
}

/** Records the consent from a paper form, or its withdrawal. */
export async function setMemberConsent(memberId: string, given: boolean): Promise<MemberConsent> {
  return parseMemberConsent(await apiCall('PUT', `${BASE}/members/${encodeURIComponent(memberId)}/consent`, { given }));
}

export type FileProblem = 'type' | 'size' | 'empty';

/** What the browser can check before the upload: the ending and the size. */
export function checkFile(file: { name: string; size: number }): FileProblem | undefined {
  if (!/\.pdf$/i.test(file.name)) return 'type';
  if (file.size === 0) return 'empty';
  if (file.size > MAX_FILE_SIZE) return 'size';
  return undefined;
}

/** The file name for the core: at most 100 characters, ending in .pdf. */
export function uploadFilename(name: string): string {
  const chars = [...name.replace(/[\\/]/g, '_')];
  if (chars.length <= MAX_FILENAME_LENGTH) return chars.join('');
  return `${chars.slice(0, MAX_FILENAME_LENGTH - 4).join('')}.pdf`;
}

/** A random UUIDv4 as the idempotency key of one run of the wizard. */
export function newKey(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID();
  const b = crypto.getRandomValues(new Uint8Array(16));
  b[6] = (b[6]! & 0x0f) | 0x40;
  b[8] = (b[8]! & 0x3f) | 0x80;
  const h = [...b].map((x) => x.toString(16).padStart(2, '0')).join('');
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

const UPLOAD_TIMEOUT_MS = 120_000;

/**
 * Delivers the PDF (multipart: meta, then file). Needs a freshly confirmed
 * session (403 reauth_required, see useReauth). Throws ApiError like apiCall.
 */
export async function deliverDocument(meta: DeliverMeta, file: Blob): Promise<Delivered> {
  const form = new FormData();
  form.append(
    'meta',
    new Blob(
      [
        JSON.stringify({
          to: meta.to,
          kind: meta.kind,
          title: meta.title,
          filename: meta.filename,
          key: meta.key,
          retain_years: meta.retainYears,
          print_after_days: meta.printAfterDays,
        }),
      ],
      { type: 'application/json' },
    ),
  );
  form.append('file', file, meta.filename);
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), UPLOAD_TIMEOUT_MS);
  try {
    let res: Response;
    try {
      res = await fetch(`${BASE}/documents`, {
        method: 'POST',
        headers: { Accept: 'application/json' },
        body: form,
        credentials: 'same-origin',
        signal: controller.signal,
      });
    } catch {
      throw new ApiError(0, 'network');
    }
    let data: unknown = null;
    try {
      data = await res.json();
    } catch {
      // handled below
    }
    if (!res.ok) {
      const err = (isRecord(data) ? data : {}) as { error?: unknown; fields?: unknown };
      throw new ApiError(
        res.status,
        typeof err.error === 'string' ? err.error : 'http',
        isRecord(err.fields) ? (err.fields as Record<string, string>) : {},
        parseRetryAfter(res.headers?.get('Retry-After')),
      );
    }
    if (!isRecord(data) || typeof data.id !== 'string') throw new ApiError(res.status, 'invalid_response');
    return { id: data.id, digital: count(data.digital), print: count(data.print) };
  } finally {
    clearTimeout(timer);
  }
}

/** The draft of "Later": only in the session of this tab, never the file or the key. */
export const DRAFT_KEY = 'vos.inbox-deliver.draft';

export interface Draft {
  title: string;
  kind: Kind;
  /** The member the wizard was opened for; "" for all active members. */
  memberId: string;
  retainYears: number;
  printAfterDays: number;
}

/** The draft, checked again; undefined if there is none or it is unusable. */
export function readDraft(): Draft | undefined {
  try {
    const raw = window.sessionStorage.getItem(DRAFT_KEY);
    if (!raw) return undefined;
    const v = JSON.parse(raw) as Record<string, unknown>;
    if (typeof v !== 'object' || v === null) return undefined;
    const days = typeof v.printAfterDays === 'number' ? Math.trunc(v.printAfterDays) : DEFAULT_PRINT_AFTER_DAYS;
    return {
      title: typeof v.title === 'string' ? v.title.slice(0, MAX_TITLE_LENGTH) : '',
      kind: KINDS.includes(v.kind as Kind) ? (v.kind as Kind) : 'invitation',
      memberId: typeof v.memberId === 'string' ? v.memberId : '',
      retainYears: RETAIN_YEARS.includes(v.retainYears as (typeof RETAIN_YEARS)[number]) ? (v.retainYears as number) : RETAIN_YEARS[0],
      printAfterDays: days >= 0 && days <= MAX_PRINT_AFTER_DAYS ? days : DEFAULT_PRINT_AFTER_DAYS,
    };
  } catch {
    return undefined;
  }
}

/** Keeps the draft, or drops it with null. */
export function writeDraft(d: Draft | null): void {
  try {
    if (d) window.sessionStorage.setItem(DRAFT_KEY, JSON.stringify(d));
    else window.sessionStorage.removeItem(DRAFT_KEY);
  } catch {
    // Without storage the draft is just gone.
  }
}

/** The wizard for the target of a draft: the same member, or all. */
export function draftPath(d: Pick<Draft, 'memberId'>): string {
  return d.memberId ? `${DELIVER_PATH}?${MEMBER_PARAM}=${encodeURIComponent(d.memberId)}` : DELIVER_PATH;
}

/** The open letters of the print list from the counts of the documents, without names. */
export async function countPrintOpen(signal?: AbortSignal): Promise<number> {
  const docs = await listDocuments(signal);
  return docs.reduce((n, d) => n + d.postalOpen, 0);
}
