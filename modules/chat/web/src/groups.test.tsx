import { act } from 'react';
import { describe, expect, it } from 'vitest';
import type { Conversation, Role } from './lib/api';
import {
  body,
  button,
  calls,
  click,
  conversation,
  flush,
  json,
  renderApp,
  stubApi,
  type,
  webStorage,
} from './test/helpers';

const TRAINER: Role = { id: 'trainer', name: 'Trainer', conversation: null };

/** A plain group the person leads, with Max and Zoë. */
const led = conversation({
  id: 8,
  kind: 'group',
  name: 'Festausschuss',
  description: 'Sommerfest 2027',
  members: [
    { subject: 'sub-me', role: 'lead' },
    { subject: 'sub-max', role: 'member' },
    { subject: 'sub-zoe', role: 'member' },
  ],
});
/** A plain group Max leads; the person is a member. */
const joined = conversation({
  id: 9,
  kind: 'group',
  name: 'Fahrgemeinschaft',
  members: [
    { subject: 'sub-max', role: 'lead' },
    { subject: 'sub-me', role: 'member' },
  ],
});
const roleGroup = conversation({
  id: 7,
  kind: 'group',
  name: 'Alle Trainer',
  role: 'trainer',
  members: [
    { subject: 'sub-me', role: 'lead' },
    { subject: 'sub-max', role: 'member' },
  ],
});

/** The answer of the server: a conversation without the per-person fields. */
function core(c: Conversation) {
  const { last_message: _l, last_read_message_id: _r, unread: _u, muted: _m, ...rest } = c;
  return rest;
}

/** The API with a direct conversation, the given groups and the role Trainer. */
function stub(groups: Conversation[], routes: Parameters<typeof stubApi>[0] = {}) {
  return stubApi({
    'GET /api/v1/conversations': () => json({ conversations: [conversation({ id: 1 }), ...groups] }),
    'GET /api/v1/roles': () => json({ roles: [TRAINER] }),
    ...Object.fromEntries(groups.map((g) => [`GET /api/v1/conversations/${g.id}/messages`, () => json({ messages: [] })])),
    ...routes,
  });
}

type Mock = ReturnType<typeof stubApi>;
const find = (mock: Mock, method: string, url: string) =>
  mock.mock.calls.find(([u, init]) => String(u) === url && (init?.method ?? 'GET') === method);
const alertText = (c: HTMLElement) => c.querySelector('[role="alert"]')?.textContent;
const announced = (c: HTMLElement) => c.querySelector('[data-announce]')?.textContent;
const dialog = () => document.querySelector<HTMLDialogElement>('dialog[data-confirm]');
const dialogOpen = () => dialog()?.hasAttribute('open') ?? false;
const memberNames = (c: HTMLElement) => [...c.querySelectorAll('[data-member-name]')].map((e) => e.textContent);
const checkboxes = (c: HTMLElement) => [...c.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')];
const checkbox = (c: HTMLElement, subject: string) => checkboxes(c).find((i) => i.value === subject);
const menuButtons = (c: HTMLElement) =>
  [...c.querySelectorAll('[data-member] button[aria-haspopup="menu"]')].map((b) => b.getAttribute('aria-label'));
/** Opens the menu ⋮ of a member and returns its entries. */
async function memberMenu(c: HTMLElement, name: string): Promise<HTMLButtonElement[]> {
  await click(button(c, `Aktionen für ${name}`));
  return [...c.querySelectorAll<HTMLButtonElement>('[role="menuitem"]')];
}
async function choose(c: HTMLElement, name: string, entry: string) {
  const item = (await memberMenu(c, name)).find((b) => b.textContent === entry);
  await click(item);
}

describe('"Neues Gespräch"', () => {
  it.each([
    ['with a role', () => json({ roles: [TRAINER] }), ['Neue Gruppe', 'Gruppe für eine Funktion']],
    ['without a role', () => json({ roles: [] }), ['Neue Gruppe']],
    ['without the role directory', () => json({ error: 'roles_unavailable' }, 503), ['Neue Gruppe']],
  ])('always offers "Neue Gruppe" (%s)', async (_, roles, entries) => {
    stubApi({ 'GET /api/v1/roles': roles });
    const r = await renderApp({ path: '/neu' });
    expect([...r.container.querySelectorAll('[data-entries] a')].map((a) => a.textContent)).toEqual(entries);
    await click(r.container.querySelector('a[data-new-group]'));
    expect(r.path()).toBe('/neu/gruppe');
  });

  it('shows entries and people together once the roles are there, so the list does not move', async () => {
    let release: (r: Response) => void = () => {};
    stubApi({ 'GET /api/v1/roles': () => new Promise<Response>((resolve) => (release = resolve)) });
    const r = await renderApp({ path: '/neu' });
    expect(r.container.querySelector('[data-entries]')).toBeNull();
    expect(r.container.querySelector('[data-people]')).toBeNull();
    expect(r.container.querySelector('[role="status"]')?.textContent).toBe('Lädt …');
    await act(async () => release(json({ roles: [TRAINER] })));
    await flush();
    const entries = r.container.querySelector('[data-entries]');
    const people = r.container.querySelector('[data-people]');
    expect(entries?.querySelectorAll('a')).toHaveLength(2);
    expect(people).not.toBeNull();
    // Entries above the people.
    expect(entries!.compareDocumentPosition(people!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });
});

describe('/neu/gruppe', () => {
  const created = conversation({
    id: 12,
    kind: 'group',
    name: 'Festausschuss',
    description: 'Sommerfest',
    members: [
      { subject: 'sub-me', role: 'lead' },
      { subject: 'sub-max', role: 'member' },
    ],
  });

  it('creates the group with name, description and the chosen people, without oneself, and opens it', async () => {
    let list = [conversation({ id: 1 })];
    const mock = stub([], {
      'GET /api/v1/conversations': () => json({ conversations: list }),
      'POST /api/v1/conversations/groups': () => {
        list = [...list, created];
        return json(core(created), 201);
      },
      'GET /api/v1/conversations/12/messages': () => json({ messages: [] }),
    });
    const r = await renderApp({ path: '/neu/gruppe' });
    expect(document.activeElement?.id).toBe('new-group-title');
    expect(r.container.querySelector('[data-history-hint]')?.textContent).toBe('Neue Mitglieder sehen den ganzen Verlauf.');
    // Everybody but oneself, by name; nobody chosen is fine.
    expect(checkboxes(r.container).map((i) => i.value)).toEqual(['sub-anna', 'sub-max', 'sub-zoe']);
    expect(button(r.container, 'Gruppe anlegen').disabled).toBe(true);

    await type(r.container.querySelector('form input:not([type])'), '  Festausschuss ');
    await type(r.container.querySelector('textarea'), 'Sommerfest');
    await click(checkbox(r.container, 'sub-max'));
    // The search ignores case and accents.
    await type(r.container.querySelector('input[type="search"]'), 'ZOE');
    expect(checkboxes(r.container).map((i) => i.value)).toEqual(['sub-zoe']);
    await click(checkbox(r.container, 'sub-zoe'));
    expect([...r.container.querySelectorAll('[data-chip]')].map((e) => e.getAttribute('data-chip'))).toEqual([
      'sub-max',
      'sub-zoe',
    ]);
    // The chip takes the choice back.
    await click(button(r.container, 'Zoë entfernen'));
    expect(checkbox(r.container, 'sub-zoe')?.checked).toBe(false);
    expect(r.container.querySelector('[data-chip="sub-zoe"]')).toBeNull();

    await click(button(r.container, 'Gruppe anlegen'));
    expect(body(find(mock, 'POST', '/api/v1/conversations/groups')?.[1])).toEqual({
      name: 'Festausschuss',
      description: 'Sommerfest',
      members: ['sub-max'],
    });
    expect(r.path()).toBe('/c/12');
    expect(r.container.querySelector('#conversation-title')?.textContent).toBe('Festausschuss');
    // Directory and choice stay in memory.
    expect(webStorage().join()).not.toMatch(/Max|Festausschuss/);
  });

  it('a group without anyone else is fine', async () => {
    const mock = stub([], {
      'POST /api/v1/conversations/groups': () => json(core({ ...created, members: [{ subject: 'sub-me', role: 'lead' }] }), 201),
      'GET /api/v1/conversations/12/messages': () => json({ messages: [] }),
    });
    const r = await renderApp({ path: '/neu/gruppe' });
    await type(r.container.querySelector('form input:not([type])'), 'Nur ich');
    await click(button(r.container, 'Gruppe anlegen'));
    expect(body(find(mock, 'POST', '/api/v1/conversations/groups')?.[1])).toEqual({ name: 'Nur ich', description: '', members: [] });
    expect(r.path()).toBe('/c/12');
  });

  it('an empty or too long name locks "Gruppe anlegen"', async () => {
    stub([]);
    const r = await renderApp({ path: '/neu/gruppe' });
    const name = r.container.querySelector<HTMLInputElement>('form input:not([type])');
    await type(name, '   ');
    expect(button(r.container, 'Gruppe anlegen').disabled).toBe(true);
    expect(name?.getAttribute('aria-invalid')).toBe('true');
    await type(name, 'x'.repeat(81));
    expect(button(r.container, 'Gruppe anlegen').disabled).toBe(true);
    await type(name, 'x'.repeat(80));
    expect(button(r.container, 'Gruppe anlegen').disabled).toBe(false);
  });

  it('unknown_subject says so, loads the people anew and keeps the input', async () => {
    let loads = 0;
    const mock = stub([], {
      'GET /api/v1/people': () =>
        json({
          people: [
            { subject: 'sub-me', name: 'Erika' },
            { subject: 'sub-max', name: 'Max' },
            ...(loads++ === 0 ? [{ subject: 'sub-zoe', name: 'Zoë' }] : []),
          ],
        }),
      'POST /api/v1/conversations/groups': () => json({ error: 'unknown_subject' }, 400),
    });
    const r = await renderApp({ path: '/neu/gruppe' });
    await type(r.container.querySelector('form input:not([type])'), 'Festausschuss');
    await type(r.container.querySelector('textarea'), 'Sommerfest');
    await click(checkbox(r.container, 'sub-max'));
    await click(checkbox(r.container, 'sub-zoe'));
    const before = calls(mock).filter((c) => c === 'GET /api/v1/people').length;
    await click(button(r.container, 'Gruppe anlegen'));
    expect(alertText(r.container)).toBe(
      'Mindestens eine gewählte Person kann gerade nicht aufgenommen werden. Die Liste der Personen ist jetzt aktuell und deine Auswahl bereinigt; prüfe sie und lege die Gruppe noch einmal an.',
    );
    expect(calls(mock).filter((c) => c === 'GET /api/v1/people')).toHaveLength(before + 1);
    expect(r.path()).toBe('/neu/gruppe');
    expect(r.container.querySelector<HTMLInputElement>('form input:not([type])')?.value).toBe('Festausschuss');
    expect(r.container.querySelector('textarea')?.value).toBe('Sommerfest');
    // Zoë left the directory: only Max is still chosen.
    expect([...r.container.querySelectorAll('[data-chip]')].map((e) => e.getAttribute('data-chip'))).toEqual(['sub-max']);
  });

  it.each([
    [() => json({ error: 'directory_unavailable' }, 503), 'Die Liste der Mitglieder ist gerade nicht verfügbar. Versuche es später noch einmal.'],
    [() => json({ error: 'rate_limited' }, 429), 'Zu viele Versuche auf einmal. Warte einen Moment und versuche es noch einmal.'],
    [
      () => {
        throw new TypeError('offline');
      },
      'Keine Verbindung. Versuche es noch einmal, sobald du wieder Netz hast.',
    ],
    [() => json({ error: 'internal' }, 500), 'Das hat nicht geklappt. Versuche es noch einmal.'],
  ])('other errors show their text and keep the input (%#)', async (answer, text) => {
    stub([], { 'POST /api/v1/conversations/groups': answer });
    const r = await renderApp({ path: '/neu/gruppe' });
    await type(r.container.querySelector('form input:not([type])'), 'Festausschuss');
    await click(checkbox(r.container, 'sub-max'));
    await click(button(r.container, 'Gruppe anlegen'));
    expect(alertText(r.container)).toBe(text);
    expect(r.path()).toBe('/neu/gruppe');
    expect(r.container.querySelector<HTMLInputElement>('form input:not([type])')?.value).toBe('Festausschuss');
    expect(checkbox(r.container, 'sub-max')?.checked).toBe(true);
  });

  it('"Gruppe anlegen" is locked while the request runs; a second click sends nothing', async () => {
    let answer: (r: Response) => void = () => {};
    const mock = stub([], {
      'POST /api/v1/conversations/groups': () => new Promise<Response>((resolve) => (answer = resolve)),
      'GET /api/v1/conversations/8/messages': () => json({ messages: [] }),
    });
    const r = await renderApp({ path: '/neu/gruppe' });
    await type(r.container.querySelector('form input:not([type])'), 'Festausschuss');
    const create = button(r.container, 'Gruppe anlegen');
    await click(create);
    expect(create.disabled).toBe(true);
    expect(create.textContent).toBe('Wird angelegt …');
    await act(async () => {
      create.closest('form')!.requestSubmit();
    });
    await click(create);
    expect(calls(mock).filter((c) => c === 'POST /api/v1/conversations/groups')).toHaveLength(1);
    await act(async () => answer(json(core(led), 201)));
    await flush();
    expect(r.path()).toBe('/c/8');
  });

  it('"Abbrechen" goes back to "Neues Gespräch"', async () => {
    stub([]);
    const r = await renderApp({ path: '/neu/gruppe' });
    await click(button(r.container, 'Abbrechen'));
    expect(r.path()).toBe('/neu');
  });
});

describe('group info of a plain group', () => {
  it('lets the lead change only what changed, in place', async () => {
    const mock = stub([led], {
      'PATCH /api/v1/conversations/8': () => json(core({ ...led, name: 'Festkomitee' })),
    });
    const r = await renderApp({ path: '/c/8/info' });
    const edit = button(r.container, 'Bearbeiten');
    await click(edit);
    const name = r.container.querySelector<HTMLInputElement>('[data-group-edit] input');
    expect(document.activeElement).toBe(name);
    expect(name?.value).toBe('Festausschuss');
    expect(r.container.querySelector('[data-group-edit] textarea')?.textContent).toBe('Sommerfest 2027');
    await type(name, 'Festkomitee ');
    await click(button(r.container, 'Speichern'));
    expect(body(find(mock, 'PATCH', '/api/v1/conversations/8')?.[1])).toEqual({ name: 'Festkomitee' });
    expect(r.container.querySelector('[data-group-edit]')).toBeNull();
    expect(r.container.querySelector('[data-group-name]')?.textContent).toBe('Festkomitee');
    expect(announced(r.container)).toBe('Gespeichert');
    expect(document.activeElement?.textContent).toBe('Bearbeiten');
  });

  it('nothing changed sends nothing; nothing_to_change counts as saved', async () => {
    const mock = stub([led], { 'PATCH /api/v1/conversations/8': () => json({ error: 'nothing_to_change' }, 400) });
    const r = await renderApp({ path: '/c/8/info' });
    await click(button(r.container, 'Bearbeiten'));
    await click(button(r.container, 'Speichern'));
    expect(find(mock, 'PATCH', '/api/v1/conversations/8')).toBeUndefined();
    await click(button(r.container, 'Bearbeiten'));
    await type(r.container.querySelector('[data-group-edit] textarea'), '');
    await click(button(r.container, 'Speichern'));
    expect(body(find(mock, 'PATCH', '/api/v1/conversations/8')?.[1])).toEqual({ description: '' });
    expect(r.container.querySelector('[data-group-edit]')).toBeNull();
    expect(alertText(r.container)).toBeUndefined();
  });

  it('"Abbrechen" leaves the group as it is', async () => {
    const mock = stub([led]);
    const r = await renderApp({ path: '/c/8/info' });
    await click(button(r.container, 'Bearbeiten'));
    await type(r.container.querySelector('[data-group-edit] input'), 'Anders');
    await click(button(r.container, 'Abbrechen'));
    expect(r.container.querySelector('[data-group-name]')?.textContent).toBe('Festausschuss');
    expect(calls(mock).some((c) => c.startsWith('PATCH'))).toBe(false);
  });

  it('the lead removes a member after asking', async () => {
    const mock = stub([led], { 'DELETE /api/v1/conversations/8/members/sub-max': () => json(null, 204) });
    const r = await renderApp({ path: '/c/8/info' });
    expect(memberNames(r.container)).toEqual(['Du', 'Max', 'Zoë']);
    // Not oneself.
    expect(menuButtons(r.container)).toEqual(['Aktionen für Max', 'Aktionen für Zoë']);
    expect((await memberMenu(r.container, 'Max')).map((b) => b.textContent)).toEqual(['Leitung übergeben', 'Entfernen']);
    await click(r.container.querySelector('[role="menuitem"]:nth-child(2)'));
    expect(dialogOpen()).toBe(true);
    expect(dialog()?.querySelector('h2')?.textContent).toBe('Max entfernen?');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog()!, 'Entfernen'));
    expect(find(mock, 'DELETE', '/api/v1/conversations/8/members/sub-max')).toBeDefined();
    expect(dialogOpen()).toBe(false);
    expect(memberNames(r.container)).toEqual(['Du', 'Zoë']);
    expect(announced(r.container)).toBe('Max ist nicht mehr in der Gruppe.');
    // The menu went with Max: the focus goes to the members.
    expect(document.activeElement?.id).toBe('group-members-title');
  });

  it('"Abbrechen" and Escape in the dialog send nothing and give the focus back', async () => {
    const mock = stub([led]);
    const r = await renderApp({ path: '/c/8/info' });
    const menu = button(r.container, 'Aktionen für Max');
    await choose(r.container, 'Max', 'Entfernen');
    await click(button(dialog()!, 'Abbrechen'));
    expect(dialogOpen()).toBe(false);
    expect(document.activeElement).toBe(menu);

    await choose(r.container, 'Max', 'Entfernen');
    expect(dialogOpen()).toBe(true);
    await act(async () => {
      dialog()!.dispatchEvent(new Event('cancel', { cancelable: true }));
    });
    expect(dialogOpen()).toBe(false);
    expect(document.activeElement).toBe(menu);
    expect(calls(mock).some((c) => c.startsWith('DELETE'))).toBe(false);
    expect(memberNames(r.container)).toEqual(['Du', 'Max', 'Zoë']);
  });

  it('a member sees no "Bearbeiten", "Hinzufügen" or menu; leaving asks, goes and forgets the group', async () => {
    const mock = stub([joined], { 'DELETE /api/v1/conversations/9/members/sub-me': () => json(null, 204) });
    const r = await renderApp({ path: '/c/9/info' });
    expect(memberNames(r.container)).toEqual(['Du', 'Max']);
    const info = r.container.querySelector<HTMLElement>('[data-group-info]')!;
    expect([...info.querySelectorAll('button, a')].map((b) => b.getAttribute('aria-label') ?? b.textContent)).toEqual([
      'Zurück zum Gespräch',
      'Gruppe verlassen',
    ]);
    await click(button(r.container, 'Gruppe verlassen'));
    expect(dialog()?.querySelector('h2')?.textContent).toBe('Gruppe verlassen?');
    expect(dialog()?.querySelector('p')?.textContent).toBe(
      'Du siehst die Gruppe und ihre Nachrichten danach nicht mehr. Zurück kommst du nur, wenn die Leitung dich wieder hinzufügt.',
    );
    await click(button(dialog()!, 'Verlassen'));
    expect(find(mock, 'DELETE', '/api/v1/conversations/9/members/sub-me')).toBeDefined();
    expect(r.path()).toBe('/');
    expect(r.store.getState().conversations.map((c) => c.id)).toEqual([1]);
    expect(r.container.querySelector('a[href="/c/9"]')).toBeNull();
  });

  it.each([
    [
      'the last member',
      [{ subject: 'sub-me', role: 'lead' as const }],
      'Du bist das letzte Mitglied. Die Gruppe wird mit allen Nachrichten gelöscht.',
    ],
    [
      'the only lead',
      [
        { subject: 'sub-me', role: 'lead' as const },
        { subject: 'sub-max', role: 'member' as const },
      ],
      'Du siehst die Gruppe und ihre Nachrichten danach nicht mehr. Die Leitung geht an das am längsten anwesende Mitglied.',
    ],
  ])('leaving as %s says what happens', async (_, members, text) => {
    stub([{ ...led, members }]);
    const r = await renderApp({ path: '/c/8/info' });
    await click(button(r.container, 'Gruppe verlassen'));
    expect(dialog()?.querySelector('p')?.textContent).toBe(text);
  });

  it('in a role group the lead edits and hands over, but neither adds, removes nor leaves', async () => {
    const mock = stub([roleGroup], {
      'PATCH /api/v1/conversations/7': () => json(core({ ...roleGroup, name: 'Trainerteam' })),
    });
    const r = await renderApp({ path: '/c/7/info' });
    const info = r.container.querySelector<HTMLElement>('[data-group-info]')!;
    expect([...info.querySelectorAll('button, a')].map((b) => b.getAttribute('aria-label') ?? b.textContent)).toEqual([
      'Zurück zum Gespräch',
      'Bearbeiten',
      'Aktionen für Max',
    ]);
    expect((await memberMenu(r.container, 'Max')).map((b) => b.textContent)).toEqual(['Leitung übergeben']);
    await click(button(r.container, 'Bearbeiten'));
    await type(r.container.querySelector('[data-group-edit] input'), 'Trainerteam');
    await click(button(r.container, 'Speichern'));
    expect(body(find(mock, 'PATCH', '/api/v1/conversations/7')?.[1])).toEqual({ name: 'Trainerteam' });
    expect(r.container.querySelector('[data-group-name]')?.textContent).toBe('Trainerteam');
    // Nor its page for adding.
    const add = await renderApp({ path: '/c/7/info/neu' });
    expect(add.path()).toBe('/c/7/info');
  });

  it('403 forbidden on removing says so and loads the list anew', async () => {
    const mock = stub([led], { 'DELETE /api/v1/conversations/8/members/sub-max': () => json({ error: 'forbidden' }, 403) });
    const r = await renderApp({ path: '/c/8/info' });
    const before = calls(mock).filter((c) => c === 'GET /api/v1/conversations').length;
    await choose(r.container, 'Max', 'Entfernen');
    await click(button(dialog()!, 'Entfernen'));
    expect(alertText(r.container)).toBe('Du leitest diese Gruppe nicht mehr. Die Gruppeninfo ist jetzt aktuell.');
    expect(calls(mock).filter((c) => c === 'GET /api/v1/conversations')).toHaveLength(before + 1);
  });

  it('the lead hands the lead over after asking; then "Bearbeiten" and the menus are gone', async () => {
    const handed = {
      ...led,
      members: led.members.map((m) => ({ ...m, role: m.subject === 'sub-max' ? ('lead' as const) : ('member' as const) })),
    };
    const mock = stub([led], { 'PUT /api/v1/conversations/8/lead': () => json(core(handed)) });
    const r = await renderApp({ path: '/c/8/info' });
    await choose(r.container, 'Max', 'Leitung übergeben');
    expect(dialogOpen()).toBe(true);
    expect(dialog()?.querySelector('h2')?.textContent).toBe('Leitung an Max übergeben?');
    expect(dialog()?.querySelector('p')?.textContent).toBe(
      'Max leitet danach die Gruppe. Du kannst dann nichts mehr bearbeiten.',
    );
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    expect(find(mock, 'PUT', '/api/v1/conversations/8/lead')).toBeUndefined();
    expect(r.container.querySelector('[data-announce]')?.classList.contains('sr-only')).toBe(true);
    await click(button(dialog()!, 'Übergeben'));
    expect(body(find(mock, 'PUT', '/api/v1/conversations/8/lead')?.[1])).toEqual({ subject: 'sub-max' });
    expect(dialogOpen()).toBe(false);
    expect(announced(r.container)).toBe('Max leitet jetzt die Gruppe.');
    // Seen as well as heard, like adding a member.
    expect(r.container.querySelector('[data-announce]')?.classList.contains('sr-only')).toBe(false);
    expect(() => button(r.container, 'Bearbeiten')).toThrow();
    expect(menuButtons(r.container)).toEqual([]);
    expect(r.container.querySelector('a[data-add-members]')).toBeNull();
    expect(r.container.querySelector('[data-member="sub-max"] [data-lead]')).not.toBeNull();
    // The menu went away: the focus goes to the members.
    expect(document.activeElement?.id).toBe('group-members-title');
  });

  it.each([
    ['forbidden', 403, 'Du leitest diese Gruppe nicht mehr. Die Gruppeninfo ist jetzt aktuell.'],
    ['not_member', 400, 'Diese Person ist nicht mehr in der Gruppe. Die Gruppeninfo ist jetzt aktuell.'],
  ])('%s on handing over says so and loads the list anew', async (code, status, text) => {
    const mock = stub([led], { 'PUT /api/v1/conversations/8/lead': () => json({ error: code }, status) });
    const r = await renderApp({ path: '/c/8/info' });
    const before = calls(mock).filter((c) => c === 'GET /api/v1/conversations').length;
    await choose(r.container, 'Max', 'Leitung übergeben');
    await click(button(dialog()!, 'Übergeben'));
    expect(alertText(r.container)).toBe(text);
    expect(calls(mock).filter((c) => c === 'GET /api/v1/conversations')).toHaveLength(before + 1);
  });

  it('404 shows "not found" as before', async () => {
    stub([led], { 'PATCH /api/v1/conversations/8': () => json({ error: 'not_found' }, 404) });
    const r = await renderApp({ path: '/c/8/info' });
    await click(button(r.container, 'Bearbeiten'));
    await type(r.container.querySelector('[data-group-edit] input'), 'Neu');
    await click(button(r.container, 'Speichern'));
    expect(r.text()).toContain('Dieses Gespräch gibt es nicht oder nicht mehr.');
  });
});

describe('/c/:id/info/neu', () => {
  it('lists neither members nor oneself; a click adds and says so', async () => {
    const withAnna = { ...led, members: [...led.members, { subject: 'sub-anna', role: 'member' as const }] };
    const mock = stub([led], { 'POST /api/v1/conversations/8/members': () => json(core(withAnna)) });
    const r = await renderApp({ path: '/c/8/info' });
    await click(r.container.querySelector('a[data-add-members]'));
    expect(r.path()).toBe('/c/8/info/neu');
    expect(document.activeElement?.id).toBe('add-members-title');
    expect(r.container.querySelector('[data-history-hint]')?.textContent).toBe('Neue Mitglieder sehen den ganzen Verlauf.');
    const people = () => [...r.container.querySelectorAll('[data-people] button')].map((b) => b.getAttribute('aria-label'));
    expect(people()).toEqual(['Anna hinzufügen']);
    // Empty, the live region takes no room.
    expect(r.container.querySelector('[data-announce]')?.classList.contains('sr-only')).toBe(true);
    await click(button(r.container, 'Anna hinzufügen'));
    expect(body(find(mock, 'POST', '/api/v1/conversations/8/members')?.[1])).toEqual({ subject: 'sub-anna' });
    const status = r.container.querySelector('[role="status"][data-announce]');
    expect(status?.textContent).toBe('Anna ist jetzt in der Gruppe.');
    expect(status?.classList.contains('sr-only')).toBe(false);
    expect(r.container.querySelector('[data-people]')).toBeNull();
    expect(r.text()).toContain('Alle aus dem Mitgliederverzeichnis sind schon in der Gruppe.');
    await click(button(r.container, 'Zurück zur Gruppeninfo'));
    expect(r.path()).toBe('/c/8/info');
    expect(memberNames(r.container)).toEqual(['Du', 'Anna', 'Max', 'Zoë']);
  });

  it('403 forbidden says so and loads the list anew', async () => {
    let lead = true;
    const mock = stub([led], {
      'GET /api/v1/conversations': () =>
        json({
          conversations: [
            lead
              ? led
              : {
                  ...led,
                  members: led.members.map((m) => ({ ...m, role: m.subject === 'sub-max' ? 'lead' : 'member' })),
                },
          ],
        }),
      'POST /api/v1/conversations/8/members': () => {
        lead = false;
        return json({ error: 'forbidden' }, 403);
      },
    });
    const r = await renderApp({ path: '/c/8/info/neu' });
    await click(button(r.container, 'Anna hinzufügen'));
    expect(alertText(r.container)).toBe('Du leitest diese Gruppe nicht mehr. Die Gruppeninfo ist jetzt aktuell.');
    expect(calls(mock).filter((c) => c === 'GET /api/v1/conversations')).toHaveLength(2);
    expect(r.text()).toContain('Nur die Leitung der Gruppe kann Mitglieder hinzufügen.');
    expect(r.container.querySelector('[data-people]')).toBeNull();
  });
});

describe('conversation list', () => {
  it('marks groups and role groups by a symbol with a name, direct conversations not', async () => {
    stub([led, roleGroup]);
    const r = await renderApp({ path: '/' });
    const kind = (id: number) => {
      const icon = r.container.querySelector(`a[href="/c/${id}"] [role="img"]:not([data-muted])`);
      return icon ? [icon.getAttribute('data-kind'), icon.getAttribute('aria-label')] : null;
    };
    expect(kind(8)).toEqual(['group', 'Gruppe']);
    expect(kind(7)).toEqual(['role-group', 'Gruppe für eine Funktion']);
    expect(kind(1)).toBeNull();
  });
});

describe('/neu/rolle', () => {
  const KASSE: Role = { id: 'kasse', name: 'Kasse', conversation: null };
  const radio = (c: HTMLElement, id: string) => c.querySelector<HTMLInputElement>(`input[type="radio"][value="${id}"]`);
  const nameField = (c: HTMLElement) => c.querySelector<HTMLInputElement>('form input:not([type="radio"])');

  it('a name changed by the person stays when the role changes; an unchanged one follows the role', async () => {
    stub([], { 'GET /api/v1/roles': () => json({ roles: [TRAINER, KASSE] }) });
    const r = await renderApp({ path: '/neu/rolle' });
    await click(radio(r.container, 'trainer'));
    expect(nameField(r.container)?.value).toBe('Trainer');
    await click(radio(r.container, 'kasse'));
    expect(nameField(r.container)?.value).toBe('Kasse');
    await type(nameField(r.container), 'Kassenteam');
    await click(radio(r.container, 'trainer'));
    expect(nameField(r.container)?.value).toBe('Kassenteam');
  });
});
