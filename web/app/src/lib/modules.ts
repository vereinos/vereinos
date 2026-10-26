// The module overview (/api/v1/modules): state and resource usage from
// vos-supervisor, joined with what the core knows (sign-in, address,
// circuit breaker). Only reads; needs core.system.read (docs/supervisor.md).
import { ADMIN_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/modules';

export const MODULES_PATH = `${ADMIN_PATH}/module`;

/** States of a module; each has a text under modules.states.<state>. */
export const MODULE_STATES = ['running', 'starting', 'stopped', 'failing', 'unknown'] as const;
export type ModuleState = (typeof MODULE_STATES)[number];

/** "off": no supervisor_socket; "unavailable": the supervisor did not answer. */
export type SupervisorState = 'ok' | 'off' | 'unavailable';

export interface ModuleResources {
  memoryLimitMB: number;
  cpuLimit: number;
  /** null while unknown. */
  memoryUsedBytes: number | null;
  /** Relative to one CPU core, as Docker reports it; null while unknown. */
  cpuPercent: number | null;
}

export interface ModuleInfo {
  id: string;
  /** By language; may be empty. */
  name: Record<string, string>;
  /** '' when unknown. */
  version: string;
  /** Run by the supervisor; otherwise only registered in the core. */
  managed: boolean;
  installedAt: string | null;
  state: ModuleState;
  /** The module has an OIDC client, so members can sign in to it. */
  signIn: boolean;
  /** Where its surface opens; null if the core does not serve one. */
  url: string | null;
  /** Its surface failed several times in a row (circuit breaker open). */
  disturbed: boolean;
  /** null for modules the supervisor does not run. */
  resources: ModuleResources | null;
}

export interface ModuleOverview {
  supervisor: SupervisorState;
  modules: ModuleInfo[];
}

const isString = (v: unknown): v is string => typeof v === 'string';
const isCount = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v) && v >= 0;

function invalid(): never {
  throw new ApiError(200, 'invalid_response');
}

function toResources(v: unknown): ModuleResources | null {
  if (v === null) return null;
  const r = (v ?? {}) as Record<string, unknown>;
  if (
    !isCount(r.memory_limit_mb) ||
    !isCount(r.cpu_limit) ||
    (r.memory_used_bytes !== null && !isCount(r.memory_used_bytes)) ||
    (r.cpu_percent !== null && !isCount(r.cpu_percent))
  ) {
    invalid();
  }
  return {
    memoryLimitMB: r.memory_limit_mb,
    cpuLimit: r.cpu_limit,
    memoryUsedBytes: r.memory_used_bytes as number | null,
    cpuPercent: r.cpu_percent as number | null,
  };
}

/** Only http(s) addresses become links. */
function toURL(v: unknown): string | null {
  if (!isString(v)) return null;
  try {
    const u = new URL(v);
    return u.protocol === 'https:' || u.protocol === 'http:' ? u.href : null;
  } catch {
    return null;
  }
}

function toModule(v: unknown): ModuleInfo {
  const m = (v ?? {}) as Record<string, unknown>;
  const name = (m.name ?? {}) as Record<string, unknown>;
  if (
    !isString(m.id) ||
    typeof name !== 'object' ||
    !Object.values(name).every(isString) ||
    !isString(m.version) ||
    typeof m.managed !== 'boolean' ||
    (m.installed_at !== null && (!isString(m.installed_at) || Number.isNaN(Date.parse(m.installed_at)))) ||
    !isString(m.state) ||
    typeof m.sign_in !== 'boolean' ||
    typeof m.disturbed !== 'boolean'
  ) {
    invalid();
  }
  return {
    id: m.id,
    name: name as Record<string, string>,
    version: m.version,
    managed: m.managed,
    installedAt: m.installed_at as string | null,
    // A state a newer core knows is shown as "unknown".
    state: (MODULE_STATES as readonly string[]).includes(m.state) ? (m.state as ModuleState) : 'unknown',
    signIn: m.sign_in,
    url: toURL(m.url),
    disturbed: m.disturbed,
    resources: toResources(m.resources),
  };
}

export function toOverview(body: unknown): ModuleOverview {
  const b = (body ?? {}) as Record<string, unknown>;
  if ((b.supervisor !== 'ok' && b.supervisor !== 'off' && b.supervisor !== 'unavailable') || !Array.isArray(b.modules)) {
    invalid();
  }
  return { supervisor: b.supervisor, modules: b.modules.map(toModule) };
}

/** The modules with their state; 403 without core.system.read. */
export async function getModules(signal?: AbortSignal): Promise<ModuleOverview> {
  return toOverview(await apiCall('GET', BASE, undefined, signal));
}

/** The name in the language of the UI, else English, else the ID. */
export function moduleName(m: Pick<ModuleInfo, 'id' | 'name'>, language: string): string {
  return m.name[language] || m.name.en || m.id;
}
