// The update of the core a transport plan needs (docs/stand.md,
// "Kern-Update"): a person with core.transport.apply releases it with a
// fresh confirmation, the core downloads and checks both releases, and
// vos-upgrade installs the new package as root, rolling back on its own
// when the new core does not get healthy. While it runs, the core is down
// for a few minutes; the page asks again until it answers.
import { apiCall } from './api';
import { ApiError } from './auth';
import { parseStand } from './transport';

const CORE_UPDATE = '/api/v1/transport/core-update';
const ACK = `${CORE_UPDATE}/ack`;

/** How long the page waits for an answer of a restarting core before it shows an error (as vos stand apply). */
export const CORE_RESTART_MS = 10 * 60 * 1000;

/** How often the page asks once the core has not answered for CORE_RESTART_MS. */
export const CORE_LOST_POLL_MS = 30 * 1000;

/** The steps of the progress, each with a text under transport.core.steps.<step>. */
export const CORE_STEPS = ['download', 'check', 'backup', 'install', 'restart', 'health'] as const;
export type CoreStep = (typeof CORE_STEPS)[number];

/** Where a step of vos-upgrade (state.json, result step) is in CORE_STEPS. */
const STEP_OF: Record<string, CoreStep> = {
  download: 'download',
  checking: 'check',
  snapshot: 'backup',
  installing: 'install',
  starting: 'restart',
  health: 'health',
};

/** Outcomes of a finished update. */
export const CORE_OUTCOMES = ['updated', 'refused', 'rolled_back', 'rollback_failed'] as const;
export type CoreOutcome = (typeof CORE_OUTCOMES)[number];

/** Codes of a result, each with a text under transport.core.code.<code>; rollback_<step> has its own. */
export const CORE_CODES = [
  'bad_request',
  'version_mismatch',
  'not_newer',
  'files_missing',
  'signature_invalid',
  'checksum_mismatch',
  'package_mismatch',
  'no_space',
  'snapshot_failed',
  'backup_failed',
  'install_failed',
  'core_failed',
  'health_timeout',
  'interrupted',
  // Set by the core itself when the download of a package in the background fails.
  'release_unavailable',
] as const;

/** Steps of a rollback (code rollback_<step>), each with a text under transport.core.rollbackSteps.<step>. */
const ROLLBACK_STEPS = ['stop', 'install', 'restore', 'start'] as const;

/** Errors of POST core-update, each with a text under transport.core.error.<code>. */
export const CORE_REQUEST_ERRORS = ['updater_missing', 'release_unavailable', 'signature_invalid', 'no_core_update', 'blocked'] as const;

export type CorePhase = '' | 'downloading' | 'requested' | 'running' | 'finished';
const PHASES: readonly string[] = ['', 'downloading', 'requested', 'running', 'finished'];

/** A row of core_updates. */
export interface CoreUpdate {
  id: string;
  from: string;
  to: string;
  /** '' while it runs. */
  outcome: CoreOutcome | '';
  code: string;
  step: string;
  /** Erasures the rollback queued again; -1 without rollback. */
  replays: number;
  acknowledgedAt: string;
}

/** The answer of GET core-update. */
export interface CoreStatus {
  phase: CorePhase;
  /** The phase of vos-upgrade while it runs (checking, snapshot, …). */
  step: string;
  /** false without vos-upgrade (development, Windows, another data_dir). */
  available: boolean;
  /** No key for backups: the update runs without a backup before. */
  noBackupRecipients: boolean;
  /** release_url: the releases come from <source>/v<version>/. */
  source: string;
  update: CoreUpdate | null;
  /** The log of vos-upgrade once the update ended; no personal data. */
  log: string;
}

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);
const isString = (v: unknown): v is string => typeof v === 'string';

function invalid(): never {
  throw new ApiError(200, 'invalid_response');
}

function toUpdate(v: unknown): CoreUpdate {
  if (!isObject(v)) invalid();
  const { id, from, to, outcome, code, step, replays, acknowledged_at: ack } = v;
  if (![id, from, to, outcome, code, step, ack].every(isString) || typeof replays !== 'number') invalid();
  // An outcome a newer core knows counts as a failure of the update.
  const known = outcome === '' || (CORE_OUTCOMES as readonly string[]).includes(outcome as string);
  return {
    id: id as string,
    from: from as string,
    to: to as string,
    outcome: (known ? outcome : 'rollback_failed') as CoreOutcome | '',
    code: code as string,
    step: step as string,
    replays,
    acknowledgedAt: ack as string,
  };
}

export function toCoreStatus(body: unknown): CoreStatus {
  if (!isObject(body)) invalid();
  const { phase, step, available, no_backup_recipients: noBackup, source, update, log } = body;
  if (!isString(phase) || !PHASES.includes(phase) || !isString(step) || typeof available !== 'boolean' || typeof noBackup !== 'boolean') invalid();
  return {
    phase: phase as CorePhase,
    step,
    available,
    noBackupRecipients: noBackup,
    source: isString(source) ? source : '',
    update: update === null || update === undefined ? null : toUpdate(update),
    log: isString(log) ? log : '',
  };
}

/** The state of the last update of the core; 403 without core.transport.apply. */
export async function getCoreUpdate(signal?: AbortSignal): Promise<CoreStatus> {
  return toCoreStatus(await apiCall('GET', CORE_UPDATE, undefined, signal));
}

/**
 * Releases the core update of plan planId for the stand in text and
 * returns its ID. 403 reauth_required without a fresh session, 409
 * plan_changed, core_update_running, no_core_update or blocked, 422
 * release_unavailable or signature_invalid, 503 updater_missing.
 */
export async function requestCoreUpdate(text: string, planId: string): Promise<string> {
  const stand = parseStand(text);
  if (!stand) throw new ApiError(400, 'invalid_stand');
  const body = await apiCall('POST', CORE_UPDATE, { stand, plan_id: planId });
  if (!isObject(body) || !isString(body.id)) invalid();
  return body.id;
}

/** The person saw the result of update id: the start page of the administration stops showing it. */
export async function ackCoreUpdate(id: string): Promise<void> {
  await apiCall('POST', ACK, { id });
}

/** Whether an update is under way: the page polls. */
export function coreBusy(s: CoreStatus | null): boolean {
  return s !== null && (s.phase === 'downloading' || s.phase === 'requested' || s.phase === 'running');
}

/** A finished update the person has not confirmed yet; failed ones show on the start page of the administration. */
export function coreUnseen(s: CoreStatus | null): CoreUpdate | null {
  const u = s?.update;
  return s?.phase === 'finished' && u && u.outcome !== '' && u.acknowledgedAt === '' ? u : null;
}

/** How a result that did not bring the new core is shown: calm after a refusal, which changed nothing. */
export function coreTone(outcome: string): 'calm' | 'error' {
  return outcome === 'refused' ? 'calm' : 'error';
}

/** A finished update that did not bring the new core and is not confirmed yet. */
export function coreFailedUnseen(s: CoreStatus | null): CoreUpdate | null {
  const u = coreUnseen(s);
  return u && u.outcome !== 'updated' ? u : null;
}

/** The step of the progress the update is at; vos-upgrade rolling back stays at the health check. */
export function coreStepOf(s: CoreStatus): number {
  switch (s.phase) {
    case 'downloading':
      return 0;
    case 'requested':
      return 1;
    case 'running':
      if (s.step === 'rolling_back') return CORE_STEPS.length - 1;
      return Math.max(1, CORE_STEPS.indexOf(STEP_OF[s.step] ?? 'check'));
    default:
      return s.update?.outcome === 'updated' ? CORE_STEPS.length : 0;
  }
}

/** The step of the progress a result names, or undefined for an unknown one. */
export function coreStepName(step: string): CoreStep | undefined {
  return STEP_OF[step];
}

/** The key of the text of a result code under transport.core; rollback_<step> and unknown codes have one of their own. */
export function coreCodeKey(code: string): string {
  if ((CORE_CODES as readonly string[]).includes(code)) return `transport.core.code.${code}`;
  if (code.startsWith('rollback_')) return coreRollbackStep(code) ? 'transport.core.code.rollback' : 'transport.core.code.rollbackOther';
  return 'transport.core.code.unknown';
}

/** The step of the rollback a code rollback_<step> names, or undefined. */
export function coreRollbackStep(code: string): (typeof ROLLBACK_STEPS)[number] | undefined {
  if (!code.startsWith('rollback_')) return undefined;
  const step = code.slice('rollback_'.length);
  return ROLLBACK_STEPS.find((s) => s === step);
}

/** The file name of the log of update id. */
export function coreLogFileName(id: string): string {
  return `vos-upgrade-${id.replace(/[^0-9a-f]/g, '') || 'log'}.log`;
}

/** Downloads the log of update id as a text file. */
export function downloadCoreLog(id: string, log: string): void {
  const url = URL.createObjectURL(new Blob([log], { type: 'text/plain' }));
  try {
    const a = document.createElement('a');
    a.href = url;
    a.download = coreLogFileName(id);
    a.hidden = true;
    document.body.append(a);
    a.click();
    a.remove();
  } finally {
    // Revoked after the click has started the download.
    setTimeout(() => URL.revokeObjectURL(url), 0);
  }
}
