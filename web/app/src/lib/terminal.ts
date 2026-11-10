// The web terminal of the core (docs/supervisor.md, "Terminal"). No import
// of @xterm/xterm here: only src/terminal/ may, so xterm stays in the lazy
// chunk of the terminal page.
import { apiCall } from './api';
import { ADMIN_PATH } from './admin';

export const TERMINAL_PATH = `${ADMIN_PATH}/terminal`;
export const RIGHT_TERMINAL_USE = 'core.terminal.use';

const SOCKET_PATH = '/api/v1/terminal';
const CHECK_PATH = `${SOCKET_PATH}/check`;

/** End reasons of the core that the page explains; every other one is an error. */
export const END_REASONS = [
  'idle',
  'max_duration',
  'session_ended',
  'account_locked',
  'right_revoked',
  'shutdown',
  'exit',
  'closed',
] as const;
export type EndReason = (typeof END_REASONS)[number];

export function isEndReason(reason: unknown): reason is EndReason {
  return typeof reason === 'string' && (END_REASONS as readonly string[]).includes(reason);
}

/**
 * Asks the core whether a start could succeed now: resolves on 204, throws
 * ApiError otherwise (401, 403 forbidden, 503 supervisor_off, 409
 * terminal_open, 403 reauth_required). Starts nothing.
 */
export async function checkTerminal(signal?: AbortSignal): Promise<void> {
  await apiCall('GET', CHECK_PATH, undefined, signal);
}

/** The URL of the WebSocket on the origin of the page: wss on https, ws otherwise. */
export function terminalSocketURL(location: Pick<Location, 'protocol' | 'host'> = window.location): string {
  return `${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}${SOCKET_PATH}`;
}

/**
 * Reads the end message of the core, {"type":"end","reason":"…"}; null for
 * anything else.
 */
export function parseEnd(text: string): string | null {
  try {
    const msg = JSON.parse(text) as { type?: unknown; reason?: unknown };
    return msg.type === 'end' && typeof msg.reason === 'string' ? msg.reason : null;
  } catch {
    return null;
  }
}

/** The resize message of the core; rows and cols are 1 to 500. */
export function resizeMessage(rows: number, cols: number): string {
  return JSON.stringify({ type: 'resize', rows, cols });
}

// Confirmations (docs/supervisor.md, "Supervisor-Befehle in der Shell"):
// the shell asks for start, stop or backup, the browser that opened the
// terminal confirms each one.

const CONFIRM_PATH = `${SOCKET_PATH}/confirmations`;

export const CONFIRM_ACTIONS = ['start', 'stop', 'backup'] as const;
export type ConfirmAction = (typeof CONFIRM_ACTIONS)[number];

export const CONFIRM_STATES = ['confirmed', 'rejected', 'expired', 'cancelled', 'failed'] as const;
export type ConfirmState = (typeof CONFIRM_STATES)[number];

/** An action the shell asked for; module is '' for a backup of all modules. */
export interface ConfirmRequest {
  id: string;
  action: ConfirmAction;
  module: string;
  all: boolean;
  expiresAt: Date;
}

export interface ConfirmClosed {
  id: string;
  state: ConfirmState;
}

const CONFIRM_ID = /^[0-9a-f]{32}$/;
// The module ID of the manifest: 2–32 lowercase letters, digits and dashes.
const MODULE_ID = /^[a-z][a-z0-9-]{1,31}$/;

/** The object of a text message with exactly these keys, else null. */
function message(text: string, keys: readonly string[]): Record<string, unknown> | null {
  let msg: unknown;
  try {
    msg = JSON.parse(text);
  } catch {
    return null;
  }
  if (typeof msg !== 'object' || msg === null || Array.isArray(msg)) return null;
  const got = Object.keys(msg).sort();
  const want = [...keys].sort();
  if (got.length !== want.length || got.some((k, i) => k !== want[i])) return null;
  return msg as Record<string, unknown>;
}

/**
 * Reads {"type":"confirm","id","action","module","all","expires_at"},
 * strictly: exactly these fields, a known action, a module ID or all for
 * a backup; null for anything else.
 */
export function parseConfirm(text: string): ConfirmRequest | null {
  const m = message(text, ['type', 'id', 'action', 'module', 'all', 'expires_at']);
  if (!m || m.type !== 'confirm' || typeof m.id !== 'string' || !CONFIRM_ID.test(m.id)) return null;
  if (!(CONFIRM_ACTIONS as readonly unknown[]).includes(m.action) || typeof m.all !== 'boolean' || typeof m.module !== 'string') return null;
  if (m.all ? m.action !== 'backup' || m.module !== '' : !MODULE_ID.test(m.module) || m.module === 'core') return null;
  if (typeof m.expires_at !== 'string') return null;
  const expiresAt = new Date(m.expires_at);
  if (Number.isNaN(expiresAt.getTime())) return null;
  return { id: m.id, action: m.action as ConfirmAction, module: m.module, all: m.all, expiresAt };
}

/** Reads {"type":"confirm_closed","id","state"}, strictly; null for anything else. */
export function parseConfirmClosed(text: string): ConfirmClosed | null {
  const m = message(text, ['type', 'id', 'state']);
  if (!m || m.type !== 'confirm_closed' || typeof m.id !== 'string' || !CONFIRM_ID.test(m.id)) return null;
  if (!(CONFIRM_STATES as readonly unknown[]).includes(m.state)) return null;
  return { id: m.id, state: m.state as ConfirmState };
}

/**
 * Confirms the request: the core runs exactly this action. Throws ApiError
 * (403 reauth_required, 410 confirmation_expired, 409 confirmation_closed
 * or busy, 503).
 */
export async function confirmRequest(req: ConfirmRequest): Promise<void> {
  await apiCall('POST', `${CONFIRM_PATH}/${req.id}`, { action: req.action, module: req.module, all: req.all });
}

/** Rejects the request; nothing runs. */
export async function rejectRequest(id: string): Promise<void> {
  await apiCall('DELETE', `${CONFIRM_PATH}/${id}`);
}
