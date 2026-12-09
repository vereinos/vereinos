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
  const s = [...document.querySelectorAll<HTMLElement>('main ul[aria-labelledby="role-list"] section')].find((e) => e.querySelector('h3')?.textContent === name);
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
  it('links to the editor pages', async () => {
    const { app } = await open({ held: { admin: [ME] } });
    expect(document.querySelector('main a[href="/verwaltung/rollen/neu"]')?.textContent).toBe('Eigene Funktion anlegen');
    await click(button(card('Kassenwart'), 'Funktion anpassen: Kassenwart'));
    await flush();
    expect(app.current().pathname).toBe('/verwaltung/rollen/kassenwart');
  });

  it('names the rights of a role by their short titles', async () => {
    await open({ held: { admin: [ME] } });
    const items = [...card('Kassenwart').querySelectorAll('[data-role-can] li')].map((li) => li.textContent);
    expect(items).toEqual(['Mitglieder lesen', 'Mitglieder ändern']);
  });

  it('offers no buttons without core.roles.write', async () => {
    await open({ held: { leser: [ME] } });
    expect(card('Kassenwart')).toBeDefined();
    expect(document.querySelectorAll('main button')).toHaveLength(0);
  });

  it('offers the actions on every own role, never on admin', async () => {
    await open({ held: { admin: [ME] } });
    const admin = card('Administration');
    expect(admin.textContent).toContain('Eingebaut – alle Rechte');
    expect(admin.querySelectorAll('button')).toHaveLength(0);
    const kasse = card('Kassenwart');
    expect([...kasse.querySelectorAll('button')].map((b) => b.getAttribute('aria-label'))).toEqual([
      'Funktion anpassen: Kassenwart',
      'Umbenennen: Kassenwart',
      'Löschen: Kassenwart',
    ]);
    for (const b of kasse.querySelectorAll('button')) expect(b.getAttribute('aria-disabled')).toBeNull();
    // Rename has its own icon, not the pencil of "Edit rights".
    const icon = (label: string) => button(kasse, label).querySelector('svg')?.getAttribute('class');
    expect(icon('Umbenennen: Kassenwart')).toContain('lucide-pencil-line');
    expect(icon('Umbenennen: Kassenwart')).not.toBe(icon('Funktion anpassen: Kassenwart'));
  });

  it('disables changing a role with rights one lacks, with the reason', async () => {
    await open({ held: { rollenwart: [ME], standwart: [ME] } });
    const kasse = card('Kassenwart');
    const reason = kasse.querySelector('p[id]:last-child')!;
    expect(reason.textContent).toContain('Diese Funktion hat Rechte, die du selbst nicht hast.');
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
    expect(dialog.textContent).toContain('2 Personen haben diese Funktion.');
    expect(dialog.textContent).toContain('verlieren ihre Rechte, wenn keine andere Funktion sie gibt');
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
    expect(dialog.textContent).toContain('1 Person hat diese Funktion.');
    expect(dialog.querySelector('[role="note"]')?.textContent).toContain('Du hast diese Funktion selbst');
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
    expect(dialog.querySelector('h2')?.textContent).toBe('Funktion löschen?');
    expect(dialogError(dialog)).toBe('');
  });
});

describe('errors', () => {
  it('says a role is gone after 404 and loads the list again', async () => {
    const { mock } = await open({ held: { admin: [ME] }, change: () => jsonResponse({ error: 'not_found' }, 404) });
    await click(button(card('Kassenwart'), 'Löschen: Kassenwart'));
    await flush();
    await click(button(openDialog(), 'Löschen'));
    await flush();
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(alertText()).toBe('Diese Funktion gibt es nicht mehr. Die Anzeige ist jetzt aktuell.');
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
      // A role with a removed module: rename, delete with an error.
      expect(card('Alt').textContent).toContain('kasse.buchen');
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
