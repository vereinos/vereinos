import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { SOURCE_LANGUAGES } from '@/i18n';
import { click, expectForbidden, flush, idsOutsideDetails, jsonResponse, rightsOnly } from '@/test/render';
import { renderMembersApp, requests, stubMembersApi } from '@/test/members';
import { dept, deptId } from '@/test/departments';
import { groupId, manualGroup } from '@/test/groups';
import { ADMIN, apiRole, apiTemplate, CHAT, GROUPS, KASSE, LEITUNG, LESER, rolesApi, ROLLEN, type ApiTemplate } from '@/test/roles';
import type { RightGroup } from '@/lib/roles';

const ME = 'acc-1';
const MODULE = apiRole('imker', 'Imker', ['core.members.read', 'imkerei.staende.lesen', 'imkerei.nachweise.drucken', 'kasse.buchen']);
const NAMED = apiRole('imker', 'Imker', ['core.members.read', 'imkerei.staende.lesen']);
const EMPTY = apiRole('neu', 'Neu');

/** The catalogue of the tests with the finance module. */
const WITH_FINANCE: RightGroup[] = [
  ...GROUPS,
  {
    module: 'finanzen',
    name: { de: 'Finanzen', en: 'Finances' },
    rights: [
      { id: 'finanzen.lesen', name: { de: 'Kassenbuch, Konten und Auswertungen ansehen', en: 'View the cash book' }, requires: [] },
      { id: 'finanzen.buchen', name: { de: 'Buchen', en: 'Book' }, requires: ['finanzen.lesen'] },
    ],
  },
];

const TEMPLATES: ApiTemplate[] = [
  apiTemplate('vorstand', ['core.members.read', 'core.members.write', 'finanzen.lesen'], {
    state: 'extend',
    missing: ['core.members.write'],
    role_name: 'Vorstandsrunde',
    role_rights: ['core.members.read', 'finanzen.lesen'],
    holders: 3,
  }),
  apiTemplate('kassenwart', ['finanzen.buchen', 'finanzen.lesen']),
  apiTemplate('schriftfuehrung', ['core.members.read'], { state: 'present', missing: [], role_name: 'Schrift', role_rights: ['core.members.read'] }),
  apiTemplate('abteilungsleitung', ['core.members.read'], { scoped: true }),
  apiTemplate('abteilungskassierer', []),
  apiTemplate('kassenpruefer', ['finanzen.lesen'], { allowed: false, reason: 'escalation' }),
];

function stub(options: Parameters<typeof rolesApi>[0] = {}, extra?: (method: string, url: string) => Response | undefined) {
  const api = rolesApi({ roles: [ADMIN, KASSE, MODULE, EMPTY], ...options });
  const { mock } = stubMembersApi({ override: (method, url, init) => extra?.(method, url) ?? api.handle(method, url, init) });
  return { mock, api };
}

const main = () => document.querySelector('main')!;

/** The text of an element without its "Details". */
function withoutDetails(e: Element | undefined): string {
  const c = e?.cloneNode(true) as Element | undefined;
  c?.querySelectorAll('details').forEach((d) => d.remove());
  return c?.textContent ?? '';
}

function card(name: string): HTMLElement {
  const s = [...main().querySelectorAll<HTMLElement>('ul[aria-labelledby="role-list"] section')].find((e) => e.querySelector('h3')?.textContent === name);
  if (!s) throw new Error(`no role "${name}"`);
  return s;
}

const template = (id: string) => main().querySelector<HTMLElement>(`[data-template="${id}"]`)!;
const can = (root: Element) =>
  [...root.querySelectorAll('[data-sentence-group]')].map((g) => [g.querySelector('p')?.textContent, [...g.querySelectorAll('li')].map((li) => li.textContent)]);

function button(root: ParentNode, label: string): HTMLButtonElement {
  const b = [...root.querySelectorAll('button')].find((e) => e.getAttribute('aria-label') === label || e.textContent?.trim() === label);
  if (!b) throw new Error(`no button "${label}"`);
  return b;
}

/** The text a person sees without opening any disclosure. */
function visibleText(): string {
  const copy = main().cloneNode(true) as HTMLElement;
  for (const d of copy.querySelectorAll('details')) for (const c of [...d.children]) if (c.tagName !== 'SUMMARY') c.remove();
  return copy.textContent ?? '';
}

async function openHolders(name: string) {
  const d = card(name).querySelector<HTMLDetailsElement>('details[data-role-holders]')!;
  d.open = true;
  d.dispatchEvent(new Event('toggle'));
  await flush();
  return d;
}

describe('roles page', () => {
  it('is in the navigation as "Funktionen" and says what each role can do', async () => {
    stub();
    const app = await renderMembersApp({ path: '/verwaltung' });
    await flush();
    const nav = [...app.container.querySelectorAll('nav a')].find((a) => a.textContent === 'Funktionen');
    expect(nav?.getAttribute('href')).toBe('/verwaltung/rollen');
    await click(nav!);
    await flush();
    expect(main().querySelector('h1')?.textContent).toBe('Funktionen');
    expect(document.title).toBe('Funktionen – VereinOS');
    expect(main().textContent).toContain('Eine Funktion ist eine Aufgabe im Verein, zum Beispiel Kassenwart.');

    const admin = card('Administration');
    expect(admin.textContent).toContain('Eingebaut – alle Rechte');
    expect(admin.textContent).toContain('Alles, auch was künftig installierte Module mitbringen.');
    expect(can(card('Kassenwart'))).toEqual([['Verein', ['Mitglieder lesen', 'Mitglieder ändern']]]);
    // A module right under the module's name, so it cannot pass for one of the club; without a name, and for
    // a removed module, "Another right" with its own folded "Details" holding its ID.
    const imker = card('Imker');
    expect(
      [...imker.querySelectorAll('[data-sentence-group]')].map((g) => [g.querySelector('p')?.textContent, [...g.querySelectorAll('li[data-right]')].map(withoutDetails)]),
    ).toEqual([
      ['Verein', ['Mitglieder lesen']],
      ['Imkerei', ['Stände und Völker ansehen', 'Weiteres Recht aus „Imkerei“ (Kennung unter „Details“)']],
      ['kasse', ['Ein weiteres Recht (unter „Details“)']],
    ]);
    expect([...imker.querySelectorAll('[data-role-can] details[data-right-id]')].map((d) => [(d as HTMLDetailsElement).open, d.querySelector('code')?.textContent])).toEqual([
      [false, 'imkerei.nachweise.drucken'],
      [false, 'kasse.buchen'],
    ]);
    expect(card('Neu').textContent).toContain('Kann noch nichts sehen oder ändern.');
    // The ID and the rights IDs under "Details".
    const details = card('Imker').querySelector('details[data-role-details]')!;
    expect(details.querySelector('summary')?.textContent).toBe('Details');
    expect([...details.querySelectorAll('code')].map((c) => c.textContent)).toEqual(['imker', ...MODULE.rights]);
    expect(idsOutsideDetails(card('Imker'), ['imker', ...MODULE.rights])).toEqual([]);

    const accounts = main().querySelector('a[href="/verwaltung/personen"]')!;
    expect(accounts.textContent).toBe('Zu den Personen');
    expect(accounts.className.split(' ')).toContain('min-h-12');
    // Read only without core.roles.write: nothing to press, only links and disclosures.
    expect(main().querySelectorAll('button')).toHaveLength(0);
    expect(main().querySelector('a[href="/hilfe/rollen"]')).not.toBeNull();
  });

  it('folds the introduction and long lists of rights when they need more than two lines', async () => {
    stub({ groups: WITH_FINANCE, templates: TEMPLATES });
    // Stands in for the layout jsdom lacks: whatever has more than one line of text overflows.
    await renderMembersApp({ path: '/verwaltung/rollen', measure: (el) => (el.textContent ?? '').length > 40 });
    await flush();
    const intro = [...main().querySelectorAll<HTMLElement>('[data-expandable]')].find((e) => e.textContent?.startsWith('Eine Funktion ist eine Aufgabe'))!;
    const introButton = main().querySelector<HTMLButtonElement>(`button[aria-controls="${intro.id}"]`)!;
    expect(introButton.textContent).toBe('Mehr anzeigen');
    expect(introButton.getAttribute('aria-expanded')).toBe('false');
    expect(intro.className).toContain('line-clamp-2');

    const list = card('Imker').querySelector<HTMLElement>('[data-role-can] [data-expandable]')!;
    expect(list.className).toContain('max-h-[2lh]');
    const more = card('Imker').querySelector<HTMLButtonElement>(`button[aria-controls="${list.id}"]`)!;
    expect(more.textContent).toBe('Alle Rechte anzeigen');
    await click(more);
    expect(more.getAttribute('aria-expanded')).toBe('true');
    expect(more.textContent).toBe('Weniger Rechte anzeigen');
    expect(list.className).not.toContain('max-h-[2lh]');
    // A template is about to be created: its rights stay whole.
    expect(template('kassenwart').querySelectorAll('li[data-right]').length).toBeGreaterThan(1);
    expect(main().querySelectorAll('[data-template] div[data-expandable]')).toHaveLength(0);
    // The whole list is in the DOM even while folded: a screen reader reads it all.
    expect(can(card('Kassenwart'))).toEqual([['Verein', ['Mitglieder lesen', 'Mitglieder ändern']]]);
  });

  it('shows no ID outside "Details" when every right has a name', async () => {
    stub({ roles: [ADMIN, KASSE, NAMED], groups: WITH_FINANCE, templates: TEMPLATES, held: { admin: [ME] } });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    const text = visibleText();
    expect(text).toContain('Fertige Funktionen');
    for (const id of ['core.', 'finanzen.', 'imkerei.', 'vorstand', 'kassenwart', 'schriftfuehrung']) expect(text).not.toContain(id);
  });

  it('tells two rights without a name apart, each with its own ID', async () => {
    stub({ roles: [ADMIN, apiRole('chat', 'Chat', ['chat.lesen', 'chat.schreiben'])], groups: [...GROUPS, CHAT] });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    const rights = [...card('Chat').querySelectorAll('[data-sentence-group] li[data-right]')];
    expect(rights.map((li) => [withoutDetails(li), li.querySelector('details[data-right-id] code')?.textContent])).toEqual([
      ['Weiteres Recht 1 von 2 aus „Chat“ (Kennung unter „Details“)', 'chat.lesen'],
      ['Weiteres Recht 2 von 2 aus „Chat“ (Kennung unter „Details“)', 'chat.schreiben'],
    ]);
  });

  it('says so without the right to read roles', async () => {
    stub({ list: 403 });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    expectForbidden(document.body as HTMLElement);
    expect(main().querySelectorAll('section')).toHaveLength(0);
  });

  it('offers to try again after an error', async () => {
    let fail = true;
    const api = rolesApi({ roles: [KASSE] });
    stubMembersApi({
      override: (method, url) => (fail && url === '/api/v1/roles' ? jsonResponse({ error: 'internal' }, 500) : api.handle(method, url)),
    });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    expect(main().querySelector('[role="alert"]')?.textContent).toContain('Die Funktionen konnten nicht geladen werden');
    fail = false;
    await click(main().querySelector('button'));
    await flush();
    expect(card('Kassenwart')).toBeDefined();
  });
});

describe('ready-made roles', () => {
  it('shows each with whom it is for, what it can do and the one button of its state', async () => {
    stub({ groups: WITH_FINANCE, templates: TEMPLATES, held: { admin: [ME] } });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    expect([...main().querySelectorAll('[data-template] h3')].map((h) => h.textContent)).toEqual([
      'Vorsitz',
      'Kassenwart',
      'Schriftführung',
      'Abteilungsleitung',
      'Abteilungskassierer',
      'Kassenprüfung',
    ]);
    const kw = template('kassenwart');
    expect(kw.textContent).toContain('Kasse, Beiträge und Spenden');
    expect(can(kw)).toEqual([['Finanzen', ['Kassenbuch, Konten und Auswertungen ansehen', 'Buchen']]]);
    expect(button(kw, 'Funktion anlegen: Kassenwart').getAttribute('aria-disabled')).toBeNull();

    const vorstand = template('vorstand');
    const extend = vorstand.querySelector('[data-template-extend]')!;
    expect(extend.textContent).toContain('Die Funktion „Vorstandsrunde“ gibt es schon. Sie bekommt zusätzlich:');
    expect(can(extend)).toEqual([['Verein', ['Mitglieder ändern']]]);
    expect(extend.textContent).toContain('Wirkt sofort für 3 Personen, die sie schon haben.');
    expect(button(vorstand, 'Funktion ergänzen: Vorsitz')).toBeDefined();

    const present = template('schriftfuehrung');
    expect(present.textContent).toContain('Gibt es schon als „Schrift“.');
    expect(present.querySelector('a[href="/verwaltung/rollen/schriftfuehrung"]')?.textContent).toBe('Funktion anpassen');
    expect(present.querySelectorAll('button')).toHaveLength(0);

    expect(template('abteilungsleitung').textContent).toContain('Gilt nur für eine Abteilung. Vergeben auf der Seite einer Person mit „Nur für eine Abteilung“.');

    for (const [id, name, text] of [
      ['abteilungskassierer', 'Abteilungskassierer', 'Dafür fehlt noch ein Baustein für die Kasse: Finanzen, Beiträge oder Spenden.'],
      ['kassenpruefer', 'Kassenprüfung', 'Du kannst nur Funktionen anlegen oder ergänzen, deren Rechte du alle selbst hast.'],
    ] as const) {
      const b = button(template(id), `Funktion anlegen: ${name}`);
      expect(b.getAttribute('aria-disabled')).toBe('true');
      expect(document.getElementById(b.getAttribute('aria-describedby')!)?.textContent).toContain(text);
    }
  });

  it('creates a role with one click and says where to give it', async () => {
    const { mock, api } = stub({ groups: WITH_FINANCE, templates: TEMPLATES, held: { admin: [ME] } });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    await click(button(template('kassenwart'), 'Funktion anlegen: Kassenwart'));
    await flush();
    const post = mock.mock.calls.find(([url, init]) => String(url) === '/api/v1/role-templates/kassenwart' && init?.method === 'POST');
    expect(JSON.parse(String(post?.[1]?.body))).toEqual({ name: 'Kassenwart', rights: ['finanzen.buchen', 'finanzen.lesen'] });
    expect(main().querySelector('[aria-live="polite"]')?.textContent).toBe('Funktion „Kassenwart“ angelegt. Vergeben kannst du sie auf der Seite einer Person.');
    expect(main().querySelector('a[data-template-notice]')?.getAttribute('href')).toBe('/verwaltung/personen');
    // The page loads again and shows the new role with what it can do.
    expect(requests(mock).filter((r) => r === 'GET /api/v1/role-templates')).toHaveLength(2);
    expect(api.roles.some((r) => r.id === 'kassenwart' && r.rights.includes('finanzen.buchen'))).toBe(true);
  });

  it('completes an existing role with what the page saw of it', async () => {
    const { mock } = stub({ groups: WITH_FINANCE, templates: TEMPLATES, held: { admin: [ME] } });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    await click(button(template('vorstand'), 'Funktion ergänzen: Vorsitz'));
    await flush();
    const post = mock.mock.calls.find(([url, init]) => String(url) === '/api/v1/role-templates/vorstand' && init?.method === 'POST');
    expect(JSON.parse(String(post?.[1]?.body))).toEqual({
      rights: ['core.members.read', 'core.members.write', 'finanzen.lesen'],
      from_name: 'Vorstandsrunde',
      from_rights: ['core.members.read', 'finanzen.lesen'],
    });
    expect(main().querySelector('[aria-live="polite"]')?.textContent).toBe('Funktion „Vorstandsrunde“ ergänzt.');
  });

  it('says when the role changed meanwhile and loads it again', async () => {
    const { mock } = stub({
      groups: WITH_FINANCE,
      templates: TEMPLATES,
      held: { admin: [ME] },
      templateWrite: () => jsonResponse({ error: 'changed' }, 409),
    });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    await click(button(template('vorstand'), 'Funktion ergänzen: Vorsitz'));
    await flush();
    expect(main().querySelector('[aria-live="assertive"]')?.textContent).toContain('Die Funktion hat sich inzwischen geändert.');
    expect(requests(mock).filter((r) => r === 'GET /api/v1/role-templates')).toHaveLength(2);
  });

  it('offers no button without core.roles.write, but says why a template is empty', async () => {
    stub({ groups: WITH_FINANCE, templates: TEMPLATES, held: { leser: [ME] }, roles: [ADMIN, KASSE, LESER] });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    expect(main().querySelectorAll('[data-template] button')).toHaveLength(0);
    expect(main().querySelectorAll('[data-template] a')).toHaveLength(0);
    expect(template('abteilungskassierer').textContent).toContain('Dafür fehlt noch ein Baustein für die Kasse: Finanzen, Beiträge oder Spenden.');
    expect(template('kassenpruefer').querySelector('[data-template-reason]')).toBeNull();
  });
});

describe('ready-made roles: money, reach and outage', () => {
  it('says when a role is about money and who confirms approvals', async () => {
    const templates = [
      apiTemplate('vorstand', ['core.members.read', 'finanzen.bestaetigen', 'finanzen.lesen']),
      apiTemplate('kassenwart', ['finanzen.buchen', 'finanzen.lesen']),
      apiTemplate('kassenpruefer', ['finanzen.lesen']),
      apiTemplate('abteilungskassierer', []),
    ];
    stub({ groups: WITH_FINANCE, templates, held: { admin: [ME] } });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    expect(template('vorstand').querySelector('[data-template-money="confirm"]')?.textContent).toContain('bestätigt man Freigaben der Kasse als zweite Person');
    expect(template('kassenwart').querySelector('[data-template-money="book"]')?.textContent).toContain('etwa jemand mit der Funktion Vorsitz');
    expect(template('kassenpruefer').querySelector('[data-template-money]')).toBeNull();
    // A template without rights leads to the modules.
    expect(template('abteilungskassierer').querySelector('a[data-template-modules]')?.getAttribute('href')).toBe('/verwaltung/module');
  });

  it('asks to confirm the reach when completing a role bound to a rule group', async () => {
    const { mock } = stub({
      groups: WITH_FINANCE,
      templates: TEMPLATES,
      held: { admin: [ME] },
      templateWrite: (_id, body) =>
        body.confirm_reach !== 4 ? jsonResponse({ error: 'confirmation_required', reach: 4, rights: ['core.roles.write'] }, 409) : undefined,
    });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    await click(button(template('vorstand'), 'Funktion ergänzen: Vorsitz'));
    await flush();
    const dialog = document.querySelector<HTMLElement>('dialog[open] [data-reach-confirm]')!;
    expect(dialog.querySelector('[data-reach-count]')?.textContent).toBe('Diese Funktion wirkt dann für 4 Personen.');
    await click(button(dialog, 'Für 4 Personen freigeben'));
    await flush();
    const posts = mock.mock.calls.filter(([url, init]) => String(url) === '/api/v1/role-templates/vorstand' && init?.method === 'POST');
    expect(posts.map(([, init]) => JSON.parse(String(init?.body)).confirm_reach)).toEqual([undefined, 4]);
    expect(main().querySelector('[aria-live="polite"]')?.textContent).toBe('Funktion „Vorstandsrunde“ ergänzt.');
  });

  it('changes nothing and says nothing when the reach is not confirmed', async () => {
    const { mock } = stub({
      groups: WITH_FINANCE,
      templates: TEMPLATES,
      held: { admin: [ME] },
      templateWrite: () => jsonResponse({ error: 'confirmation_required', reach: 4 }, 409),
    });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    await click(button(template('vorstand'), 'Funktion ergänzen: Vorsitz'));
    await flush();
    await click(button(document.querySelector<HTMLElement>('dialog[open] [data-reach-confirm]')!, 'Abbrechen'));
    await flush();
    expect(document.querySelector('dialog[open] [data-reach-confirm]')).toBeNull();
    expect(main().querySelector('[aria-live="assertive"]')?.textContent).toBe('');
    expect(requests(mock).filter((r) => r === 'POST /api/v1/role-templates/vorstand')).toHaveLength(1);
  });

  it('keeps the roles of the club when the templates fail to load, and tries again', async () => {
    let fail = true;
    const { mock } = stub({ groups: WITH_FINANCE, templates: TEMPLATES, held: { admin: [ME] } }, (method, url) =>
      fail && method === 'GET' && url === '/api/v1/role-templates' ? jsonResponse({ error: 'internal' }, 500) : undefined,
    );
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    expect(card('Kassenwart')).toBeDefined();
    const unavailable = main().querySelector('[data-templates-unavailable]')!;
    expect(unavailable.querySelector('[role="alert"]')?.textContent).toBe(
      'Die fertigen Funktionen sind gerade nicht verfügbar. Die Funktionen des Vereins kannst du trotzdem ansehen.',
    );
    fail = false;
    await click(button(unavailable, 'Erneut versuchen'));
    await flush();
    expect(main().querySelector('[data-templates-unavailable]')).toBeNull();
    expect(template('kassenwart')).not.toBeNull();
    expect(requests(mock).filter((r) => r === 'GET /api/v1/role-templates')).toHaveLength(2);
  });
});

describe('who has a role', () => {
  const accounts = [
    { id: 'acc-2', display_name: 'Berta Beispiel', member_id: 'm-2' },
    { id: 'acc-3', display_name: 'Carl Ohne', member_id: null },
  ].map((a) => ({ ...a, created_at: '2026-10-01T08:00:00Z', status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] }));
  const extra = (method: string, url: string) => {
    if (method !== 'GET') return undefined;
    if (url === '/api/v1/accounts') return jsonResponse({ accounts });
    if (url === '/api/v1/departments') return jsonResponse({ departments: [dept(1, 'Jugend')] });
    if (url === '/api/v1/groups') return jsonResponse({ groups: [{ ...manualGroup(1, 'Vorstandsrunde'), count: 4 }] });
    return undefined;
  };
  const options = (held: Record<string, string[]>) => ({
    roles: [ADMIN, LEITUNG, ROLLEN, LESER],
    held: { ...held, leitung: ['acc-2'] },
    scoped: { leitung: [{ principal: 'acc-3', department: deptId(1) }] },
    bindings: { leitung: [{ group_id: groupId(1), kind: 'manual' as const, reach: 4 }] },
  });

  it('names the holders directly, for a department and through a group, with links', async () => {
    const { mock } = stub(options({ admin: [ME] }), extra);
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    expect(requests(mock)).not.toContain('GET /api/v1/roles/leitung/principals');
    const d = await openHolders('Abteilungsleitung');
    expect(d.querySelector('summary')?.textContent).toBe('Wer hat diese Funktion?');
    const items = [...d.querySelectorAll('li')];
    expect(items.map((li) => li.textContent)).toEqual(['Berta Beispieldirekt', 'Carl Ohnenur für Abteilung Jugend', 'alle in Gruppe Vorstandsrunde']);
    expect(items[0]?.querySelector('a')?.getAttribute('href')).toBe('/verwaltung/personen/m-2');
    expect(items[1]?.querySelector('a')).toBeNull();
    expect(items[2]?.querySelector('a')?.getAttribute('href')).toBe(`/verwaltung/gruppen/${groupId(1)}`);
  });

  it('shows only how many without the right to read accounts', async () => {
    const { mock } = stub(options({ leser: [ME] }), extra);
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    const d = await openHolders('Abteilungsleitung');
    expect(d.textContent).toContain('2 Personen haben diese Funktion direkt oder für eine Abteilung.');
    expect(d.textContent).toContain('Dazu alle in 1 Gruppe.');
    expect(d.textContent).not.toContain('Berta');
    expect(requests(mock)).not.toContain('GET /api/v1/accounts');
    expect(requests(mock)).not.toContain('GET /api/v1/groups');
  });

  it('says when nobody has it', async () => {
    stub({ roles: [ADMIN, LESER], held: { admin: [ME] } }, extra);
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    expect((await openHolders('Leser')).textContent).toContain('Niemand hat diese Funktion.');
  });
});

describe('roles translations', () => {
  for (const language of SOURCE_LANGUAGES) {
    it(`render in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const api = rolesApi({
        roles: [ADMIN, KASSE, MODULE, EMPTY, LEITUNG],
        groups: WITH_FINANCE,
        templates: TEMPLATES,
        held: { admin: ['acc-1'], kassenwart: ['acc-2'] },
        // acc-3 keeps no role, for "No role" on the accounts.
        scoped: { leitung: [{ principal: 'acc-2', department: deptId(1) }] },
        bindings: { leitung: [{ group_id: groupId(1), kind: 'manual', reach: 4 }] },
      });
      stubMembersApi({
        override: (method, url, init) => {
          if (url === '/api/v1/accounts') {
            return jsonResponse({
              accounts: ['acc-1', 'acc-2', 'acc-3'].map((id, i) => ({
                id,
                display_name: 'ABC'[i],
                created_at: '2026-10-01T08:00:00Z',
                member_id: null,
                status: 'active',
                disabled_at: null,
                disabled_reason: null,
                locked_roles: [],
              })),
            });
          }
          if (url === '/api/v1/accounts/invites') return jsonResponse({ invites: [] });
          if (url === '/api/v1/departments') return jsonResponse({ departments: [dept(1, 'Jugend')] });
          if (url === '/api/v1/groups') return jsonResponse({ groups: [{ ...manualGroup(1, 'Vorstandsrunde'), count: 4 }] });
          return api.handle(method, url, init);
        },
      });
      const roles = await renderMembersApp({ path: '/verwaltung/rollen', language, i18nOptions });
      await flush();
      await openHolders('Abteilungsleitung');
      await click(button(template('kassenwart'), language === 'de' ? 'Funktion anlegen: Kassenwart' : 'Create role: Treasurer'));
      await flush();
      const accounts = await renderMembersApp({ path: '/verwaltung/konten', language, i18nOptions });
      await flush();
      const buttons = [...accounts.container.querySelectorAll('main button')];
      // Give a role (admin, with its hint), then the question before taking one from oneself.
      const label = (de: string, en: string) => buttons.find((b) => b.getAttribute('aria-label') === (language === 'de' ? de : en));
      await click(label('Funktion vergeben an B', 'Give role to B')!);
      await click(document.querySelector('dialog[open] input[value="admin"]'));
      expect(document.querySelector('dialog[open] [role="note"]')).not.toBeNull();
      await click(label('Funktion Administration von A entziehen', 'Take role Administration from A')!);
      expect(document.querySelector('dialog[open] [role="note"]')).not.toBeNull();

      expect(missing).toEqual([]);
      expect(roles.text()).toContain(language === 'de' ? 'Fertige Funktionen' : 'Ready-made roles');
      expect(accounts.text()).toContain(language === 'de' ? 'Keine Funktion' : 'No role');
    });
  }
});

describe('tooltips on the roles page', () => {
  /** The tooltip right after a button. */
  const tooltipOf = (b: Element) => {
    const tip = b.nextElementSibling;
    expect(tip?.getAttribute('role')).toBe('tooltip');
    return tip as HTMLElement;
  };

  it('shows the reason of a blocked button as its tooltip, read once', async () => {
    const api = rolesApi({ roles: [ADMIN, KASSE, ROLLEN], held: { rollenwart: [ME] } });
    stubMembersApi({ rights: rightsOnly(...ROLLEN.rights), override: (method, url, init) => api.handle(method, url, init) });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    const reason = 'Diese Funktion hat Rechte, die du selbst nicht hast. Ändern, umbenennen und löschen kann sie nur, wer alle ihre Rechte hat.';
    const del = button(card('Kassenwart'), 'Löschen: Kassenwart');
    expect(del.getAttribute('aria-disabled')).toBe('true');
    expect(document.getElementById(del.getAttribute('aria-describedby')!)?.textContent).toBe(reason);
    const tip = tooltipOf(del);
    expect(tip.textContent).toBe(reason);
    expect(tip.getAttribute('aria-hidden')).toBe('true');
    expect(tip.hidden).toBe(true);
    // As after Tab: like a browser, jsdom shows no focus ring after a click.
    act(() => {
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab' }));
      del.focus();
    });
    expect(tip.hidden).toBe(false);
  });

  it('describes what deleting does on a button that works', async () => {
    stub({ held: { admin: [ME] } });
    await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    const del = button(card('Kassenwart'), 'Löschen: Kassenwart');
    const ids = del.getAttribute('aria-describedby')!.split(' ');
    expect(ids.map((id) => document.getElementById(id)?.textContent)).toEqual(['Nimmt die Funktion allen Personen, nicht rückgängig. Vorher siehst du, wie viele.']);
    expect(tooltipOf(del).getAttribute('aria-hidden')).toBeNull();
  });
});
