import { describe, expect, it } from 'vitest';
import { SOURCE_LANGUAGES } from '@/i18n';
import { click, flush, jsonResponse, SIGNED_IN } from '@/test/render';
import { renderMembersApp, requests, stubMembersApi, type } from '@/test/members';
import { ADMIN, apiRole, IMKER, KASSE, LESER, rolesApi, ROLLEN } from '@/test/roles';
import { stubWebAuthn } from '@/test/webauthn';

const ME = 'acc-1';
/** Has core.roles.write and the right to see apiaries, nothing else of the module. */
const STAND = apiRole('standwart', 'Standwart', ['imkerei.staende.lesen']);

type Options = Parameters<typeof rolesApi>[0] & {
  status?: unknown;
  extra?: (method: string, url: string) => Response | undefined;
};

async function open(options: Options = {}) {
  const api = rolesApi({ roles: [ADMIN, KASSE, ROLLEN, LESER, IMKER, STAND], ...options });
  const { mock } = stubMembersApi({
    status: options.status,
    override: (method, url, init) => options.extra?.(method, url) ?? api.handle(method, url, init),
  });
  const app = await renderMembersApp({ path: '/verwaltung/rollen' });
  await flush();
  return { mock, api, app };
}

function card(name: string): HTMLElement {
  const s = [...document.querySelectorAll<HTMLElement>('main section')].find((e) => e.querySelector('h2')?.textContent === name);
  if (!s) throw new Error(`no role "${name}"`);
  return s;
}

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

function field(dialog: Element, label: string): HTMLInputElement {
  const l = [...dialog.querySelectorAll('label')].find((e) => e.textContent === label);
  const input = l && document.getElementById(l.htmlFor);
  if (!(input instanceof HTMLInputElement)) throw new Error(`no field "${label}"`);
  return input;
}

/** The checkbox of a right, found by its id. */
const box = (dialog: Element, right: string) => dialog.querySelector<HTMLInputElement>(`input[type="checkbox"][value="${right}"]`)!;

const writes = (mock: ReturnType<typeof stubMembersApi>['mock']) =>
  requests(mock).filter((r) => r.includes('/api/v1/roles') && !r.startsWith('GET'));

function body(mock: ReturnType<typeof stubMembersApi>['mock'], method: string): unknown {
  const call = mock.mock.calls.filter(([, init]) => init?.method === method).pop();
  return JSON.parse(String(call?.[1]?.body));
}

const alertText = () => document.querySelector('main [aria-live="assertive"]:not(:empty)')?.textContent ?? '';
const dialogError = (d: Element) => d.querySelector('[aria-live="assertive"]')?.textContent ?? '';

async function save(dialog: HTMLDialogElement, label = 'Speichern') {
  await click(button(dialog, label));
  await flush();
}

describe('roles page with core.roles.write', () => {
  it('offers no buttons without core.roles.write', async () => {
    await open({ held: { leser: [ME] } });
    expect(card('Kassenwart')).toBeDefined();
    expect(document.querySelectorAll('main button')).toHaveLength(0);
  });

  it('offers the actions on every own role, never on admin', async () => {
    await open({ held: { admin: [ME] } });
    expect(button(document.querySelector('main')!, 'Rolle anlegen')).toBeDefined();
    const admin = card('Administration');
    expect(admin.textContent).toContain('Eingebaut – alle Rechte');
    expect(admin.querySelectorAll('button')).toHaveLength(0);
    const kasse = card('Kassenwart');
    expect([...kasse.querySelectorAll('button')].map((b) => b.getAttribute('aria-label'))).toEqual([
      'Rechte bearbeiten: Kassenwart',
      'Umbenennen: Kassenwart',
      'Löschen: Kassenwart',
    ]);
    for (const b of kasse.querySelectorAll('button')) expect(b.getAttribute('aria-disabled')).toBeNull();
  });

  it('disables changing a role with rights one lacks, with the reason', async () => {
    await open({ held: { rollenwart: [ME], standwart: [ME] } });
    const kasse = card('Kassenwart');
    const reason = kasse.querySelector('p[id]:last-child')!;
    expect(reason.textContent).toContain('Diese Rolle hat Rechte, die du selbst nicht hast.');
    for (const b of kasse.querySelectorAll('button')) {
      expect(b.getAttribute('aria-disabled')).toBe('true');
      expect(b.getAttribute('aria-describedby')).toBe(reason.id);
    }
    await click(button(kasse, 'Löschen: Kassenwart'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    // Leser has only core.roles.read, which the account holds.
    expect(button(card('Leser'), 'Löschen: Leser').getAttribute('aria-disabled')).toBeNull();
  });
});

describe('role editor', () => {
  it('offers only own rights to a non-admin, by group with the module name', async () => {
    await open({ held: { rollenwart: [ME], standwart: [ME] } });
    await click(button(document.querySelector('main')!, 'Rolle anlegen'));
    const dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Rolle anlegen');
    const summaries = [...dialog.querySelectorAll('details > summary')].map((s) => s.firstElementChild?.textContent);
    expect(summaries).toEqual(['Verein (Kern)', 'Imkerei (Modul imkerei)']);
    for (const right of ['core.roles.read', 'core.roles.write', 'core.members.read', 'imkerei.staende.lesen']) {
      expect(box(dialog, right).disabled, right).toBe(false);
    }
    for (const right of ['core.members.write', 'core.accounts.manage', 'imkerei.staende.schreiben', 'imkerei.nachweise.drucken']) {
      const input = box(dialog, right);
      expect(input.disabled, right).toBe(true);
      const reason = document.getElementById(input.getAttribute('aria-describedby')!);
      expect(reason?.textContent).toBe('Du hast dieses Recht selbst nicht. Niemand vergibt mehr, als er selbst hat.');
      // Visible next to the right, not only for screen readers.
      expect(reason?.closest('label')).toBe(input.closest('label'));
    }
    // Names: core texts, the module's name with its id below, else the id.
    expect(box(dialog, 'core.members.read').closest('label')?.textContent).toContain('Mitglieder lesen');
    expect(box(dialog, 'core.members.read').closest('label')?.querySelector('code')).toBeNull();
    const named = box(dialog, 'imkerei.staende.lesen').closest('label')!;
    expect(named.textContent).toBe('Stände und Völker ansehenimkerei.staende.lesen');
    expect(named.querySelector('code')?.textContent).toBe('imkerei.staende.lesen');
    expect(box(dialog, 'imkerei.nachweise.drucken').closest('label')?.querySelector('code')?.textContent).toBe('imkerei.nachweise.drucken');
    // 48 px per row.
    expect(box(dialog, 'core.members.read').closest('label')?.className.split(' ')).toContain('min-h-12');
  });

  it('lets admin grant every right, also the explicit ones', async () => {
    await open({ held: { admin: [ME] } });
    await click(button(document.querySelector('main')!, 'Rolle anlegen'));
    const dialog = openDialog();
    expect([...dialog.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')].filter((b) => b.disabled)).toEqual([]);
    expect(box(dialog, 'core.mcp.use')).toBeDefined();
  });

  it('names a module in English without a name in the language, else by its id', async () => {
    await open({
      held: { admin: [ME] },
      groups: [
        { module: 'core', rights: [{ id: 'core.members.read' }] },
        { module: 'kasse', name: { en: 'Cash desk' }, rights: [{ id: 'kasse.buchen', name: { fr: 'Comptabiliser' } }] },
        { module: 'brett', rights: [{ id: 'brett.lesen' }] },
      ],
    });
    await click(button(document.querySelector('main')!, 'Rolle anlegen'));
    const dialog = openDialog();
    const summaries = [...dialog.querySelectorAll('details > summary')].map((s) => s.firstElementChild?.textContent);
    expect(summaries).toEqual(['Verein (Kern)', 'Cash desk (Modul kasse)', 'brett']);
    expect(box(dialog, 'kasse.buchen').closest('label')?.querySelector('code')?.textContent).toBe('kasse.buchen');
  });

  it('suggests the id from the name and sends POST with id, name and rights', async () => {
    const { mock } = await open({ held: { admin: [ME] } });
    await click(button(document.querySelector('main')!, 'Rolle anlegen'));
    const dialog = openDialog();
    expect(document.activeElement).toBe(field(dialog, 'Name'));
    expect(dialog.textContent).toContain('nach dem Speichern fest');
    await type(field(dialog, 'Name'), '  Übungsleitung Jugend ');
    expect(field(dialog, 'Kennung').value).toBe('uebungsleitung-jugend');
    await type(field(dialog, 'Kennung'), 'jugend');
    await type(field(dialog, 'Name'), 'Übungsleitung Jugend');
    // Changed by hand, the id stays.
    expect(field(dialog, 'Kennung').value).toBe('jugend');
    await click(box(dialog, 'imkerei.staende.lesen'));
    await click(box(dialog, 'core.members.read'));
    expect(dialog.querySelector('details[data-right-group="core"] summary')?.textContent).toContain('1 gewählt');
    await save(dialog);
    expect(writes(mock)).toEqual(['POST /api/v1/roles']);
    expect(body(mock, 'POST')).toEqual({ id: 'jugend', name: 'Übungsleitung Jugend', rights: ['core.members.read', 'imkerei.staende.lesen'] });
    expect(dialog.open).toBe(false);
    expect(card('Übungsleitung Jugend').textContent).toContain('Stände und Völker ansehen');
    expect(document.querySelector('main [aria-live="polite"]')?.textContent).toContain('Die Rolle „Übungsleitung Jugend“ ist angelegt.');
  });

  it('checks the fields before sending', async () => {
    const { mock } = await open({ held: { admin: [ME] } });
    await click(button(document.querySelector('main')!, 'Rolle anlegen'));
    const dialog = openDialog();
    await save(dialog);
    expect(field(dialog, 'Name').getAttribute('aria-invalid')).toBe('true');
    expect(dialog.textContent).toContain('Bitte gib einen Namen ein.');
    await type(field(dialog, 'Name'), 'Rights');
    expect(field(dialog, 'Kennung').value).not.toBe('rights');
    await type(field(dialog, 'Kennung'), 'rights');
    await save(dialog);
    expect(dialog.textContent).toContain('„rights“ ist reserviert.');
    expect(document.activeElement).toBe(field(dialog, 'Kennung'));
    expect(writes(mock)).toEqual([]);
  });

  it('shows a taken id at the field and stays open', async () => {
    await open({ held: { admin: [ME] } });
    await click(button(document.querySelector('main')!, 'Rolle anlegen'));
    const dialog = openDialog();
    await type(field(dialog, 'Name'), 'Kassenwart');
    await save(dialog);
    const id = field(dialog, 'Kennung');
    expect(id.getAttribute('aria-invalid')).toBe('true');
    expect(document.getElementById(id.getAttribute('aria-describedby')!)?.textContent).toBe('Kennung schon vergeben. Bitte wähle eine andere.');
    expect(dialog.open).toBe(true);
    expect(document.activeElement).toBe(id);
  });

  it('shows field codes of the core at their fields', async () => {
    await open({
      held: { admin: [ME] },
      change: () => jsonResponse({ error: 'invalid', fields: { name: 'invalid_chars', id: 'too_long' } }, 400),
    });
    await click(button(document.querySelector('main')!, 'Rolle anlegen'));
    const dialog = openDialog();
    await type(field(dialog, 'Name'), 'Neue Rolle');
    await save(dialog);
    expect(document.getElementById(field(dialog, 'Name').getAttribute('aria-describedby')!)?.textContent).toContain('Zeichen, die nicht erlaubt sind');
    expect(document.getElementById(field(dialog, 'Kennung').getAttribute('aria-describedby')!)?.textContent).toContain('2 bis 32 Zeichen');
    expect(dialog.textContent).not.toContain('invalid_chars');
  });

  it('loads the catalogue again after unknown_right', async () => {
    let calls = 0;
    const { mock } = await open({
      held: { admin: [ME] },
      change: () => (calls++ === 0 ? jsonResponse({ error: 'invalid', fields: { rights: 'unknown_right' } }, 400) : undefined),
    });
    await click(button(card('Kassenwart'), 'Rechte bearbeiten: Kassenwart'));
    const dialog = openDialog();
    const before = requests(mock).filter((r) => r === 'GET /api/v1/roles/rights').length;
    await save(dialog);
    expect(dialogError(dialog)).toContain('Ein gewähltes Recht gibt es nicht mehr');
    expect(requests(mock).filter((r) => r === 'GET /api/v1/roles/rights').length).toBe(before + 1);
    expect(dialog.open).toBe(true);
  });

  it('keeps rights of removed modules and sends them again', async () => {
    const OLD = apiRole('kasse', 'Kasse', ['core.members.read', 'kasse.buchen']);
    const { mock } = await open({ roles: [ADMIN, OLD], held: { admin: [ME] } });
    await click(button(card('Kasse'), 'Rechte bearbeiten: Kasse'));
    const dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Rechte von „Kasse“');
    expect(box(dialog, 'core.members.read').checked).toBe(true);
    const removed = [...dialog.querySelectorAll('section')].find((s) => s.querySelector('h4')?.textContent === 'Rechte entfernter Module');
    expect(removed?.querySelector('code')?.textContent).toBe('kasse.buchen');
    expect(removed?.querySelector('input')).toBeNull();
    await click(box(dialog, 'core.members.write'));
    await save(dialog);
    expect(writes(mock)).toEqual(['PUT /api/v1/roles/kasse/rights']);
    expect(body(mock, 'PUT')).toEqual({ rights: ['core.members.read', 'core.members.write', 'kasse.buchen'] });
    expect(dialog.open).toBe(false);
  });

  it('loads the own rights again after changing an own role', async () => {
    const { mock } = await open({ held: { admin: [ME], leser: [ME] } });
    await click(button(card('Leser'), 'Rechte bearbeiten: Leser'));
    await save(openDialog());
    const me = requests(mock).filter((r) => r === `GET /api/v1/roles?principal=${ME}` || r === 'GET /api/v1/me/rights');
    expect(me.filter((r) => r.includes('principal'))).toHaveLength(2);
    expect(me.filter((r) => r.includes('me/rights')).length).toBeGreaterThanOrEqual(2);
  });
});

describe('rename and delete', () => {
  it('renames with PATCH', async () => {
    const { mock } = await open({ held: { admin: [ME] } });
    await click(button(card('Kassenwart'), 'Umbenennen: Kassenwart'));
    const dialog = openDialog();
    const name = field(dialog, 'Name');
    expect(name.value).toBe('Kassenwart');
    expect(dialog.textContent).toContain('Die Kennung kassenwart bleibt.');
    await type(name, 'Kasse und Beiträge');
    await save(dialog, 'Umbenennen');
    expect(writes(mock)).toEqual(['PATCH /api/v1/roles/kassenwart']);
    expect(body(mock, 'PATCH')).toEqual({ name: 'Kasse und Beiträge' });
    expect(card('Kasse und Beiträge')).toBeDefined();
  });

  it('asks before deleting, with the number of accounts and Cancel focused', async () => {
    const { mock, api } = await open({ held: { admin: [ME], kassenwart: ['acc-2', 'acc-3'] } });
    await click(button(card('Kassenwart'), 'Löschen: Kassenwart'));
    await flush();
    const dialog = openDialog();
    expect(dialog.getAttribute('role')).toBe('alertdialog');
    expect(dialog.textContent).toContain('2 Konten haben diese Rolle.');
    expect(dialog.textContent).toContain('verlieren ihre Rechte, wenn keine andere Rolle sie gibt');
    expect(dialog.querySelector('[role="note"]')).toBeNull();
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    expect(writes(mock)).toEqual([]);
    await click(button(dialog, 'Abbrechen'));
    expect(writes(mock)).toEqual([]);

    await click(button(card('Kassenwart'), 'Löschen: Kassenwart'));
    await flush();
    await click(button(openDialog(), 'Löschen'));
    await flush();
    expect(writes(mock)).toEqual(['DELETE /api/v1/roles/kassenwart']);
    expect(api.roles.some((r) => r.id === 'kassenwart')).toBe(false);
    expect([...document.querySelectorAll('main section h2')].map((h) => h.textContent)).not.toContain('Kassenwart');
    expect(document.activeElement?.tagName).toBe('UL');
  });

  it('warns before deleting an own role and loads the own rights again', async () => {
    const { mock } = await open({ held: { admin: [ME], leser: [ME] } });
    await click(button(card('Leser'), 'Löschen: Leser'));
    await flush();
    const dialog = openDialog();
    expect(dialog.textContent).toContain('1 Konto hat diese Rolle.');
    expect(dialog.querySelector('[role="note"]')?.textContent).toContain('Du hast diese Rolle selbst');
    await click(button(dialog, 'Löschen'));
    await flush();
    expect(requests(mock).filter((r) => r === `GET /api/v1/roles?principal=${ME}`)).toHaveLength(2);
  });
});

describe('fresh confirmation', () => {
  const status = { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } };

  function reauth() {
    let fresh = false;
    return {
      status,
      change: () => (fresh ? undefined : jsonResponse({ error: 'reauth_required' }, 403)),
      extra: (method: string, url: string) => {
        if (method === 'POST' && url === '/api/v1/auth/reauth/begin') return jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } });
        if (method === 'POST' && url === '/api/v1/auth/reauth/finish') {
          fresh = true;
          return jsonResponse({});
        }
        return undefined;
      },
    };
  }

  it('asks for it and repeats the write once', async () => {
    stubWebAuthn();
    const { mock } = await open({ held: { admin: [ME] }, ...reauth() });
    await click(button(card('Kassenwart'), 'Umbenennen: Kassenwart'));
    await type(field(openDialog(), 'Name'), 'Kasse');
    await save(openDialog(), 'Umbenennen');
    const confirm = openDialog();
    expect(confirm.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    await click(button(confirm, 'Mit Passkey bestätigen'));
    await flush();
    expect(writes(mock)).toEqual(['PATCH /api/v1/roles/kassenwart', 'PATCH /api/v1/roles/kassenwart']);
    expect(card('Kasse')).toBeDefined();
  });

  it('changes nothing when cancelled', async () => {
    stubWebAuthn();
    const { mock, api } = await open({ held: { admin: [ME] }, ...reauth() });
    await click(button(card('Kassenwart'), 'Löschen: Kassenwart'));
    await flush();
    await click(button(openDialog(), 'Löschen'));
    await flush();
    await click(button(openDialog(), 'Abbrechen'));
    await flush();
    expect(writes(mock)).toEqual(['DELETE /api/v1/roles/kassenwart']);
    expect(api.roles.some((r) => r.id === 'kassenwart')).toBe(true);
    // The question is still open, without an error.
    const dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Rolle löschen?');
    expect(dialogError(dialog)).toBe('');
  });
});

describe('errors', () => {
  const cases: { name: string; answer: () => Response; text: string; raw: string }[] = [
    { name: '403 forbidden', answer: () => jsonResponse({ error: 'forbidden' }, 403), text: 'Niemand vergibt mehr, als er selbst hat', raw: 'forbidden' },
    { name: '409 builtin', answer: () => jsonResponse({ error: 'builtin' }, 409), text: 'Eingebaute Rolle kann nicht geändert werden.', raw: 'builtin' },
    { name: '500', answer: () => jsonResponse({ error: 'internal' }, 500), text: 'Das hat nicht geklappt.', raw: 'internal' },
  ];
  for (const c of cases) {
    it(`shows ${c.name} in words`, async () => {
      await open({ held: { admin: [ME] }, change: c.answer });
      await click(button(card('Kassenwart'), 'Rechte bearbeiten: Kassenwart'));
      const dialog = openDialog();
      await save(dialog);
      expect(dialogError(dialog)).toContain(c.text);
      expect(dialog.textContent).not.toContain(c.raw);
      expect(dialog.open).toBe(true);
    });
  }

  it('offers to try again after a general error', async () => {
    let fail = true;
    const { mock } = await open({ held: { admin: [ME] }, change: () => (fail ? jsonResponse({ error: 'internal' }, 500) : undefined) });
    await click(button(card('Kassenwart'), 'Umbenennen: Kassenwart'));
    const dialog = openDialog();
    await save(dialog, 'Umbenennen');
    fail = false;
    await click(button(dialog, 'Erneut versuchen'));
    await flush();
    expect(writes(mock)).toEqual(['PATCH /api/v1/roles/kassenwart', 'PATCH /api/v1/roles/kassenwart']);
    expect(dialog.open).toBe(false);
  });

  it('says a role is gone after 404 and loads the list again', async () => {
    const { mock } = await open({ held: { admin: [ME] }, change: () => jsonResponse({ error: 'not_found' }, 404) });
    await click(button(card('Kassenwart'), 'Löschen: Kassenwart'));
    await flush();
    await click(button(openDialog(), 'Löschen'));
    await flush();
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(alertText()).toBe('Diese Rolle gibt es nicht mehr. Die Anzeige ist jetzt aktuell.');
    expect(requests(mock).filter((r) => r === 'GET /api/v1/roles')).toHaveLength(2);
  });
});

describe('role editor translations', () => {
  function collect() {
    const missing: string[] = [];
    const i18nOptions = {
      fallbackLng: false as const,
      parseMissingKeyHandler: (key: string) => {
        missing.push(key);
        return key;
      },
    };
    return { missing, i18nOptions };
  }

  async function show(language: (typeof SOURCE_LANGUAGES)[number], held: Record<string, string[]>, i18nOptions: ReturnType<typeof collect>['i18nOptions']) {
    const api = rolesApi({
      roles: [ADMIN, KASSE, ROLLEN, apiRole('alt', 'Alt', ['kasse.buchen']), STAND],
      held,
      change: () => jsonResponse({ error: 'internal' }, 500),
    });
    stubMembersApi({ override: (method, url, init) => api.handle(method, url, init) });
    await renderMembersApp({ path: '/verwaltung/rollen', language, i18nOptions });
    await flush();
  }

  for (const language of SOURCE_LANGUAGES) {
    const L = (de: string, en: string) => (language === 'de' ? de : en);

    it(`render in ${language} for a role manager without missing keys`, async () => {
      const { missing, i18nOptions } = collect();
      await show(language, { rollenwart: [ME], standwart: [ME], kassenwart: ['acc-2'] }, i18nOptions);
      // A role one may not change shows its reason.
      expect(card('Kassenwart').querySelector('p[id]:last-child')).not.toBeNull();

      // Create: a field error, rights one lacks, then a general error with "try again".
      await click(button(document.querySelector('main')!, L('Rolle anlegen', 'Create role')));
      const create = openDialog();
      expect(create.querySelector('input[type="checkbox"]:disabled')).not.toBeNull();
      await save(create, L('Speichern', 'Save'));
      await type(field(create, 'Name'), 'X y');
      await save(create, L('Speichern', 'Save'));
      expect(dialogError(create)).not.toBe('');
      expect(button(create, L('Erneut versuchen', 'Try again'))).toBeDefined();
      await click(button(create, L('Abbrechen', 'Cancel')));

      // Delete an own role.
      await click(button(card('Standwart'), L('Löschen: Standwart', 'Delete: Standwart')));
      await flush();
      expect(openDialog().querySelector('[role="note"]')).not.toBeNull();
      await click(button(openDialog(), L('Abbrechen', 'Cancel')));
      expect(missing).toEqual([]);
    });

    it(`render in ${language} for admin without missing keys`, async () => {
      const { missing, i18nOptions } = collect();
      await show(language, { admin: [ME] }, i18nOptions);
      // Rights of a role with a removed module, rename, delete with an error.
      await click(button(card('Alt'), L('Rechte bearbeiten: Alt', 'Edit rights: Alt')));
      expect(openDialog().querySelectorAll('section h4')).toHaveLength(1);
      await click(button(openDialog(), L('Abbrechen', 'Cancel')));
      await click(button(card('Alt'), L('Umbenennen: Alt', 'Rename: Alt')));
      await click(button(openDialog(), L('Abbrechen', 'Cancel')));
      await click(button(card('Alt'), L('Löschen: Alt', 'Delete: Alt')));
      await flush();
      await click(button(openDialog(), L('Löschen', 'Delete')));
      await flush();
      expect(dialogError(openDialog())).not.toBe('');
      expect(missing).toEqual([]);
    });
  }
});
