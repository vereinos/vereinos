// The record of processing activities (Art. 30 GDPR, /api/v1/privacy/records,
// docs/datenschutz/verzeichnis.md): the core collects its own records and
// the part of every installed module anew on every call. Its head holds the
// name of the club and the details of the controller, which name persons
// (/api/v1/privacy/controller, same right).
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

export const RECORDS_PATH = `${ADMIN_PATH}/verarbeitungsverzeichnis`;
const BASE = '/api/v1/privacy/records';
const CONTROLLER = '/api/v1/privacy/controller';
/** The core asks the modules for up to 30 seconds; the request waits longer. */
const TIMEOUT_MS = 45_000;

export type RecordsLang = 'de' | 'en';
export type ModuleStatus = 'ok' | 'unreachable' | 'invalid' | 'too_large';
const STATUSES: readonly ModuleStatus[] = ['ok', 'unreachable', 'invalid', 'too_large'];

export interface RecordText {
  de: string;
  en: string;
}

export interface ProcessingRecord {
  id: string;
  storage: string;
  purpose: RecordText;
  dataCategories: RecordText;
  dataSubjects: RecordText;
  legalBasis: RecordText;
  retention: RecordText;
  recipients: RecordText;
}

export interface ModulePart {
  id: string;
  name: string;
  status: ModuleStatus;
  records: ProcessingRecord[];
}

/** What the head of the register can lack, in the order of the core. */
export type MissingKey = 'club_name' | 'address' | 'representation' | 'contact' | 'dpo';
export const MISSING_KEYS: readonly MissingKey[] = ['club_name', 'address', 'representation', 'contact', 'dpo'];

/** The details of the controller (Art. 30(1)(a) GDPR); '' is not given. */
export interface ControllerDetails {
  address: string;
  representation: string;
  contact: string;
  /** null until someone says whether the club has a data protection officer. */
  dpoAppointed: boolean | null;
  /** Only set while dpoAppointed is true. */
  dpoContact: string;
}

export interface Register {
  generatedAt: Date;
  lang: RecordsLang;
  clubName: string;
  controller: ControllerDetails;
  missing: MissingKey[];
  core: ProcessingRecord[];
  /** Sorted by name. */
  modules: ModulePart[];
  toms: RecordText[];
}

/** The language of the register for a language of the page: English or German. */
export function recordsLang(language: string): RecordsLang {
  return language === 'en' ? 'en' : 'de';
}

export function downloadUrl(format: 'md' | 'json', lang: RecordsLang): string {
  return `${BASE}/download?${new URLSearchParams({ format, lang }).toString()}`;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function text(v: unknown): RecordText {
  if (!isRecord(v) || typeof v.de !== 'string' || typeof v.en !== 'string') throw new ApiError(200, 'invalid_response');
  return { de: v.de, en: v.en };
}

function toRecord(v: unknown): ProcessingRecord {
  if (!isRecord(v) || typeof v.id !== 'string' || typeof v.storage !== 'string') throw new ApiError(200, 'invalid_response');
  return {
    id: v.id,
    storage: v.storage,
    purpose: text(v.purpose),
    dataCategories: text(v.data_categories),
    dataSubjects: text(v.data_subjects),
    legalBasis: text(v.legal_basis),
    retention: text(v.retention),
    recipients: text(v.recipients),
  };
}

function records(v: unknown): ProcessingRecord[] {
  if (v === null || v === undefined) return [];
  if (!Array.isArray(v)) throw new ApiError(200, 'invalid_response');
  return v.map(toRecord);
}

function toModule(v: unknown): ModulePart {
  if (!isRecord(v) || typeof v.id !== 'string' || typeof v.name !== 'string' || !STATUSES.includes(v.status as ModuleStatus)) {
    throw new ApiError(200, 'invalid_response');
  }
  return { id: v.id, name: v.name, status: v.status as ModuleStatus, records: records(v.records) };
}

function str(v: unknown): string {
  if (typeof v !== 'string') throw new ApiError(200, 'invalid_response');
  return v;
}

function toController(v: unknown): ControllerDetails {
  if (!isRecord(v) || (v.dpo_appointed !== null && typeof v.dpo_appointed !== 'boolean')) throw new ApiError(200, 'invalid_response');
  return {
    address: str(v.address),
    representation: str(v.representation),
    contact: str(v.contact),
    dpoAppointed: v.dpo_appointed,
    dpoContact: str(v.dpo_contact),
  };
}

/** What the head lacks, as the core computes it; for showing a save at once. */
export function missingOf(clubName: string, c: ControllerDetails): MissingKey[] {
  const given: Record<MissingKey, boolean> = {
    club_name: clubName.trim() !== '',
    address: c.address.trim() !== '',
    representation: c.representation.trim() !== '',
    contact: c.contact.trim() !== '',
    dpo: c.dpoAppointed !== null,
  };
  return MISSING_KEYS.filter((k) => !given[k]);
}

/**
 * Saves the details of the controller and returns what the core stored
 * (trimmed; the officer's contact empty unless one is designated). A 400
 * "invalid" carries field codes: address, representation, contact, dpo_contact.
 */
export async function putController(c: ControllerDetails): Promise<ControllerDetails> {
  return toController(
    await apiCall('PUT', CONTROLLER, {
      address: c.address,
      representation: c.representation,
      contact: c.contact,
      dpo_appointed: c.dpoAppointed,
      dpo_contact: c.dpoAppointed ? c.dpoContact : '',
    }),
  );
}

export async function getRegister(lang: RecordsLang, signal?: AbortSignal): Promise<Register> {
  const v = await apiCall('GET', `${BASE}?${new URLSearchParams({ lang }).toString()}`, undefined, signal, TIMEOUT_MS);
  if (!isRecord(v) || !isRecord(v.controller) || !isRecord(v.core) || !Array.isArray(v.modules) || !Array.isArray(v.toms)) {
    throw new ApiError(200, 'invalid_response');
  }
  const generatedAt = new Date(typeof v.generated_at === 'string' ? v.generated_at : NaN);
  if (Number.isNaN(generatedAt.getTime()) || typeof v.controller.club_name !== 'string') throw new ApiError(200, 'invalid_response');
  const missing: unknown = v.controller.missing;
  if (!Array.isArray(missing)) throw new ApiError(200, 'invalid_response');
  return {
    generatedAt,
    lang: recordsLang(String(v.lang)),
    clubName: v.controller.club_name,
    controller: toController(v.controller),
    missing: MISSING_KEYS.filter((k) => missing.includes(k)),
    core: records(v.core.records),
    modules: v.modules.map(toModule),
    toms: v.toms.map(text),
  };
}
