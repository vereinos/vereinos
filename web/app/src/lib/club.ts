// The club itself (/api/v1/club): name, colour and whether guests are
// allowed, public; the state of the setup wizard, which needs
// core.club.write (docs/verein.md).
import { CLUB_PATH } from './admin';
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/club';

export const CLUB_WIZARD_PATH = `${CLUB_PATH}/einrichten`;

export const RIGHT_CLUB_WRITE = 'core.club.write';

/** The id of the card "Guests" on Verwaltung → Verein; "My helpers" links there. */
export const GUESTS_ANCHOR = 'gaeste';

/** The steps of the wizard: language, club, you in the club, domain, security. */
export const WIZARD_STEPS = 5;

export const WIZARD_STATES = ['open', 'later', 'dismissed', 'done'] as const;
export type WizardState = (typeof WIZARD_STATES)[number];

export interface Club {
  name: string;
  /** #rrggbb, or null for the default colour. */
  color: string | null;
  /** Members may invite guests (Verwaltung → Verein); missing in an older core. */
  guestsEnabled?: boolean;
}

export interface Wizard {
  state: WizardState;
  /** 0 to WIZARD_STEPS - 1. */
  step: number;
}

const COLOR = /^#[0-9a-f]{6}$/;

export const isColor = (v: unknown): v is string => typeof v === 'string' && COLOR.test(v);

function toClub(body: unknown): Club {
  const b = (body ?? {}) as Record<string, unknown>;
  if (typeof b.name !== 'string' || !(b.color === null || isColor(b.color))) {
    throw new ApiError(200, 'invalid_response');
  }
  const club: Club = { name: b.name, color: b.color };
  if (typeof b.guests_enabled === 'boolean') club.guestsEnabled = b.guests_enabled;
  return club;
}

function toWizard(body: unknown): Wizard {
  const b = (body ?? {}) as Record<string, unknown>;
  if (
    !WIZARD_STATES.includes(b.state as WizardState) ||
    typeof b.step !== 'number' ||
    !Number.isInteger(b.step) ||
    b.step < 0 ||
    b.step >= WIZARD_STEPS
  ) {
    throw new ApiError(200, 'invalid_response');
  }
  return { state: b.state as WizardState, step: b.step };
}

/** Name and colour; needs no sign-in. */
export async function getClub(signal?: AbortSignal): Promise<Club> {
  return toClub(await apiCall('GET', BASE, undefined, signal));
}

/** Stores name and colour and returns what the core keeps (name trimmed, colour in lower case). */
export async function saveClub(club: Club): Promise<Club> {
  return toClub(await apiCall('PUT', BASE, { name: club.name, color: club.color }));
}

/** Switches guests on or off (core.club.write) and returns the club as the core keeps it. */
export async function saveGuestsEnabled(enabled: boolean): Promise<Club> {
  return toClub(await apiCall('PUT', BASE, { guests_enabled: enabled }));
}

/** The state of the wizard; 403 without core.club.write. */
export async function getWizard(signal?: AbortSignal): Promise<Wizard> {
  return toWizard(await apiCall('GET', `${BASE}/wizard`, undefined, signal));
}

export async function saveWizard(wizard: Wizard): Promise<Wizard> {
  return toWizard(await apiCall('PUT', `${BASE}/wizard`, { state: wizard.state, step: wizard.step }));
}

/** Whether the home page offers to continue the wizard. */
export const wizardPending = (w: Wizard) => w.state === 'open' || w.state === 'later';

/**
 * The last known club colour, so main.tsx can apply it before the first
 * render. Only the colour: the name is not needed that early.
 */
export const CLUB_STORAGE_KEY = 'vereinos.club';

function storage(): Storage | undefined {
  try {
    return window.localStorage;
  } catch {
    return undefined; // blocked, e.g. by privacy settings
  }
}

export function loadCachedColor(): string | null {
  try {
    const raw = storage()?.getItem(CLUB_STORAGE_KEY);
    if (!raw) return null;
    const { color } = JSON.parse(raw) as { color?: unknown };
    return isColor(color) ? color : null;
  } catch {
    return null;
  }
}

export function cacheColor(color: string | null): void {
  try {
    storage()?.setItem(CLUB_STORAGE_KEY, JSON.stringify({ color }));
  } catch {
    // Quota or privacy mode: the colour comes from the core on the next visit.
  }
}
