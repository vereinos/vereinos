import { act } from 'react';
import { describe, expect, it } from 'vitest';
import type { Role } from './lib/api';
import {
  body,
  button,
  calls,
  click,
  conversation,
  FakeEventSource,
  flush,
  json,
  renderApp,
  stubApi,
  type,
  webStorage,
} from './test/helpers';
import { screen } from './test/setup';

const TRAINER: Role = { id: 'trainer', name: 'Trainer', conversation: null };
const KASSE: Role = { id: 'kasse', name: 'Kasse', conversation: 7 };

const roleGroup = conversation({
  id: 7,
  kind: 'group',
  name: 'Alle Trainer',
  description: 'Training und Hallenzeiten',
  role: 'trainer',
  members: [
    { subject: 'sub-max', role: 'lead' },
    { subject: 'sub-me', role: 'member' },
    { subject: 'sub-gone', role: 'member' },
  ],
});
const plainGroup = conversation({
  id: 8,
  kind: 'group',
  name: 'Vorstand',
  members: [
    { subject: 'sub-me', role: 'lead' },
    { subject: 'sub-zoe', role: 'member' },
  ],
});

/** The API with the given roles (or answer) and a direct, a role and a plain group. */
function stub(roles: Role[] | (() => Response), routes: Parameters<typeof stubApi>[0] = {}) {
  return stubApi({
    'GET /api/v1/conversations': () => json({ conversations: [conversation({ id: 1 }), roleGroup, plainGroup] }),
    'GET /api/v1/roles': typeof roles === 'function' ? roles : () => json({ roles }),
    'GET /api/v1/conversations/7/messages': () => json({ messages: [] }),
    'GET /api/v1/conversations/8/messages': () => json({ messages: [] }),
    ...routes,
  });
}

const entry = (c: HTMLElement) => c.querySelector<HTMLAnchorElement>('a[data-role-group]');
const radios = (c: HTMLElement) => [...c.querySelectorAll<HTMLInputElement>('input[type="radio"]')];
const createButton = (c: HTMLElement) => button(c, 'Gruppe anlegen');
const nameField = (c: HTMLElement) => c.querySelector<HTMLInputElement>('form input:not([type="radio"])');
const alert = (c: HTMLElement) => c.querySelector('[role="alert"]')?.textContent;

async function choose(input: HTMLInputElement | undefined) {
  if (!input) throw new Error('no radio');
  await click(input);
}

describe('"Neues Gespräch"', () => {
  it('offers "Gruppe für eine Funktion" to a person with a role', async () => {
    stub([TRAINER]);
    const r = await renderApp({ path: '/neu' });
    expect(entry(r.container)?.textContent).toBe('Gruppe für eine Funktion');
    await click(entry(r.container));
    expect(r.path()).toBe('/neu/rolle');
  });

  it('leaves it out without a role', async () => {
    stub([]);
    const r = await renderApp({ path: '/neu' });
    expect(entry(r.container)).toBeNull();
    expect(r.container.querySelector('[data-people]')).not.toBeNull();
  });

  it('leaves it out without an error when the role directory is unavailable (503)', async () => {
    stub(() => json({ error: 'roles_unavailable' }, 503));
    const r = await renderApp({ path: '/neu' });
    expect(entry(r.container)).toBeNull();
    expect(r.container.querySelector('[role="alert"]')).toBeNull();
    expect(r.container.querySelector('[data-people]')).not.toBeNull();
  });
});

describe('/neu/rolle', () => {
  it('lists the own roles by name; a role with a group offers to open it', async () => {
    stub([TRAINER, KASSE, { id: 'jugend', name: 'Ätherjugend', conversation: null }]);
    const r = await renderApp({ path: '/neu/rolle' });
    expect(document.activeElement?.id).toBe('role-group-title');
    const rows = [...r.container.querySelectorAll('fieldset label, fieldset [data-role-bound]')].map((e) => e.textContent);
    expect(rows).toEqual(['Ätherjugend', 'KasseGruppe öffnen', 'Trainer']);
    expect(radios(r.container).map((i) => i.value)).toEqual(['jugend', 'trainer']);
    // Nothing chosen yet: no fields, "Gruppe anlegen" locked.
    expect(nameField(r.container)).toBeNull();
    expect(createButton(r.container).disabled).toBe(true);
    const open = r.container.querySelector<HTMLAnchorElement>('[data-role-bound="kasse"] a');
    expect(open?.getAttribute('aria-label')).toBe('Gruppe öffnen: Kasse');
    await click(open);
    expect(r.path()).toBe('/c/7');
  });

  it('creates the group with role, name and description, without members, and opens it', async () => {
    const created = { ...roleGroup, id: 9, name: 'Trainerteam' };
    let list = [conversation({ id: 1 }), roleGroup];
    const mock = stub([TRAINER], {
      'GET /api/v1/conversations': () => json({ conversations: list }),
      'POST /api/v1/conversations/groups': () => {
        list = [...list, created];
        return json(created, 201);
      },
      'GET /api/v1/conversations/9/messages': () => json({ messages: [] }),
    });
    const r = await renderApp({ path: '/neu/rolle' });
    await choose(radios(r.container)[0]);
    expect(nameField(r.container)?.value).toBe('Trainer');
    expect(r.container.querySelector('[data-role-hint]')?.textContent).toBe(
      'Alle mit der Funktion „Trainer“ sind Mitglied, auch künftige. Wer die Funktion verliert, verlässt die Gruppe. Neue Mitglieder sehen den ganzen Verlauf.',
    );
    await type(nameField(r.container), '  Trainerteam ');
    await type(r.container.querySelector('textarea'), 'Hallenzeiten');
    await click(createButton(r.container));
    const post = mock.mock.calls.find(([u, init]) => String(u) === '/api/v1/conversations/groups' && init?.method === 'POST');
    expect(body(post?.[1])).toEqual({ role: 'trainer', name: 'Trainerteam', description: 'Hallenzeiten' });
    expect(r.path()).toBe('/c/9');
    expect(r.container.querySelector('#conversation-title')?.textContent).toBe('Trainerteam');
    expect(r.store.getState().roles).toEqual({ status: 'ok', list: [{ ...TRAINER, conversation: 9 }] });
    // Role names stay in memory.
    expect(webStorage().join()).not.toContain('Trainer');
  });

  it('sends no description when it is empty', async () => {
    const mock = stub([TRAINER], {
      'POST /api/v1/conversations/groups': () => json({ ...roleGroup, id: 9 }, 201),
      'GET /api/v1/conversations/9/messages': () => json({ messages: [] }),
    });
    const r = await renderApp({ path: '/neu/rolle' });
    await choose(radios(r.container)[0]);
    await click(createButton(r.container));
    const post = mock.mock.calls.find(([url, init]) => init?.method === 'POST' && String(url).endsWith('/groups'));
    expect(body(post?.[1])).toEqual({ role: 'trainer', name: 'Trainer' });
  });

  it('"Gruppe anlegen" is locked while the request runs; a second click sends nothing', async () => {
    let answer: (r: Response) => void = () => {};
    const mock = stub([TRAINER], {
      'POST /api/v1/conversations/groups': () => new Promise<Response>((resolve) => (answer = resolve)),
      'GET /api/v1/conversations/9/messages': () => json({ messages: [] }),
    });
    const r = await renderApp({ path: '/neu/rolle' });
    await choose(radios(r.container)[0]);
    const create = createButton(r.container);
    await click(create);
    expect(create.disabled).toBe(true);
    expect(create.textContent).toBe('Wird angelegt …');
    await act(async () => {
      create.closest('form')!.requestSubmit();
    });
    await click(create);
    expect(calls(mock).filter((c) => c === 'POST /api/v1/conversations/groups')).toHaveLength(1);
    await act(async () => answer(json({ ...roleGroup, id: 9 }, 201)));
    await flush();
    expect(r.path()).toBe('/c/9');
  });

  it('an empty name locks "Gruppe anlegen"', async () => {
    stub([TRAINER]);
    const r = await renderApp({ path: '/neu/rolle' });
    await choose(radios(r.container)[0]);
    expect(createButton(r.container).disabled).toBe(false);
    await type(nameField(r.container), '   ');
    expect(createButton(r.container).disabled).toBe(true);
    expect(nameField(r.container)?.getAttribute('aria-invalid')).toBe('true');
    await type(nameField(r.container), 'x'.repeat(81));
    expect(createButton(r.container).disabled).toBe(true);
    await type(nameField(r.container), 'x'.repeat(80));
    expect(createButton(r.container).disabled).toBe(false);
  });

  it('role_taken with the group goes there', async () => {
    stub([TRAINER], { 'POST /api/v1/conversations/groups': () => json({ error: 'role_taken', conversation: 7 }, 409) });
    const r = await renderApp({ path: '/neu/rolle' });
    await choose(radios(r.container)[0]);
    await click(createButton(r.container));
    expect(r.path()).toBe('/c/7');
  });

  it('role_taken without the group says so', async () => {
    stub([TRAINER], { 'POST /api/v1/conversations/groups': () => json({ error: 'role_taken' }, 409) });
    const r = await renderApp({ path: '/neu/rolle' });
    await choose(radios(r.container)[0]);
    await click(createButton(r.container));
    expect(r.path()).toBe('/neu/rolle');
    expect(alert(r.container)).toBe('Für diese Funktion gibt es schon eine Gruppe.');
  });

  it.each([
    ['not_in_role', 403, 'Du hast diese Funktion nicht mehr. Die Liste deiner Funktionen ist jetzt aktuell.'],
    ['invalid_role', 400, 'Diese Funktion gibt es nicht mehr. Die Liste deiner Funktionen ist jetzt aktuell.'],
  ])('%s shows the text and loads the roles anew', async (code, status, text) => {
    const kasse = { ...KASSE, conversation: null };
    let loads = 0;
    const mock = stub(() => json({ roles: loads++ === 0 ? [TRAINER, kasse] : [kasse] }), {
      'POST /api/v1/conversations/groups': () => json({ error: code }, status),
    });
    const r = await renderApp({ path: '/neu/rolle' });
    await choose(radios(r.container).find((i) => i.value === 'trainer'));
    await click(createButton(r.container));
    expect(alert(r.container)).toBe(text);
    expect(calls(mock).filter((c) => c === 'GET /api/v1/roles')).toHaveLength(2);
    expect(radios(r.container).map((i) => i.value)).toEqual(['kasse']);
    // The role is gone: nothing chosen, nothing to create.
    expect(nameField(r.container)).toBeNull();
    expect(createButton(r.container).disabled).toBe(true);
  });

  it.each([
    [() => json({ error: 'roles_unavailable' }, 503), 'Die Funktionen sind gerade nicht verfügbar. Versuche es später noch einmal.'],
    [() => json({ error: 'rate_limited' }, 429), 'Zu viele Versuche auf einmal. Warte einen Moment und versuche es noch einmal.'],
    [
      () => {
        throw new TypeError('offline');
      },
      'Keine Verbindung. Versuche es noch einmal, sobald du wieder Netz hast.',
    ],
    [() => json({ error: 'internal' }, 500), 'Das hat nicht geklappt. Versuche es noch einmal.'],
  ])('other errors show their text (%#)', async (answer, text) => {
    stub([TRAINER], { 'POST /api/v1/conversations/groups': answer });
    const r = await renderApp({ path: '/neu/rolle' });
    await choose(radios(r.container)[0]);
    await click(createButton(r.container));
    expect(alert(r.container)).toBe(text);
    expect(r.path()).toBe('/neu/rolle');
  });

  it('without the role directory it says so, without an error', async () => {
    stub(() => json({ error: 'roles_unavailable' }, 503));
    const r = await renderApp({ path: '/neu/rolle' });
    expect(r.text()).toContain('Die Funktionen sind gerade nicht verfügbar.');
    expect(r.container.querySelector('[role="alert"]')).toBeNull();
    expect(radios(r.container)).toHaveLength(0);
  });

  it('"Abbrechen" goes back to "Neues Gespräch"', async () => {
    stub([TRAINER]);
    const r = await renderApp({ path: '/neu/rolle' });
    await click(button(r.container, 'Abbrechen'));
    expect(r.path()).toBe('/neu');
  });
});

describe('group info', () => {
  const menuEntries = async (r: Awaited<ReturnType<typeof renderApp>>) => {
    await click(button(r.container, 'Optionen zum Gespräch'));
    return [...r.container.querySelectorAll('[role="menuitem"]')].map((e) => e.textContent);
  };

  it('of a role group: members with lead, "Du", former member and the role note; nothing to change', async () => {
    stub([TRAINER]);
    const r = await renderApp({ path: '/c/7' });
    expect(r.container.querySelector('[data-role-line]')?.textContent).toBe('Funktion: Trainer');
    expect(await menuEntries(r)).toEqual(['Gruppeninfo', 'Stummschalten']);
    await click(button(r.container, 'Gruppeninfo'));
    expect(r.path()).toBe('/c/7/info');
    const info = r.container.querySelector<HTMLElement>('[data-group-info]')!;
    expect(document.activeElement?.id).toBe('group-info-title');
    expect(info.querySelector('[data-group-name]')?.textContent).toBe('Alle Trainer');
    expect(info.querySelector('[data-group-description]')?.textContent).toBe('Training und Hallenzeiten');
    expect(info.querySelector('h3')?.textContent).toBe('3 Mitglieder');
    const members = [...info.querySelectorAll('[data-member]')].map((e) => e.textContent);
    expect(members).toEqual(['Du', 'Ehemaliges Mitglied', 'MaxLeitung']);
    expect(info.querySelector('[data-role-note]')?.textContent).toBe(
      'Mitglieder aus der Funktion „Trainer“ – sie kommen und gehen mit der Funktion. Hinzufügen, Entfernen und Verlassen gibt es hier nicht.',
    );
    // Only the way back, no adding, removing or leaving.
    expect([...info.querySelectorAll('button')].map((b) => b.getAttribute('aria-label') ?? b.textContent)).toEqual([
      'Zurück zum Gespräch',
    ]);
    // On the desktop in place of the history, next to the list.
    expect(r.container.querySelector('[data-pane="list"]')).not.toBeNull();
    expect(r.container.querySelector('[role="log"]')).toBeNull();
    await click(button(r.container, 'Zurück zum Gespräch'));
    expect(r.path()).toBe('/c/7');
  });

  it('without the name of the role says so without it', async () => {
    stub([]);
    const r = await renderApp({ path: '/c/7/info' });
    expect(r.container.querySelector('[data-role-note]')?.textContent).toBe(
      'Mitglieder aus einer Funktion – sie kommen und gehen mit der Funktion. Hinzufügen, Entfernen und Verlassen gibt es hier nicht.',
    );
    await click(button(r.container, 'Zurück zum Gespräch'));
    expect(r.container.querySelector('[data-role-line]')?.textContent).toBe('Gruppe für eine Funktion');
  });

  it('of a plain group has no role note; a direct conversation has no "Gruppeninfo"', async () => {
    stub([TRAINER]);
    const r = await renderApp({ path: '/c/8' });
    expect(r.container.querySelector('[data-role-line]')).toBeNull();
    expect(await menuEntries(r)).toEqual(['Gruppeninfo', 'Stummschalten']);
    await click(button(r.container, 'Gruppeninfo'));
    expect(r.container.querySelector('[data-group-info]')).not.toBeNull();
    expect(r.container.querySelector('[data-role-note]')).toBeNull();
    // The lead has a menu for the others (groups.test.tsx).
    expect([...r.container.querySelectorAll('[data-member]')].map((e) => e.textContent)).toEqual(['DuLeitung', 'Zoë']);
    expect(r.container.querySelector('[data-member="sub-zoe"] button')?.getAttribute('aria-label')).toBe('Aktionen für Zoë');

    const direct = await renderApp({ path: '/c/1' });
    expect(await menuEntries(direct)).toEqual(['Stummschalten']);
  });

  it('a direct conversation at /info shows the history', async () => {
    stub([]);
    const r = await renderApp({ path: '/c/1/info' });
    expect(r.path()).toBe('/c/1');
  });

  it('on the phone it is a view of its own', async () => {
    screen.width = 375;
    stub([TRAINER]);
    const r = await renderApp({ path: '/c/7/info' });
    expect(r.container.querySelector('[data-pane="list"]')).toBeNull();
    expect(r.container.querySelector('[data-group-info]')).not.toBeNull();
  });

  it('takes the role from events: a role deleted by the club makes it a plain group', async () => {
    stub([TRAINER]);
    const r = await renderApp({ path: '/c/7' });
    expect(r.container.querySelector('[data-role-line]')).not.toBeNull();
    const { last_message: _l, last_read_message_id: _r, unread: _u, muted: _m, ...core } = roleGroup;
    await FakeEventSource.latest().emit('conversation.updated', { ...core, role: null });
    expect(r.container.querySelector('[data-role-line]')).toBeNull();
  });
});
