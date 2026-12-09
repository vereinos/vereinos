import { describe, expect, it } from 'vitest';
import { SOURCE_LANGUAGES } from '@/i18n';
import { click, flush, idsOutsideDetails, jsonResponse } from '@/test/render';
import { PHONE, setDevice } from '@/test/media';
import { renderMembersApp, requests, stubMembersApi, type } from '@/test/members';
import { ADMIN, apiRole, CHAT, GROUPS, IMKER, KASSE, LESER, rolesApi, ROLLEN } from '@/test/roles';
import type { RightGroup } from '@/lib/roles';

const ME = 'acc-1';
/** Has core.roles.write and the right to see apiaries, nothing else of the module. */
const STAND = apiRole('standwart', 'Standwart', ['imkerei.staende.lesen']);

type Options = Parameters<typeof rolesApi>[0] & { path?: string };

async function open(options: Options = {}) {
  const api = rolesApi({ roles: [ADMIN, KASSE, ROLLEN, LESER, IMKER, STAND], ...options });
  const { mock } = stubMembersApi({ override: (method, url, init) => api.handle(method, url, init) });
  const app = await renderMembersApp({ path: options.path ?? '/verwaltung/rollen/neu' });
  await flush();
  return { mock, api, app };
}

const main = () => document.querySelector('main')!;

function button(root: ParentNode, text: string): HTMLButtonElement {
  const b = [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text || e.getAttribute('aria-label') === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
}

function field(label: string): HTMLInputElement {
  const l = [...main().querySelectorAll('label')].find((e) => e.textContent === label);
  const input = l && document.getElementById(l.htmlFor);
  if (!(input instanceof HTMLInputElement)) throw new Error(`no field "${label}"`);
  return input;
}

/** The checkbox of a right, found by its id. */
const box = (right: string) => main().querySelector<HTMLInputElement>(`input[type="checkbox"][value="${right}"]`)!;
const row = (right: string) => main().querySelector<HTMLElement>(`[data-right-row="${right}"]`)!;
const group = (module: string) => main().querySelector<HTMLElement>(`[data-right-group="${module}"]`)!;
const header = (module: string) => group(module).querySelector('button')!;
const step = () => main().querySelector('form')?.getAttribute('data-role-editor');
const formError = () => main().querySelector('form [aria-live="assertive"]')?.textContent ?? '';
const announced = () => main().querySelector('form [aria-live="polite"].sr-only')?.textContent ?? '';

function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].filter((e) => e.open).pop();
  if (!d) throw new Error('no open dialog');
  return d;
}

const writes = (mock: ReturnType<typeof stubMembersApi>['mock']) =>
  requests(mock).filter((r) => r.includes('/api/v1/roles') && !r.startsWith('GET'));

function body(mock: ReturnType<typeof stubMembersApi>['mock'], method: string): unknown {
  const call = mock.mock.calls.filter(([, init]) => init?.method === method).pop();
  return JSON.parse(String(call?.[1]?.body));
}

async function next(label = 'Weiter') {
  await click(button(main(), label));
  await flush();
}

/** Opens a group if it is folded. */
async function unfold(module: string) {
  if (header(module).getAttribute('aria-expanded') === 'false') await click(header(module));
}

describe('role editor page on a phone', () => {
  it.each([
    ['create', '/verwaltung/rollen/neu', 'Funktion anlegen'],
    ['edit', '/verwaltung/rollen/kassenwart', 'Funktion „Kassenwart“ bearbeiten'],
  ])('shows the notice instead of the editor (%s)', async (_, path, title) => {
    setDevice(PHONE);
    const { mock } = await open({ held: { admin: [ME] }, path });
    expect(main().querySelector('h1')?.textContent).toBe(title);
    const notice = main().querySelectorAll('[data-editor-page] [data-desktop-only="roles"]');
    expect(notice).toHaveLength(1);
    expect(main().querySelector('form')).toBeNull();
    expect([...main().querySelectorAll('button')].map((b) => b.textContent?.trim())).toEqual(['Trotzdem in der Desktop-Ansicht öffnen']);
    expect(main().querySelector('a[href="/verwaltung/rollen"]')).not.toBeNull();
    expect(requests(mock).filter((r) => !r.startsWith('GET'))).toEqual([]);
  });
});

describe('role editor page: create', () => {
  it('creates a role in three steps', async () => {
    const { mock, app } = await open({ held: { admin: [ME] } });
    expect(main().querySelector('h1')?.textContent).toBe('Funktion anlegen');
    expect(main().textContent).toContain('Schritt 1 von 3');
    expect(step()).toBe('name');
    await type(field('Name'), '  Übungsleitung Jugend ');
    // The id is suggested from the name and waits under "Details", folded at first.
    const idDetails = field('Kennung').closest('details')!;
    expect(idDetails.open).toBe(false);
    expect(idDetails.querySelector('summary')?.textContent).toBe('Details');
    expect(field('Kennung').value).toBe('uebungsleitung-jugend');
    await type(field('Kennung'), 'jugend');
    await type(field('Name'), 'Übungsleitung Jugend');
    // Changed by hand, the id stays.
    expect(field('Kennung').value).toBe('jugend');
    await next();

    expect(step()).toBe('rights');
    expect(main().textContent).toContain('Schritt 2 von 3');
    expect(document.activeElement?.textContent).toBe('Rechte');
    // Folded at first, with the counter in the header.
    for (const module of ['core', 'imkerei']) {
      expect(header(module).getAttribute('aria-expanded')).toBe('false');
      expect(document.getElementById(header(module).getAttribute('aria-controls')!)?.hidden).toBe(true);
    }
    expect(header('core').textContent).toContain('0 von 24 ausgewählt');
    expect(header('imkerei').textContent).toContain('0 von 3 ausgewählt');
    await unfold('core');
    expect(header('core').getAttribute('aria-expanded')).toBe('true');
    expect(document.getElementById(header('core').getAttribute('aria-controls')!)?.hidden).toBe(false);

    // Edit members brings read members along and says it needs it.
    expect(row('core.members.write').textContent).toContain('Benötigt: Mitglieder lesen');
    await click(box('core.members.write'));
    expect(box('core.members.write').checked).toBe(true);
    expect(box('core.members.read').checked).toBe(true);
    expect(header('core').textContent).toContain('2 von 24 ausgewählt');
    expect(announced()).toContain('Mit ausgewählt, weil benötigt: Mitglieder lesen');
    expect(announced()).toContain('Verein (Kern): 2 von 24 ausgewählt');
    // Title and explanation.
    expect(row('core.members.write').textContent).toContain('Mitglieder ändern');
    expect(row('core.members.write').textContent).toContain('Mitglieder anlegen, ändern und Austritte eintragen');
    // K5-ii-d: the right for mandatory notices, given for one department too.
    expect(row('core.mail.mandatory').textContent).toContain('Pflichtmitteilungen senden');
    expect(row('core.mail.mandatory').textContent).toContain('auch nur für eine Abteilung vergebbar');
    await unfold('imkerei');
    await click(box('imkerei.staende.lesen'));
    await next();

    expect(step()).toBe('summary');
    const summary = main().querySelector('[data-role-summary]')!;
    expect(summary.textContent).toContain('Übungsleitung Jugend');
    expect(summary.querySelector<HTMLDetailsElement>('details[data-summary-ids]')?.open).toBe(false);
    expect(summary.querySelector('details[data-summary-ids]')?.textContent).toContain('Kennung: jugend');
    expect(idsOutsideDetails(summary, ['jugend', 'core.members.read', 'core.members.write'])).toEqual([]);
    const core = summary.querySelector('[data-summary-group="core"]')!;
    expect(core.querySelector('h3')?.textContent).toBe('Verein (Kern)');
    expect(core.querySelector('[data-summary-right="core.members.read"] [data-auto]')?.textContent).toBe('automatisch ergänzt');
    expect(core.querySelector('[data-summary-right="core.members.write"] [data-auto]')).toBeNull();
    expect(summary.querySelector('[data-summary-group="imkerei"]')?.textContent).toContain('Stände und Völker ansehen');
    expect(writes(mock)).toEqual([]);

    await next('Speichern');
    expect(writes(mock)).toEqual(['POST /api/v1/roles']);
    expect(body(mock, 'POST')).toEqual({
      id: 'jugend',
      name: 'Übungsleitung Jugend',
      rights: ['core.members.read', 'core.members.write', 'imkerei.staende.lesen'],
    });
    expect(app.current().pathname).toBe('/verwaltung/rollen');
    expect(main().querySelector('[aria-live="polite"]')?.textContent).toContain('Die Funktion „Übungsleitung Jugend“ ist angelegt.');
  });

  it('asks before taking a prerequisite away and names what needs it', async () => {
    const { mock } = await open({ held: { admin: [ME] } });
    await type(field('Name'), 'Pflege');
    await next();
    await unfold('core');
    await click(box('core.members.write'));
    await click(box('core.members.read'));
    const ask = openDialog();
    expect(ask.getAttribute('role')).toBe('alertdialog');
    expect(ask.textContent).toContain('„Mitglieder lesen“ wird von diesen gewählten Rechten benötigt: Mitglieder ändern.');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(ask, 'Abbrechen'));
    await flush();
    expect(box('core.members.read').checked).toBe(true);
    expect(box('core.members.write').checked).toBe(true);

    await click(box('core.members.read'));
    await click(button(openDialog(), 'Alle abwählen'));
    await flush();
    expect(box('core.members.read').checked).toBe(false);
    expect(box('core.members.write').checked).toBe(false);
    expect(header('core').textContent).toContain('0 von 24 ausgewählt');
    // A right nothing needs goes without asking.
    await click(box('core.club.write'));
    await click(box('core.club.write'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(writes(mock)).toEqual([]);
  });

  it('offers only own rights to a non-admin, by group with the module name', async () => {
    await open({ held: { rollenwart: [ME], standwart: [ME] } });
    await type(field('Name'), 'Neu');
    await next();
    const titles = [...main().querySelectorAll('[data-right-group] h3 button')].map((b) => b.querySelector('span span')?.textContent);
    expect(titles).toEqual(['Verein (Kern)', 'Imkerei (Modul imkerei)']);
    for (const right of ['core.roles.read', 'core.roles.write', 'core.members.read', 'imkerei.staende.lesen']) {
      expect(box(right).disabled, right).toBe(false);
    }
    for (const right of ['core.members.write', 'core.accounts.manage', 'imkerei.staende.schreiben', 'imkerei.nachweise.drucken']) {
      expect(box(right).disabled, right).toBe(true);
      const reasons = box(right).getAttribute('aria-describedby')!.split(' ').map((id) => document.getElementById(id)?.textContent);
      expect(reasons).toContain('Du hast dieses Recht selbst nicht. Niemand vergibt mehr, als er selbst hat.');
    }
    // A module right shows its name, one without a name "Another right" with its own "Details";
    // all IDs stand under "Details" of the group, folded at first.
    expect(row('imkerei.staende.lesen').textContent).toBe('Stände und Völker ansehen');
    expect(row('imkerei.nachweise.drucken').querySelector('label')?.textContent).toBe('Weiteres Recht aus „Imkerei“ (Kennung unter „Details“)');
    expect(row('imkerei.nachweise.drucken').querySelector('details[data-right-id] code')?.textContent).toBe('imkerei.nachweise.drucken');
    const ids = group('imkerei').querySelector<HTMLDetailsElement>('details[data-right-ids="imkerei"]')!;
    expect(ids.open).toBe(false);
    expect([...ids.querySelectorAll('code')].map((c) => c.textContent)).toEqual([
      'imkerei.staende.lesen',
      'imkerei.staende.schreiben',
      'imkerei.nachweise.drucken',
    ]);
    const all = ['core.roles.read', 'core.members.read', 'imkerei.staende.lesen', 'imkerei.staende.schreiben', 'imkerei.nachweise.drucken'];
    expect(idsOutsideDetails(main(), all)).toEqual([]);
    expect(row('imkerei.nachweise.drucken').textContent).toContain('Benötigt: Stände und Völker ansehen');
    // 48 px per row and per header.
    expect(box('core.members.read').closest('label')?.className.split(' ')).toContain('min-h-12');
    expect(header('core').className.split(' ')).toContain('min-h-12');
  });

  it('checks the fields before going on', async () => {
    const { mock } = await open({ held: { admin: [ME] } });
    expect(document.activeElement?.tagName).toBe('H1');
    await next();
    expect(step()).toBe('name');
    expect(field('Name').getAttribute('aria-invalid')).toBe('true');
    expect(main().textContent).toContain('Bitte gib einen Namen ein.');
    expect(document.activeElement).toBe(field('Name'));
    await type(field('Name'), 'Rights');
    await type(field('Kennung'), 'rights');
    await next();
    expect(main().textContent).toContain('„rights“ ist reserviert.');
    expect(document.activeElement).toBe(field('Kennung'));
    expect(field('Kennung').closest('details')?.open).toBe(true);
    expect(writes(mock)).toEqual([]);
  });

  it('goes back to the name for a taken id', async () => {
    await open({ held: { admin: [ME] } });
    await type(field('Name'), 'Kassenwart');
    await next();
    await next();
    await next('Speichern');
    expect(step()).toBe('name');
    expect(field('Kennung').getAttribute('aria-invalid')).toBe('true');
    expect(main().textContent).toContain('Kennung schon vergeben. Bitte wähle eine andere.');
    expect(document.activeElement).toBe(field('Kennung'));
  });

  it('shows missing_requirement in words, never the code', async () => {
    await open({ held: { admin: [ME] }, change: () => jsonResponse({ error: 'invalid', fields: { rights: 'missing_requirement' } }, 400) });
    await type(field('Name'), 'Neu');
    await next();
    await next();
    await next('Speichern');
    expect(step()).toBe('summary');
    expect(formError()).toContain('Einem gewählten Recht fehlt ein Recht, das es braucht.');
    expect(main().textContent).not.toContain('missing_requirement');
  });

  it('asks before dropping changes on cancel, and leaves at once without any', async () => {
    const { app } = await open({ held: { admin: [ME] } });
    await click(button(main(), 'Abbrechen'));
    await flush();
    expect(app.current().pathname).toBe('/verwaltung/rollen');

    await click(main().querySelector('a[href="/verwaltung/rollen/neu"]'));
    await flush();
    await type(field('Name'), 'Neu');
    await click(button(main(), 'Abbrechen'));
    const ask = openDialog();
    expect(ask.querySelector('h2')?.textContent).toBe('Änderungen verwerfen?');
    expect(document.activeElement?.textContent).toBe('Weiter bearbeiten');
    await click(button(ask, 'Weiter bearbeiten'));
    expect(field('Name').value).toBe('Neu');
    await click(button(main(), 'Abbrechen'));
    await click(button(openDialog(), 'Verwerfen'));
    await flush();
    expect(app.current().pathname).toBe('/verwaltung/rollen');
  });
});

describe('role editor page: many groups', () => {
  const module = (id: string, name: string): RightGroup => ({
    module: id,
    name: { de: name, en: name },
    rights: [{ id: `${id}.lesen`, requires: [] }],
  });
  const fold = () => main().querySelector<HTMLButtonElement>('[data-fold-all]');
  const expanded = () => [...main().querySelectorAll('[data-right-group] > h3 > button')].map((b) => b.getAttribute('aria-expanded'));

  it('folds and unfolds all groups with one button from four groups on', async () => {
    await open({ held: { admin: [ME] }, groups: [...GROUPS, module('garten', 'Garten'), module('kasse', 'Kasse')] });
    await type(field('Name'), 'Viele');
    await next();
    expect(expanded()).toEqual(['false', 'false', 'false', 'false']);
    expect(fold()?.textContent).toBe('Alle aufklappen');
    await click(fold());
    expect(expanded()).toEqual(['true', 'true', 'true', 'true']);
    expect(fold()?.textContent).toBe('Alle zuklappen');
    await click(fold());
    expect(expanded()).toEqual(['false', 'false', 'false', 'false']);
    expect(fold()?.textContent).toBe('Alle aufklappen');
    // One open group is enough for "Collapse all".
    await unfold('garten');
    expect(fold()?.textContent).toBe('Alle zuklappen');
    expect(fold()?.className).toContain('min-h-12');
  });

  it('has no such button with three groups', async () => {
    await open({ held: { admin: [ME] }, groups: [...GROUPS, module('garten', 'Garten')] });
    await type(field('Name'), 'Wenige');
    await next();
    expect(expanded()).toHaveLength(3);
    expect(fold()).toBeNull();
  });
});

describe('role editor page: edit', () => {
  it('opens from the list, shows the stored rights and saves name and rights', async () => {
    const { mock, app } = await open({ held: { admin: [ME] }, path: '/verwaltung/rollen' });
    await click(button(main(), 'Funktion anpassen: Kassenwart'));
    await flush();
    expect(app.current().pathname).toBe('/verwaltung/rollen/kassenwart');
    expect(main().querySelector('h1')?.textContent).toBe('Funktion „Kassenwart“ bearbeiten');
    expect(field('Name').value).toBe('Kassenwart');
    expect(main().textContent).toContain('Die Kennung kassenwart bleibt.');
    expect(() => field('Kennung')).toThrow();
    await type(field('Name'), 'Kasse');
    await next();
    expect(header('core').textContent).toContain('2 von 24 ausgewählt');
    await unfold('core');
    expect(box('core.members.read').checked).toBe(true);
    await click(box('core.club.write'));
    await next();
    await next('Speichern');
    expect(writes(mock)).toEqual(['PUT /api/v1/roles/kassenwart/rights', 'PATCH /api/v1/roles/kassenwart']);
    expect(body(mock, 'PUT')).toEqual({ rights: ['core.members.read', 'core.members.write', 'core.club.write'] });
    expect(body(mock, 'PATCH')).toEqual({ name: 'Kasse' });
    expect(app.current().pathname).toBe('/verwaltung/rollen');
    expect(main().querySelector('[aria-live="polite"]')?.textContent).toContain('Die Funktion „Kasse“ ist gespeichert.');
    await flush();
    // Back on the list, the card says what the role can do now, without loading the page anew.
    const kasse = [...main().querySelectorAll('ul[aria-labelledby="role-list"] section')].find((e) => e.querySelector('h3')?.textContent === 'Kasse')!;
    expect([...kasse.querySelectorAll('[data-role-can] li')].map((li) => li.textContent)).toEqual([
      'Mitglieder lesen',
      'Mitglieder ändern',
      'Verein einrichten',
    ]);
  });

  it('fills the gaps of a role stored before the prerequisites and says so', async () => {
    const OLD = apiRole('alt', 'Alt', ['core.members.write', 'imkerei.nachweise.drucken']);
    const { mock } = await open({ roles: [ADMIN, OLD], held: { admin: [ME] }, path: '/verwaltung/rollen/alt' });
    await next();
    const note = main().querySelector('[data-role-gaps]')!;
    expect(note.textContent).toContain('Mitglieder lesen');
    expect(note.textContent).toContain('Stände und Völker ansehen');
    expect(header('core').textContent).toContain('2 von 24 ausgewählt');
    await next();
    expect(main().querySelector('[data-summary-right="core.members.read"] [data-auto]')).not.toBeNull();
    await next('Speichern');
    expect(body(mock, 'PUT')).toEqual({ rights: ['core.members.read', 'core.members.write', 'imkerei.staende.lesen', 'imkerei.nachweise.drucken'] });
    expect(writes(mock)).toEqual(['PUT /api/v1/roles/alt/rights']);
  });

  it('keeps rights of removed modules and sends them again', async () => {
    const OLD = apiRole('kasse', 'Kasse', ['core.members.read', 'kasse.buchen']);
    const { mock } = await open({ roles: [ADMIN, OLD], held: { admin: [ME] }, path: '/verwaltung/rollen/kasse' });
    await next();
    const removed = [...main().querySelectorAll('section')].find((s) => s.querySelector('h3')?.textContent === 'Rechte entfernter Module');
    expect(removed?.querySelector('li > span')?.textContent).toBe('Ein weiteres Recht (unter „Details“)');
    expect(removed?.querySelector<HTMLDetailsElement>('li details[data-right-id="kasse.buchen"]')?.open).toBe(false);
    expect(removed?.querySelector('li details code')?.textContent).toBe('kasse.buchen');
    expect(idsOutsideDetails(main(), ['kasse.buchen'])).toEqual([]);
    expect(removed?.querySelector('input')).toBeNull();
    await unfold('core');
    await click(box('core.club.write'));
    await next();
    await next('Speichern');
    expect(body(mock, 'PUT')).toEqual({ rights: ['core.members.read', 'core.club.write', 'kasse.buchen'] });
  });

  it('tells two rights without a name apart in rows, notes and questions', async () => {
    const OLD = apiRole('alt', 'Alt', ['chat.schreiben']);
    await open({ roles: [ADMIN, OLD], held: { admin: [ME] }, groups: [...GROUPS, CHAT], path: '/verwaltung/rollen/alt' });
    await next();
    const one = 'Weiteres Recht 1 von 2 aus „Chat“ (Kennung unter „Details“)';
    const two = 'Weiteres Recht 2 von 2 aus „Chat“ (Kennung unter „Details“)';
    // The gap filled in names the right by its number.
    expect(main().querySelector('[data-role-gaps]')?.textContent).toContain(one);
    await unfold('chat');
    // Each box is tied to exactly its ID by its own folded "Details".
    for (const [right, text] of [
      ['chat.lesen', one],
      ['chat.schreiben', two],
    ] as const) {
      expect(row(right).querySelector('label')?.textContent).toBe(text);
      const details = row(right).querySelectorAll<HTMLDetailsElement>('details[data-right-id]');
      expect(details).toHaveLength(1);
      expect(details[0]!.open).toBe(false);
      expect([...details[0]!.querySelectorAll('code')].map((c) => c.textContent)).toEqual([right]);
    }
    expect(row('chat.schreiben').textContent).toContain(`Benötigt: ${one}`);
    // Dropping the first asks about the second, by its own number.
    await click(box('chat.lesen'));
    await flush();
    expect(openDialog().textContent).toContain(two);
    await click(button(openDialog(), 'Abbrechen'));
    await flush();
    // Choosing the second again after dropping both says the first came with it.
    await click(box('chat.schreiben'));
    await click(box('chat.lesen'));
    await click(box('chat.schreiben'));
    expect(announced()).toContain(one);
    await next();
    expect(main().querySelector('[data-summary-right="chat.lesen"]')?.textContent).toContain(one);
    expect(main().querySelector('[data-summary-right="chat.lesen"] details[data-right-id] code')?.textContent).toBe('chat.lesen');
  });

  it('loads the catalogue again after unknown_right', async () => {
    let calls = 0;
    const { mock } = await open({
      held: { admin: [ME] },
      path: '/verwaltung/rollen/kassenwart',
      change: () => (calls++ === 0 ? jsonResponse({ error: 'invalid', fields: { rights: 'unknown_right' } }, 400) : undefined),
    });
    await next();
    await unfold('core');
    await click(box('core.club.write'));
    await next();
    const before = requests(mock).filter((r) => r === 'GET /api/v1/roles/rights').length;
    await next('Speichern');
    expect(formError()).toContain('Ein gewähltes Recht gibt es nicht mehr');
    expect(requests(mock).filter((r) => r === 'GET /api/v1/roles/rights').length).toBe(before + 1);
  });

  it('edits the role with the id "neu" on the path of a new role', async () => {
    const NEU = apiRole('neu', 'Neu', ['core.members.read']);
    const { app } = await open({ roles: [ADMIN, NEU], held: { admin: [ME] }, path: '/verwaltung/rollen' });
    await click(button(main(), 'Funktion anpassen: Neu'));
    await flush();
    expect(app.current().pathname + app.current().search).toBe('/verwaltung/rollen/neu?bearbeiten');
    expect(main().querySelector('h1')?.textContent).toBe('Funktion „Neu“ bearbeiten');
  });

  it('says a role is gone, and that admin or a role with foreign rights cannot be edited', async () => {
    await open({ held: { admin: [ME] }, path: '/verwaltung/rollen/fehlt' });
    expect(main().textContent).toContain('Diese Funktion gibt es nicht mehr.');
    expect(main().querySelector('a[href="/verwaltung/rollen"]')?.textContent).toBe('Zurück zu den Funktionen');
  });

  it('shows why admin cannot be edited', async () => {
    await open({ held: { admin: [ME] }, path: '/verwaltung/rollen/admin' });
    expect(main().textContent).toContain('Die Administration ist eingebaut und hat alle Rechte.');
    expect(main().querySelector('form')).toBeNull();
  });

  it('shows why a role with rights one lacks cannot be edited', async () => {
    await open({ held: { rollenwart: [ME] }, path: '/verwaltung/rollen/kassenwart' });
    expect(main().textContent).toContain('Diese Funktion hat Rechte, die du selbst nicht hast.');
    expect(main().querySelector('form')).toBeNull();
  });

  it('says a role is gone after 404 on saving', async () => {
    await open({ held: { admin: [ME] }, path: '/verwaltung/rollen/kassenwart', change: () => jsonResponse({ error: 'not_found' }, 404) });
    await next();
    await unfold('core');
    await click(box('core.club.write'));
    await next();
    await next('Speichern');
    expect(main().textContent).toContain('Diese Funktion gibt es nicht mehr.');
    expect(main().querySelector('form')).toBeNull();
  });

  const cases: { name: string; answer: () => Response; text: string; raw: string }[] = [
    { name: '403 forbidden', answer: () => jsonResponse({ error: 'forbidden' }, 403), text: 'Niemand vergibt mehr, als er selbst hat', raw: 'forbidden' },
    { name: '409 builtin', answer: () => jsonResponse({ error: 'builtin' }, 409), text: 'Eine eingebaute Funktion kann nicht geändert werden.', raw: 'builtin' },
    { name: '500', answer: () => jsonResponse({ error: 'internal' }, 500), text: 'Das hat nicht geklappt.', raw: 'internal' },
  ];
  for (const c of cases) {
    it(`shows ${c.name} in words`, async () => {
      await open({ held: { admin: [ME] }, path: '/verwaltung/rollen/kassenwart', change: c.answer });
      await type(field('Name'), 'Kasse');
      await next();
      await next();
      await next('Speichern');
      expect(formError()).toContain(c.text);
      expect(main().textContent).not.toContain(c.raw);
    });
  }

  it('offers to try again after a general error', async () => {
    let fail = true;
    const { mock } = await open({
      held: { admin: [ME] },
      path: '/verwaltung/rollen/kassenwart',
      change: () => (fail ? jsonResponse({ error: 'internal' }, 500) : undefined),
    });
    await type(field('Name'), 'Kasse');
    await next();
    await next();
    await next('Speichern');
    fail = false;
    await click(button(main(), 'Erneut versuchen'));
    await flush();
    expect(writes(mock)).toEqual(['PATCH /api/v1/roles/kassenwart', 'PATCH /api/v1/roles/kassenwart']);
  });

  it('loads the own rights again after changing an own role', async () => {
    const { mock } = await open({ held: { admin: [ME], leser: [ME] }, path: '/verwaltung/rollen/leser' });
    await type(field('Name'), 'Lesende');
    await next();
    await next();
    const before = requests(mock).filter((r) => r === 'GET /api/v1/me/rights').length;
    await next('Speichern');
    expect(requests(mock).filter((r) => r === 'GET /api/v1/me/rights').length).toBeGreaterThan(before);
  });
});

describe('role editor page translations', () => {
  for (const language of SOURCE_LANGUAGES) {
    const L = (de: string, en: string) => (language === 'de' ? de : en);

    it(`renders every step in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const OLD = apiRole('alt', 'Alt', ['core.members.write', 'kasse.buchen']);
      const api = rolesApi({ roles: [ADMIN, ROLLEN, OLD, STAND], held: { admin: [ME] }, change: () => jsonResponse({ error: 'invalid', fields: { rights: 'missing_requirement' } }, 400) });
      stubMembersApi({ override: (method, url, init) => api.handle(method, url, init) });
      await renderMembersApp({ path: '/verwaltung/rollen/alt', language, i18nOptions });
      await flush();
      await type(field('Name'), '');
      await next(L('Weiter', 'Next'));
      await type(field('Name'), 'Alt 2');
      await next(L('Weiter', 'Next'));
      await unfold('core');
      await unfold('imkerei');
      await click(box('core.members.read'));
      await click(button(openDialog(), L('Abbrechen', 'Cancel')));
      await flush();
      await next(L('Weiter', 'Next'));
      await next(L('Speichern', 'Save'));
      expect(formError()).not.toBe('');
      await click(button(main(), L('Abbrechen', 'Cancel')));
      await click(button(openDialog(), L('Weiter bearbeiten', 'Keep editing')));
      expect(missing).toEqual([]);
    });
  }
});
