// The record of processing activities (Art. 30 GDPR, /api/v1/privacy/records,
// docs/datenschutz/verzeichnis.md): the core collects its own records and
// the part of every installed module anew on every call. It holds no
// personal data, only the name of the club.
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

export const RECORDS_PATH = `${ADMIN_PATH}/verarbeitungsverzeichnis`;
const BASE = '/api/v1/privacy/records';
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

export interface Register {
  generatedAt: Date;
  lang: RecordsLang;
  clubName: string;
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

export async function getRegister(lang: RecordsLang, signal?: AbortSignal): Promise<Register> {
  const v = await apiCall('GET', `${BASE}?${new URLSearchParams({ lang }).toString()}`, undefined, signal, TIMEOUT_MS);
  if (!isRecord(v) || !isRecord(v.controller) || !isRecord(v.core) || !Array.isArray(v.modules) || !Array.isArray(v.toms)) {
    throw new ApiError(200, 'invalid_response');
  }
  const generatedAt = new Date(typeof v.generated_at === 'string' ? v.generated_at : NaN);
  if (Number.isNaN(generatedAt.getTime()) || typeof v.controller.club_name !== 'string') throw new ApiError(200, 'invalid_response');
  return {
    generatedAt,
    lang: recordsLang(String(v.lang)),
    clubName: v.controller.club_name,
    core: records(v.core.records),
    modules: v.modules.map(toModule),
    toms: v.toms.map(text),
  };
}
