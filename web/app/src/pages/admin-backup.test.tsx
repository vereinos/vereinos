import { act } from 'react';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { SOURCE_LANGUAGES } from '@/i18n';
import { BACKUP_PATH, identityFile, identityFileName, keyTail } from '@/lib/backup';
import { PHONE, setDevice } from '@/test/media';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, stubApi, warmUp } from '@/test/render';

const API = '/api/v1/system/backup';
const IDENTITY = 'AGE-SECRET-KEY-PQ-1QQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQX7K2';
const PAIR = { identity: IDENTITY, recipient: 'age1pq1' + 'q'.repeat(60), created: '2026-11-19T10:00:00Z' };

const part = (p: string, over: Record<string, unknown> = {}) => ({
  part: p,
  last_ok: '2026-11-19T03:15:00Z',
  last_run: '2026-11-19T03:15:00Z',
  result: 'ok',
  code: '',
  age_hours: 5,
  warning: false,
  ...over,
});
const report = (over: Record<string, unknown> = {}) => ({ level: 'ok', key: 'ok', supervisor: 'ok', grace: false, parts: [part('core'), part('imkerei')], ...over });
const OFF = report({
  level: 'off',
  key: 'missing',
  parts: [part('core', { last_ok: null, last_run: null, result: '', age_hours: null })],
});

const main = () => document.querySelector('main')!;
function button(root: ParentNode, text: string): HTMLElement {
  const b = [...root.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}" in ${root.textContent}`);
  return b as HTMLElement;
}
function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].find((e) => e.open);
  if (!d) throw new Error('no open dialog');
  return d;
}
async function settle() {
  await flush();
  await flush();
  await flush();
}

/** Every value in localStorage and sessionStorage. */
function stored(): string[] {
  const out: string[] = [];
  for (const s of [window.localStorage, window.sessionStorage]) {
    for (let i = 0; i < s.length; i++) out.push(`${s.key(i)}=${s.getItem(s.key(i)!)}`);
  }
  return out;
}

beforeAll(async () => {
  stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(report()) } });
  await warmUp(BACKUP_PATH);
});

afterEach(() => {
  window.localStorage.clear();
  window.sessionStorage.clear();
});

describe('backup page', () => {
  it('shows each part with its state and age, without a banner when all is well', async () => {
    stubApi({
      rights: rightsOnly('core.system.read'),
      routes: {
        [`GET ${API}`]: () =>
          jsonResponse(report({ parts: [part('core', { age_hours: 0 }), part('chor', { age_hours: 50 }), part('kasse', { last_ok: null, last_run: null, result: '', age_hours: null })] })),
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(document.querySelector('h1')?.textContent).toBe('Backup');
    expect(main().querySelector('[data-backup-level="ok"]')?.textContent).toContain('Backups sind aktuell');
    expect(main().querySelector('[data-backup-banner]')).toBeNull();
    const row = (p: string) => main().querySelector(`[data-backup-part="${p}"]`)!;
    expect(row('core').textContent).toContain('Kern');
    expect(row('core').textContent).toContain('OK');
    expect(row('core').textContent).toContain('unter 1 Stunde');
    expect(row('chor').textContent).toContain('2 Tage');
    expect(row('kasse').textContent).toContain('Noch keins');
    expect(main().querySelector('a[href="/hilfe/backup"]')).not.toBeNull();
    // Reading only: nothing to set up.
    expect(main().querySelector('[data-backup-setup]')).toBeNull();
  });

  it('warns with a banner and names the failed run', async () => {
    stubApi({
      rights: rightsOnly('core.system.read'),
      routes: {
        [`GET ${API}`]: () =>
          jsonResponse(report({ level: 'warning', parts: [part('core', { result: 'failed', code: 'locked', warning: true, age_hours: 49 }), part('imkerei', { result: 'failed', code: 'something_new', warning: true })] })),
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const banner = main().querySelector('[data-backup-banner="warning"]');
    expect(banner?.textContent).toContain('Ein Backup fehlt');
    expect(banner?.textContent).toContain('48 Stunden');
    expect(main().querySelector('[data-backup-part="core"]')?.textContent).toContain('Fehler: lief schon');
    expect(main().querySelector('[data-backup-part="core"]')?.textContent).toContain('2 Tage');
    expect(main().querySelector('[data-backup-part="imkerei"]')?.textContent).toContain('Fehler: Grund im Journal des Servers');
  });

  it('shows the banner while backups are off; an unusable key file needs the server, not the assistant', async () => {
    stubApi({ routes: { [`GET ${API}`]: () => jsonResponse({ ...OFF, key: 'unreadable' }) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const banner = main().querySelector('[data-backup-banner="off"]');
    expect(banner?.textContent).toContain('Backups sind aus');
    expect(banner?.textContent).toContain('sudo chmod 644');
    expect(main().querySelector('[data-backup-setup]')).toBeNull();
  });

  it('sets up the key: the identity stays in the assistant, the last 4 characters confirm it, then the core takes the public key', async () => {
    let installed = false;
    const mock = stubApi({
      routes: {
        [`GET ${API}`]: () => jsonResponse(installed ? report({ grace: true }) : OFF),
        [`POST ${API}/keygen`]: () => jsonResponse(PAIR),
        [`POST ${API}/recipient`]: () => {
          installed = true;
          return jsonResponse({}, 202);
        },
      },
    });
    const print = vi.fn();
    vi.stubGlobal('print', print);
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(button(main(), 'Backup einrichten'));
    let dialog = openDialog();
    expect(dialog.textContent).toContain('Jetzt nicht');
    expect(dialog.textContent).toContain('Später');
    await click(button(dialog, 'Weiter'));
    await click(dialog.querySelector('[data-backup-generate]'));
    await settle();
    dialog = openDialog();
    expect(dialog.querySelector('[data-backup-identity]')?.textContent).toBe(IDENTITY);
    expect(dialog.querySelector('[role="alert"]')?.textContent).toContain('verloren, wenn du dieses Fenster schließt');
    // The print view holds the key line only, outside the page.
    const sheet = document.body.querySelector(':scope > [data-print-backup-key]');
    expect(sheet?.textContent).toContain(IDENTITY);
    expect(sheet?.textContent).not.toContain(PAIR.recipient);
    await click(button(dialog, 'Drucken'));
    expect(print).toHaveBeenCalledOnce();
    expect(stored().some((s) => s.includes('AGE-SECRET'))).toBe(false);

    await click(button(dialog, 'Weiter'));
    const field = dialog.querySelector('input')!;
    await act(async () => {
      const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
      set.call(field, 'abcd');
      field.dispatchEvent(new Event('input', { bubbles: true }));
    });
    await act(async () => dialog.querySelector('form')!.requestSubmit());
    expect(dialog.textContent).toContain('Die Zeichen passen nicht');
    await act(async () => {
      const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
      set.call(field, keyTail(IDENTITY).toLowerCase());
      field.dispatchEvent(new Event('input', { bubbles: true }));
    });
    await act(async () => dialog.querySelector('form')!.requestSubmit());
    expect(calls(mock).some((c) => c === `POST ${API}/recipient`)).toBe(false);

    await click(dialog.querySelector('[data-backup-enter]'));
    await settle();
    await settle();
    const body = mock.mock.calls.find(([url, init]) => String(url) === `${API}/recipient` && init?.method === 'POST')?.[1]?.body;
    expect(JSON.parse(String(body))).toEqual({ recipient: PAIR.recipient });
    expect(dialog.querySelector('[data-backup-install="done"]')?.textContent).toContain('Fertig');
    expect(dialog.textContent).not.toContain(IDENTITY);
    expect(stored().some((s) => s.includes('AGE-SECRET'))).toBe(false);
    await click(button(dialog, 'Fertig'));
    await settle();
    expect(main().querySelector('[data-backup-banner]')).toBeNull();
    expect(document.querySelector('[data-print-backup-key]')).toBeNull();
  });

  it('sends nothing when the assistant closes before "Enter", and drops the identity', async () => {
    const mock = stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(OFF), [`POST ${API}/keygen`]: () => jsonResponse(PAIR) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(button(main(), 'Backup einrichten'));
    await click(button(openDialog(), 'Weiter'));
    await click(openDialog().querySelector('[data-backup-generate]'));
    await settle();
    await act(async () => {
      openDialog().dispatchEvent(new Event('cancel', { cancelable: true }));
    });
    expect([...document.querySelectorAll('dialog')].some((d) => d.open)).toBe(false);
    expect(document.body.textContent).not.toContain(IDENTITY);
    expect(calls(mock).filter((c) => c.startsWith('POST'))).toEqual([`POST ${API}/keygen`]);
    // Opened again, it starts from the beginning without the old key.
    await click(button(main(), 'Backup einrichten'));
    expect(openDialog().textContent).not.toContain(IDENTITY);
  });

  it('on a phone reads freely but locks "Set up"', async () => {
    setDevice(PHONE);
    stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(OFF) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(main().querySelector('[data-desktop-only="backup"]')?.textContent).toContain('Bitte am Computer erledigen');
    expect(main().querySelector('[data-backup-banner="off"]')).not.toBeNull();
    expect(main().querySelector('[data-backup-part="core"]')).not.toBeNull();
    expect(main().querySelector('[data-backup-setup]')).toBeNull();
  });

  it('is forbidden without core.system.read or core.modules.manage', async () => {
    const mock = stubApi({ rights: rightsOnly('core.members.read') });
    const app = await renderApp({ path: BACKUP_PATH });
    await settle();
    expectForbidden(app.container);
    expect(calls(mock).some((c) => c.includes(API))).toBe(false);
  });

  for (const language of SOURCE_LANGUAGES) {
    it(`renders every step in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      stubApi({ routes: { [`GET ${API}`]: () => jsonResponse({ ...OFF, parts: [...OFF.parts, part('chor', { result: 'failed', code: 'no_recipients', warning: true })] }), [`POST ${API}/keygen`]: () => jsonResponse(PAIR) } });
      await renderApp({
        path: BACKUP_PATH,
        settings: { scheme: 'system', language },
        i18nOptions: {
          fallbackLng: false,
          parseMissingKeyHandler: (key: string) => {
            missing.push(key);
            return key;
          },
        },
      });
      await settle();
      await click(main().querySelector('[data-backup-setup]'));
      await click(openDialog().querySelectorAll('button')[2]!);
      await click(openDialog().querySelector('[data-backup-generate]'));
      await settle();
      expect(missing).toEqual([]);
    });
  }
});

describe('backup reminder on the start page', () => {
  it('offers the assistant while backups are off, until "Not now"', async () => {
    stubApi({ rights: rightsOnly('core.modules.manage'), routes: { [`GET ${API}`]: () => jsonResponse(OFF) } });
    await renderApp({ path: '/verwaltung' });
    await settle();
    const card = main().querySelector('[data-backup-reminder]');
    expect(card?.textContent).toContain('Noch keine Backups');
    expect(card?.querySelector(`a[href="${BACKUP_PATH}"]`)?.textContent).toBe('Backup einrichten');
    expect(main().querySelector(`a[href="${BACKUP_PATH}"][class]`)).not.toBeNull();
    await click(button(card!, 'Jetzt nicht'));
    expect(main().querySelector('[data-backup-reminder]')).toBeNull();
    expect(stored()).toContain('vos.backupReminder.dismissed=1');
  });

  it('shows no card when backups run', async () => {
    stubApi({ rights: rightsOnly('core.modules.manage'), routes: { [`GET ${API}`]: () => jsonResponse(report()) } });
    await renderApp({ path: '/verwaltung' });
    await settle();
    expect(main().querySelector('[data-backup-reminder]')).toBeNull();
    // The tile is there for whoever may read the state.
    expect(main().querySelector(`a[href="${BACKUP_PATH}"]`)?.textContent).toContain('Backup');
  });
});

describe('identity file', () => {
  it('has the date in its name and the key with a comment', () => {
    expect(identityFileName(PAIR.created)).toBe('vereinos-backup-identitaet-2026-11-19.txt');
    expect(identityFile(PAIR)).toBe(`# VereinOS backup identity, created: 2026-11-19T10:00:00Z\n${IDENTITY}\n`);
  });
});
