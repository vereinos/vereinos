import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import { CLUB_PATH } from '@/lib/admin';
import { CLUB_WIZARD_PATH, type Wizard } from '@/lib/club';
import {
  DOMAIN_PATH,
  HOST_STATES,
  PROVIDER_GUIDES,
  REASON_CODES,
  reasonKey,
  RESTART_COMMAND,
  SET_TLS_COMMAND,
  UNSET_ADDR_COMMAND,
  retryCommand,
  stateKey,
} from '@/lib/domain';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, settingsButton, stubApi } from '@/test/render';
import { clock, resetAutoCheck } from './domain-setup';

const DOMAIN = '/api/v1/setup/domain';
const IP_COMMAND = 'sudo vos-core config set public_url https://<deine-domain>';

/**
 * The steps keep their numbers: every child of the <ol> is a plain <li>
 * (a flex <li> is no list item, gets no number and does not count).
 */
function expectNumbered(section: Element) {
  const lists = section.querySelectorAll('ol');
  expect(lists.length).toBeGreaterThan(0);
  for (const ol of lists) {
    expect(ol.className).toContain('list-decimal');
    for (const li of ol.children) {
      expect(li.tagName).toBe('LI');
      expect(li.className.split(/\s+/)).not.toContain('flex');
    }
  }
}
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
  wizard = { state: 'open', step: 3 } as Wizard,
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

/** A tile of the administration: a link whose name (first line) is text. */
const areaLink = (container: ParentNode, text: string) =>
  [...container.querySelectorAll<HTMLAnchorElement>('main a')].find((a) => a.querySelector('.text-title-medium')?.textContent === text) ?? null;

beforeEach(() => resetAutoCheck());
afterEach(() => {
  delete (navigator as { clipboard?: unknown }).clipboard;
});

describe('setup step "Domain"', () => {
  it('shows step 4 with the records of the core and checks them on opening', async () => {
    const a = api();
    const fetchMock = stubApi({ routes: a.routes });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    await flush();
    expect(heading(app.container)?.textContent).toBe('Domain');
    expect(document.activeElement).toBe(heading(app.container));
    expect(app.text()).toContain('Schritt 4 von 5');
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
    // The live region is there before the first message, so that one is announced too.
    const region = app.container.querySelector('section[aria-labelledby="domain-records-title"] [role="status"]')!;
    // role="status" is polite already; a second aria-live makes some screen readers read twice.
    expect(region.getAttribute('aria-live')).toBeNull();
    expect(region.textContent).toBe('');
    await click(copy);
    await flush();
    expect(writeText).toHaveBeenCalledWith('203.0.113.10');
    expect(region.textContent).toBe('Kopiert: Wert für A *.verein.example.');
    // The same message again is a new node, so it is announced again.
    const first = region.firstElementChild;
    await click(copy);
    await flush();
    expect(region.textContent).toBe('Kopiert: Wert für A *.verein.example.');
    expect(region.firstElementChild).not.toBe(first);
    expect(heading(app.container)?.textContent).toBe('Domain');
  });

  it('keeps the table semantics on small screens', async () => {
    stubApi({ routes: api().routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    expect(app.container.querySelector('table')?.getAttribute('role')).toBe('table');
    const rows = app.container.querySelectorAll('tbody [role="row"]');
    expect(rows).toHaveLength(4);
    for (const r of rows) expect(r.querySelectorAll('[role="cell"]')).toHaveLength(4);
    expect(app.container.querySelectorAll('thead [role="columnheader"]')).toHaveLength(4);
    // "@" and "*" are explained before the table.
    const section = app.container.querySelector('section[aria-labelledby="domain-records-title"]')!;
    const hint = [...section.querySelectorAll('p')].find((p) => p.textContent?.includes('„@“'))!;
    expect(hint.compareDocumentPosition(section.querySelector('table')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(section.textContent).toContain('Den „Wert“ nennen manche Anbieter auch „Ziel“');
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

  it('with tls "off" says so with the steps to switch it on and offers nothing to switch', async () => {
    const writeText = vi.fn(async () => {});
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });
    const check = () =>
      jsonResponse({ mode: 'dns', host: { reason: 'dns_other_host', addrs: ['198.51.100.7'] }, wildcard: { reason: 'ok', addrs: [] } });
    stubApi({ routes: api({ domain: { ...ACME, tls: 'off', hosts: [] }, check }).routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    await flush();
    const tls = app.container.querySelector('section[aria-labelledby="domain-tls-title"]')!;
    expect(tls.textContent).toContain('TLS ist ausgeschaltet: VereinOS verschlüsselt die Verbindung nicht selbst. Das ist richtig, wenn ein eigener Proxy');
    // The steps are here, no link away; only the built-in help, in a new tab.
    expect([...tls.querySelectorAll('a')].map((l) => l.getAttribute('href'))).toEqual(['/hilfe/domain#zertifikat']);
    const steps = [...tls.querySelectorAll('ol > li')].map((li) => li.textContent ?? '');
    expect(steps).toHaveLength(5);
    expect(steps[1]).toContain('Port 80 und 443');
    expect(steps[2]).toContain('Konsole');
    expect(steps[2]).toContain('gib diese Schritte an die Person weiter, die den Server betreut');
    // No text editor and no JSON to type: commands that check the value.
    expect(steps[3]).toContain('sudo vos-core config set public_url https://verein.example');
    expect(steps[3]).toContain(SET_TLS_COMMAND);
    expect(steps[3]).toContain(UNSET_ADDR_COMMAND);
    expect(steps[3]).toContain('Beim Tippen erscheint nichts');
    expect(tls.textContent).not.toMatch(/nano|"tls":|core\.json/);
    expect(steps[4]).toContain(RESTART_COMMAND);
    expect(steps[4]).toContain('Heißt der Dienst bei dir anders');
    expect(steps[4]).toContain('Eingänge für Webseiten (Port 80 und 443)');
    expectNumbered(tls);
    expect(tls.querySelectorAll('input, select, [role="switch"]')).toHaveLength(0);
    expect([...tls.querySelectorAll('button')].map((b) => b.textContent)).toEqual(['Kopieren', 'Kopieren', 'Kopieren', 'Kopieren']);
    await click(tls.querySelector(`button[aria-label="${RESTART_COMMAND} kopieren"]`));
    await flush();
    expect(writeText).toHaveBeenCalledWith(RESTART_COMMAND);
    expect(tls.querySelector('[role="status"]')?.textContent).toBe('Kopiert.');
    expect(app.text()).toContain('Weil TLS ausgeschaltet ist, prüft es Port 80 nicht.');
    // Another host behind DNS is a note here (a proxy may be right), not a problem.
    const live = app.container.querySelector('section[aria-labelledby="domain-check-title"] [aria-live="polite"]')!;
    expect(live.textContent).toContain('verein.example: Die Adresse gehört nicht zu diesem Server. Betroffene Adressen: 198.51.100.7');
    expect(live.textContent).toContain('Steht ein eigener Proxy vor VereinOS, ist das richtig.');
    expect(live.textContent).not.toContain('Eine Adresse führt zu einem anderen Server');
  });

  it('when the core host is paused says how to go on instead of "tries again by itself"', async () => {
    const hosts = ACME.hosts.map((h) =>
      h.host === 'verein.example' ? { ...h, state: 'paused', reason: 'port80_unreachable', valid_until: null } : h,
    );
    stubApi({ routes: api({ domain: { ...ACME, hosts } }).routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    const tls = app.container.querySelector('section[aria-labelledby="domain-tls-title"]')!;
    expect(tls.textContent).toContain('Pausiert: VereinOS versucht es für verein.example nicht mehr von selbst. Behebe zuerst die Ursache');
    expect(tls.textContent).not.toContain('versucht es selbst wieder');
    expect(tls.querySelector(`button[aria-label="${retryCommand('verein.example')} kopieren"]`)).toBeTruthy();
  });

  it('a 429 says "Bitte kurz warten" and locks the button until Retry-After', async () => {
    // Fake time for the lock of Retry-After: 1 s, without waiting for it.
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    onTestFinished(() => {
      vi.useRealTimers();
    });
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
    // Locked is visible too, not only for screen readers.
    expect(b.className.split(' ')).toContain('opacity-38');
    await click(b);
    await flush();
    expect(posts).toBe(1);
    // Still locked halfway through the second (Date.now() is real, so not to the millisecond).
    await act(() => vi.advanceTimersByTimeAsync(500));
    expect(b.getAttribute('aria-disabled')).toBe('true');
    await act(() => vi.advanceTimersByTimeAsync(600));
    expect(b.getAttribute('aria-disabled')).toBeNull();
    expect(b.className.split(' ')).not.toContain('opacity-38');
    expect(politeTexts(app.container).join(' ')).toContain('Du kannst jetzt wieder prüfen.');
    await click(b);
    await flush();
    expect(posts).toBe(2);
    expect(politeTexts(app.container).join(' ')).toContain('verein.example: Alles richtig eingetragen.');
  });

  it('tells the time of day in 24 hours in both languages', () => {
    const afternoon = new Date(2026, 9, 24, 14, 5).getTime();
    expect(clock(afternoon, 'de')).toBe('14:05');
    expect(clock(afternoon, 'en')).toBe('14:05');
    expect(clock(new Date(2026, 9, 24, 0, 7).getTime(), 'en')).toBe('00:07');
  });

  it('a long wait is told in minutes with the time, a running check with its own text', async () => {
    const tooMany = (code: string, seconds: number) => () =>
      new Response(JSON.stringify({ error: code }), {
        status: 429,
        headers: { 'Content-Type': 'application/json', 'Retry-After': String(seconds) },
      });
    stubApi({ routes: api({ check: tooMany('rate_limited', 1501) }).routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    await flush();
    const live = politeTexts(app.container).join(' ');
    expect(live).toMatch(/Bitte warten: In der letzten Stunde wurde oft geprüft\. Versuche es um \d\d:\d\d Uhr erneut \(in etwa 26 Minuten\)\./);
    expect(live).not.toContain('Sekunde');

    resetAutoCheck();
    stubApi({ routes: api({ check: tooMany('busy', 5) }).routes });
    const busy = await renderApp({ path: DOMAIN_PATH, settings: { scheme: 'system', language: 'en' } });
    await flush();
    await flush();
    expect(politeTexts(busy.container).join(' ')).toContain('A check is running right now. Try again in a moment.');
    expect(button(busy.container, 'Check the records').getAttribute('aria-disabled')).toBe('true');
  });

  it('a failed check names possible causes', async () => {
    stubApi({ routes: api({ check: () => jsonResponse({ error: 'internal' }, 500) }).routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    await flush();
    expect(politeTexts(app.container).join(' ')).toContain('Der Server erreicht gerade das Internet oder sein DNS nicht');
  });

  it('without core.system.read says "nur Administratoren" and the wizard goes on', async () => {
    const a = api({ domainStatus: 403 });
    const fetchMock = stubApi({ routes: a.routes, rights: rightsOnly('core.club.write') });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    expect(heading(app.container)?.textContent).toBe('Domain');
    expect(app.container.querySelector('[role="note"]')?.textContent).toContain('Domain und Zertifikate sehen nur Administratoren');
    expect(calls(fetchMock)).not.toContain(`POST ${CHECK}`);
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)?.textContent).toBe('Verein absichern');
    await click(button(app.container, 'Zurück'));
    await flush();
    await click(button(app.container, 'Später'));
    await flush();
    expect(a.state.puts).toEqual([{ state: 'later', step: 3 }]);

    const again = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    await click(button(again.container, 'Jetzt nicht'));
    await flush();
    expect(a.state.puts).toEqual([
      { state: 'later', step: 3 },
      { state: 'dismissed', step: 3 },
    ]);

    // Verwaltung → Verein has the wizard (core.club.write), but no domain entry.
    const club = await renderApp({ path: CLUB_PATH });
    await flush();
    expect(areaLink(club.container, 'Verein einrichten')).toBeTruthy();
    expect(areaLink(club.container, 'Domain und Zertifikate')).toBeNull();
    // Called directly, the page says the right is missing, without asking the API.
    const direct = await renderApp({ path: DOMAIN_PATH });
    await flush();
    expectForbidden(direct.container);
  });

  it('Verwaltung → Verein → "Domain und Zertifikate" leads to the page', async () => {
    stubApi({ routes: api().routes });
    const app = await renderApp({ path: CLUB_PATH });
    await flush();
    expect(heading(app.container)?.textContent).toBe('Verein');
    const entry = areaLink(app.container, 'Domain und Zertifikate')!;
    expect(entry.getAttribute('href')).toBe(DOMAIN_PATH);
    expect(areaLink(app.container, 'Verein einrichten')).toBeTruthy();
    await click(entry);
    await flush();
    await flush();
    expect(heading(app.container)?.textContent).toBe('Domain und Zertifikate');
    expect(app.container.querySelectorAll('tbody tr')).toHaveLength(4);
  });

  it('shows Forbidden when the API answers 403 on loading the page', async () => {
    stubApi({ routes: api({ domainStatus: 403 }).routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    await flush();
    expectForbidden(app.container);
    expect(app.text()).not.toContain('nur Administratoren');
  });

  it('with an IP address as public_url shows the steps to a domain right here', async () => {
    const writeText = vi.fn(async () => {});
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });
    const fetchMock = stubApi({
      routes: api({ domain: { ...ACME, host: '203.0.113.10', host_is_ip: true, records: [], tls: 'off', hosts: [] } }).routes,
    });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    expect(app.text()).toContain('Eine Domain fehlt noch');
    expect(app.text()).toContain('unter der IP-Adresse 203.0.113.10');
    expect(app.text()).not.toMatch(/Kern/);
    const steps = [...app.container.querySelectorAll('ol > li')].map((li) => li.textContent ?? '');
    expect(steps).toHaveLength(6);
    expect(steps[0]).toContain('Besorge eine Domain');
    expect(steps[1]).toContain('„@“');
    expect(steps[1]).toContain('203.0.113.10');
    expect(steps[2]).toContain('Web-Konsole');
    expect(steps[2]).toContain('gib diese Schritte an die Person weiter, die den Server betreut');
    expect(steps[3]).toContain(IP_COMMAND);
    expect(steps[3]).toContain('Ersetze dafür im Befehl <deine-domain> durch deine Domain');
    expect(steps[3]).toContain('Beim Tippen erscheint nichts');
    expect(steps[4]).toContain('sudo systemctl restart vos-core');
    expect(steps[4]).toContain('Heißt der Dienst bei dir anders');
    expect(steps[5]).toContain('https://<deine-domain>');
    expect(app.text()).not.toMatch(/nano|"public_url":|core\.json/);
    expectNumbered(app.container.querySelector('section[aria-labelledby="domain-ip-title"]')!);
    // The only link there is the help on the public address.
    const ipLinks = [...app.container.querySelectorAll('section[aria-labelledby="domain-ip-title"] a')];
    expect(ipLinks.map((l) => l.getAttribute('href'))).toEqual(['/hilfe/konfiguration#public-url']);
    expect(app.container.querySelector('table')).toBeNull();
    expect(calls(fetchMock)).not.toContain(`POST ${CHECK}`);
    await click(app.container.querySelector(`button[aria-label="${IP_COMMAND} kopieren"]`));
    await flush();
    expect(writeText).toHaveBeenCalledWith(IP_COMMAND);
    expect(app.container.querySelector('[role="status"]')?.textContent).toBe('Kopiert.');
  });

  it('with an IP address in the wizard the intro fits and "Weiter" goes on', async () => {
    stubApi({
      routes: api({ domain: { ...ACME, host: '203.0.113.10', host_is_ip: true, records: [], addrs: { v4: [], v6: [] } } }).routes,
    });
    const app = await renderApp({ path: CLUB_WIZARD_PATH });
    await flush();
    await flush();
    expect(app.text()).toContain('was dafür noch zu tun ist');
    expect(app.text()).toContain('öffentlichen IP-Adresse des Servers als Wert');
    expect(app.text()).toContain('Du kannst mit „Weiter“ fortfahren');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)?.textContent).toBe('Verein absichern');
  });

  it('behind NAT asks for the IP from the provider instead of a value to copy', async () => {
    stubApi({ routes: api({ domain: { ...ACME, addrs: { v4: [], v6: [] }, records: [] } }).routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    expect(app.text()).toContain('Der Server kennt seine öffentliche IPv4-Adresse nicht selbst');
    expect(app.text()).not.toContain('NAT');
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

describe('help links', () => {
  const helpLinks = (c: ParentNode) =>
    [...c.querySelectorAll<HTMLAnchorElement>('a[href^="/hilfe/"]')].map((a) => ({
      href: a.getAttribute('href'),
      target: a.getAttribute('target'),
      rel: a.getAttribute('rel') ?? '',
      text: a.textContent ?? '',
    }));

  it('the step links its sections of the help in a new tab', async () => {
    stubApi({ routes: api().routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    await flush();
    const links = helpLinks(app.container);
    expect(links.map((l) => l.href)).toEqual([
      '/hilfe/domain#dns',
      '/hilfe/domain#warten',
      '/hilfe/domain#pausiert',
      '/hilfe/domain#zertifikat',
    ]);
    for (const l of links) {
      expect(l.target).toBe('_blank');
      expect(l.rel.split(' ')).toContain('noopener');
      expect(l.text).toContain('Hilfe:');
      expect(l.text).toContain('(öffnet in neuem Tab)');
    }
    const records = app.container.querySelector('section[aria-labelledby="domain-records-title"]')!;
    expect(records.querySelector('a[href="/hilfe/domain#dns"]')).toBeTruthy();
    const tls = app.container.querySelector('section[aria-labelledby="domain-tls-title"]')!;
    expect(tls.querySelector('a[href="/hilfe/domain#zertifikat"]')).toBeTruthy();
  });

  it('without a paused host there is no link to "pausiert"; with tls "off" the certificate link stays', async () => {
    stubApi({ routes: api({ domain: { ...ACME, tls: 'off', hosts: [] } }).routes });
    const app = await renderApp({ path: DOMAIN_PATH });
    await flush();
    const hrefs = helpLinks(app.container).map((l) => l.href);
    expect(hrefs).toContain('/hilfe/domain#zertifikat');
    expect(hrefs).not.toContain('/hilfe/domain#pausiert');
  });

  it('the settings menu has "Hilfe" for everyone', async () => {
    stubApi({ routes: api({ domainStatus: 403 }).routes });
    const app = await renderApp();
    await flush();
    await click(settingsButton(app.container));
    await flush();
    expect(findButton(app.container, 'Domain und Zertifikate')).toBeNull();
    const entry = button(app.container, 'Hilfe');
    expect(entry.getAttribute('href')).toBe('/hilfe');
  });
});
