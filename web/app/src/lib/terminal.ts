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
