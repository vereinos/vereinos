import { randomUUID } from 'node:crypto';
import { chmodSync, mkdirSync, readFileSync, renameSync, rmdirSync, rmSync, statSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { expect, type CDPSession, type Locator, type Page } from '@playwright/test';
import { texts } from './i18n.ts';

// Helpers of the core flows (flows/core, scripts/browsercheck --core): a
// virtual WebAuthn authenticator of Chromium (CDP), the passkeys of the
// set-up and the HTTP API of the core with the session of a page. The real
// passkey ceremony runs against the unchanged vos-core; nothing here
// exists in the core.

/** The four views every core flow runs in (playwright.config.ts). */
export const VIEWS = ['mobile-hell', 'mobile-dunkel', 'desktop-hell', 'desktop-dunkel'] as const;

/**
 * Where the set-up leaves the session and the passkeys for the flows: /tmp
 * of the runner container, never the output directory, gone with the
 * container.
 */
export const CORE_DIR = '/tmp/vos-e2e-core';
/** The session of the administrator (storageState of Playwright). */
export const SESSION = path.join(CORE_DIR, 'session.json');

/** The display name of the administrator the set-up creates. */
export const ADMIN = 'Erika Vorstand';

/**
 * The member the set-up links with the administrator's account (POST
 * /api/v1/members/self): inviting helpers needs a member. Not in MEMBERS,
 * which the flows look for by name.
 */
export const ADMIN_MEMBER = { given_name: 'Erika', family_name: 'Vorstand', joined_on: '2018-04-01' };

/** Invented members; the flow personen looks for these three. */
export const MEMBERS = [
  { given_name: 'Anna', family_name: 'Beispiel', joined_on: '2019-03-01' },
  { given_name: 'Bernd', family_name: 'Muster', joined_on: '2021-09-15' },
  { given_name: 'Clara', family_name: 'Probe', joined_on: '2024-01-10' },
];
/**
 * Every optional member field, turned on by the set-up, and the invented
 * details of the first member; the flow personen looks for them. The
 * hint on member details stays open, so the member list shows it.
 */
export const MEMBER_FIELDS = ['member_number', 'email', 'phone', 'street', 'postal_code', 'city', 'country', 'birth_date'];
export const MEMBER_DETAILS = {
  member_number: '17',
  email: 'anna.beispiel@example.org',
  phone: '0371 123456',
  street: 'Lindenweg 1',
  postal_code: '09111',
  city: 'Chemnitz',
  country: 'DE',
  birth_date: '1990-05-17',
};
/**
 * Invented departments: Fußball with two fee types and Jugend below it,
 * and Turnen. The first member is in Fußball with the first fee type; the
 * flows abteilungen and personen look for them.
 */
export const DEPARTMENTS = [
  { name: 'Fußball', fees: ['Erwachsene', 'Kinder'], children: [{ name: 'Jugend', fees: [] as string[] }] },
  { name: 'Turnen', fees: [] as string[], children: [] },
];

/**
 * Invented groups: Übungsleiter by hand with the first two members, and
 * Jugend Fußball by rule over Fußball with its sub-departments (the first
 * member is in it). The flow gruppen looks for them.
 */
export const GROUPS = { manual: 'Übungsleiter', rule: 'Jugend Fußball' };

/**
 * The role next to admin; the flow rollen looks for it. Its name is no
 * template's ("Kassenprüfung" is one) and no prefix of a role the flows
 * create per project, so a search by name finds only this role.
 */
export const ROLE = { id: 'kassenpruefung', name: 'Prüfrolle Testverein', rights: ['core.members.read'] };

/**
 * The department leader of the flow abteilungsleitung: the set-up gives
 * the third member (Clara Probe, in no department) an account and keeps
 * its session in LEAD_SESSION. Each project gives it a role of its own for
 * Fußball only (leadRole, created by the set-up, reading and writing
 * members), so the projects do not take each other's assignment away.
 */
export const LEAD = `${MEMBERS[2]!.given_name} ${MEMBERS[2]!.family_name}`;
export const LEAD_SESSION = path.join(CORE_DIR, 'lead-session.json');

/**
 * Files in the output directory between the set-up and scripts/browsercheck
 * --core: ask (set-up done, make the core backup now), then done or failed.
 * The script removes them at the end.
 */
export const BACKUP_MARKERS = { ask: '.core-backup-ask', done: '.core-backup-done', failed: '.core-backup-failed' } as const;
export function leadRole(project: string): { id: string; name: string; rights: string[] } {
  return { id: `leitung-${project}`, name: `Abteilungsleitung ${project}`, rights: ['core.members.read', 'core.members.write'] };
}

/** A credential as WebAuthn.getCredentials returns it and WebAuthn.addCredential takes it. */
export interface Passkey {
  credentialId: string;
  isResidentCredential: boolean;
  rpId?: string;
  privateKey: string;
  userHandle?: string;
  signCount: number;
}

/** A virtual authenticator attached to one page. */
export interface Authenticator {
  cdp: CDPSession;
  id: string;
}

/**
 * Adds a virtual authenticator to page: a platform authenticator with
 * resident keys that confirms every request at once (user present and
 * verified), as a phone with fingerprint would.
 */
export async function authenticator(page: Page): Promise<Authenticator> {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('WebAuthn.enable', { enableUI: false });
  const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: {
      protocol: 'ctap2',
      ctap2Version: 'ctap2_1',
      transport: 'internal',
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });
  return { cdp, id: authenticatorId };
}

/** Removes the authenticator from its page. */
export async function removeAuthenticator(a: Authenticator): Promise<void> {
  await a.cdp.send('WebAuthn.removeVirtualAuthenticator', { authenticatorId: a.id });
}

function passkeyFile(name: string): string {
  return path.join(CORE_DIR, `passkey-${name}.json`);
}

/** Keeps the only credential of a for the flows, under name. */
export async function savePasskey(a: Authenticator, name: string): Promise<Passkey> {
  const { credentials } = await a.cdp.send('WebAuthn.getCredentials', { authenticatorId: a.id });
  if (credentials.length !== 1) throw new Error(`virtual authenticator holds ${credentials.length} credentials, want 1`);
  const c = credentials[0]!;
  const key: Passkey = {
    credentialId: c.credentialId,
    isResidentCredential: c.isResidentCredential,
    rpId: c.rpId,
    privateKey: c.privateKey,
    userHandle: c.userHandle,
    signCount: c.signCount,
  };
  mkdirSync(CORE_DIR, { recursive: true, mode: 0o700 });
  writeFileSync(passkeyFile(name), JSON.stringify(key), { mode: 0o600 });
  chmodSync(passkeyFile(name), 0o600);
  return key;
}

/**
 * A new authenticator on page holding the passkey saved under name, with
 * the signature counter it had when it was saved. Flows that sign with it
 * side by side must do so one after the other (withLock) and save it again
 * afterwards: a counter that does not grow makes the core reject the
 * passkey as cloned.
 */
export async function usePasskey(page: Page, name: string): Promise<Authenticator> {
  const key = JSON.parse(readFileSync(passkeyFile(name), 'utf8')) as Passkey;
  const a = await authenticator(page);
  await a.cdp.send('WebAuthn.addCredential', { authenticatorId: a.id, credential: key });
  return a;
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/**
 * Runs fn while holding the lock name, shared by all workers of the run
 * (processes in the same runner container, CORE_DIR): see lockIn.
 */
export async function withLock<T>(name: string, fn: () => Promise<T>): Promise<T> {
  return lockIn(CORE_DIR, name, fn);
}

/** How long a lock may lack its owner file before it counts as left by a dead worker. */
export const NO_OWNER_MS = 5_000;

/**
 * Runs fn while holding the lock name in dir: a directory only one process
 * can create, with the file owner ("<pid> <token>"). The lock is broken
 * only when its holder is gone (the process no longer exists, or the owner
 * file is still missing NO_OWNER_MS after the directory was made), never
 * for its age: a turn of a phone project takes its time. Breaking happens
 * under a second lock (<name>.lock.break) and removes the directory by
 * rename first, so two waiters never both break, and none breaks a lock
 * taken in between. On release the directory is only removed while the
 * owner file still holds this call's token.
 */
export async function lockIn<T>(dir: string, name: string, fn: () => Promise<T>): Promise<T> {
  mkdirSync(dir, { recursive: true, mode: 0o700 });
  const lock = path.join(dir, `${name}.lock`);
  const token = `${process.pid} ${randomUUID()}`;
  while (!tryLock(lock, token)) {
    breakIfLeft(lock);
    await sleep(100);
  }
  try {
    return await fn();
  } finally {
    if (ownerOf(lock) === token) remove(lock);
  }
}

// mkdir and writing the owner are synchronous, without a turn of the event
// loop between them: only a killed process leaves a lock without owner.
function tryLock(lock: string, token: string): boolean {
  try {
    mkdirSync(lock);
  } catch (e) {
    if ((e as NodeJS.ErrnoException).code === 'EEXIST') return false;
    throw e;
  }
  const tmp = path.join(lock, 'owner.new');
  writeFileSync(tmp, token);
  renameSync(tmp, path.join(lock, 'owner'));
  return true;
}

function ownerOf(lock: string): string | undefined {
  try {
    return readFileSync(path.join(lock, 'owner'), 'utf8');
  } catch {
    return undefined;
  }
}

function breakIfLeft(lock: string): void {
  const breaker = `${lock}.break`;
  try {
    mkdirSync(breaker);
  } catch {
    // Another waiter is breaking; its check is synchronous, so a breaker
    // lock older than NO_OWNER_MS was left by a killed process.
    try {
      if (Date.now() - statSync(breaker).mtimeMs > NO_OWNER_MS) rmdirSync(breaker);
    } catch {
      // Released in between.
    }
    return;
  }
  try {
    if (left(lock)) remove(lock);
  } finally {
    rmSync(breaker, { recursive: true, force: true });
  }
}

/** Whether the lock was left by a holder that is gone. */
function left(lock: string): boolean {
  let made: number;
  try {
    made = statSync(lock).mtimeMs;
  } catch {
    return false;
  }
  const pid = Number((ownerOf(lock) ?? '').split(' ')[0]);
  if (!Number.isInteger(pid) || pid <= 0) return Date.now() - made > NO_OWNER_MS;
  return !alive(pid);
}

function alive(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch (e) {
    return (e as NodeJS.ErrnoException).code === 'EPERM';
  }
}

function remove(lock: string): void {
  const gone = `${lock}.gone-${randomUUID()}`;
  try {
    renameSync(lock, gone);
  } catch {
    return;
  }
  rmSync(gone, { recursive: true, force: true });
}

/**
 * The limit of vos-core for POST requests under /api/v1/auth per client
 * address (core/internal/auth/ratelimit.go: hostBurst, hostRatePerMin).
 * All requests of the runner come from 127.0.0.1, so they share one bucket.
 * The rate here is a tenth slower, for the clocks.
 */
export const AUTH_BURST = 5;
export const AUTH_PER_MS = 10 / 60_000 / 1.1;

/** A token bucket as the core keeps it; tokens below 0 are promised. */
export interface Bucket {
  tokens: number;
  at: number;
}

/**
 * Takes n tokens from b at now and returns the new bucket and how long to
 * wait before sending (pure, for the tests).
 */
export function take(b: Bucket | undefined, n: number, now: number, burst = AUTH_BURST, perMs = AUTH_PER_MS): { bucket: Bucket; wait: number } {
  const start = b ?? { tokens: burst, at: now };
  const tokens = Math.min(burst, start.tokens + Math.max(0, now - start.at) * perMs) - n;
  return { bucket: { tokens, at: now }, wait: tokens >= 0 ? 0 : Math.ceil(-tokens / perMs) };
}

/**
 * Waits until n more POST requests under /api/v1/auth stay within the
 * limit of the core, so no flow runs into 429 (which the browser logs as
 * a console error). Every such request of the runner goes through here;
 * the bucket starts full with the fresh core.
 */
export async function pace(n: number): Promise<void> {
  const file = path.join(CORE_DIR, 'auth-bucket.json');
  const wait = await withLock('auth-bucket', async () => {
    let b: Bucket | undefined;
    try {
      b = JSON.parse(readFileSync(file, 'utf8')) as Bucket;
    } catch {
      b = undefined;
    }
    const next = take(b, n, Date.now());
    writeFileSync(`${file}.new`, JSON.stringify(next.bucket));
    renameSync(`${file}.new`, file);
    return next.wait;
  });
  if (wait > 0) await sleep(wait);
}

/** The answer of the core to one API call. */
export interface Answer {
  status: number;
  /** The JSON body; null without one. */
  body: unknown;
}

/**
 * One request to the HTTP API of the core from inside page, with its
 * session, as the web UI sends it (same origin, so the core's origin check
 * sees the page). page must show a page of the core.
 */
export async function request(page: Page, method: string, url: string, body?: unknown): Promise<Answer> {
  return page.evaluate(
    async ({ method, url, body }) => {
      const res = await fetch(url, {
        method,
        headers: body === undefined ? { Accept: 'application/json' } : { Accept: 'application/json', 'Content-Type': 'application/json' },
        body: body === undefined ? undefined : JSON.stringify(body),
        credentials: 'same-origin',
      });
      const text = await res.text();
      let parsed: unknown = null;
      try {
        parsed = text ? JSON.parse(text) : null;
      } catch {
        parsed = text;
      }
      return { status: res.status, body: parsed };
    },
    { method, url, body },
  );
}

/**
 * Confirms the session of page with its passkey (POST /api/v1/auth/reauth),
 * as the dialog of the web UI does before a sensitive change.
 */
export async function reauth(page: Page): Promise<void> {
  await pace(2);
  const res = await page.evaluate(async () => {
    const post = (path: string, body?: unknown) =>
      fetch(`/api/v1/auth${path}`, {
        method: 'POST',
        headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
        body: JSON.stringify(body ?? {}),
        credentials: 'same-origin',
      });
    const begin = (await (await post('/reauth/begin')).json()) as { ceremony: string; options: PublicKeyCredentialRequestOptionsJSON };
    const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(begin.options);
    const cred = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential;
    const finish = await post('/reauth/finish', { ceremony: begin.ceremony, credential: cred.toJSON() });
    // Read every answer to the end: an unread body keeps the request open,
    // and every later check would wait for network idle until its time runs out.
    await finish.text();
    return finish.status;
  });
  if (res !== 200 && res !== 204) throw new Error(`reauth: HTTP ${res}`);
}

/**
 * request, but a 403 reauth_required is answered with reauth and the call
 * made once more; any other answer than 2xx fails with what the core said.
 */
export async function api(page: Page, method: string, url: string, body?: unknown): Promise<unknown> {
  let res = await request(page, method, url, body);
  if (res.status === 403 && (res.body as { error?: unknown } | null)?.error === 'reauth_required') {
    await reauth(page);
    res = await request(page, method, url, body);
  }
  if (res.status < 200 || res.status > 299) {
    throw new Error(`${method} ${url}: HTTP ${res.status} ${JSON.stringify(res.body)}`);
  }
  return res.body;
}

/**
 * Accepts the invitation link on page (a page of the core in a context of
 * its own, without session): a new account with a passkey of a fresh
 * authenticator, as the invited person would create it.
 */
export async function acceptInvite(page: Page, link: string, displayName: string): Promise<void> {
  const token = new URL(link).hash.replace(/^#/, '');
  const a = await authenticator(page);
  await pace(2);
  try {
    const status = await page.evaluate(
      async ({ token, displayName }) => {
        const post = (path: string, body?: unknown) =>
          fetch(`/api/v1/auth${path}`, {
            method: 'POST',
            headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
            body: JSON.stringify(body ?? {}),
            credentials: 'same-origin',
          });
        const res = await post('/invite/begin', { token, display_name: displayName });
        // Read every answer to the end: an unread body keeps the request open,
        // and every later check would wait for network idle until its time runs out.
        if (!res.ok) {
          await res.text();
          return res.status;
        }
        const begin = (await res.json()) as { ceremony: string; options: PublicKeyCredentialCreationOptionsJSON };
        const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(begin.options);
        const cred = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential;
        const finish = await post('/invite/finish', { ceremony: begin.ceremony, credential: cred.toJSON() });
        await finish.text();
        return finish.status;
      },
      { token, displayName },
    );
    if (status < 200 || status > 299) throw new Error(`invitation: HTTP ${status}`);
  } finally {
    await removeAuthenticator(a);
  }
}

/**
 * Clicks action with the passkey of the administrator at hand, confirms
 * with it when the page asks (the reauth dialog; another view may have
 * confirmed the shared session a moment ago), then waits for result, or
 * runs done instead when given.
 */
export async function withFreshConfirmation(page: Page, action: () => Promise<void>, result: Locator, done?: () => Promise<void>): Promise<void> {
  // exact: the assistants have a button "Mit Passkey bestätigen und …" of their own.
  const confirm = page.getByRole('button', { name: texts('app')('auth.security.reauth.passkey'), exact: true });
  await withPasskey(page, async () => {
    await action();
    await expect(confirm.or(result).first()).toBeVisible();
    if (await confirm.isVisible()) {
      await pace(2);
      await confirm.click();
    }
    if (done) await done();
    else await expect(result).toBeVisible();
  });
}

/**
 * Runs fn with the passkey of the administrator at hand, one flow at a
 * time, and keeps its signature counter afterwards, also when fn fails
 * (usePasskey).
 */
export async function withPasskey<T>(page: Page, fn: () => Promise<T>): Promise<T> {
  return withLock('passkey-admin', async () => {
    const passkey = await usePasskey(page, 'admin');
    try {
      return await fn();
    } finally {
      // Also after a failure: a signature made before it raised the counter,
      // and a stale counter would make the next flow's passkey look cloned.
      try {
        await savePasskey(passkey, 'admin');
      } finally {
        await removeAuthenticator(passkey);
      }
    }
  });
}

/**
 * Whether the club has the role id. Asks the list of roles: a GET of a
 * role that is not there answers 404, which the browser logs as a console
 * error, a finding of the check.
 */
export async function hasRole(page: Page, id: string): Promise<boolean> {
  const { roles } = (await api(page, 'GET', '/api/v1/roles')) as { roles: { id: string }[] };
  return roles.some((r) => r.id === id);
}

/** Creates role unless the club has it already (a second run finds it). */
export async function ensureRole(page: Page, role: { id: string; name: string; rights: string[] }): Promise<void> {
  if (await hasRole(page, role.id)) return;
  await withPasskey(page, () => api(page, 'POST', '/api/v1/roles', role));
}
