// The AI provider of the assistants (/api/v1/ai, docs/datenschutz/ki.md).
// Needs core.ai.manage; changes, removal and the test need a freshly
// confirmed session (403 reauth_required). The core never sends the API
// key back, only whether one is set, and it checks every address itself.
import { CLUB_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/ai';

export const AI_PATH = `${CLUB_PATH}/ki`;

export const RIGHT_AI_MANAGE = 'core.ai.manage';

/** Country of a provider in the club's own network. */
export const COUNTRY_LOCAL = 'local';

export const SAFEGUARDS = ['adequacy', 'scc'] as const;
export type Safeguard = (typeof SAFEGUARDS)[number];

/** Outcomes of a failed test; anything else counts as 'provider_error'. */
export const TEST_ERRORS = ['timeout', 'provider_error', 'invalid', 'too_large', 'busy'] as const;
export type TestErrorCode = (typeof TEST_ERRORS)[number];

export interface AiSettings {
  baseURL: string;
  model: string;
  tasks: string[];
  /** ISO 3166 code or COUNTRY_LOCAL. */
  country: string;
  recipient: string;
  /** '' within the EU/EEA and for COUNTRY_LOCAL. */
  safeguard: Safeguard | '';
  processorContract: boolean;
  apiKeySet: boolean;
  /** A key is stored but cannot be decrypted; the AI is off. */
  keyUnreadable: boolean;
}

/** What GET returns: the setup (null without one) and the lists of the core. */
export interface AiState {
  settings: AiSettings | null;
  availableTasks: string[];
  eeaCountries: string[];
}

/**
 * What the page saves. apiKey: undefined keeps the stored key, a text
 * replaces it, null removes it.
 */
export interface AiInput extends Omit<AiSettings, 'apiKeySet' | 'keyUnreadable'> {
  apiKey?: string | null;
}

export interface AiTestResult {
  model: string;
  durationMs: number;
}

const isString = (v: unknown): v is string => typeof v === 'string';
const isStrings = (v: unknown): v is string[] => Array.isArray(v) && v.every(isString);

export function toAiState(body: unknown): AiState {
  const b = (body ?? {}) as Record<string, unknown>;
  if (!isStrings(b.available_tasks) || !isStrings(b.eea_countries)) throw new ApiError(200, 'invalid_response');
  const lists = { availableTasks: b.available_tasks, eeaCountries: b.eea_countries };
  if (b.configured === false) return { settings: null, ...lists };
  if (
    b.configured !== true ||
    !isString(b.base_url) ||
    !isString(b.model) ||
    !isStrings(b.tasks) ||
    !isString(b.country) ||
    !isString(b.recipient) ||
    !(b.safeguard === '' || SAFEGUARDS.includes(b.safeguard as Safeguard)) ||
    typeof b.processor_contract !== 'boolean' ||
    typeof b.api_key_set !== 'boolean' ||
    typeof b.key_unreadable !== 'boolean'
  ) {
    throw new ApiError(200, 'invalid_response');
  }
  return {
    settings: {
      baseURL: b.base_url,
      model: b.model,
      tasks: b.tasks,
      country: b.country,
      recipient: b.recipient,
      safeguard: b.safeguard as Safeguard | '',
      processorContract: b.processor_contract,
      apiKeySet: b.api_key_set,
      keyUnreadable: b.key_unreadable,
    },
    ...lists,
  };
}

export async function getAi(signal?: AbortSignal): Promise<AiState> {
  return toAiState(await apiCall('GET', BASE, undefined, signal));
}

/** Saves the setup. 400 with fields.api_key 'rehost' when the address points to another service and the key would go there. */
export async function saveAi(input: AiInput): Promise<AiState> {
  const body: Record<string, unknown> = {
    base_url: input.baseURL,
    model: input.model,
    tasks: input.tasks,
    country: input.country,
    recipient: input.recipient,
    safeguard: input.safeguard,
    processor_contract: input.processorContract,
  };
  if (input.apiKey !== undefined) body.api_key = input.apiKey;
  const s = toAiState(await apiCall('PUT', BASE, body));
  if (!s.settings) throw new ApiError(200, 'invalid_response');
  return s;
}

export async function deleteAi(): Promise<void> {
  await apiCall('DELETE', BASE);
}

/**
 * Tests the stored setup with a fixed text without personal data. Throws
 * ApiError 502 with one of TEST_ERRORS, or 409 not_configured or
 * key_unreadable. A call may take up to 60 seconds, so the timeout is longer.
 */
export async function testAi(): Promise<AiTestResult> {
  const b = ((await apiCall('POST', `${BASE}/test`, undefined, undefined, 75_000)) ?? {}) as Record<string, unknown>;
  if (b.ok !== true || !isString(b.model) || typeof b.duration_ms !== 'number') throw new ApiError(200, 'invalid_response');
  return { model: b.model, durationMs: b.duration_ms };
}

/** The code of a failed test, or undefined for other errors. */
export function testErrorCode(err: unknown): TestErrorCode | undefined {
  if (!(err instanceof ApiError) || err.status !== 502) return undefined;
  return TEST_ERRORS.includes(err.code as TestErrorCode) ? (err.code as TestErrorCode) : 'provider_error';
}

/** Region codes the core does not take as a country (groups, test codes). */
const NOT_COUNTRIES = new Set(['EU', 'EZ', 'QO', 'UN', 'XA', 'XB', 'ZZ']);

/**
 * ISO 3166 codes with their names in language, sorted by name. The names
 * come from the browser (Intl.DisplayNames); old codes that stand for
 * another one (UK for GB) are left out.
 */
export function countryOptions(language: string): { code: string; name: string }[] {
  const names = new Intl.DisplayNames([language], { type: 'region', fallback: 'none' });
  const out: { code: string; name: string }[] = [];
  for (let a = 65; a <= 90; a++) {
    for (let b = 65; b <= 90; b++) {
      const code = String.fromCharCode(a, b);
      if (NOT_COUNTRIES.has(code)) continue;
      const name = names.of(code);
      if (!name || Intl.getCanonicalLocales(`und-${code}`)[0] !== `und-${code}`) continue;
      out.push({ code, name });
    }
  }
  const collator = new Intl.Collator(language);
  return out.sort((x, y) => collator.compare(x.name, y.name));
}
