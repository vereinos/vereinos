// The setup step "Domain" (/api/v1/setup/domain): the DNS records the
// server needs, the certificate state and a self-test of the records.
// Needs core.system.read (docs/tls.md).
import { CLUB_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/setup/domain';

export const DOMAIN_PATH = `${CLUB_PATH}/domain`;

export const RIGHT_SYSTEM_READ = 'core.system.read';

/**
 * Every reason code of the core (package certs); each has a text under
 * domain.reasons.<code> in de and en. A Go test compares this list with
 * certs.Hints, a vitest with the locales.
 */
export const REASON_CODES = [
  'ok',
  'dns_missing',
  'dns_other_host',
  'port80_unreachable',
  'timeout',
  'budget',
  'staging_failed',
  'acme_failed',
  'store_failed',
  'not_public',
] as const;
export type ReasonCode = (typeof REASON_CODES)[number];

/** States of a host at the certificate manager; each has a text under domain.states.<state>. */
export const HOST_STATES = ['pending', 'valid', 'paused'] as const;

/** Help pages of the providers for DNS records (checked 2026-10-24), without tracking parameters. */
export const PROVIDER_GUIDES = [
  { id: 'ionos', name: 'IONOS', url: 'https://www.ionos.de/hilfe/domains/ip-adresse-konfigurieren/domain-mit-statischer-ip-adresse-verbinden/' },
  { id: 'strato', name: 'STRATO', url: 'https://www.strato.de/faq/domains/wie-kann-ich-bei-strato-meine-dns-eintraege-verwalten/' },
  { id: 'hetzner', name: 'Hetzner', url: 'https://docs.hetzner.com/dns-console/dns/manage-records/managing-a-records/' },
  { id: 'netcup', name: 'netcup', url: 'https://www.netcup.com/de/helpcenter/dokumentation/domain/dns-einstellungen' },
] as const;

/**
 * Commands the step shows for the server (docs/tls.md#einrichten,
 * docs/konfiguration.md): not translated, they are typed as they are.
 * `vos-core config` runs with sudo because the configuration file belongs
 * to root; it validates the value like a start, so nobody edits JSON.
 */
export const setPublicURLCommand = (host: string) => `sudo vos-core config set public_url https://${host}`;
export const SET_TLS_COMMAND = 'sudo vos-core config set tls acme';
export const UNSET_ADDR_COMMAND = 'sudo vos-core config unset addr';
// The Debian package names the unit vos-core.service; the steps say to use another name if it differs.
export const RESTART_COMMAND = 'sudo systemctl restart vos-core';
export const retryCommand = (host: string) => `sudo -u vereinos vos-core tls retry ${host}`;

export interface DnsRecord {
  type: 'A' | 'AAAA';
  name: string;
  value: string;
}

export interface HostStatus {
  host: string;
  state: string;
  /** A reason code, '' before the first attempt. */
  reason: string;
  /** End of the certificate (ISO), null without one. */
  validUntil: string | null;
  /** Next automatic attempt (ISO), null for none. */
  nextAttempt: string | null;
}

export interface Domain {
  host: string;
  hostIsIP: boolean;
  tls: 'acme' | 'off';
  addrs: { v4: string[]; v6: string[] };
  records: DnsRecord[];
  hosts: HostStatus[];
}

export interface CheckOutcome {
  reason: string;
  addrs: string[];
}

export interface DomainCheck {
  mode: 'http' | 'dns';
  host: CheckOutcome;
  wildcard: CheckOutcome;
}

const isString = (v: unknown): v is string => typeof v === 'string';
const isStrings = (v: unknown): v is string[] => Array.isArray(v) && v.every(isString);
const isTime = (v: unknown): v is string | null => v === null || (isString(v) && !Number.isNaN(Date.parse(v)));

function invalid(): never {
  throw new ApiError(200, 'invalid_response');
}

function toRecord(v: unknown): DnsRecord {
  const r = (v ?? {}) as Record<string, unknown>;
  if ((r.type !== 'A' && r.type !== 'AAAA') || !isString(r.name) || !isString(r.value)) invalid();
  return { type: r.type, name: r.name, value: r.value };
}

function toHost(v: unknown): HostStatus {
  const h = (v ?? {}) as Record<string, unknown>;
  if (!isString(h.host) || !isString(h.state) || !isString(h.reason) || !isTime(h.valid_until) || !isTime(h.next_attempt)) {
    invalid();
  }
  return { host: h.host, state: h.state, reason: h.reason, validUntil: h.valid_until, nextAttempt: h.next_attempt };
}

export function toDomain(body: unknown): Domain {
  const b = (body ?? {}) as Record<string, unknown>;
  const addrs = (b.addrs ?? {}) as Record<string, unknown>;
  if (
    !isString(b.host) ||
    typeof b.host_is_ip !== 'boolean' ||
    (b.tls !== 'acme' && b.tls !== 'off') ||
    !isStrings(addrs.v4) ||
    !isStrings(addrs.v6) ||
    !Array.isArray(b.records) ||
    !Array.isArray(b.hosts)
  ) {
    invalid();
  }
  return {
    host: b.host,
    hostIsIP: b.host_is_ip,
    tls: b.tls,
    addrs: { v4: addrs.v4, v6: addrs.v6 },
    records: b.records.map(toRecord),
    hosts: b.hosts.map(toHost),
  };
}

function toOutcome(v: unknown): CheckOutcome {
  const o = (v ?? {}) as Record<string, unknown>;
  if (!isString(o.reason) || !isStrings(o.addrs)) invalid();
  return { reason: o.reason, addrs: o.addrs };
}

export function toCheck(body: unknown): DomainCheck {
  const b = (body ?? {}) as Record<string, unknown>;
  if (b.mode !== 'http' && b.mode !== 'dns') invalid();
  return { mode: b.mode, host: toOutcome(b.host), wildcard: toOutcome(b.wildcard) };
}

/** Records, addresses and certificate state; 403 without core.system.read. */
export async function getDomain(signal?: AbortSignal): Promise<Domain> {
  return toDomain(await apiCall('GET', BASE, undefined, signal));
}

/**
 * Checks the records live. 429 "busy" or "rate_limited" carries
 * retryAfter. A check takes up to 15 seconds in the core, so the request
 * waits longer than others.
 */
export async function checkDomain(): Promise<DomainCheck> {
  return toCheck(await apiCall('POST', `${BASE}/check`, {}, undefined, 30_000));
}

/** The i18n key of a reason code; an unknown code gets a general text. */
export function reasonKey(code: string): string {
  return (REASON_CODES as readonly string[]).includes(code) ? `domain.reasons.${code}` : 'domain.reasons.unknown';
}

/** The i18n key of a host state; an unknown state gets a general text. */
export function stateKey(state: string): string {
  return (HOST_STATES as readonly string[]).includes(state) ? `domain.states.${state}` : 'domain.states.unknown';
}
