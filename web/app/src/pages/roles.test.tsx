import { describe, expect, it } from 'vitest';
import { SOURCE_LANGUAGES } from '@/i18n';
import { click, expectForbidden, flush, idsOutsideDetails, jsonResponse } from '@/test/render';
import { renderMembersApp, stubMembersApi } from '@/test/members';
import { ADMIN, apiRole, CHAT, GROUPS, KASSE, rolesApi } from '@/test/roles';

const MODULE = apiRole('imker', 'Imker', ['core.members.read', 'imkerei.staende.lesen', 'imkerei.nachweise.drucken', 'kasse.buchen']);
const EMPTY = apiRole('neu', 'Neu');

function stub(list?: number) {
  const api = rolesApi({ roles: [ADMIN, KASSE, MODULE, EMPTY], list });
  return stubMembersApi({ override: (method, url) => api.handle(method, url) }).mock;
}

/** The text of an element without its "Details". */
function withoutDetails(e: Element | undefined): string {
  const c = e?.cloneNode(true) as Element | undefined;
  c?.querySelectorAll('details').forEach((d) => d.remove());
  return c?.textContent ?? '';
}

function card(root: Element, name: string): HTMLElement {
  const s = [...root.querySelectorAll<HTMLElement>('main section')].find((e) => e.querySelector('h2')?.textContent === name);
  if (!s) throw new Error(`no role "${name}"`);
  return s;
}

describe('roles page', () => {
  it('is in the navigation and lists every role with its rights', async () => {
    stub();
    const app = await renderMembersApp({ path: '/verwaltung' });
    await flush();
    const nav = [...app.container.querySelectorAll('nav a')].find((a) => a.textContent === 'Funktionen');
    expect(nav?.getAttribute('href')).toBe('/verwaltung/rollen');
    await click(nav!);
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Funktionen');
    expect(document.title).toBe('Funktionen – VereinOS');

    const admin = card(app.container, 'Administration');
    expect(admin.textContent).toContain('Eingebaut – alle Rechte');
    // The ID stands under "Details", folded at first.
    const adminIds = admin.querySelector<HTMLDetailsElement>('details[data-role-ids]')!;
    expect(adminIds.open).toBe(false);
    expect(adminIds.textContent).toContain('Kennung: admin');
    expect(admin.textContent).toContain('Alle Rechte, auch die künftig installierter Module');

    const kasse = card(app.container, 'Kassenwart');
    expect(kasse.textContent).not.toContain('Eingebaut');
    expect([...kasse.querySelectorAll('[data-rights] > li')].map((li) => li.textContent)).toEqual([
      'Mitglieder lesen',
      'Mitglieder ändern',
    ]);

    const module = card(app.container, 'Imker');
    const rights = [...module.querySelectorAll('[data-rights] > li')];
    expect(rights[0]?.textContent).toBe('Mitglieder lesen');
    // A module right by its name from the manifest with the module below; without a name, and for
    // a removed module, "Another right" with its own folded "Details" holding its ID.
    expect(rights[1]?.textContent).toBe('Stände und Völker ansehenImkerei');
    expect(withoutDetails(rights[2])).toBe('Weiteres Recht aus „Imkerei“ (Kennung unter „Details“)');
    expect(withoutDetails(rights[3])).toBe('Ein weiteres Recht (unter „Details“)');
    expect([...module.querySelectorAll('[data-rights] details')].map((d) => [(d as HTMLDetailsElement).open, d.querySelector('code')?.textContent])).toEqual([
      [false, 'imkerei.nachweise.drucken'],
      [false, 'kasse.buchen'],
    ]);
    const ids = module.querySelector<HTMLDetailsElement>('details[data-role-ids]')!;
    expect(ids.open).toBe(false);
    expect(ids.querySelector('summary')?.textContent).toBe('Details');
    expect([...ids.querySelectorAll('code')].map((c) => c.textContent)).toEqual([
      'imker',
      'core.members.read',
      'imkerei.staende.lesen',
      'imkerei.nachweise.drucken',
      'kasse.buchen',
    ]);
    expect(idsOutsideDetails(module, ['imker', 'core.members.read', 'imkerei.staende.lesen', 'imkerei.nachweise.drucken', 'kasse.buchen'])).toEqual([]);

    expect(card(app.container, 'Neu').textContent).toContain('Keine Rechte');
    const accounts = app.container.querySelector('main a[href="/verwaltung/konten"]')!;
    expect(accounts.textContent).toBe('Zu den Zugängen');
    // A touch target of 48 px, not just the line of text.
    expect(accounts.className.split(' ')).toContain('min-h-12');
    // Read only without core.roles.write: nothing to press, only links.
    expect(app.container.querySelectorAll('main button')).toHaveLength(0);
    expect(app.container.querySelector('main a[href="/hilfe/rollen"]')?.textContent).toContain('Hilfe: Funktionen anlegen und Rechte wählen');
  });

  it('tells two rights without a name apart, each with its own ID', async () => {
    const api = rolesApi({ roles: [ADMIN, apiRole('chat', 'Chat', ['chat.lesen', 'chat.schreiben'])], groups: [...GROUPS, CHAT] });
    stubMembersApi({ override: (method, url) => api.handle(method, url) });
    const app = await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    const rights = [...card(app.container, 'Chat').querySelectorAll('[data-rights] > li')];
    expect(rights.map((li) => [withoutDetails(li), li.querySelector('details[data-right-id] code')?.textContent])).toEqual([
      ['Weiteres Recht 1 von 2 aus „Chat“ (Kennung unter „Details“)', 'chat.lesen'],
      ['Weiteres Recht 2 von 2 aus „Chat“ (Kennung unter „Details“)', 'chat.schreiben'],
    ]);
  });

  it('says so without the right to read roles', async () => {
    stub(403);
    const app = await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    expectForbidden(app.container);
    expect(app.container.querySelectorAll('main section')).toHaveLength(0);
  });

  it('offers to try again after an error', async () => {
    let fail = true;
    const api = rolesApi({ roles: [KASSE] });
    stubMembersApi({
      override: (method, url) => (fail && url === '/api/v1/roles' ? jsonResponse({ error: 'internal' }, 500) : api.handle(method, url)),
    });
    const app = await renderMembersApp({ path: '/verwaltung/rollen' });
    await flush();
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('Die Funktionen konnten nicht geladen werden');
    fail = false;
    await click(app.container.querySelector('main button'));
    await flush();
    expect(card(app.container, 'Kassenwart')).toBeDefined();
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
      const api = rolesApi({ roles: [ADMIN, KASSE, MODULE, EMPTY], held: { admin: ['acc-1'], kassenwart: ['acc-2'] } });
      stubMembersApi({
        override: (method, url) => {
          if (url === '/api/v1/accounts') {
            return jsonResponse({
              accounts: [
                { id: 'acc-1', display_name: 'A', created_at: '2026-10-01T08:00:00Z', member_id: null, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] },
                { id: 'acc-2', display_name: 'B', created_at: '2026-10-01T08:00:00Z', member_id: null, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] },
                { id: 'acc-3', display_name: 'C', created_at: '2026-10-01T08:00:00Z', member_id: null, status: 'active', disabled_at: null, disabled_reason: null, locked_roles: [] },
              ],
            });
          }
          if (url === '/api/v1/accounts/invites') return jsonResponse({ invites: [] });
          return api.handle(method, url);
        },
      });
      const roles = await renderMembersApp({ path: '/verwaltung/rollen', language, i18nOptions });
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
      expect(roles.text()).toContain(language === 'de' ? 'Alle Rechte' : 'All rights');
      expect(accounts.text()).toContain(language === 'de' ? 'Keine Funktion' : 'No role');
    });
  }
});
