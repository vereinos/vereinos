// The mailbox of the club (/api/v1/mail, docs/e-mail.md): the SMTP server
// the core sends through. Needs core.club.write; changes and the test
// mail need a freshly confirmed session (403 reauth_required). The core
// never sends the password back, only whether one is set.
import { CLUB_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';
import type { SourceLanguage } from '@/i18n';

const BASE = '/api/v1/mail';

export const MAIL_PATH = `${CLUB_PATH}/e-mail`;

export const SECURITIES = ['starttls', 'tls'] as const;
export type Security = (typeof SECURITIES)[number];

/** The usual port of each kind of encryption, suggested when it changes. */
export const DEFAULT_PORTS: Record<Security, number> = { starttls: 587, tls: 465 };

/** Error codes of a failed test mail; anything else counts as 'failed'. */
export const SEND_ERRORS = [
  'unreachable',
  'timeout',
  'certificate_invalid',
  'starttls_unsupported',
  'auth_failed',
  'sender_rejected',
  'recipient_rejected',
  'failed',
] as const;
export type SendErrorCode = (typeof SEND_ERRORS)[number];

export interface MailSettings {
  host: string;
  port: number;
  security: Security;
  username: string;
  senderAddress: string;
  senderName: string;
  passwordSet: boolean;
  /** Mails per minute over all senders (1–60). */
  perMinute: number;
  /** Mails per hour; 0 means no hourly limit (0–3600). */
  perHour: number;
}

/** What the page saves; password undefined keeps the stored one. */
export interface MailInput extends Omit<MailSettings, 'passwordSet'> {
  password?: string;
}

const isString = (v: unknown): v is string => typeof v === 'string';

/** Throttle of the core when the club set nothing else. */
export const DEFAULT_PER_MINUTE = 20;
export const DEFAULT_PER_HOUR = 0;
export const MAX_PER_MINUTE = 60;
export const MAX_PER_HOUR = 3600;

/** null when nothing is set up. */
export function toMailSettings(body: unknown): MailSettings | null {
  const b = (body ?? {}) as Record<string, unknown>;
  if (b.configured === false) return null;
  if (
    b.configured !== true ||
    !isString(b.host) ||
    typeof b.port !== 'number' ||
    !SECURITIES.includes(b.security as Security) ||
    !isString(b.username) ||
    !isString(b.sender_address) ||
    !isString(b.sender_name) ||
    typeof b.password_set !== 'boolean'
  ) {
    throw new ApiError(200, 'invalid_response');
  }
  return {
    host: b.host,
    port: b.port,
    security: b.security as Security,
    username: b.username,
    senderAddress: b.sender_address,
    senderName: b.sender_name,
    passwordSet: b.password_set,
    // An older core sends no throttle.
    perMinute: typeof b.per_minute === 'number' ? b.per_minute : DEFAULT_PER_MINUTE,
    perHour: typeof b.per_hour === 'number' ? b.per_hour : DEFAULT_PER_HOUR,
  };
}

export async function getMail(signal?: AbortSignal): Promise<MailSettings | null> {
  return toMailSettings(await apiCall('GET', BASE, undefined, signal));
}

export async function saveMail(input: MailInput): Promise<MailSettings> {
  const body: Record<string, unknown> = {
    host: input.host,
    port: input.port,
    security: input.security,
    username: input.username,
    sender_address: input.senderAddress,
    sender_name: input.senderName,
    per_minute: input.perMinute,
    per_hour: input.perHour,
  };
  if (input.password !== undefined) body.password = input.password;
  const s = toMailSettings(await apiCall('PUT', BASE, body));
  if (!s) throw new ApiError(200, 'invalid_response');
  return s;
}

export async function deleteMail(): Promise<void> {
  await apiCall('DELETE', BASE);
}

/**
 * Sends the test mail in lang. Resolves when the server took it; throws
 * ApiError with status 502 and one of SEND_ERRORS when it did not. The
 * SMTP session may take up to 30 seconds, so the timeout is longer. 409
 * not_configured or password_missing come before anything connects.
 */
export async function sendTestMail(to: string, lang: SourceLanguage): Promise<void> {
  await apiCall('POST', `${BASE}/test?lang=${lang}`, { to }, undefined, 45_000);
}

/** The code of a failed test mail, or undefined for other errors. */
export function sendErrorCode(err: unknown): SendErrorCode | undefined {
  if (!(err instanceof ApiError) || err.status !== 502) return undefined;
  return SEND_ERRORS.includes(err.code as SendErrorCode) ? (err.code as SendErrorCode) : 'failed';
}
