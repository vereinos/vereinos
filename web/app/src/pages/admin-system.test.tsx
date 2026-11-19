import { afterEach, describe, expect, it } from 'vitest';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import { ADMIN_PATH } from '@/lib/admin';
import { AREAS, CHECK_IDS, CODES, LEVELS, SYSTEM_PATH } from '@/lib/system';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, stubApi } from '@/test/render';

const API = '/api/v1/system/health';
const SINCE = '2026-11-18T11:00:00Z';

function health(status: string, checks: { id: string; level: string; code: string; detail?: Record<string, string> }[], events: unknown[] = []) {
  return {
    status,
    checked_at: '2026-11-18T12:00:00Z',
    checks: checks.map((c) => ({ since: SINCE, detail: {}, ...c })),
    events,
  };
}

const ALL_OK = health('ok', [
  { id: 'backup', level: 'ok', code: 'ok', detail: { days: '0' } },
  { id: 'tls', level: 'ok', code: 'ok' },
  { id: 'disk', level: 'ok', code: 'ok', detail: { area: 'data', percent: '40', free_mib: '60000' } },
  { id: 'modules', level: 'ok', code: 'ok' },
  { id: 'core_update', level: 'unknown', code: 'update_not_configured' },
]);

const main = (c: HTMLElement) => c.querySelector('main')!;

async function open(body: unknown, status = 200, rights = rightsOnly('core.system.read')) {
  const mock = stubApi({ rights, routes: { [`GET ${API}`]: () => jsonResponse(body, status) } });
  const app = await renderApp({ path: SYSTEM_PATH });
  await flush();
  await flush();
  return { app, mock };
}

describe('system page', () => {
  afterEach(() => window.localStorage.clear());

  it('shows all well with symbol and text, and the unknown core update', async () => {
    const { app } = await open(ALL_OK);
    const m = main(app.container);
    expect(app.container.querySelector('h1')?.textContent).toBe('System');
    const status = m.querySelector('[data-system-status="ok"]')!;
    expect(status.textContent).toContain('Alles in Ordnung');
    expect(status.querySelector('svg')).not.toBeNull();
    const update = m.querySelector('[data-check="core_update"]')!;
    expect(update.getAttribute('data-level')).toBe('unknown');
    expect(update.textContent).toContain('VereinOS-Update – unbekannt');
    expect(update.textContent).toContain('noch nicht eingerichtet');
    expect(m.querySelector('[data-check="backup"]')?.textContent).toContain('Backup – in Ordnung');
    expect(m.textContent).toContain('Seit dem letzten Start ist nichts passiert.');
    expect(m.querySelector('a[href="/hilfe/system"]')).not.toBeNull();
  });

  it('shows a warning with its hint and link, and the error list', async () => {
    const body = health(
      'warn',
      [
        { id: 'backup', level: 'warn', code: 'backup_stale', detail: { days: '3' } },
        { id: 'tls', level: 'warn', code: 'tls_expiring', detail: { days: '10' } },
        { id: 'modules', level: 'warn', code: 'module_update', detail: { module: 'chat', version: '2026.11.3' } },
      ],
      [{ at: '2026-11-18T11:30:00Z', area: 'transport', code: 'structure_conflict' }],
    );
    const { app } = await open(body);
    const m = main(app.container);
    expect(m.querySelector('[data-system-status="warn"]')?.textContent).toContain('Warnung');
    const backup = m.querySelector('[data-check="backup"]')!;
    expect(backup.textContent).toContain('3 Tage alt');
    expect(backup.querySelector('a[href="/hilfe/backup#schluessel"]')).not.toBeNull();
    expect(m.querySelector('[data-check="tls"] a[href="/verwaltung/verein/domain"]')).not.toBeNull();
    const mod = m.querySelector('[data-check="modules"]')!;
    expect(mod.textContent).toContain('Module: chat – Warnung');
    expect(mod.querySelector('a[href="/verwaltung/module"]')).not.toBeNull();
    const events = m.querySelector('[data-system-events]')!;
    expect(events.textContent).toContain('Transport');
    expect(events.textContent).toContain('die aber nicht dieselbe ist');
  });

  it('shows an error and checks again on request', async () => {
    const down = health('error', [{ id: 'modules', level: 'error', code: 'module_down', detail: { module: 'imkerei' } }]);
    const { app, mock } = await open(down);
    const m = main(app.container);
    expect(m.querySelector('[data-system-status="error"]')?.textContent).toContain('Störung');
    expect(m.querySelector('[data-check="modules"]')?.getAttribute('data-level')).toBe('error');
    expect(m.textContent).toContain('Das Modul imkerei läuft nicht.');
    const button = [...m.querySelectorAll('button')].find((b) => b.textContent?.includes('Jetzt prüfen'))!;
    await click(button);
    await flush();
    expect(calls(mock)).toContain(`GET ${API}?refresh=1`);
    // Within the minute the core answers with the same report: say so.
    expect(m.querySelector('[data-refresh-note]')?.textContent).toBe('Gerade erst geprüft. Neu prüfen geht einmal pro Minute.');
    expect(button.getAttribute('aria-busy')).toBeNull();
  });

  it('says when a new check is done', async () => {
    let n = 0;
    const body = () => ({ ...ALL_OK, checked_at: n++ === 0 ? '2026-11-18T12:00:00Z' : '2026-11-18T12:05:00Z' });
    stubApi({ rights: rightsOnly('core.system.read'), routes: { [`GET ${API}`]: () => jsonResponse(body()) } });
    const app = await renderApp({ path: SYSTEM_PATH });
    await flush();
    await flush();
    const m = main(app.container);
    const button = [...m.querySelectorAll('button')].find((b) => b.textContent?.includes('Jetzt prüfen'))!;
    await click(button);
    await flush();
    expect(m.querySelector('[data-refresh-note]')?.textContent).toBe('Geprüft.');
  });

  it('shows the error list without gaps where a check would show a number or module', async () => {
    const at = '2026-11-18T11:30:00Z';
    const codes = [
      ['tls', 'tls_expiring'],
      ['modules', 'module_down'],
      ['disk', 'disk_low'],
      ['backup', 'backup_stale'],
      ['core_update', 'core_update_available'],
    ];
    const { app } = await open(health('ok', [], codes.map(([area, code]) => ({ at, area, code }))));
    const items = [...main(app.container).querySelectorAll('[data-system-events] li')].map((li) => li.textContent ?? '');
    expect(items).toHaveLength(codes.length);
    for (const text of items) {
      expect(text).not.toMatch(/\{\{|\s{2}|\s[.,%]/);
    }
    expect(items.join('|')).toContain('Ein Zertifikat lief bald ab.');
    expect(items.join('|')).toContain('Ein Modul lief nicht.');
    expect(items.join('|')).toContain('Der Speicherplatz wurde knapp.');
  });

  it('offers Later and Not now without a backup; Later reminds on the start page', async () => {
    const missing = health('warn', [{ id: 'backup', level: 'warn', code: 'backup_missing' }]);
    const { app } = await open(missing);
    const hint = main(app.container).querySelector('[data-backup-hint]')!;
    expect(hint.textContent).toContain('Noch kein Backup');
    const later = [...hint.querySelectorAll('button')].find((b) => b.textContent === 'Später')!;
    expect([...hint.querySelectorAll('button')].some((b) => b.textContent === 'Jetzt nicht')).toBe(true);
    await click(later);
    expect(main(app.container).querySelector('[data-backup-hint]')).toBeNull();

    const home = await renderApp({ path: ADMIN_PATH });
    await flush();
    await flush();
    const reminder = main(home.container).querySelector('[data-backup-reminder]')!;
    expect(reminder.textContent).toContain('Noch kein Backup');
    expect(main(home.container).textContent).toContain('Warnung – bitte ansehen');
    await click([...reminder.querySelectorAll('button')].find((b) => b.textContent === 'Jetzt nicht')!);
    expect(main(home.container).querySelector('[data-backup-reminder]')).toBeNull();
  });

  it('shows the page for missing rights on 403', async () => {
    const { app } = await open({ error: 'forbidden', rights: ['core.system.read'] }, 403);
    expectForbidden(app.container);
  });

  it('has a text for every code, level, check and area in de and en', () => {
    for (const locale of [de, en] as Record<string, any>[]) {
      for (const c of CODES) expect(locale.system.code[c], c).toBeTruthy();
      for (const l of LEVELS) expect(locale.system.level[l] && locale.system.status[l], l).toBeTruthy();
      for (const c of CHECK_IDS) expect(locale.system.check[c], c).toBeTruthy();
      for (const a of AREAS) expect(locale.system.area[a], a).toBeTruthy();
      // The error list has no details: its text for a code has no placeholder.
      for (const c of CODES) expect(locale.system.event[c] ?? locale.system.code[c], c).not.toContain('{{');
    }
  });
});
