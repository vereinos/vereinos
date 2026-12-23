// Optional details of members (/api/v1/members/fields, docs/mitglieder.md
// "Angaben zu Mitgliedern"): which fields the club has turned on, the hint
// on the member list and the suggestion for a membership number. Values
// stay in memory; only the hint's "Later" is kept in sessionStorage, never
// a value.
import { CLUB_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/members';

export const MEMBER_FIELDS_PATH = `${CLUB_PATH}/angaben-mitglieder`;

/** The optional fields in the order of the forms; the names are those of the API. */
export const DETAIL_FIELDS = [
  'member_number',
  'email',
  'phone',
  'street',
  'postal_code',
  'city',
  'country',
  'birth_date',
] as const;
export type DetailField = (typeof DETAIL_FIELDS)[number];

/** Values of the optional fields; "" means none. */
export type Details = Partial<Record<DetailField, string>>;

export const RIGHT_BIRTHDATE = 'core.members.birthdate';

export const isDetailField = (v: unknown): v is DetailField => DETAIL_FIELDS.includes(v as DetailField);

function invalid(): never {
  throw new ApiError(200, 'invalid_response');
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);

function toFieldList(v: unknown): DetailField[] {
  if (!Array.isArray(v) || !v.every(isDetailField)) invalid();
  return DETAIL_FIELDS.filter((f) => v.includes(f));
}

export interface FieldConfig {
  /** Turned-on fields in form order. */
  fields: DetailField[];
  /** The account may read and write the date of birth. */
  birthDateAllowed: boolean;
}

export async function getMemberFields(signal?: AbortSignal): Promise<FieldConfig> {
  const body = await apiCall('GET', `${BASE}/fields`, undefined, signal);
  if (!isRecord(body) || typeof body.birth_date_allowed !== 'boolean') invalid();
  return { fields: toFieldList(body.fields), birthDateAllowed: body.birth_date_allowed };
}

/** The fields a form shows: the turned-on ones, the date of birth only with the right. */
export function formFields(cfg: FieldConfig): DetailField[] {
  return cfg.fields.filter((f) => f !== 'birth_date' || cfg.birthDateAllowed);
}

export interface FieldsChange {
  fields: DetailField[];
  enabled: DetailField[];
  disabled: DetailField[];
  /** Members who lose (or in a dry run would lose) a value. */
  affected: number;
}

/**
 * Turns on exactly fields. With dryRun nothing changes and the answer says
 * how many members would lose a value; turning fields off for real needs a
 * freshly confirmed session (403 reauth_required, see useReauth).
 */
export async function setMemberFields(fields: DetailField[], dryRun: boolean): Promise<FieldsChange> {
  const body = await apiCall('PUT', `${BASE}/fields`, { fields, dry_run: dryRun });
  if (!isRecord(body) || typeof body.affected !== 'number') invalid();
  return {
    fields: toFieldList(body.fields),
    enabled: toFieldList(body.enabled),
    disabled: toFieldList(body.disabled),
    affected: body.affected,
  };
}

/** Turns fields on and leaves all others as they are, whatever happened since they were read. */
export async function enableMemberFields(fields: readonly DetailField[]): Promise<void> {
  await apiCall('POST', `${BASE}/fields/enable`, { fields });
}

export const FIELDS_WIZARD_STATES = ['open', 'later', 'dismissed', 'done'] as const;
export type FieldsWizardState = (typeof FIELDS_WIZARD_STATES)[number];

function toWizard(body: unknown): FieldsWizardState {
  if (!isRecord(body) || !FIELDS_WIZARD_STATES.includes(body.state as FieldsWizardState)) invalid();
  return body.state as FieldsWizardState;
}

export async function getFieldsWizard(signal?: AbortSignal): Promise<FieldsWizardState> {
  return toWizard(await apiCall('GET', `${BASE}/fields/wizard`, undefined, signal));
}

export async function saveFieldsWizard(state: FieldsWizardState): Promise<FieldsWizardState> {
  return toWizard(await apiCall('PUT', `${BASE}/fields/wizard`, { state }));
}

/** The suggested membership number for a new member; "" if the core has none. */
export async function nextMemberNumber(signal?: AbortSignal): Promise<string> {
  const body = await apiCall('GET', `${BASE}/next-number`, undefined, signal);
  if (!isRecord(body) || typeof body.number !== 'string') invalid();
  return body.number;
}

/**
 * "Later" on the hint hides it until the next sign-in: the core keeps
 * "later" for the club, this tab remembers that the person postponed it.
 */
const LATER_KEY = 'vos.memberFields.later';

export function postponedThisSession(): boolean {
  try {
    return window.sessionStorage.getItem(LATER_KEY) === '1';
  } catch {
    return false;
  }
}

export function postponeThisSession(): void {
  try {
    window.sessionStorage.setItem(LATER_KEY, '1');
  } catch {
    // Without storage the hint shows again on the next visit.
  }
}
