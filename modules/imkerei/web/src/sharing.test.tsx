import { describe, expect, it, vi } from 'vitest';
import de from './locales/de.json';
import { MAX_SHOWN } from './components/apiary-sharing';
import { forgetApiary, offlineApiaries, saveApiaries, saveBatch, saveFeedTypes, saveHives, saveInspections, savePlans, saveRound } from './lib/offline';
import { listCommands, snapshotKeys } from './lib/queue';
import { apiary, FakeServer, feedType, hive, inspection, ME } from './test/fake-server';
import { bindTab, button, click, controls, field, flush, queryButton, renderApp, type } from './test/helpers';
import { setOnline } from './test/setup';
import { type ApiaryMember, type ApiaryRole, type Batch, RIGHT_READ, RIGHT_WRITE } from './types';

const S = de.sharing;

function member(over: Partial<ApiaryMember> = {}): ApiaryMember {
  return { id: 'm1', userId: 'sub-bernd', userName: 'Bernd Bienenfreund', role: 'VIEWER', status: 'ACTIVE', joinedAt: '2026-10-01T10:00:00.000Z', ...over };
}

function owner(members: ApiaryMember[] = [member()]) {
  const server = new FakeServer().install();
  server.apiaries = [apiary()];
  server.members = { a1: members };
  return server;
}

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

function section(container: HTMLElement): HTMLElement {
  const h = [...container.querySelectorAll('h2')].find((e) => e.textContent === S.title);
  const s = h?.closest('section');
  if (!s) throw new Error('no section "Helfer"');
  return s as HTMLElement;
}

function roleSelect(container: HTMLElement, name: string): HTMLSelectElement {
  const s = container.querySelector<HTMLSelectElement>(`select[aria-label="${S.roleOf.replace('{{name}}', name)}"]`);
  if (!s) throw new Error(`no role of ${name}`);
  return s;
}

/** The text an element points at with aria-describedby. */
function reason(el: Element): string {
  const ids = el.getAttribute('aria-describedby') ?? '';
  return ids
    .split(' ')
    .filter(Boolean)
    .map((id) => document.getElementById(id)?.textContent ?? '')
    .join(' ');
}

function radio(root: ParentNode, label: string): HTMLInputElement {
  const l = [...root.querySelectorAll('label')].find((e) => e.textContent?.trim() === label);
  const input = l?.querySelector<HTMLInputElement>('input[type="radio"]');
  if (!input) throw new Error(`no radio "${label}"`);
  return input;
}

const radios = (root: ParentNode) =>
  [...root.querySelectorAll<HTMLInputElement>('fieldset:first-of-type input[type="radio"]')].map((r) => r.closest('label')?.textContent?.trim());

describe('the section "Helfer"', () => {
  it('shows the owner all valid shares with name, role and since', async () => {
    owner([member(), member({ id: 'm2', userId: 'sub-x', userName: null, role: 'EDITOR' })]);
    const { container } = await renderApp({ path: '/apiaries/a1' });
    const s = section(container);
    expect(s.textContent).toContain('Bernd Bienenfreund');
    expect(s.textContent).toContain(S.unknown);
    expect(s.textContent).toContain('seit 01.10.2026');
    expect(roleSelect(container, 'Bernd Bienenfreund').value).toBe('VIEWER');
    expect(roleSelect(container, S.unknown).value).toBe('EDITOR');
    expect(controls(s)).toContain(S.add);
  });

  it('says "Noch keine Helfer." without shares', async () => {
    owner([]);
    const { container } = await renderApp({ path: '/apiaries/a1' });
    expect(section(container).textContent).toContain(S.empty);
  });

  it.each<[string, ApiaryRole, boolean, string[]]>([
    ['a helper with VIEWER', 'VIEWER', true, [RIGHT_READ, RIGHT_WRITE]],
    ['a helper with EDITOR', 'EDITOR', true, [RIGHT_READ, RIGHT_WRITE]],
    ['an owner without the write right', 'OWNER', false, [RIGHT_READ]],
  ])('%s sees no management and loads no shares', async (_, role, isShared, rights) => {
    const server = new FakeServer().install();
    server.me = { ...ME, rights };
    server.apiaries = [apiary({ role, isShared })];
    const { container, text } = await renderApp({ path: '/apiaries/a1' });
    expect(text()).toContain('Garten am Bach');
    expect(queryButton(container, S.add)).toBeUndefined();
    expect(container.querySelector('select[aria-label^="Freigabe von"]')).toBeNull();
    expect(server.calls().filter((c) => c.includes('/members'))).toEqual([]);
    expect(!!queryButton(container, S.leave)).toBe(isShared);
    if (isShared) expect(text()).toContain(S.shared.replace('{{role}}', S.role[role as 'VIEWER' | 'EDITOR']));
  });

  it('shows a loading line while the shares are on their way', async () => {
    const server = owner();
    let release!: () => void;
    const held = new Promise<void>((resolve) => (release = resolve));
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      if (new URL(String(input), 'https://imkerei.example').pathname === '/api/apiaries/a1/members') await held;
      return server.fetch(input, init);
    });
    const { container } = await renderApp({ path: '/apiaries/a1' });
    const loading = section(container).querySelector('[role="status"]');
    expect(loading?.textContent).toBe(de.state.loading);
    release();
    await flush();
    expect(section(container).textContent).not.toContain(de.state.loading);
    expect(section(container).textContent).toContain('Bernd Bienenfreund');
  });

  it('shows an error with "Erneut versuchen" when the shares do not load', async () => {
    const server = owner();
    server.fail['GET /api/apiaries/a1/members'] = 500;
    const { container } = await renderApp({ path: '/apiaries/a1' });
    const s = section(container);
    expect(s.textContent).toContain(S.loadError);
    expect(s.textContent).not.toContain('server text');
    delete server.fail['GET /api/apiaries/a1/members'];
    await click(button(s, de.action.retry));
    expect(section(container).textContent).toContain('Bernd Bienenfreund');
  });
});

describe('"Helfer hinzufügen"', () => {
  it('loads the directory only when opened, hides those shared already, filters and sends {userId, role}', async () => {
    const server = owner();
    server.directory = [
      { userId: 'sub-bernd', name: 'Bernd Bienenfreund' },
      { userId: 'sub-clara', name: 'Clara Wabenfee' },
      { userId: 'sub-dora', name: 'Dora Drohn' },
    ];
    await bindTab(ME);
    const { container } = await renderApp({ path: '/apiaries/a1' });
    const keys = (await snapshotKeys()).sort();
    expect(server.calls().filter((c) => c.includes('/api/directory'))).toEqual([]);

    await click(button(container, S.add));
    expect(server.calls().filter((c) => c.includes('/api/directory'))).toEqual(['GET /api/directory']);
    const d = dialog();
    expect(document.activeElement).toBe(field(d, S.search));
    expect(radios(d)).toEqual(['Clara Wabenfee', 'Dora Drohn']);
    await type(field(d, S.search), 'CLA');
    expect(radios(d)).toEqual(['Clara Wabenfee']);
    await type(field(d, S.search), 'zz');
    expect(d.textContent).toContain(S.noMatch);
    await type(field(d, S.search), 'cl');
    // The directory and the shares never land on the device.
    expect((await snapshotKeys()).sort()).toEqual(keys);

    await click(radio(d, 'Clara Wabenfee'));
    expect(radio(d, S.role.VIEWER).checked).toBe(true);
    await click(radio(d, S.role.EDITOR));
    await click(button(d, S.addConfirm));
    expect(server.lastBody('POST', '/api/apiaries/a1/members')).toEqual({ userId: 'sub-clara', role: 'EDITOR' });
    expect(document.querySelector('dialog[open]')).toBeNull();
    const s = section(container);
    expect(s.textContent).toContain('Clara Wabenfee');
    expect(roleSelect(container, 'Clara Wabenfee').value).toBe('EDITOR');
    expect(s.querySelector('[role="status"]')?.textContent).toBe(S.added.replace('{{name}}', 'Clara Wabenfee'));
    expect((await snapshotKeys()).sort()).toEqual(keys);
  });

  it('asks for a person before sending', async () => {
    const server = owner([]);
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await click(button(container, S.add));
    await click(button(dialog(), S.addConfirm));
    expect(dialog().textContent).toContain(S.pick);
    expect(server.sent).toEqual([]);
  });

  it(`shows at most ${MAX_SHOWN} people and asks to narrow the search`, async () => {
    const server = owner([]);
    server.directory = Array.from({ length: MAX_SHOWN + 1 }, (_, i) => ({ userId: `sub-${i}`, name: `Person ${String(i).padStart(2, '0')}` }));
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await click(button(container, S.add));
    expect(radios(dialog())).toHaveLength(MAX_SHOWN);
    expect(dialog().textContent).toContain(S.narrow.replace('{{count}}', String(MAX_SHOWN)));
    await type(field(dialog(), S.search), 'Person 5');
    expect(radios(dialog())).toEqual(['Person 50']);
    expect(dialog().textContent).not.toContain(S.narrow.replace('{{count}}', String(MAX_SHOWN)));
  });

  it('says so when nobody else is in the directory', async () => {
    const server = owner();
    server.directory = [{ userId: 'sub-bernd', name: 'Bernd Bienenfreund' }];
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await click(button(container, S.add));
    expect(dialog().textContent).toContain(S.nobodyToAdd);
    expect(dialog().textContent).not.toContain('Keine weiteren Mitglieder im Verzeichnis.');
    expect(queryButton(dialog(), S.addConfirm)).toBeUndefined();
  });

  it('says so when the directory cannot be reached on opening (503)', async () => {
    const server = owner();
    server.fail['GET /api/directory'] = 503;
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await click(button(container, S.add));
    expect(dialog().textContent).toContain(S.directoryUnavailable);
    expect(dialog().textContent).not.toContain('server text');
  });

  it.each([
    [503, S.directoryUnavailable],
    [409, S.taken],
  ])('on %i shows its text and keeps the form', async (status, message) => {
    const server = owner([]);
    server.fail['POST /api/apiaries/a1/members'] = status;
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await click(button(container, S.add));
    const d = dialog();
    await type(field(d, S.search), 'Clara');
    await click(radio(d, 'Clara Wabenfee'));
    await click(radio(d, S.role.EDITOR));
    await click(button(d, S.addConfirm));
    expect(dialog()).toBe(d);
    expect(d.querySelector('[role="alert"]')?.textContent).toBe(message);
    expect(d.textContent).not.toContain('server text');
    expect(field(d, S.search).value).toBe('Clara');
    expect(radio(d, 'Clara Wabenfee').checked).toBe(true);
    expect(radio(d, S.role.EDITOR).checked).toBe(true);
    // Another try goes with the same values.
    delete server.fail['POST /api/apiaries/a1/members'];
    await click(button(d, S.addConfirm));
    expect(server.lastBody('POST', '/api/apiaries/a1/members')).toEqual({ userId: 'sub-clara', role: 'EDITOR' });
  });
});

describe('role and removing', () => {
  it('a role change sends PATCH {role} and shows the new role', async () => {
    const server = owner();
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await type(roleSelect(container, 'Bernd Bienenfreund'), 'EDITOR');
    await flush();
    expect(server.lastBody('PATCH', '/api/apiaries/a1/members/m1')).toEqual({ role: 'EDITOR' });
    expect(roleSelect(container, 'Bernd Bienenfreund').value).toBe('EDITOR');
    expect(server.members.a1?.[0]?.role).toBe('EDITOR');
    expect(section(container).querySelector('[role="status"]')?.textContent).toBe('Freigabe von Bernd Bienenfreund geändert: Bearbeiten.');
  });

  it('a failed role change shows the old role again and says why', async () => {
    const server = owner();
    server.fail['PATCH /api/apiaries/a1/members/m1'] = 500;
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await type(roleSelect(container, 'Bernd Bienenfreund'), 'EDITOR');
    await flush();
    expect(roleSelect(container, 'Bernd Bienenfreund').value).toBe('VIEWER');
    expect(section(container).querySelector('[role="alert"]')?.textContent).toBe(de.error.save);
  });

  it('removes only after the confirmation, with DELETE …/members/{id}', async () => {
    const server = owner();
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await click(button(container, S.removeOne.replace('{{name}}', 'Bernd Bienenfreund')));
    const d = dialog();
    expect(d.textContent).toContain(S.removeTitle.replace('{{name}}', 'Bernd Bienenfreund'));
    expect(document.activeElement?.textContent).toBe(de.action.cancel);
    expect(server.sent).toEqual([]);
    await click(button(d, de.action.cancel));
    expect(server.sent).toEqual([]);

    await click(button(container, S.removeOne.replace('{{name}}', 'Bernd Bienenfreund')));
    await click(button(dialog(), S.remove));
    expect(server.sent.map((x) => `${x.method} ${x.path}`)).toEqual(['DELETE /api/apiaries/a1/members/m1']);
    const s = section(container);
    expect(s.textContent).toContain(S.empty);
    expect(s.querySelector('[role="status"]')?.textContent).toBe(S.removed.replace('{{name}}', 'Bernd Bienenfreund'));
  });
});

describe('without network', () => {
  it('adding, the role and removing are off and say why; nothing goes into the queue', async () => {
    const server = owner();
    const { container } = await renderApp({ path: '/apiaries/a1' });
    setOnline(false);
    server.fail['*'] = 0;
    await flush();
    const s = section(container);
    for (const el of [
      button(s, S.add),
      roleSelect(container, 'Bernd Bienenfreund'),
      button(s, S.removeOne.replace('{{name}}', 'Bernd Bienenfreund')),
    ]) {
      expect(el.hasAttribute('disabled'), el.textContent ?? '').toBe(true);
      expect(reason(el)).toBe(S.offline);
    }
    expect(await listCommands()).toEqual([]);
    expect(server.sent).toEqual([]);
  });

  it('"Stand verlassen" is off and says why', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary({ role: 'VIEWER', isShared: true })];
    const { container } = await renderApp({ path: '/apiaries/a1' });
    setOnline(false);
    await flush();
    const leave = button(container, S.leave);
    expect(leave.hasAttribute('disabled')).toBe(true);
    expect(reason(leave)).toBe(S.offline);
    expect(await listCommands()).toEqual([]);
  });
});

const BATCH = {
  id: 'b1',
  name: 'Sammel',
  apiaryId: 'a1',
  status: 'IN_PROGRESS',
  startedAt: '2026-11-01T10:00:00.000Z',
  completedAt: null,
  createdAt: '2026-11-01T10:00:00.000Z',
  updatedAt: '2026-11-01T10:00:00.000Z',
  hives: [],
  progress: { total: 0, completed: 0, skipped: 0, pending: 0 },
} as unknown as Batch;

/** The device with everything of apiary a1 (shared, role) and of an own apiary a2. */
async function storedShared(role: ApiaryRole = 'VIEWER') {
  await bindTab(ME);
  await saveApiaries({ apiaries: [apiary({ role, isShared: true }), apiary({ id: 'a2', name: 'Eigener Stand' })], pendingMemberships: 0 });
  for (const id of ['a1', 'a2']) {
    await saveRound({ apiary: { id, name: id }, hives: [] });
    await saveHives(id, [hive({ id: `h-${id}`, apiaryId: id })]);
    await savePlans(id, [inspection({ id: `p-${id}`, hiveId: `h-${id}`, status: 'SCHEDULED' })]);
    await saveInspections(id, [inspection({ id: `i-${id}`, hiveId: `h-${id}` })]);
    await saveFeedTypes(id, [feedType()]);
    await saveBatch({ ...BATCH, id: `b-${id}`, apiaryId: id });
  }
}

const ofA1 = (keys: string[]) => keys.filter((k) => /^(round|hives|plan|insp|feed):a1$/.test(k) || k === 'batch:b-a1');

describe('leaving and losing an apiary', () => {
  it('forgetApiary drops the apiary and its copies; those of other apiaries stay', async () => {
    await storedShared();
    expect(ofA1(await snapshotKeys())).toHaveLength(6);
    await forgetApiary('a1');
    expect(ofA1(await snapshotKeys())).toEqual([]);
    expect((await offlineApiaries())?.offline?.apiaries.map((a) => a.id)).toEqual(['a2']);
    expect(await snapshotKeys()).toContain('hives:a2');
  });

  it('a helper leaves: DELETE …/members/me, the copies of the apiary leave the device, on to /apiaries', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary({ role: 'VIEWER', isShared: true }), apiary({ id: 'a2', name: 'Eigener Stand' })];
    await storedShared();
    expect(ofA1(await snapshotKeys())).toHaveLength(6);
    const { container, path } = await renderApp({ path: '/apiaries/a1' });
    await click(button(container, S.leave));
    const d = dialog();
    expect(d.textContent).toContain(S.leaveText);
    await click(button(d, S.leave));
    await flush();
    expect(server.sent.map((x) => `${x.method} ${x.path}`)).toEqual(['DELETE /api/apiaries/a1/members/me']);
    expect(path()).toBe('/apiaries');
    const keys = await snapshotKeys();
    expect(ofA1(keys)).toEqual([]);
    expect(keys).toContain('round:a2');
    expect(keys).toContain('batch:b-a2');
    const list = await offlineApiaries();
    expect(list?.offline?.apiaries.map((a) => a.id)).toEqual(['a2']);
    // The page of the apiary was not asked again (no 404 on the way out).
    expect(server.calls().filter((c) => c === 'GET /api/apiaries/a1')).toHaveLength(1);
  });

  it('a 404 of the apiary deletes its copies at once', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary({ id: 'a2', name: 'Eigener Stand' })];
    await storedShared();
    const { text } = await renderApp({ path: '/apiaries/a1' });
    await flush();
    expect(text()).toContain(de.notFound.title);
    expect(ofA1(await snapshotKeys())).toEqual([]);
    expect((await offlineApiaries())?.offline?.apiaries.map((a) => a.id)).toEqual(['a2']);
  });

  it('EDITOR to VIEWER: after the list the snapshot says VIEWER, and without network there are no write buttons', async () => {
    await storedShared('EDITOR');
    await saveApiaries({ apiaries: [apiary({ role: 'VIEWER', isShared: true }), apiary({ id: 'a2' })], pendingMemberships: 0 });
    expect((await offlineApiaries())?.offline?.apiaries.find((a) => a.id === 'a1')?.role).toBe('VIEWER');
    const server = new FakeServer().install();
    server.fail['*'] = 0;
    setOnline(false);
    const { container, text } = await renderApp({ path: '/apiaries/a1' });
    expect(text()).toContain('Garten am Bach');
    const names = controls(container);
    expect(names).not.toContain(de.round.start);
    expect(names).not.toContain(de.batch.start);
    expect(names).not.toContain(S.leave);
  });
});
