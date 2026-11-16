// Web push on this device (/api/v1/notifications/push,
// docs/benachrichtigungen.md#push): the service worker /sw.js, the
// subscription of the browser and the devices of the account. The device
// shows only the title of a notification; the text stays in VereinOS.
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/notifications/push';
export const SW_URL = '/sw.js';

/** ID of this device at the core; a UUID, nothing else. */
export const DEVICE_KEY = 'vereinos.pushDevice';
/** What was chosen in the hint of the list: "notNow" for good, "later" until the next sign-in. */
export const HINT_KEY = 'vereinos.pushHint';

export type HintChoice = 'later' | 'notNow';

/**
 * Version of the consent dialog (notifications.push.dialog.*), the same as
 * push.ConsentVersion of the core: raise both together when the texts
 * change in substance. The core takes no other version.
 */
export const PUSH_CONSENT_VERSION = 1;

export interface Device {
  id: string;
  label: string;
  createdAt: Date;
  lastSuccessAt?: Date;
  /** Whether the device consented to the current dialog; otherwise it gets no push. */
  consentCurrent: boolean;
}

/**
 * What this browser can do: "supported", "ios-install" (Safari on iOS
 * outside a home screen app, which has no push there) or "unsupported".
 */
export type Support = 'supported' | 'ios-install' | 'unsupported';

function isIOS(): boolean {
  const nav = window.navigator;
  return /iPad|iPhone|iPod/.test(nav.userAgent) || (nav.platform === 'MacIntel' && nav.maxTouchPoints > 1);
}

function standalone(): boolean {
  return (
    window.matchMedia?.('(display-mode: standalone)').matches === true ||
    (window.navigator as Navigator & { standalone?: boolean }).standalone === true
  );
}

export function pushSupport(): Support {
  const ok = 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
  if (ok) return 'supported';
  return isIOS() && !standalone() ? 'ios-install' : 'unsupported';
}

/** The permission for notifications, or "unsupported". */
export function permission(): NotificationPermission | 'unsupported' {
  return pushSupport() === 'supported' ? Notification.permission : 'unsupported';
}

function storage(): Storage | undefined {
  try {
    return window.localStorage;
  } catch {
    return undefined; // blocked, e.g. by privacy settings
  }
}

function read(key: string): string | null {
  try {
    return storage()?.getItem(key) ?? null;
  } catch {
    return null;
  }
}

function write(key: string, value: string | null): void {
  try {
    if (value === null) storage()?.removeItem(key);
    else storage()?.setItem(key, value);
  } catch {
    // full or blocked: then it is simply asked again
  }
}

export function thisDeviceId(): string | null {
  return read(DEVICE_KEY);
}

export function hintChoice(): HintChoice | null {
  const v = read(HINT_KEY);
  return v === 'later' || v === 'notNow' ? v : null;
}

export function setHintChoice(choice: HintChoice): void {
  write(HINT_KEY, choice);
}

/** At the next sign-in "Later" ends; "Not now" stays. */
export function clearLater(): void {
  if (hintChoice() === 'later') write(HINT_KEY, null);
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function date(v: unknown): Date | undefined {
  if (typeof v !== 'string') return undefined;
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? undefined : d;
}

/** Reads an answer of GET …/devices; entries that do not fit are left out. */
export function parseDevices(body: unknown): Device[] {
  if (!isRecord(body) || !Array.isArray(body.devices)) throw new ApiError(200, 'invalid_response');
  const out: Device[] = [];
  for (const d of body.devices) {
    if (!isRecord(d) || typeof d.id !== 'string') continue;
    const createdAt = date(d.createdAt);
    if (!createdAt) continue;
    const dev: Device = { id: d.id, label: typeof d.label === 'string' ? d.label : '', createdAt, consentCurrent: d.consentCurrent !== false };
    const last = date(d.lastSuccessAt);
    if (last) dev.lastSuccessAt = last;
    out.push(dev);
  }
  return out;
}

export async function listDevices(signal?: AbortSignal): Promise<Device[]> {
  return parseDevices(await apiCall('GET', `${BASE}/devices`, undefined, signal));
}

/** Signs a device off at the core; for this device also in the browser. */
export async function removeDevice(id: string): Promise<void> {
  await apiCall('DELETE', `${BASE}/devices/${encodeURIComponent(id)}`);
  if (id === thisDeviceId()) {
    write(DEVICE_KEY, null);
    await unsubscribeBrowser();
  }
}

async function serverKey(): Promise<string> {
  const body = await apiCall('GET', `${BASE}/key`);
  if (!isRecord(body) || typeof body.key !== 'string' || body.key === '') throw new ApiError(200, 'invalid_response');
  return body.key;
}

function decodeKey(b64url: string): Uint8Array<ArrayBuffer> {
  const b64 = b64url.replace(/-/g, '+').replace(/_/g, '/');
  const raw = atob(b64 + '='.repeat((4 - (b64.length % 4)) % 4));
  const out = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

function encodeKey(buf: ArrayBuffer | null): string {
  if (!buf) return '';
  let s = '';
  for (const b of new Uint8Array(buf)) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function sameKey(a: ArrayBuffer | null | undefined, b: Uint8Array): boolean {
  if (!a) return false;
  const x = new Uint8Array(a);
  return x.length === b.length && x.every((v, i) => v === b[i]);
}

/** Language of the app for the titles on the device, e.g. "de". */
function lang(): string {
  return (document.documentElement.lang || 'de').toLowerCase();
}

function subscriptionBody(sub: PushSubscription, label: string) {
  const json = sub.toJSON();
  return {
    endpoint: sub.endpoint,
    keys: { p256dh: json.keys?.p256dh ?? encodeKey(sub.getKey('p256dh')), auth: json.keys?.auth ?? encodeKey(sub.getKey('auth')) },
    lang: lang(),
    label: label.slice(0, 64),
  };
}

/** Reports sub to the core as a device after consent to this version of the dialog, and keeps its ID. */
async function report(sub: PushSubscription, label: string): Promise<string> {
  const body = await apiCall('POST', `${BASE}/devices`, { ...subscriptionBody(sub, label), consentVersion: PUSH_CONSENT_VERSION });
  if (!isRecord(body) || typeof body.id !== 'string') throw new ApiError(200, 'invalid_response');
  write(DEVICE_KEY, body.id);
  return body.id;
}

async function registration(): Promise<ServiceWorkerRegistration> {
  await navigator.serviceWorker.register(SW_URL, { scope: '/' });
  return navigator.serviceWorker.ready;
}

/**
 * Why enablePush failed in the browser: "unsupported" when the browser
 * lacks PushManager or a service worker after all, "subscribe" when the
 * service worker or the subscription at the push service of the browser
 * fails (AbortError, NotAllowedError: a privacy setting or a blocker, in
 * Brave without "Google services for push messaging"). Failures at the core
 * stay ApiError.
 */
export class PushEnableError extends Error {
  constructor(
    readonly kind: 'unsupported' | 'subscribe',
    options?: { cause?: unknown },
  ) {
    super(`push: ${kind}`, options);
    this.name = 'PushEnableError';
  }
}

/**
 * Turns push on for this device. Call it right in the click handler: the
 * browser asks for permission only on a user action. It returns the
 * permission; with "granted" the device is subscribed and reported. It
 * throws PushEnableError when the browser cannot subscribe and ApiError
 * when the core fails.
 */
export async function enablePush(label: string): Promise<NotificationPermission> {
  if (!('Notification' in window) || !('PushManager' in window) || !('serviceWorker' in navigator)) {
    throw new PushEnableError('unsupported');
  }
  // First, before anything awaits: the click must still count.
  const result = await Notification.requestPermission();
  if (result !== 'granted') return result;
  const [reg, key] = await Promise.all([
    registration().catch((e: unknown) => {
      throw new PushEnableError('subscribe', { cause: e });
    }),
    serverKey(),
  ]);
  const raw = decodeKey(key);
  let sub: PushSubscription | null;
  try {
    sub = await reg.pushManager.getSubscription();
    if (sub && !sameKey(sub.options.applicationServerKey, raw)) {
      await sub.unsubscribe();
      sub = null;
    }
    sub ??= await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: raw });
  } catch (e) {
    throw new PushEnableError('subscribe', { cause: e });
  }
  await report(sub, label);
  return result;
}

let brave: Promise<boolean> | undefined;

/**
 * Whether this is Brave (navigator.brave.isBrave), asked once and kept.
 * Brave subscribes to push only with "Use Google services for push
 * messaging" on; the dialog then names that setting.
 */
export function isBrave(): Promise<boolean> {
  brave ??= (async () => {
    try {
      const b = (navigator as Navigator & { brave?: { isBrave?: () => Promise<boolean> } }).brave;
      return typeof b?.isBrave === 'function' && (await b.isBrave()) === true;
    } catch {
      return false;
    }
  })();
  return brave;
}

/** For tests: asks isBrave anew. */
export function forgetBrave(): void {
  brave = undefined;
}

/**
 * At the start of the app with permission "granted": confirms this device
 * at the core again (last seen, a renewed subscription, a new key of the
 * core) with PUT …/devices/{id}. It never creates a device: only the
 * consent dialog does (enablePush). If the signed-in account does not have
 * the stored ID (signed off on another device, another account signed in
 * here, a new key of the core dropped every device), or no ID is stored,
 * the browser subscription ends and the device stays off. If the device
 * consented to an older dialog (409), everything stays and it returns
 * "consent": the app asks again, and until then the core sends nothing.
 */
export async function syncPush(label: string): Promise<'consent' | undefined> {
  if (permission() !== 'granted') return;
  const reg = await navigator.serviceWorker.getRegistration('/');
  let sub = await reg?.pushManager.getSubscription();
  if (!reg || !sub) return;
  const id = thisDeviceId();
  if (id === null) {
    await sub.unsubscribe();
    return;
  }
  const raw = decodeKey(await serverKey());
  if (!sameKey(sub.options.applicationServerKey, raw)) {
    await sub.unsubscribe();
    sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: raw });
  }
  try {
    await apiCall('PUT', `${BASE}/devices/${encodeURIComponent(id)}`, subscriptionBody(sub, label));
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) {
      write(DEVICE_KEY, null);
      await sub.unsubscribe();
      return;
    }
    if (e instanceof ApiError && e.status === 409) return 'consent';
    throw e;
  }
  return undefined;
}

async function unsubscribeBrowser(): Promise<void> {
  try {
    if (!('serviceWorker' in navigator)) return;
    const reg = await navigator.serviceWorker.getRegistration('/');
    await (await reg?.pushManager.getSubscription())?.unsubscribe();
  } catch {
    // the browser keeps it; the core does not know it any more
  }
}

/** Whether this browser holds a subscription. */
export async function subscribed(): Promise<boolean> {
  if (pushSupport() !== 'supported') return false;
  try {
    const reg = await navigator.serviceWorker.getRegistration('/');
    return !!(await reg?.pushManager.getSubscription());
  } catch {
    return false;
  }
}

/**
 * When signing out of VereinOS: this device gets no push any more, at the
 * core and in the browser. Errors are ignored; signing out goes on.
 */
export async function forgetThisDevice(): Promise<void> {
  const id = thisDeviceId();
  write(DEVICE_KEY, null);
  if (id) {
    try {
      await apiCall('DELETE', `${BASE}/devices/${encodeURIComponent(id)}`, undefined, undefined, 5_000);
    } catch {
      // gone already, offline or the session ended: the core drops it later
    }
  }
  await unsubscribeBrowser();
}

/**
 * "Not now" when asked to consent again: this device gets no push any
 * more, at the core and in the browser, as when signing out.
 */
export async function declineConsent(): Promise<void> {
  await forgetThisDevice();
}

/**
 * When signing out everywhere: no device of the account gets push any
 * more, the lost phone included. Errors are ignored; signing out goes on.
 */
export async function forgetAllDevices(): Promise<void> {
  try {
    await apiCall('DELETE', `${BASE}/devices`, undefined, undefined, 5_000);
  } catch {
    // offline or the session ended: the devices stay in the list
  }
}

/** A name for this device from the browser, e.g. ["Firefox", "Android"]. */
export function browserAndSystem(ua: string): { browser: string; system: string } {
  const browser = /Edg\//.test(ua)
    ? 'Edge'
    : /OPR\//.test(ua)
      ? 'Opera'
      : /SamsungBrowser\//.test(ua)
        ? 'Samsung Internet'
        : /Firefox\/|FxiOS\//.test(ua)
          ? 'Firefox'
          : /Chrome\/|CriOS\//.test(ua)
            ? 'Chrome'
            : /Safari\//.test(ua)
              ? 'Safari'
              : '';
  const system = /Android/.test(ua)
    ? 'Android'
    : /iPhone|iPad|iPod/.test(ua)
      ? 'iOS'
      : /Windows/.test(ua)
        ? 'Windows'
        : /Mac OS X|Macintosh/.test(ua)
          ? 'macOS'
          : /CrOS/.test(ua)
            ? 'ChromeOS'
            : /Linux/.test(ua)
              ? 'Linux'
              : '';
  return { browser, system };
}
