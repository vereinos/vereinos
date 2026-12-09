import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, SIGNED_IN } from '@/test/render';
import { renderMembersApp, requests, stubMembersApi, type } from '@/test/members';
import { ADMIN, apiRole, GROUPS, KASSE, LESER, rolesApi, ROLLEN } from '@/test/roles';
import { stubWebAuthn } from '@/test/webauthn';

const ME = 'acc-1';
const G1 = { id: 'g1', key: 'uebungsleiter', name: 'Übungsleiter', kind: 'rule', rule: [], count: 4 };
const G2 = { id: 'g2', key: 'vorstand', name: 'Vorstand', kind: 'manual', rule: null, count: 2 };
/** Holds a sensitive right: binding it to a rule group needs the reach confirmed. */
const KONTEN = apiRole('kontenwart', 'Kontenwart', ['core.accounts.read', 'core.members.read']);

type Options = Parameters<typeof rolesApi>[0] & { path?: string; status?: unknown; reauth?: boolean };

async function open(options: Options = {}) {
  const api = rolesApi({ roles: [ADMIN, KASSE, ROLLEN, LESER, KONTEN], held: { admin: [ME] }, ...options });
  let fresh = !options.reauth;
  const { mock } = stubMembersApi({
    status: options.status,
    override: (method, url, init) => {
      if (method === 'POST' && url === '/api/v1/auth/reauth/begin') return jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } });
      if (method === 'POST' && url === '/api/v1/auth/reauth/finish') {
        fresh = true;
        return jsonResponse({});
      }
      if (url === '/api/v1/groups' && method === 'GET') return jsonResponse({ groups: [G1, G2] });
      if (!fresh && method !== 'GET' && url.includes('/groups/')) return jsonResponse({ error: 'reauth_required' }, 403);
      return api.handle(method, url, init);
    },
  });
  const app = await renderMembersApp({ path: options.path ?? '/verwaltung/rollen/kassenwart' });
  await flush();
  return { mock, api, app };
}

const main = () => document.querySelector('main')!;
const section = () => main().querySelector<HTMLElement>('[data-role-groups]');
const header = () => section()!.querySelector('button')!;
const binding = (id: string) => section()!.querySelector<HTMLElement>(`[data-role-group="${id}"]`);

function button(root: ParentNode, text: string): HTMLButtonElement {
  const b = [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text || e.getAttribute('aria-label') === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
}

function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].filter((e) => e.open).pop();
  if (!d) throw new Error('no open dialog');
  return d;
}

/** "METHOD path body" of the writes to roles. */
const writes = (mock: ReturnType<typeof stubMembersApi>['mock']) =>
  mock.mock.calls
    .filter(([u, init]) => String(u).startsWith('/api/v1/roles') && init?.method && init.method !== 'GET')
    .map(([u, init]) => `${init!.method} ${String(u)}${init!.body === undefined ? '' : ` ${String(init!.body)}`}`);

async function toRights() {
  await click(button(main(), 'Weiter'));
  await flush();
}

async function unfold() {
  if (header().getAttribute('aria-expanded') === 'false') await click(header());
}

async function chooseGroup(id: string) {
  const select = openDialog().querySelector('select')!;
  select.value = id;
  select.dispatchEvent(new Event('change', { bubbles: true }));
  await flush();
}

async function bindVia(id: string) {
  await click(button(section()!, 'Gruppe hinzufügen'));
  await chooseGroup(id);
  await click(button(openDialog(), 'Verbinden'));
  await flush();
}

const reachDialog = () => document.querySelector<HTMLElement>('dialog[open] [data-reach-confirm]');

describe('role editor: groups', () => {
  it('lists the bound groups with kind and reach, binds and unbinds with the confirmation, then loads again', async () => {
    stubWebAuthn();
    const status = { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } };
    const { mock } = await open({ bindings: { kassenwart: [{ group_id: 'g1', kind: 'rule', reach: 7 }] }, status, reauth: true });
    await toRights();
    // Folded like the groups of rights, with the count in the header.
    expect(header().getAttribute('aria-expanded')).toBe('false');
    expect(header().textContent).toContain('Gruppen');
    expect(header().textContent).toContain('Mit 1 Gruppe verbunden');
    await unfold();
    expect(binding('g1')!.textContent).toContain('Übungsleiter');
    expect(binding('g1')!.textContent).toContain('nach Regel');
    expect(binding('g1')!.querySelector('[data-reach]')?.textContent).toBe('wirkt für 7 Personen');
    expect(binding('g1')!.querySelector('a')?.getAttribute('href')).toBe('/verwaltung/gruppen/g1');

    // Bind: only the groups not bound yet; PUT without a body, after the confirmation.
    await click(button(section()!, 'Gruppe hinzufügen'));
    expect([...openDialog().querySelectorAll('option')].map((o) => o.textContent)).toEqual(['Gruppe wählen', 'Vorstand (von Hand)']);
    await chooseGroup('g2');
    await click(button(openDialog(), 'Verbinden'));
    await flush();
    const reauth = [...document.querySelectorAll('dialog')].find((d) => d.open && d.querySelector('h2')?.textContent === 'Bitte bestätigen');
    expect(reauth).toBeDefined();
    await click(button(reauth!, 'Mit Passkey bestätigen'));
    await flush();
    expect(writes(mock)).toEqual(['PUT /api/v1/roles/kassenwart/groups/g2', 'PUT /api/v1/roles/kassenwart/groups/g2']);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(binding('g2')!.textContent).toContain('Vorstand');
    expect(header().textContent).toContain('Mit 2 Gruppen verbunden');
    expect(section()!.textContent).toContain('Die Funktion ist mit „Vorstand“ verbunden.');
    expect(requests(mock).filter((r) => r === 'GET /api/v1/roles/kassenwart/groups')).toHaveLength(2);

    // Unbind: asked once more, then DELETE.
    await click(button(binding('g1')!, 'Trennen'));
    expect(openDialog().textContent).toContain('„Übungsleiter“');
    await click(button(openDialog(), 'Trennen'));
    await flush();
    expect(writes(mock).slice(2)).toEqual(['DELETE /api/v1/roles/kassenwart/groups/g1']);
    expect(binding('g1')).toBeNull();
    expect(section()!.textContent).toContain('Die Funktion ist von „Übungsleiter“ getrennt.');
    expect(requests(mock).filter((r) => r === 'GET /api/v1/roles/kassenwart/groups')).toHaveLength(3);
  });

  it('is part of "Expand all" and says when nothing is bound', async () => {
    const module = (id: string) => ({ module: id, name: { de: id, en: id }, rights: [{ id: `${id}.lesen`, requires: [] }] });
    await open({ groups: [...GROUPS, module('garten'), module('kasse')] });
    await toRights();
    await click(main().querySelector('[data-fold-all]'));
    expect(header().getAttribute('aria-expanded')).toBe('true');
    expect(section()!.textContent).toContain('Diese Funktion ist mit keiner Gruppe verbunden.');
    expect(header().textContent).toContain('Mit keiner Gruppe verbunden');
    await click(main().querySelector('[data-fold-all]'));
    expect(header().getAttribute('aria-expanded')).toBe('false');
  });

  it('is not there for a new role', async () => {
    const { mock } = await open({ path: '/verwaltung/rollen/neu' });
    await type(main().querySelector('input[name="name"]'), 'Neu');
    await toRights();
    expect(main().querySelector('[data-role-editor="rights"]')).not.toBeNull();
    expect(section()).toBeNull();
    expect(requests(mock).filter((r) => r.includes('/groups'))).toEqual([]);
  });

  it('is not there for admin', async () => {
    const { mock } = await open({ path: '/verwaltung/rollen/admin' });
    expect(main().textContent).toContain('Die Administration ist eingebaut');
    expect(section()).toBeNull();
    expect(requests(mock).filter((r) => r.includes('/groups'))).toEqual([]);
  });
});

describe('role editor: confirmation of the reach', () => {
  it('asks with the reach of the core, sends it back and shows a new one', async () => {
    // The first answer asks for 7; meanwhile one more joined, so the second asks for 8.
    let puts = 0;
    const { mock } = await open({
      path: '/verwaltung/rollen/kontenwart',
      bind: (method) => {
        if (method !== 'PUT') return undefined;
        puts++;
        if (puts === 1) return jsonResponse({ error: 'confirmation_required', reach: 7, rights: ['core.accounts.read'] }, 409);
        if (puts === 2) return jsonResponse({ error: 'confirmation_required', reach: 8, rights: ['core.accounts.manage', 'core.accounts.read'] }, 409);
        return undefined;
      },
    });
    await toRights();
    await unfold();
    await bindVia('g1');
    const dialog = reachDialog()!;
    expect(dialog).not.toBeNull();
    // In the colour of a warning, Cancel focused.
    const warning = dialog.querySelector('[data-reach-warning]')!;
    expect(warning.className).toContain('bg-error-container');
    expect(warning.textContent).toContain('Diese Funktion wirkt dann für 7 Personen.');
    // The rights the core named, not a list of the client.
    expect(dialog.querySelector('[data-reach-rights]')?.textContent).toBe('Sensible Rechte der Funktion: Zugänge sehen');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    expect(writes(mock)).toEqual(['PUT /api/v1/roles/kontenwart/groups/g1']);

    // Meanwhile the reach grew: the dialog shows the new number.
    await click(button(dialog, 'Für 7 Personen freigeben'));
    await flush();
    expect(writes(mock)[1]).toBe('PUT /api/v1/roles/kontenwart/groups/g1 {"confirm_reach":7}');
    expect(reachDialog()?.querySelector('[data-reach-count]')?.textContent).toBe('Diese Funktion wirkt dann für 8 Personen.');
    expect(reachDialog()?.querySelector('[data-reach-rights]')?.textContent).toBe('Sensible Rechte der Funktion: Zugänge sperren und löschen, Zugänge sehen');
    await click(button(reachDialog()!, 'Für 8 Personen freigeben'));
    await flush();
    expect(writes(mock)).toEqual([
      'PUT /api/v1/roles/kontenwart/groups/g1',
      'PUT /api/v1/roles/kontenwart/groups/g1 {"confirm_reach":7}',
      'PUT /api/v1/roles/kontenwart/groups/g1 {"confirm_reach":8}',
    ]);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(binding('g1')).not.toBeNull();
  });

  it('sends nothing more on Cancel', async () => {
    const { mock } = await open({
      path: '/verwaltung/rollen/kontenwart',
      bind: (method, _r, _g, body) => (method === 'PUT' && body.confirm_reach === undefined ? jsonResponse({ error: 'confirmation_required', reach: 7 }, 409) : undefined),
    });
    await toRights();
    await unfold();
    await bindVia('g1');
    // An answer without rights names none.
    expect(reachDialog()?.querySelector('[data-reach-rights]')).toBeNull();
    await click(button(reachDialog()!, 'Abbrechen'));
    await flush();
    expect(reachDialog()).toBeNull();
    expect(writes(mock)).toEqual(['PUT /api/v1/roles/kontenwart/groups/g1']);
    // The dialog of the choice stays, without an error.
    expect(openDialog().querySelector('[aria-live="assertive"]')?.textContent).toBe('');
    expect(binding('g1')).toBeNull();
  });

  it('confirms the reach when saving rights', async () => {
    const { mock, app } = await open({
      path: '/verwaltung/rollen/kassenwart',
      bindings: { kassenwart: [{ group_id: 'g1', kind: 'rule', reach: 3 }] },
      change: (method, path, body) =>
        method === 'PUT' && path.endsWith('/rights') && body.confirm_reach !== 3 ? jsonResponse({ error: 'confirmation_required', reach: 3, rights: ['core.roles.write'] }, 409) : undefined,
    });
    await toRights();
    const core = main().querySelector('[data-right-group="core"] button')!;
    await click(core);
    await click(main().querySelector('input[value="core.roles.write"]'));
    await click(button(main(), 'Weiter'));
    await flush();
    await click(button(main(), 'Speichern'));
    await flush();
    expect(reachDialog()?.textContent).toContain('Diese Funktion wirkt dann für 3 Personen.');
    expect(reachDialog()?.querySelector('[data-reach-rights]')?.textContent).toBe('Sensible Rechte der Funktion: Funktionen verwalten');
    await click(button(reachDialog()!, 'Für 3 Personen freigeben'));
    await flush();
    const puts = writes(mock);
    expect(puts).toHaveLength(2);
    expect(JSON.parse(puts[1]!.slice(puts[1]!.indexOf(' {') + 1))).toEqual({
      rights: ['core.members.read', 'core.members.write', 'core.roles.read', 'core.roles.write'],
      confirm_reach: 3,
    });
    expect(app.current().pathname).toBe('/verwaltung/rollen');
  });

  it('saves nothing when the reach is not confirmed', async () => {
    const { mock, app } = await open({
      path: '/verwaltung/rollen/kassenwart',
      change: (method, path, body) =>
        method === 'PUT' && path.endsWith('/rights') && body.confirm_reach === undefined ? jsonResponse({ error: 'confirmation_required', reach: 3 }, 409) : undefined,
    });
    await toRights();
    await click(main().querySelector('[data-right-group="core"] button'));
    await click(main().querySelector('input[value="core.roles.write"]'));
    await click(button(main(), 'Weiter'));
    await flush();
    await click(button(main(), 'Speichern'));
    await flush();
    await click(button(reachDialog()!, 'Abbrechen'));
    await flush();
    expect(writes(mock)).toHaveLength(1);
    expect(app.current().pathname).toBe('/verwaltung/rollen/kassenwart');
    expect(main().querySelector('form [aria-live="assertive"]')?.textContent).toBe('');
  });
});

describe('role editor: errors of binding', () => {
  it.each([
    ['admin_not_allowed', 400, 'Die Administration lässt sich nicht mit einer Gruppe verbinden.'],
    ['forbidden', 403, 'Verbinden und trennen kann nur, wer alle Rechte der Funktion selbst hat.'],
    ['not_found', 404, 'Diese Gruppe oder Funktion gibt es nicht mehr.'],
  ])('names %s in words', async (code, status, text) => {
    await open({ bind: () => jsonResponse({ error: code }, status) });
    await toRights();
    await unfold();
    await bindVia('g2');
    const error = openDialog().querySelector('[aria-live="assertive"]')?.textContent ?? '';
    expect(error).toContain(text);
    expect(error).not.toContain('Das hat nicht geklappt');
    expect(document.body.textContent).not.toContain(code);
  });

  it('only names the number without the right to see groups, and offers no binding', async () => {
    const { mock } = await open({
      path: '/verwaltung/rollen/leser',
      held: { rollenwart: [ME] },
      bindings: { leser: [{ group_id: 'g1', kind: 'rule', reach: 2 }, { group_id: 'g2', kind: 'manual', reach: 1 }] },
    });
    await toRights();
    await unfold();
    expect(header().textContent).toContain('Mit 2 Gruppen verbunden');
    expect(section()!.querySelector('[data-role-groups-hidden]')?.textContent).toContain('Die Funktion ist mit 2 Gruppen verbunden.');
    expect(section()!.textContent).not.toContain('Übungsleiter');
    expect(() => button(section()!, 'Gruppe hinzufügen')).toThrow();
    expect(requests(mock)).not.toContain('GET /api/v1/groups');
  });
});
