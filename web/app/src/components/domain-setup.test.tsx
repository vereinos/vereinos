import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import { CLUB_WIZARD_PATH, type Wizard } from '@/lib/club';
import {
  DOCS_CONFIGURATION,
  DOCS_TLS_SETUP,
  DOMAIN_PATH,
  HOST_STATES,
  PROVIDER_GUIDES,
  REASON_CODES,
  reasonKey,
  stateKey,
} from '@/lib/domain';
import { calls, click, flush, jsonResponse, renderApp, stubApi } from '@/test/render';
import { resetAutoCheck } from './domain-setup';

const DOMAIN = '/api/v1/setup/domain';
const CHECK = `${DOMAIN}/check`;
const WIZARD = '/api/v1/club/wizard';

const ACME = {
  host: 'verein.example',
  host_is_ip: false,
  tls: 'acme',
  addrs: { v4: ['203.0.113.10'], v6: ['2001:db8::10'] },
  records: [
    { type: 'A', name: 'verein.example', value: '203.0.113.10' },
    { type: 'AAAA', name: 'verein.example', value: '2001:db8::10' },
    { type: 'A', name: '*.verein.example', value: '203.0.113.10' },
    { type: 'AAAA', name: '*.verein.example', value: '2001:db8::10' },
  ],
  hosts: [
    { host: 'imkerei-k7m2qx9a.verein.example', state: 'paused', reason: 'acme_failed', valid_until: null, next_attempt: null },
    { host: 'kasse-23456789.verein.example', state: 'pending', reason: '', valid_until: null, next_attempt: '2026-10-24T09:05:00Z' },
    { host: 'verein.example', state: 'valid', reason: 'ok', valid_until: '2027-01-20T08:00:00Z', next_attempt: null },
  ],
};

const CHECKED = {
  mode: 'http',
  host: { reason: 'ok', addrs: [] },
  wildcard: { reason: 'dns_missing', addrs: [] },
};

type Route = (init?: RequestInit) => Response | Promise<Response>;

/** Wizard at `step`, domain API with `domain` (or a status) and `check`. */
function api({
  wizard = { state: 'open', step: 2 } as Wizard,
  domain = ACME as unknown,
  domainStatus = 200,
  check = (() => jsonResponse(CHECKED)) as Route,
} = {}) {
  const state = { puts: [] as unknown[] };
  const routes: Record<string, Route> = {
    'GET /api/v1/club': () => jsonResponse({ name: 'TSV', color: null }),
    [`GET ${WIZARD}`]: () => jsonResponse(wizard),
    [`PUT ${WIZARD}`]: (init) => {
      const body = JSON.parse(String(init?.body)) as Wizard;
      state.puts.push(body);
      return jsonResponse(body);
    },
    [`GET ${DOMAIN}`]: () => (domainStatus === 200 ? jsonResponse(domain) : jsonResponse({ error: 'forbidden' }, domainStatus)),
    [`POST ${CHECK}`]: check,
  };
  return { state, routes };
}

const heading = (c: HTMLElement) => c.querySelector('h1');
const politeTexts = (c: HTMLElement) => [...c.querySelectorAll('[aria-live="polite"]')].map((e) => e.textContent ?? '');

function button(container: ParentNode, text: string) {
  const b = [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b as HTMLElement;
}

const findButton = (container: ParentNode, text: string) =>
  [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text) ?? null;

beforeEach(() => resetAutoCheck());
afterEach(() => {
  delete (navigator as { clipboard?: unknown }).clipboard;
});

describe('setup step "Domain"', () => {
  it('shows step 3 with the records of the core and checks them on opening', async () => {
    const a = api();
    const fetchMock = stubApi({ routes: a.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    await flush();
    expect(heading(app.container)?.textContent).toBe('Domain');
    expect(document.activeElement).toBe(heading(app.container));
    expect(app.text()).toContain('Schritt 3 von 4');
    const rows = [...app.container.querySelectorAll('tbody tr')].map((tr) =>
      [...tr.querySelectorAll('td')].map((td) => td.querySelector('.font-mono, .break-all')?.textContent ?? td.textContent),
    );
    expect(rows.map((r) => r.slice(0, 3))).toEqual([
      ['A', 'verein.example', '203.0.113.10'],
      ['AAAA', 'verein.example', '2001:db8::10'],
      ['A', '*.verein.example', '203.0.113.10'],
      ['AAAA', '*.verein.example', '2001:db8::10'],
    ]);
    expect(app.text()).toContain('AAAA-Einträge nur, wenn dein Anbieter IPv6 gibt.');
    expect(app.text()).toContain('„@“');
    expect(app.text()).toContain('bis zu einer Stunde');

    // The result of the check is announced politely.
    const live = politeTexts(app.container).join(' ');
    expect(live).toContain('verein.example: Alles richtig eingetragen.');
    expect(live).toContain(
      'Für *.verein.example fehlt noch der Eintrag. Ohne ihn läuft VereinOS, aber Module mit eigener Oberfläche sind nicht erreichbar.',
    );
    expect(calls(fetchMock).filter((c) => c === `POST ${CHECK}`)).toHaveLength(1);
    // The body is {} with a JSON content type (CSRF).
    const post = fetchMock.mock.calls.find(([u, i]) => u === CHECK && i?.method === 'POST')!;
    expect(post[1]?.body).toBe('{}');
    expect((post[1]?.headers as Record<string, string>)['Content-Type']).toBe('application/json');

    // TLS state per host, never by colour alone.
    expect(app.text()).toContain('Aktiv: verein.example hat ein gültiges Zertifikat');
    expect(app.text()).toContain('Pausiert');
    expect(app.text()).toContain('sudo -u vereinos vos-core tls retry imkerei-k7m2qx9a.verein.example');
    expect(app.text()).toContain('Let’s Encrypt hat die Bestellung abgelehnt');
    expect(app.text()).toContain('Wartet auf den ersten Versuch');
    expect(app.text()).toContain('Gültig bis');
    expect(app.text()).toContain('Nächster Versuch');

    // Check again on request; the buttons inside the form do not submit it.
    await click(button(app.container, 'Einträge prüfen'));
    await flush();
    expect(heading(app.container)?.textContent).toBe('Domain');
    expect(a.state.puts).toEqual([]);
  });

  it('"Kopieren" puts the value on the clipboard and says "Kopiert"', async () => {
    const writeText = vi.fn(async () => {});
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });
    stubApi({ routes: api().routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    await flush();
    const copy = app.container.querySelector('button[aria-label="Wert für A *.verein.example kopieren"]') as HTMLElement;
    expect(copy.textContent).toBe('Kopieren');
    expect(copy.getAttribute('type')).toBe('button');
    await click(copy);
    await flush();
    expect(writeText).toHaveBeenCalledWith('203.0.113.10');
    expect(politeTexts(app.container)).toContain('Kopiert: Wert für A *.verein.example.');
    expect(heading(app.container)?.textContent).toBe('Domain');
  });

  it('shows the addresses and a general text for an unknown reason', async () => {
    const check = () =>
      jsonResponse({
        mode: 'http',
        host: { reason: 'dns_other_host', addrs: ['198.51.100.7'] },
        wildcard: { reason: 'something_new', addrs: [] },
      });
    stubApi({ routes: api({ check }).routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH, settings: { scheme: 'system', language: 'en' } });
    await flush();
    await flush();
    const live = politeTexts(app.container).join(' ');
    expect(live).toContain('verein.example: An address leads to another server');
    expect(live).toContain('Affected addresses: 198.51.100.7');
    expect(live).toContain('*.verein.example: There is a problem this interface does not know yet.');
  });

  it('with tls "off" says so with a link and offers nothing to switch', async () => {
    const check = () =>
      jsonResponse({ mode: 'dns', host: { reason: 'dns_other_host', addrs: ['198.51.100.7'] }, wildcard: { reason: 'ok', addrs: [] } });
    stubApi({ routes: api({ domain: { ...ACME, tls: 'off', hosts: [] }, check }).routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    await flush();
    const tls = app.container.querySelector('section[aria-labelledby="domain-tls-title"]')!;
    expect(tls.textContent).toContain('TLS ist ausgeschaltet. Das ist richtig, wenn ein eigener Proxy');
    const link = tls.querySelector('a')!;
    expect(link.getAttribute('href')).toBe(DOCS_TLS_SETUP);
    expect(link.getAttribute('rel')).toBe('noopener noreferrer');
    expect(tls.querySelectorAll('input, button, select, [role="switch"]')).toHaveLength(0);
    expect(app.text()).toContain('Weil TLS ausgeschaltet ist, prüft es Port 80 nicht.');
    expect(politeTexts(app.container).join(' ')).toContain('Steht ein eigener Proxy vor VereinOS, ist das richtig.');
  });

  it('a 429 says "Bitte kurz warten" and locks the button until Retry-After', async () => {
    let posts = 0;
    const check = () => {
      posts++;
      return posts === 1
        ? new Response(JSON.stringify({ error: 'rate_limited' }), {
            status: 429,
            headers: { 'Content-Type': 'application/json', 'Retry-After': '1' },
          })
        : jsonResponse(CHECKED);
    };
    stubApi({ routes: api({ check }).routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    await flush();
    expect(politeTexts(app.container).join(' ')).toContain('Bitte kurz warten: Die nächste Prüfung geht in 1 Sekunde.');
    const b = button(app.container, 'Einträge prüfen');
    expect(b.getAttribute('aria-disabled')).toBe('true');
    await click(b);
    await flush();
    expect(posts).toBe(1);
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 1100));
    });
    expect(b.getAttribute('aria-disabled')).toBeNull();
    await click(b);
    await flush();
    expect(posts).toBe(2);
    expect(politeTexts(app.container).join(' ')).toContain('verein.example: Alles richtig eingetragen.');
  });

  it('without core.system.read says "nur Administratoren" and the wizard goes on', async () => {
    const a = api({ domainStatus: 403 });
    const fetchMock = stubApi({ routes: a.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expect(heading(app.container)?.textContent).toBe('Domain');
    expect(app.container.querySelector('[role="note"]')?.textContent).toContain('Domain und Zertifikate sehen nur Administratoren');
    expect(calls(fetchMock)).not.toContain(`POST ${CHECK}`);
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)?.textContent).toBe('Zugang absichern');
    await click(button(app.container, 'Zurück'));
    await flush();
    await click(button(app.container, 'Später'));
    await flush();
    expect(a.state.puts).toEqual([{ state: 'later', step: 2 }]);

    const again = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    await click(button(again.container, 'Jetzt nicht'));
    await flush();
    expect(a.state.puts).toEqual([
      { state: 'later', step: 2 },
      { state: 'dismissed', step: 2 },
    ]);

    // The menu has the wizard entry (core.club.write), but no domain entry.
    const home = await renderApp();
    await flush();
    await click(home.container.querySelector('button[aria-expanded]'));
    await flush();
    expect(findButton(home.container, 'Verein einrichten')).toBeTruthy();
    expect(findButton(home.container, 'Domain und Zertifikate')).toBeNull();
  });

  it('the menu entry leads to the settings page', async () => {
    stubApi({ routes: api().routes });
    const app = await renderApp();
    await flush();
    await click(app.container.querySelector('button[aria-expanded]'));
    await flush();
    const entry = button(app.container, 'Domain und Zertifikate');
    expect(entry.getAttribute('href')).toBe(DOMAIN_PATH);
    await click(entry);
    await flush();
    await flush();
    expect(heading(app.container)?.textContent).toBe('Domain und Zertifikate');
    expect(app.container.querySelectorAll('tbody tr')).toHaveLength(4);
  });

  it('with an IP address as public_url explains that a domain is needed', async () => {
    const fetchMock = stubApi({
      routes: api({ domain: { ...ACME, host: '203.0.113.10', host_is_ip: true, records: [], tls: 'off', hosts: [] } }).routes,
    });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    expect(app.text()).toContain('Eine Domain fehlt noch');
    expect(app.text()).toContain('unter der IP-Adresse 203.0.113.10');
    expect(app.container.querySelector(`a[href="${DOCS_CONFIGURATION}"]`)).toBeTruthy();
    expect(app.container.querySelector('table')).toBeNull();
    expect(calls(fetchMock)).not.toContain(`POST ${CHECK}`);
  });

  it('behind NAT asks for the IP from the provider instead of a value to copy', async () => {
    stubApi({ routes: api({ domain: { ...ACME, addrs: { v4: [], v6: [] }, records: [] } }).routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    expect(app.text()).toContain('Nimm die IP aus dem Kundenmenü deines Anbieters.');
    const rows = app.container.querySelectorAll('tbody tr');
    expect(rows).toHaveLength(2);
    for (const r of rows) {
      expect(r.textContent).toContain('IP aus dem Kundenmenü deines Anbieters');
      expect(r.querySelector('button')).toBeNull();
    }
  });

  it('has short guides for four providers with links without referrer or tracking', async () => {
    stubApi({ routes: api().routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    const details = app.container.querySelectorAll('details');
    expect([...details].map((d) => d.querySelector('summary')?.textContent)).toEqual(['IONOS', 'STRATO', 'Hetzner', 'netcup']);
    for (const d of details) {
      const a = d.querySelector('a')!;
      expect(a.getAttribute('rel')).toBe('noopener noreferrer');
      expect(a.getAttribute('href')).toMatch(/^https:\/\/[^?#]+$/);
      const sentences = (d.querySelector('p')?.textContent ?? '').split(/[.!?](?:\s|$)/).filter((s) => s.trim());
      expect(sentences.length).toBeGreaterThanOrEqual(2);
      expect(sentences.length).toBeLessThanOrEqual(4);
      expect(d.querySelector('img')).toBeNull();
    }
    expect(PROVIDER_GUIDES.map((g) => new URL(g.url).search)).toEqual(['', '', '', '']);
  });

  it('uses no fixed colour for the states: an icon and a text each', async () => {
    stubApi({ routes: api().routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    await flush();
    for (const svg of app.container.querySelectorAll('section svg')) {
      expect(svg.getAttribute('aria-hidden')).toBe('true');
    }
    const items = app.container.querySelectorAll('section[aria-labelledby="domain-tls-title"] li');
    expect(items).toHaveLength(3);
    for (const li of items) {
      expect(li.querySelector('svg')).toBeTruthy();
      expect(li.textContent).toMatch(/Zertifikat gültig|Wartet auf Zertifikat|Pausiert/);
    }
  });
});

describe('domain texts', () => {
  const sub = (locale: object, path: string) =>
    path.split('.').reduce<Record<string, unknown>>((o, p) => o[p] as Record<string, unknown>, locale as Record<string, unknown>);

  it('have a text for every reason code and state in de and en, and no other', () => {
    for (const locale of [de, en]) {
      expect(Object.keys(sub(locale, 'domain.reasons')).sort()).toEqual([...REASON_CODES, 'unknown'].sort());
      expect(Object.keys(sub(locale, 'domain.states')).sort()).toEqual([...HOST_STATES, 'unknown'].sort());
      for (const code of REASON_CODES) expect(String(sub(locale, 'domain.reasons')[code]).trim()).not.toBe('');
      expect(String(sub(locale, 'roles.right')['core_system_read'])).not.toBe('');
    }
  });

  it('map unknown codes and states to a general text', () => {
    expect(reasonKey('not_public')).toBe('domain.reasons.not_public');
    expect(reasonKey('something_new')).toBe('domain.reasons.unknown');
    expect(reasonKey('')).toBe('domain.reasons.unknown');
    expect(stateKey('valid')).toBe('domain.states.valid');
    expect(stateKey('gone')).toBe('domain.states.unknown');
  });

  for (const language of ['de', 'en'] as const) {
    it(`renders the page in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const settings = { scheme: 'system' as const, language };
      stubApi({ routes: api().routes });
      await renderApp({ path: DOMAIN_PATH, settings, i18nOptions });
      await flush();
      await flush();
      resetAutoCheck();
      stubApi({ routes: api({ domain: { ...ACME, tls: 'off', addrs: { v4: [], v6: [] }, records: [] } }).routes });
      await renderApp({ path: DOMAIN_PATH, settings, i18nOptions });
      await flush();
      await flush();
      stubApi({ routes: api({ domain: { ...ACME, host_is_ip: true } }).routes });
      await renderApp({ path: DOMAIN_PATH, settings, i18nOptions });
      await flush();
      stubApi({ routes: api({ domainStatus: 403 }).routes });
      await renderApp({ path: CLUB_WIZARD_PATH, settings, i18nOptions });
      await flush();
      expect(missing).toEqual([]);
    });
  }
});
