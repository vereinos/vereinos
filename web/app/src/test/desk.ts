import type { Wizard } from '@/lib/club';

/** A desk answer without entries; `active` lists the sections with a source. */
export function deskBody(over: Record<string, unknown> = {}) {
  return {
    sections: { today: [], new: [], tiles: [], wizards: [] },
    active: [],
    unavailable: [],
    unavailableSections: [],
    tiles: [],
    ...over,
  };
}

/** The entry of the source core.setup for a wizard, as the core builds it (desk_wiring.go). */
export function setupEntry(w: Wizard) {
  const text = w.step === 4 ? 'setup.textSecurity' : w.step === 3 ? 'setup.textDomain' : 'setup.text';
  return {
    source: 'core.setup',
    id: 'setup',
    title: { key: 'setup.title' },
    text: { key: text },
    url: '/verwaltung/verein/einrichten',
    step: { done: w.step, total: 5 },
  };
}

/** The desk of an account with core.club.write: the setup card while the wizard is open or later. */
export function setupDesk(w: Wizard | null) {
  const pending = w !== null && (w.state === 'open' || w.state === 'later');
  return deskBody({ active: ['wizards'], sections: { today: [], new: [], tiles: [], wizards: pending ? [setupEntry(w)] : [] } });
}

/** The card of the setup wizard on the desk. */
export const SETUP_CARD = 'article[data-source="core.setup"]';
