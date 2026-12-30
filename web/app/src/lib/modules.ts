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

/**
 * Phase of an unfinished update: "updating" while it is interrupted,
 * "restore_pending" while the backup from before it waits to be restored.
 */
export type ModuleUpdate = '' | 'updating' | 'restore_pending';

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
  /** '' unless an update of the module is unfinished. */
  update: ModuleUpdate;
  /** The way back to the version before the last update; null without one. */
  rollback: ModuleRollback | null;
  /** The setup wizard of a module with provides.setup; undefined without one. */
  setup?: ModuleSetup;
  /** The publisher the supervisor binds the module to; '' for one it does not run. */
  publisher: string;
  /** What the pages may say about where the installed version comes from. */
  origin: ModuleOrigin;
  /** The stored manifest needs a newer VereinOS. */
  tooNew: boolean;
  /** What the module asks for, has allowed and uses now. */
  capabilities: ModuleCapabilities;
  /** Why offline is not effective although asked for, or runs on the grace period. */
  offlineHint: OfflineHint;
  /** The lists that give it an identifier of members on an import, with the consent for each. */
  importConsents: ImportConsent[];
}

export const CONSENT_STATES = ['missing', 'given', 'changed'] as const;
/** missing also while VereinOS cannot check where the module comes from. */
export type ConsentState = (typeof CONSENT_STATES)[number];

/** A list with members and what the text of its consent names. */
export interface ImportConsent {
  kind: string;
  name: Record<string, string>;
  fields: { name: Record<string, string>; member: boolean }[];
  /** Goes back with the consent: it is for exactly this text. */
  shownSha256: string;
  state: ConsentState;
}

/**
 * Where a module comes from: "project" from the catalog of the project,
 * "publisher" from the catalog of another publisher, "manual" installed by
 * hand on the server, "unknown" when VereinOS cannot check it.
 */
export const MODULE_ORIGINS = ['project', 'publisher', 'manual', 'unknown'] as const;
export type ModuleOrigin = (typeof MODULE_ORIGINS)[number];

/** The capabilities a module may ask for in its manifest (contract 2). */
export const CAPABILITIES = ['offline', 'wasm'] as const;
export type Capability = (typeof CAPABILITIES)[number];

export interface ModuleCapabilities {
  requested: Capability[];
  granted: Capability[];
  effective: Capability[];
}

/**
 * "grace": the takeover after the core update still checks where the
 * module comes from, offline runs meanwhile; "lapsed": it could not
 * check in time, offline is off; "not_from_catalog": the module is not
 * known to come from the catalog of the project (origin tells more).
 */
export type OfflineHint = '' | 'grace' | 'lapsed' | 'not_from_catalog';

/** The grace period of the takeover of the offline mode, while it matters. */
export interface CapabilityGrace {
  until: string;
  expired: boolean;
  /** The modules it concerns. */
  modules: string[];
}

/**
 * The way back of a module: "interrupted" takes back an unfinished
 * update, "completed" goes back from a finished one, until "until".
 */
export interface ModuleRollback {
  kind: 'interrupted' | 'completed';
  /** The version it goes back to. */
  version: string;
  /** The module gets back its data from before the update: what changed since is lost. */
  withData: boolean;
  /** When the update began (ISO 8601). */
  since: string;
  /** Until when it is possible (ISO 8601); null for an interrupted update. */
  until: string | null;
}

/** States of a setup wizard; "unknown" while the module has not answered validly. */
export const SETUP_STATES = ['open', 'later', 'dismissed', 'done', 'unknown'] as const;
export type SetupState = (typeof SETUP_STATES)[number];

export interface ModuleSetup {
  state: SetupState;
  /** Where the wizard opens; null without its right. */
  url: string | null;
  /** The account holds the right of the wizard. */
  allowed: boolean;
}

/**
 * Whether the core can read the key file of the backups, which the
 * supervisor reads as well before an update: "missing" (no file),
 * "unreadable" (no permission), "invalid" (refused otherwise).
 */
export type BackupKeyState = 'ok' | 'missing' | 'unreadable' | 'invalid';

export interface ModuleOverview {
  supervisor: SupervisorState;
  /** undefined when the core does not tell. */
  backupKey?: BackupKeyState;
  modules: ModuleInfo[];
  /** null when it does not matter, also from an older core. */
  capabilityGrace: CapabilityGrace | null;
  /** The modules whose offline mode the takeover kept. */
  grandfathered: string[];
}

const BACKUP_KEY_STATES: readonly string[] = ['ok', 'missing', 'unreadable', 'invalid'];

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

/** A state a newer core knows counts as "unknown"; without the right there is no address. */
function toSetup(v: unknown): ModuleSetup | undefined {
  if (v === undefined || v === null) return undefined;
  const s = v as Record<string, unknown>;
  if (typeof s !== 'object' || !isString(s.state) || typeof s.allowed !== 'boolean') invalid();
  return {
    state: (SETUP_STATES as readonly string[]).includes(s.state) ? (s.state as SetupState) : 'unknown',
    url: s.allowed ? toURL(s.url) : null,
    allowed: s.allowed,
  };
}

/** A missing phase is none (older core); one this UI does not know blocks like "updating". */
function toUpdate(v: unknown): ModuleUpdate {
  if (v === undefined || v === '') return '';
  return v === 'restore_pending' ? v : 'updating';
}

const isTime = (v: unknown): v is string => isString(v) && !Number.isNaN(Date.parse(v));

/** A kind a newer core knows offers no way back here. */
function toRollback(v: unknown): ModuleRollback | null {
  if (v === undefined || v === null) return null;
  const r = v as Record<string, unknown>;
  if (
    typeof r !== 'object' ||
    !isString(r.kind) ||
    !isString(r.version) ||
    typeof r.with_data !== 'boolean' ||
    !isTime(r.since) ||
    !isString(r.until)
  ) {
    invalid();
  }
  if (r.kind === 'interrupted') return { kind: r.kind, version: r.version, withData: r.with_data, since: r.since, until: null };
  if (r.kind === 'completed' && isTime(r.until)) {
    return { kind: r.kind, version: r.version, withData: r.with_data, since: r.since, until: r.until };
  }
  return null;
}

const OFFLINE_HINTS: readonly string[] = ['grace', 'lapsed', 'not_from_catalog'];

/** Known capabilities only, in their order; one a newer core knows is left out. */
function toCapabilities(v: unknown): Capability[] {
  if (v === undefined || v === null) return [];
  if (!isStrings(v)) invalid();
  return CAPABILITIES.filter((c) => v.includes(c));
}

function toModuleCapabilities(v: unknown): ModuleCapabilities {
  const c = (v ?? {}) as Record<string, unknown>;
  return { requested: toCapabilities(c.requested), granted: toCapabilities(c.granted), effective: toCapabilities(c.effective) };
}

function toGrace(v: unknown): CapabilityGrace | null {
  if (v === undefined || v === null) return null;
  const g = v as Record<string, unknown>;
  if (typeof g !== 'object' || !isTime(g.until) || typeof g.expired !== 'boolean' || !isStrings(g.modules)) invalid();
  return { until: g.until, expired: g.expired, modules: g.modules };
}

export function toModule(v: unknown): ModuleInfo {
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
    update: toUpdate(m.update),
    rollback: toRollback(m.rollback),
    setup: toSetup(m.setup),
    // An older core sends none of these.
    publisher: isString(m.publisher) ? m.publisher : '',
    origin: (MODULE_ORIGINS as readonly unknown[]).includes(m.origin) ? (m.origin as ModuleOrigin) : 'unknown',
    tooNew: m.too_new === true,
    capabilities: toModuleCapabilities(m.capabilities),
    offlineHint: isString(m.offline_hint) && OFFLINE_HINTS.includes(m.offline_hint) ? (m.offline_hint as OfflineHint) : '',
    importConsents: toImportConsents(m.import_consents),
  };
}

function toImportConsents(v: unknown): ImportConsent[] {
  if (v === undefined || v === null) return [];
  if (!Array.isArray(v)) invalid();
  return v.map((x) => {
    const c = (x ?? {}) as Record<string, unknown>;
    if (!isString(c.kind) || !isString(c.shown_sha256) || !Array.isArray(c.fields)) invalid();
    return {
      kind: c.kind,
      name: (c.name ?? {}) as Record<string, string>,
      fields: (c.fields as { name?: Record<string, string>; type?: string }[]).map((f) => ({ name: f.name ?? {}, member: f.type === 'member' })),
      shownSha256: c.shown_sha256,
      state: CONSENT_STATES.includes(c.state as ConsentState) ? (c.state as ConsentState) : 'missing',
    };
  });
}

export function toOverview(body: unknown): ModuleOverview {
  const b = (body ?? {}) as Record<string, unknown>;
  if ((b.supervisor !== 'ok' && b.supervisor !== 'off' && b.supervisor !== 'unavailable') || !Array.isArray(b.modules)) {
    invalid();
  }
  const overview: ModuleOverview = {
    supervisor: b.supervisor,
    modules: b.modules.map(toModule),
    capabilityGrace: toGrace(b.capability_grace),
    grandfathered: isStrings(b.grandfathered) ? b.grandfathered : [],
  };
  // An unknown state is left out: the supervisor decides anyway.
  if (typeof b.backup_key === 'string' && BACKUP_KEY_STATES.includes(b.backup_key)) {
    overview.backupKey = b.backup_key as BackupKeyState;
  }
  return overview;
}

/** The modules with their state; 403 without core.system.read. */
export async function getModules(signal?: AbortSignal): Promise<ModuleOverview> {
  return toOverview(await apiCall('GET', BASE, undefined, signal));
}

/** The name in the language of the UI, else English, else the ID. */
export function moduleName(m: Pick<ModuleInfo, 'id' | 'name'>, language: string): string {
  return m.name[language] || m.name.en || m.id;
}

/** The page of one module below the module page. */
export function moduleDetailPath(id: string): string {
  return `${MODULES_PATH}/${encodeURIComponent(id)}`;
}

/** The tabs of the module page, as ?tab= names them; the first is the default. */
export const MODULE_TABS = ['installed', 'add', 'updates', 'publishers'] as const;
export type ModuleTab = (typeof MODULE_TABS)[number];

// Installing, removing, starting, stopping and backing up: the catalog of
// vos-supervisor and its jobs. Every call needs core.modules.manage; every
// POST also a freshly confirmed session (403 reauth_required).

export const RIGHT_MODULES_MANAGE = 'core.modules.manage';

const CATALOG = `${BASE}/catalog`;
const JOBS = `${BASE}/jobs`;

/** How often the page asks for the state of a running job. */
export const JOB_POLL_MS = 2000;

/** After this long adding or updating says calmly that it takes longer than usual. */
export const JOB_SLOW_MS = 5 * 60 * 1000;

/** Codes of a failed job; each has a text under modules.jobCodes.<code>. */
export const JOB_CODES = [
  'locked',
  'docker_unavailable',
  'rootful',
  'pull_failed',
  'image_not_found',
  'not_pinned',
  'digest_mismatch',
  'update_not_supported',
  'foreign_object',
  'start_timeout',
  'not_installed',
  'updating',
  'no_recipients',
  'recipients_unreadable',
  'interrupted',
  'failed',
  'catalog_differs',
  'consent_required',
  'update_unsupported',
  'not_newer',
  'publisher_differs',
  'data_key_changed',
  'no_rollback',
  'rollback_differs',
] as const;
export type JobCode = (typeof JOB_CODES)[number];

/** Core permissions a module may ask for; each has a text under modules.permissions.<id with _ for .>. */
export const MODULE_PERMISSIONS = [
  'core.members.read',
  'core.members.write',
  'core.roles.read',
  'core.events.publish',
  'core.events.subscribe',
  'core.ai.use',
  'core.mail.send',
  'core.notifications.send',
  'core.calendar.write',
  'core.tiles.write',
  'core.inbox.deliver',
  'core.counters.write',
  'core.helpers.read',
  'core.departments.read',
  'core.memberships.read',
  'core.register.read',
  'core.register.address',
  'core.ledger.read',
] as const;

/** The permission to read postal addresses of members: install and update need the tick of the person. */
export const ADDRESS_PERMISSION = 'core.register.address';

/** i18n key of a permission's text, or null for one this UI does not know. */
export function permissionLabelKey(p: string): string | null {
  return (MODULE_PERMISSIONS as readonly string[]).includes(p) ? `modules.permissions.${p.replaceAll('.', '_')}` : null;
}

export type ModuleDatabase = '' | 'sqlite' | 'postgres';

/** The publisher of the modules of VereinOS itself. */
export const PUBLISHER_VEREINOS = 'vereinos';

// The name of another publisher, as core and supervisor check it; keep it
// the same as there (TestPublisherPatternCopies in the supervisor).
const PUBLISHER_RE = /^[a-z][a-z0-9-]{1,30}[a-z0-9]$/;

/** Whether p is vereinos or the name of another publisher (nothing that starts like vereinos). */
export function isPublisher(p: unknown): p is string {
  return (
    p === PUBLISHER_VEREINOS || (isString(p) && PUBLISHER_RE.test(p) && !p.startsWith(PUBLISHER_VEREINOS))
  );
}

export interface CatalogModule {
  id: string;
  name: Record<string, string>;
  version: string;
  database: ModuleDatabase;
  /** The module may connect to the internet. */
  egress: boolean;
  /** The module has a surface of its own. */
  ingress: boolean;
  memoryMB: number;
  cpu: number;
  permissions: string[];
  installed: boolean;
  /**
   * PUBLISHER_VEREINOS, or the publisher of the signed catalog the entry
   * comes from. Install and update send it back: the supervisor runs the
   * job only with the publisher the person saw.
   */
  publisher: string;
  /** Install and update send it back with version: the job runs with exactly this manifest. */
  manifestSha256: string;
  /** '' unless installed. */
  installedVersion: string;
  /** Installed, and the catalog has a newer version. */
  updateAvailable: boolean;
  /** What that version changes that needs consent ("permissions", "egress", …); empty unless installed. */
  consent: string[];
  /** The module may read postal addresses already; false from an older core. */
  addressConsented: boolean;
  /** Image name of the catalog version, without tag or digest; shown as text only. */
  image: string;
  /** Path of the module's own surface; '' without one. */
  ingressPath: string;
  /** What that version changes that no update can ("database", "ingress"); empty unless installed. */
  unsupported: string[];
  /** The installed version to compare with; null exactly unless installed. */
  previous: CatalogPrevious | null;
  /** The roles the catalog version suggests, as they stand for the person asking. */
  roleHints: RoleHint[];
  /** Rights of the catalog version a host may pass on to guests (provides.guest_rights); empty without. */
  guestRights: string[];
  /** Names of those rights by right and language; a right without one shows its ID. */
  guestRightNames: Record<string, Record<string, string>>;
  /** Kinds of booking suggestions the catalog version offers the cash book (provides.ledger); empty without. */
  ledger: LedgerKind[];
  /** Foreign origins the surface of the catalog version loads from in the browser (browser_origins); empty without. */
  browserOrigins: string[];
  /** The module contract of the catalog version; 1 from an older core. */
  contract: number;
  /** What the catalog version asks for beyond the ceiling of the ingress. */
  capabilities: Capability[];
  /** What the module has allowed for the publisher of the entry already. */
  capabilitiesGranted: Capability[];
}

/** A kind of booking suggestions a module offers the cash book (provides.ledger). */
export interface LedgerKind {
  kind: string;
  /** Name by language, from the manifest; shown as text only. */
  name: Record<string, string>;
  /** The entries are single items of a person. */
  personal: boolean;
}

/**
 * A role the module suggests (provides.role_hints): "create" makes a new
 * role, "extend" adds the missing rights to the existing role of that
 * ID, "present" means it has them all already.
 */
export interface RoleHint {
  role: string;
  /** Name of the role by language, from the manifest; shown as text only. */
  name: Record<string, string>;
  rights: string[];
  /** Names of those rights by right and language; a right without one shows its ID. */
  rightNames: Record<string, Record<string, string>>;
  state: 'create' | 'extend' | 'present';
  /** The suggested rights the role lacks; all of them for "create". */
  missing: string[];
  /** Name and rights of the existing role; '' and [] for "create". */
  roleName: string;
  roleRights: string[];
  /** How many people hold the existing role directly. */
  holders: number;
  /** Whether the person may take the suggestion over; reason says why not. */
  allowed: boolean;
  reason: '' | 'builtin' | 'escalation';
}

/**
 * What the page sends to take a suggested role over: the suggested rights
 * and the existing role as it saw them.
 */
export interface RoleHintChoice {
  role: string;
  rights: string[];
  from_name?: string;
  from_rights?: string[];
}

/** The suggestions the dialogs show: those that would change something. */
export function openRoleHints(hints: readonly RoleHint[]): RoleHint[] {
  return hints.filter((h) => h.state !== 'present');
}

/**
 * Preselected: every suggestion the person may take over, also an
 * extension of an existing role (a ready-made role created before the
 * module); the dialog highlights those with the number of people affected.
 */
export function preselectedRoleHints(hints: readonly RoleHint[]): string[] {
  return openRoleHints(hints)
    .filter((h) => h.allowed)
    .map((h) => h.role);
}

/** The choices for the roles of hints named in selected, with what the page saw of each. */
export function roleHintChoices(hints: readonly RoleHint[], selected: readonly string[]): RoleHintChoice[] {
  return openRoleHints(hints)
    .filter((h) => h.allowed && selected.includes(h.role))
    .map((h) =>
      h.state === 'create'
        ? { role: h.role, rights: h.rights }
        : { role: h.role, rights: h.rights, from_name: h.roleName, from_rights: h.roleRights },
    );
}

/** The name of a suggested role or right in language, else in English, else its ID. */
export function hintName(names: Record<string, string> | undefined, id: string, language: string): string {
  return names?.[language] || names?.en || id;
}

/** The installed version of a catalog module, as the supervisor stored it. */
export interface CatalogPrevious {
  version: string;
  /** '' when the supervisor could not read the stored manifest (then no update is offered). */
  image: string;
  egress: boolean;
  ingressPath: string;
  permissions: string[];
  /** Guest rights of the installed version, as the administration agreed to them. */
  guestRights: string[];
  /** Kinds of booking suggestions of the installed version, as the administration agreed to them. */
  ledger: LedgerKind[];
  /** Foreign origins the surface of the installed version loads from in the browser. */
  browserOrigins: string[];
  /** The module contract of the installed version; 0 when unknown. */
  contract: number;
}

/** The guest rights of e that the installed version does not have. */
export function newGuestRights(e: Pick<CatalogModule, 'guestRights' | 'previous'>): string[] {
  const before = e.previous?.guestRights ?? [];
  return e.guestRights.filter((r) => !before.includes(r));
}

/** The browser origins an update to e adds and drops, each in the order of its version. */
export function browserOriginChanges(e: Pick<CatalogModule, 'browserOrigins' | 'previous'>): { added: string[]; removed: string[] } {
  const before = e.previous?.browserOrigins ?? [];
  return {
    added: e.browserOrigins.filter((o) => !before.includes(o)),
    removed: before.filter((o) => !e.browserOrigins.includes(o)),
  };
}

/**
 * The kinds of booking suggestions of e to name in the consent of an
 * update: those the installed version does not have, and those that
 * become personal. Kinds that go or stop being personal need the consent
 * as well, but share less and are not named.
 */
export function ledgerChanges(e: Pick<CatalogModule, 'ledger' | 'previous'>): LedgerKind[] {
  const before = e.previous?.ledger ?? [];
  return e.ledger.filter((k) => {
    const old = before.find((b) => b.kind === k.kind);
    return old === undefined || (k.personal && !old.personal);
  });
}

export const JOB_ACTIONS = ['install', 'remove', 'start', 'stop', 'backup', 'update', 'rollback'] as const;
export type JobAction = (typeof JOB_ACTIONS)[number];
export type JobState = 'running' | 'succeeded' | 'failed';

export interface ModuleJob {
  id: string;
  action: JobAction;
  /** '' for a backup of all modules (all). */
  module: string;
  all: boolean;
  purge: boolean;
  state: JobState;
  /** Why a failed job failed; null otherwise. */
  code: JobCode | null;
  startedAt: string;
  finishedAt: string | null;
}

const isNames = (v: unknown): v is Record<string, string> =>
  typeof v === 'object' && v !== null && !Array.isArray(v) && Object.values(v).every(isString);

const isStrings = (v: unknown): v is string[] => Array.isArray(v) && v.every(isString);

const isLedgerKind = (v: unknown): v is LedgerKind => {
  const k = (v ?? {}) as Record<string, unknown>;
  return isString(k.kind) && isNames(k.name) && typeof k.personal === 'boolean';
};

/** The kinds of a catalog field "ledger"; [] from an older core, which sends none. */
function toLedger(v: unknown): LedgerKind[] {
  if (v === undefined) return [];
  if (!Array.isArray(v) || !v.every(isLedgerKind)) invalid();
  return v.map((k) => ({ kind: k.kind, name: k.name, personal: k.personal }));
}

function toPrevious(v: unknown): CatalogPrevious | null {
  if (v === null) return null;
  const p = (v ?? {}) as Record<string, unknown>;
  if (
    !isString(p.version) ||
    !isString(p.image) ||
    typeof p.egress !== 'boolean' ||
    !isString(p.ingress_path) ||
    !isStrings(p.permissions) ||
    (p.guest_rights !== undefined && !isStrings(p.guest_rights)) ||
    (p.browser_origins !== undefined && !isStrings(p.browser_origins))
  ) {
    invalid();
  }
  return {
    version: p.version,
    image: p.image,
    egress: p.egress,
    ingressPath: p.ingress_path,
    permissions: p.permissions,
    // An older core sends none.
    guestRights: p.guest_rights ?? [],
    ledger: toLedger(p.ledger),
    browserOrigins: p.browser_origins ?? [],
    contract: typeof p.contract === 'number' ? p.contract : 0,
  };
}

const isNamesByKey = (v: unknown): v is Record<string, Record<string, string>> =>
  typeof v === 'object' && v !== null && !Array.isArray(v) && Object.values(v).every(isNames);

function toRoleHint(v: unknown): RoleHint {
  const h = (v ?? {}) as Record<string, unknown>;
  if (
    !isString(h.role) ||
    !isNames(h.name) ||
    !isStrings(h.rights) ||
    !isNamesByKey(h.right_names) ||
    (h.state !== 'create' && h.state !== 'extend' && h.state !== 'present') ||
    !isStrings(h.missing) ||
    !isString(h.role_name) ||
    !isStrings(h.role_rights) ||
    !isCount(h.holders) ||
    typeof h.allowed !== 'boolean' ||
    (h.reason !== '' && h.reason !== 'builtin' && h.reason !== 'escalation')
  ) {
    invalid();
  }
  return {
    role: h.role,
    name: h.name,
    rights: h.rights,
    rightNames: h.right_names,
    state: h.state,
    missing: h.missing,
    roleName: h.role_name,
    roleRights: h.role_rights,
    holders: h.holders,
    allowed: h.allowed,
    reason: h.reason,
  };
}

function toCatalogModule(v: unknown): CatalogModule {
  const m = (v ?? {}) as Record<string, unknown>;
  const r = (m.resources ?? {}) as Record<string, unknown>;
  const previous = toPrevious(m.previous);
  if (
    !isString(m.id) ||
    !isNames(m.name) ||
    !isString(m.version) ||
    (m.database !== '' && m.database !== 'sqlite' && m.database !== 'postgres') ||
    typeof m.egress !== 'boolean' ||
    typeof m.ingress !== 'boolean' ||
    !isCount(r.memory_mb) ||
    !isCount(r.cpu) ||
    !Array.isArray(m.permissions) ||
    !m.permissions.every(isString) ||
    typeof m.installed !== 'boolean' ||
    !isPublisher(m.publisher) ||
    !isString(m.manifest_sha256) ||
    !/^[0-9a-f]{64}$/.test(m.manifest_sha256) ||
    !isString(m.installed_version) ||
    typeof m.update_available !== 'boolean' ||
    !isStrings(m.consent) ||
    !isString(m.image) ||
    m.image === '' ||
    !isString(m.ingress_path) ||
    !isStrings(m.unsupported) ||
    !m.unsupported.every((u) => u === 'database' || u === 'ingress') ||
    (previous === null) === m.installed ||
    (m.guest_rights !== undefined && !isStrings(m.guest_rights)) ||
    (m.guest_right_names !== undefined && !isNamesByKey(m.guest_right_names)) ||
    (m.address_consented !== undefined && typeof m.address_consented !== 'boolean') ||
    (m.browser_origins !== undefined && !isStrings(m.browser_origins))
  ) {
    invalid();
  }
  return {
    id: m.id,
    name: m.name,
    version: m.version,
    database: m.database,
    egress: m.egress,
    ingress: m.ingress,
    memoryMB: r.memory_mb,
    cpu: r.cpu,
    permissions: m.permissions as string[],
    installed: m.installed,
    publisher: m.publisher as string,
    manifestSha256: m.manifest_sha256,
    installedVersion: m.installed_version,
    updateAvailable: m.update_available,
    consent: m.consent,
    addressConsented: m.address_consented === true,
    image: m.image,
    ingressPath: m.ingress_path,
    unsupported: m.unsupported,
    previous,
    // An older core sends none.
    roleHints: Array.isArray(m.role_hints) ? m.role_hints.map(toRoleHint) : [],
    guestRights: (m.guest_rights as string[] | undefined) ?? [],
    guestRightNames: (m.guest_right_names as Record<string, Record<string, string>> | undefined) ?? {},
    ledger: toLedger(m.ledger),
    browserOrigins: (m.browser_origins as string[] | undefined) ?? [],
    contract: typeof m.contract === 'number' && m.contract > 0 ? m.contract : 1,
    capabilities: toCapabilities(m.capabilities),
    capabilitiesGranted: toCapabilities(m.capabilities_granted),
  };
}

/**
 * An entry of the catalog that needs a newer version of VereinOS (a
 * higher module contract): it cannot be added, the page only names it.
 */
export interface TooNewModule {
  id: string;
  version: string;
  publisher: string;
}

/** The catalog: what can be added or updated, and what needs a newer VereinOS. */
export interface Catalog {
  modules: CatalogModule[];
  tooNew: TooNewModule[];
  /**
   * The page of a module added now waits a few minutes for its
   * certificate (tls "acme"); an older core sends nothing, read as false.
   */
  addressWait: boolean;
}

export function toCatalog(body: unknown): CatalogModule[] {
  const b = (body ?? {}) as Record<string, unknown>;
  if (!Array.isArray(b.modules)) invalid();
  return b.modules.map(toCatalogModule);
}

/** The entries of "too_new"; an older core sends none, a malformed entry is left out. */
export function toTooNew(body: unknown): TooNewModule[] {
  const list = ((body ?? {}) as Record<string, unknown>).too_new;
  if (!Array.isArray(list)) return [];
  return list.flatMap((v) => {
    const m = (v ?? {}) as Record<string, unknown>;
    return isString(m.id) && isString(m.version) && isPublisher(m.publisher)
      ? [{ id: m.id, version: m.version, publisher: m.publisher }]
      : [];
  });
}

/**
 * For each installed module the newest version in "too_new" from the
 * publisher the module comes from, if it is newer than the installed one.
 * Nothing for a module bound to no publisher (installed by hand).
 */
export function tooNewUpdates(modules: readonly ModuleInfo[], tooNew: readonly TooNewModule[]): { module: ModuleInfo; version: string }[] {
  const newer = (a: string, b: string) => a.localeCompare(b, 'en', { numeric: true }) > 0;
  return modules.flatMap((module) => {
    if (!module.publisher) return [];
    let version = module.version;
    for (const n of tooNew) {
      if (n.id === module.id && n.publisher === module.publisher && newer(n.version, version)) version = n.version;
    }
    return version === module.version ? [] : [{ module, version }];
  });
}

export function toJob(v: unknown): ModuleJob {
  const j = (v ?? {}) as Record<string, unknown>;
  if (
    !isString(j.id) ||
    !(JOB_ACTIONS as readonly unknown[]).includes(j.action) ||
    !isString(j.module) ||
    (j.all !== undefined && typeof j.all !== 'boolean') ||
    typeof j.purge !== 'boolean' ||
    (j.state !== 'running' && j.state !== 'succeeded' && j.state !== 'failed') ||
    !isString(j.code) ||
    !isString(j.started_at) ||
    (j.finished_at !== null && !isString(j.finished_at))
  ) {
    invalid();
  }
  // A code a newer core knows is shown as "failed".
  const code =
    j.state !== 'failed' ? null : (JOB_CODES as readonly string[]).includes(j.code) ? (j.code as JobCode) : 'failed';
  return {
    id: j.id,
    action: j.action as JobAction,
    module: j.module,
    all: j.all === true,
    purge: j.purge,
    state: j.state,
    code,
    startedAt: j.started_at,
    finishedAt: j.finished_at as string | null,
  };
}

export function toJobs(body: unknown): ModuleJob[] {
  const b = (body ?? {}) as Record<string, unknown>;
  if (!Array.isArray(b.jobs)) invalid();
  // A transport (lib/transport.ts) or an action of a newer core is not a job of this page.
  return b.jobs.filter((j) => (JOB_ACTIONS as readonly unknown[]).includes(((j ?? {}) as Record<string, unknown>).action)).map(toJob);
}

function jobOf(body: unknown): ModuleJob {
  return toJob(((body ?? {}) as Record<string, unknown>).job);
}

/** The modules of the catalog; 503 supervisor_off or supervisor_unavailable without supervisor. */
export async function getCatalog(signal?: AbortSignal): Promise<Catalog> {
  const body = await apiCall('GET', CATALOG, undefined, signal);
  return { modules: toCatalog(body), tooNew: toTooNew(body), addressWait: ((body ?? {}) as Record<string, unknown>).address_wait === true };
}

/**
 * Whether the page of a module can be opened: "waiting" until the core has
 * its certificate, "paused" when ordering it stopped (docs/tls.md).
 */
export type AddressState = 'ready' | 'waiting' | 'paused';

/** How often the finish asks for the address, and for how long at most. */
export const ADDRESS_POLL_MS = 5000;
export const ADDRESS_WAIT_MS = 10 * 60 * 1000;

const ADDRESS_STATES: readonly string[] = ['ready', 'waiting', 'paused'];

/** The state of the address of module id; core.modules.manage, 404 for a module the core does not know. */
export async function getModuleAddress(id: string, signal?: AbortSignal): Promise<AddressState> {
  const body = (await apiCall('GET', `${BASE}/${encodeURIComponent(id)}/address`, undefined, signal)) as Record<string, unknown> | null;
  const state = body?.state;
  if (!isString(state) || !ADDRESS_STATES.includes(state)) invalid();
  return state as AddressState;
}

/** The last jobs of the supervisor, newest first. */
export async function getJobs(signal?: AbortSignal): Promise<ModuleJob[]> {
  return toJobs(await apiCall('GET', JOBS, undefined, signal));
}

/**
 * Whether install or update to entry e needs the tick that the module
 * may read postal addresses: the version asks for it and the module has
 * no consent yet.
 */
export function needsAddressConsent(e: Pick<CatalogModule, 'permissions' | 'addressConsented'>): boolean {
  return e.permissions.includes(ADDRESS_PERMISSION) && !e.addressConsented;
}

/** What binds install and update to the catalog entry the page showed. */
export type CatalogBinding = Pick<CatalogModule, 'id' | 'version' | 'manifestSha256' | 'publisher'>;

const bindingOf = (e: CatalogBinding) => ({
  version: e.version,
  manifest_sha256: e.manifestSha256,
  publisher: e.publisher,
});

const addressOf = (addressConsent: boolean) => (addressConsent ? { address_consent: true } : {});

const capabilitiesOf = (allowed: readonly Capability[]) => (allowed.length > 0 ? { capability_consent: [...allowed] } : {});

/** What install or update to e asks the person: the capabilities of the version not allowed yet. */
export function capabilitiesToAsk(e: Pick<CatalogModule, 'capabilities' | 'capabilitiesGranted'>): Capability[] {
  return e.capabilities.filter((c) => !e.capabilitiesGranted.includes(c));
}

/** The first contract with capabilities; an update to it from below cannot go back to 2026.12.6 directly. */
export const CAPABILITIES_CONTRACT = 2;

/** Whether the update to e raises the module to contract 2 or higher from below. */
export function raisesContract(e: Pick<CatalogModule, 'contract' | 'previous'>): boolean {
  return e.contract >= CAPABILITIES_CONTRACT && e.previous !== null && e.previous.contract > 0 && e.previous.contract < CAPABILITIES_CONTRACT;
}

/**
 * Allows capability c of module id from the module view; publisher and
 * origin are what the page showed. 409 not_requested, publisher_differs,
 * origin_differs; 403 reauth_required.
 */
export async function setCapability(id: string, c: Capability, publisher: string, origin: ModuleOrigin): Promise<void> {
  await apiCall('PUT', `${BASE}/${encodeURIComponent(id)}/capabilities/${c}`, { publisher, origin });
}

/**
 * Lets the import of list kind give module m an identifier of members, for
 * exactly the text shown: 409 if publisher, origin or list are others now,
 * 503 while the origin cannot be checked, 403 reauth_required.
 */
export async function allowImport(m: Pick<ModuleInfo, 'id' | 'publisher' | 'origin'>, c: ImportConsent): Promise<void> {
  await apiCall('PUT', `${BASE}/${encodeURIComponent(m.id)}/import-consents/${encodeURIComponent(c.kind)}`, {
    publisher: m.publisher,
    origin: m.origin,
    shown_sha256: c.shownSha256,
  });
}

/** Takes the consent back, in any state; 403 reauth_required. */
export async function withdrawImport(id: string, kind: string): Promise<void> {
  await apiCall('DELETE', `${BASE}/${encodeURIComponent(id)}/import-consents/${encodeURIComponent(kind)}`);
}

/** Switches capability c of module id off; 403 reauth_required. */
export async function deleteCapability(id: string, c: Capability): Promise<void> {
  await apiCall('DELETE', `${BASE}/${encodeURIComponent(id)}/capabilities/${c}`);
}

/**
 * Starts installing a module of the catalog in the version, with the
 * manifest and from the publisher the page showed; 409 busy, 404
 * not_in_catalog, 409 catalog_differs when the catalog has changed since.
 * addressConsent is the tick that the module may read postal addresses;
 * without it a version that asks for them gets 409 consent_required.
 */
export async function installModule(entry: CatalogBinding, addressConsent = false, capabilities: readonly Capability[] = []): Promise<ModuleJob> {
  return jobOf(
    await apiCall('POST', `${BASE}/${encodeURIComponent(entry.id)}/install`, {
      ...bindingOf(entry),
      ...addressOf(addressConsent),
      ...capabilitiesOf(capabilities),
    }),
  );
}

/**
 * Starts updating module id to the catalog version the page showed.
 * consent is exactly what the page showed as changing; the supervisor
 * compares it with its own list. 409 busy, catalog_differs, not_newer,
 * not_installed, update_unsupported or consent_required (addressConsent,
 * as for installModule); the supervisor ends the job with
 * consent_required if the consent no longer matches.
 */
export async function updateModule(
  entry: CatalogBinding,
  consent: readonly string[],
  addressConsent = false,
  capabilities: readonly Capability[] = [],
): Promise<ModuleJob> {
  return jobOf(
    await apiCall('POST', `${BASE}/${encodeURIComponent(entry.id)}/update`, {
      ...bindingOf(entry),
      consent,
      ...addressOf(addressConsent),
      ...capabilitiesOf(capabilities),
    }),
  );
}

/**
 * Takes over suggested roles of the installed module id: the core creates
 * or extends them with names (in lang) and rights from the manifest it
 * stores, all or none. 403 reauth_required or forbidden, 404
 * not_installed, 409 changed when a role or the suggested rights are no
 * longer as the page saw them.
 */
export async function applyRoleHints(id: string, lang: 'de' | 'en', apply: readonly RoleHintChoice[]): Promise<void> {
  await apiCall('POST', `${BASE}/${encodeURIComponent(id)}/role-hints`, { lang, apply });
}

/** The language the core names new roles in: de or en. */
export function roleHintLanguage(language: string): 'de' | 'en' {
  return language.startsWith('de') ? 'de' : 'en';
}

// "Not now" in the update dialog, kept in this browser per module: only
// the module ID (in the key) and the version the person put aside.
const DISMISSED_PREFIX = 'vos.moduleUpdate.dismissed.';

function storage(): Storage | undefined {
  try {
    return window.localStorage;
  } catch {
    return undefined; // blocked, e.g. by privacy settings
  }
}

/** The version of module id whose update the person put aside here, or null. */
export function dismissedUpdate(id: string): string | null {
  try {
    return storage()?.getItem(DISMISSED_PREFIX + id) ?? null;
  } catch {
    return null;
  }
}

/** Puts the update of module id to version aside in this browser. */
export function dismissUpdate(id: string, version: string): void {
  try {
    storage()?.setItem(DISMISSED_PREFIX + id, version);
  } catch {
    // full or blocked: the hint simply stays
  }
}

/**
 * Starts removing a module; with purge its data too. confirm is what the
 * person typed, sent unchanged: the core checks it against the ID.
 */
export async function removeModule(id: string, purge: boolean, confirm = ''): Promise<ModuleJob> {
  const body = purge ? { purge, confirm } : { purge };
  return jobOf(await apiCall('POST', `${BASE}/${encodeURIComponent(id)}/remove`, body));
}

/**
 * Starts taking module id back to version, the way back the page showed.
 * 409 busy, not_installed, no_rollback (no way back any more) or
 * rollback_differs (another one than the page showed).
 */
export async function rollbackModule(id: string, version: string): Promise<ModuleJob> {
  return jobOf(await apiCall('POST', `${BASE}/${encodeURIComponent(id)}/rollback`, { version }));
}

/** Starts module id; 409 busy. */
export async function startModule(id: string): Promise<ModuleJob> {
  return jobOf(await apiCall('POST', `${BASE}/${encodeURIComponent(id)}/start`));
}

/** Stops module id; 409 busy. */
export async function stopModule(id: string): Promise<ModuleJob> {
  return jobOf(await apiCall('POST', `${BASE}/${encodeURIComponent(id)}/stop`));
}

/** Backs up module id with the defaults of the server; 409 busy. */
export async function backupModule(id: string): Promise<ModuleJob> {
  return jobOf(await apiCall('POST', `${BASE}/backups`, { module: id }));
}

/** Backs up every module with data of its own; 409 busy. */
export async function backupAllModules(): Promise<ModuleJob> {
  return jobOf(await apiCall('POST', `${BASE}/backups`, { all: true }));
}
