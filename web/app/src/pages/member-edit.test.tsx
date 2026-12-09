import { describe, expect, it, vi } from 'vitest';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import { click, expectForbidden, flush, jsonResponse } from '@/test/render';
import {
  apiMember,
  byText,
  memberRequests,
  renderMembersApp,
  requests,
  stubMembersApi,
  type,
  type ApiMember,
} from '@/test/members';

function input(root: Element, name: string) {
  return root.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
}

function describedBy(el: HTMLElement) {
  return document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent;
}

function body(mock: ReturnType<typeof stubMembersApi>['mock'], method: string, path: string) {
  const call = mock.mock.calls.find(([url, init]) => init?.method === method && String(url) === path);
  return call ? (JSON.parse(String(call[1]?.body)) as unknown) : undefined;
}

function live(root: Element) {
  return [...root.querySelectorAll('main [aria-live]')].map((e) => e.textContent).join(' ');
}

describe('new member', () => {
  it('marks empty fields as required without asking the core', async () => {
    const { mock } = stubMembersApi();
    const app = await renderMembersApp({ path: '/verwaltung/personen/neu' });
    await flush();
    expect(document.activeElement).toBe(app.container.querySelector('h1'));
    expect(input(app.container, 'joined_on').type).toBe('date');
    await type(input(app.container, 'joined_on'), '');
    await click(byText(app.container, 'button', 'Anlegen'));

    for (const name of ['given_name', 'family_name', 'joined_on']) {
      const el = input(app.container, name);
      expect(el.required, name).toBe(true);
      expect(el.getAttribute('aria-invalid'), name).toBe('true');
      expect(describedBy(el), name).toBe('Bitte fülle dieses Feld aus.');
    }
    expect(document.activeElement).toBe(input(app.container, 'given_name'));
    expect(live(app.container)).toContain('Bitte prüfe die markierten Felder.');
    expect(memberRequests(mock)).toEqual([]);
  });

  it('keeps the browser from suggesting or storing names', async () => {
    stubMembersApi();
    const app = await renderMembersApp({ path: '/verwaltung/personen/neu' });
    await flush();
    for (const name of ['given_name', 'family_name']) {
      expect(input(app.container, name).getAttribute('autocomplete')).toBe('off');
      expect(input(app.container, name).getAttribute('spellcheck')).toBe('false');
    }
  });

  it('shows the field error code of the core at the field and focuses it', async () => {
    stubMembersApi({
      override: (method, url) =>
        method === 'POST' && url === '/api/v1/members'
          ? jsonResponse({ error: 'invalid', fields: { family_name: 'invalid_chars' } }, 400)
          : undefined,
    });
    const app = await renderMembersApp({ path: '/verwaltung/personen/neu' });
    await flush();
    await type(input(app.container, 'given_name'), 'Ada');
    await type(input(app.container, 'family_name'), '​');
    await click(byText(app.container, 'button', 'Anlegen'));
    await flush();

    const family = input(app.container, 'family_name');
    expect(family.getAttribute('aria-invalid')).toBe('true');
    expect(describedBy(family)).toBe(
      'Der Name braucht mindestens einen Buchstaben. Hast du ihn aus anderem Text kopiert? Dann leere das Feld und tippe den Namen neu ein, damit keine unsichtbaren Zeichen mitkommen.',
    );
    expect(document.activeElement).toBe(family);
    expect(input(app.container, 'given_name').getAttribute('aria-invalid')).toBeNull();
    expect(input(app.container, 'given_name').value).toBe('Ada');
  });

  it.each([
    ['too_long', 'Höchstens 100 Zeichen.'],
    ['invalid_date', 'Bitte gib ein gültiges Datum ein.'],
    ['after_left', 'Der Eintritt darf nicht nach dem Austritt liegen.'],
    ['something_new', 'Bitte prüfe diese Eingabe.'],
  ])('has a text for the field code %s', async (code, text) => {
    stubMembersApi({
      override: (method) =>
        method === 'POST' ? jsonResponse({ error: 'invalid', fields: { joined_on: code } }, 400) : undefined,
    });
    const app = await renderMembersApp({ path: '/verwaltung/personen/neu' });
    await flush();
    await type(input(app.container, 'given_name'), 'Ada');
    await type(input(app.container, 'family_name'), 'Lovelace');
    await click(byText(app.container, 'button', 'Anlegen'));
    await flush();
    expect(describedBy(input(app.container, 'joined_on'))).toBe(text);
  });

  it('goes to the new person page and says "Mitglied angelegt"', async () => {
    const { mock } = stubMembersApi();
    const app = await renderMembersApp({ path: '/verwaltung/personen/neu' });
    await flush();
    await type(input(app.container, 'given_name'), 'Ada');
    await type(input(app.container, 'family_name'), 'Lovelace');
    await type(input(app.container, 'joined_on'), '2021-04-01');
    await click(byText(app.container, 'button', 'Anlegen'));
    await flush();
    await flush();

    expect(body(mock, 'POST', '/api/v1/members')).toEqual({
      given_name: 'Ada',
      family_name: 'Lovelace',
      joined_on: '2021-04-01',
    });
    expect(app.current().pathname).toMatch(/^\/verwaltung\/personen\/[0-9a-f-]{36}$/);
    expect(byText(app.container, '[role="status"]', 'Mitglied angelegt.')).toBeTruthy();
    expect(app.container.querySelector('h1')?.textContent).toBe('Ada Lovelace');
    expect(app.text()).toContain('Mitglied seit 01.04.2021');
    // The notice is gone from the history entry, so a reload does not repeat it.
    expect(app.current().state).toBeNull();
  });

  it('keeps the input on 403 and says why', async () => {
    stubMembersApi({
      override: (method) => (method === 'POST' ? jsonResponse({ error: 'forbidden' }, 403) : undefined),
    });
    const app = await renderMembersApp({ path: '/verwaltung/personen/neu' });
    await flush();
    await type(input(app.container, 'given_name'), 'Ada');
    await type(input(app.container, 'family_name'), 'Lovelace');
    await click(byText(app.container, 'button', 'Anlegen'));
    await flush();
    expect(live(app.container)).toContain('Keine Berechtigung zum Ändern');
    expect(input(app.container, 'family_name').value).toBe('Lovelace');
    expect(app.current().pathname).toBe('/verwaltung/personen/neu');
  });

  it('"Abbrechen" leads back to the list', async () => {
    stubMembersApi();
    const app = await renderMembersApp({ path: '/verwaltung/personen/neu' });
    await flush();
    expect(byText(app.container, 'main a', 'Abbrechen').getAttribute('href')).toBe('/verwaltung/personen');
  });
});

describe('edit member', () => {
  it('sends only the changed fields; "Speichern" is disabled without a change', async () => {
    const m = apiMember('Ada', 'Lovelace', { joined_on: '2021-04-01' });
    const { mock } = stubMembersApi({ members: [m] });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    expect(input(app.container, 'given_name').value).toBe('Ada');
    const save = byText<HTMLButtonElement>(app.container, 'button', 'Speichern');
    expect(save.getAttribute('aria-disabled')).toBe('true');
    await click(save);
    expect(memberRequests(mock).filter((r) => r.startsWith('PATCH'))).toEqual([]);

    await type(input(app.container, 'family_name'), 'Byron');
    expect(save.getAttribute('aria-disabled')).toBeNull();
    save.focus();
    await click(save);
    await flush();
    expect(body(mock, 'PATCH', `/api/v1/members/${m.id}`)).toEqual({ family_name: 'Byron' });
    expect(live(app.container)).toContain('Änderungen gespeichert.');
    expect(save.getAttribute('aria-disabled')).toBe('true');
    // Not disabled, so the button keeps the keyboard focus after saving.
    expect(save.disabled).toBe(false);
    expect(document.activeElement).toBe(save);
  });

  it('shows "Mitglied nicht gefunden" with a link to the list on 404', async () => {
    stubMembersApi();
    const app = await renderMembersApp({ path: '/verwaltung/personen/00000000-0000-4000-8000-00000000dead' });
    await flush();
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('Mitglied nicht gefunden');
    expect(byText(app.container, 'main a', 'Zur Mitgliederliste').getAttribute('href')).toBe('/verwaltung/personen');
  });

  it('explains a missing permission on load, without error colours', async () => {
    const m = apiMember('Ada', 'Lovelace');
    stubMembersApi({
      members: [m],
      override: (method, url) =>
        method === 'GET' && url.startsWith('/api/v1/members') ? jsonResponse({ error: 'forbidden' }, 403) : undefined,
    });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    expectForbidden(app.container);
    expect(app.container.querySelector('form')).toBeNull();
  });

  it('keeps the input on 403 when saving', async () => {
    const m = apiMember('Ada', 'Lovelace');
    stubMembersApi({
      members: [m],
      override: (method) => (method === 'PATCH' ? jsonResponse({ error: 'forbidden' }, 403) : undefined),
    });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    await type(input(app.container, 'given_name'), 'Augusta Ada');
    await click(byText(app.container, 'button', 'Speichern'));
    await flush();
    expect(live(app.container)).toContain('Keine Berechtigung zum Ändern');
    expect(input(app.container, 'given_name').value).toBe('Augusta Ada');
  });

  it('shows the load error with "try again"', async () => {
    const m = apiMember('Ada', 'Lovelace');
    let fail = true;
    stubMembersApi({
      members: [m],
      override: (method, url) =>
        fail && method === 'GET' && url.startsWith('/api/v1/members') ? Promise.reject(new TypeError('offline')) : undefined,
    });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain(
      'Das Mitglied konnte nicht geladen werden',
    );
    fail = false;
    await click(byText(app.container, 'button', 'Erneut versuchen'));
    await flush();
    expect(input(app.container, 'given_name').value).toBe('Ada');
  });

  it('"Abbrechen" returns to the filter the person came from', async () => {
    const m = apiMember('Carl', 'Weg', { left_on: '2025-06-30' });
    stubMembersApi({ members: [m] });
    const app = await renderMembersApp({ path: '/verwaltung/personen?status=left' });
    await flush();
    await click(app.container.querySelector('main li[data-person] a'));
    await flush();
    expect(byText(app.container, 'main a', 'Abbrechen').getAttribute('href')).toBe('/verwaltung/personen?status=left');
  });
});

describe('leaving', () => {
  it('records the date, then shows the status and until when the data is kept', async () => {
    const m = apiMember('Ada', 'Lovelace', { joined_on: '2021-04-01' });
    const { mock } = stubMembersApi({ members: [m] });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    const section = byText(app.container, 'section', 'Austrittsdatum');
    expect(section.textContent).toContain('automatisch und endgültig gelöscht');
    expect(app.text()).not.toContain('Gespeichert bis einschließlich');

    await type(input(app.container, 'left_on'), '2025-06-30');
    await click(byText(section, 'button', 'Austritt erfassen'));
    await flush();

    expect(body(mock, 'POST', `/api/v1/members/${m.id}/leave`)).toEqual({ left_on: '2025-06-30' });
    const summary = app.container.querySelector('section[aria-label="Mitgliedschaft"]')!;
    expect(summary.textContent).toContain('Ausgetreten');
    expect(summary.textContent).toContain('Ausgetreten am 30.06.2025');
    expect(summary.textContent).toContain(
      'Gespeichert bis einschließlich 31.12.2035, danach automatisch und endgültig gelöscht.',
    );
    expect(live(app.container)).not.toMatch(/gespeichert\. Gespeichert/i);
    expect(live(app.container)).toContain(
      'Austritt gespeichert. Die Daten werden bis einschließlich 31.12.2035 aufbewahrt und danach automatisch und endgültig gelöscht.',
    );
    expect(byText(section, 'button', 'Austrittsdatum ändern')).toBeTruthy();
  });

  it('a leaving date in the future keeps the member active', async () => {
    const m = apiMember('Ada', 'Lovelace');
    stubMembersApi({ members: [m] });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    await type(input(app.container, 'left_on'), '2026-12-31');
    await click(byText(app.container, 'button', 'Austritt erfassen'));
    await flush();
    const summary = app.container.querySelector('section[aria-label="Mitgliedschaft"]')!;
    expect(summary.textContent).toContain('Aktiv');
    expect(summary.textContent).toContain('Austritt zum 31.12.2026');
    expect(summary.textContent).toContain('Gespeichert bis einschließlich 31.12.2036');
  });

  it('shows before_joined at the field', async () => {
    const m = apiMember('Ada', 'Lovelace', { joined_on: '2021-04-01' });
    stubMembersApi({ members: [m] });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    await type(input(app.container, 'left_on'), '2020-01-01');
    await click(byText(app.container, 'button', 'Austritt erfassen'));
    await flush();
    const leftOn = input(app.container, 'left_on');
    expect(leftOn.getAttribute('aria-invalid')).toBe('true');
    expect(describedBy(leftOn)).toBe('Der Austritt darf nicht vor dem Eintritt liegen.');
    expect(document.activeElement).toBe(leftOn);
  });

  it('asks for a date before recording', async () => {
    const m = apiMember('Ada', 'Lovelace');
    const { mock } = stubMembersApi({ members: [m] });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    await click(byText(app.container, 'button', 'Austritt erfassen'));
    expect(input(app.container, 'left_on').getAttribute('aria-invalid')).toBe('true');
    expect(requests(mock).some((r) => r.endsWith('/leave'))).toBe(false);
  });

  it('changes an existing leaving date and keeps unsaved form input', async () => {
    const m = apiMember('Ada', 'Lovelace', { left_on: '2026-12-31' });
    const { mock } = stubMembersApi({ members: [m] });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    expect(input(app.container, 'left_on').value).toBe('2026-12-31');
    const change = byText(app.container, 'button', 'Austrittsdatum ändern');
    expect(change.getAttribute('aria-disabled')).toBe('true');

    await type(input(app.container, 'given_name'), 'Augusta');
    await type(input(app.container, 'left_on'), '2027-03-31');
    await click(change);
    await flush();
    expect(body(mock, 'POST', `/api/v1/members/${m.id}/leave`)).toEqual({ left_on: '2027-03-31' });
    expect(app.text()).toContain('Austritt zum 31.03.2027');
    expect(input(app.container, 'given_name').value).toBe('Augusta');
  });
});

describe('leaving refused for the account roles', () => {
  it('says why on 403 forbidden and keeps the date', async () => {
    const m = apiMember('Ada', 'Lovelace');
    stubMembersApi({
      members: [m],
      override: (method, url) =>
        method === 'POST' && url.endsWith('/leave') ? jsonResponse({ error: 'forbidden' }, 403) : undefined,
    });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    const section = byText(app.container, 'section', 'Austrittsdatum');
    await type(input(app.container, 'left_on'), '2026-12-31');
    await click(byText(section, 'button', 'Austritt erfassen'));
    await flush();
    const message = section.querySelector('[aria-live]')?.textContent ?? '';
    expect(message).toBe(de.members.leave.forbidden);
    expect(message).not.toBe(de.members.form.forbidden);
    expect(input(app.container, 'left_on').value).toBe('2026-12-31');
    expect(app.text()).not.toContain('Austritt zum');
  });

  it('has the text in de and en', () => {
    expect(de.members.leave.forbidden).toContain('Funktionen, die du nicht entziehen darfst');
    expect(en.members.leave.forbidden).toContain('roles you may not withdraw');
  });
});

describe('leaving refused for the last administrator', () => {
  it('says why on 409 last_admin and keeps the date', async () => {
    const m = apiMember('Ada', 'Lovelace');
    stubMembersApi({
      members: [m],
      override: (method, url) =>
        method === 'POST' && url.endsWith('/leave') ? jsonResponse({ error: 'last_admin' }, 409) : undefined,
    });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    const section = byText(app.container, 'section', 'Austrittsdatum');
    await type(input(app.container, 'left_on'), '2026-12-31');
    await click(byText(section, 'button', 'Austritt erfassen'));
    await flush();
    const message = section.querySelector('[aria-live]')?.textContent ?? '';
    expect(message).toBe(de.members.leave.lastAdmin);
    expect(input(app.container, 'left_on').value).toBe('2026-12-31');
    expect(app.text()).not.toContain('Austritt zum');
  });

  it('has the text in de and en', () => {
    expect(de.members.leave.lastAdmin).toContain('letzte mit Administration');
    expect(en.members.leave.lastAdmin).toContain('last one with administration');
  });
});

describe('cancelling a leaving', () => {
  function openDialog(): HTMLDialogElement {
    const d = [...document.querySelectorAll('dialog')].find((e) => e.open);
    if (!d) throw new Error('no open dialog');
    return d;
  }

  async function openPage(
    left_on: string | null,
    override?: NonNullable<Parameters<typeof stubMembersApi>[0]>['override'],
    { account = false } = {},
  ) {
    const m = apiMember('Ada', 'Lovelace', { left_on });
    // With account: the account API names an account of the member.
    const accounts = (method: string, url: string) => {
      if (!account || method !== 'GET') return undefined;
      if (url === '/api/v1/accounts') {
        return jsonResponse({
          accounts: [
            {
              id: 'acc-1',
              display_name: 'Kassenwart',
              created_at: '2026-10-01T09:00:00Z',
              member_id: m.id,
              status: 'active',
              disabled_at: null,
              disabled_reason: null,
              locked_roles: [],
              member_left_on: left_on,
            },
          ],
        });
      }
      if (url === '/api/v1/accounts/invites') return jsonResponse({ invites: [] });
      return undefined;
    };
    const api = stubMembersApi({
      members: [m],
      override: (method, url, init) => override?.(method, url, init) ?? accounts(method, url),
    });
    const app = await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    const section = byText(app.container, 'section', 'Austrittsdatum');
    return { ...api, app, m, section };
  }

  const cancelButton = (section: Element) =>
    [...section.querySelectorAll('button')].find((b) => b.textContent === 'Austritt zurücknehmen') ?? null;

  it('asks first with the focus on "Abbrechen", then removes the date', async () => {
    const { app, m, mock, section } = await openPage('2026-12-31');
    await click(cancelButton(section));
    const dialog = openDialog();
    expect(dialog.textContent).toContain('Der Austritt zum 31.12.2026 wird gelöscht. Die Person bleibt Mitglied.');
    expect(dialog.textContent).not.toContain('Zugang');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    expect(dialog.contains(document.activeElement)).toBe(true);

    await click(byText(dialog, 'button', 'Zurücknehmen'));
    await flush();
    expect(requests(mock)).toContain(`DELETE /api/v1/members/${m.id}/leave`);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(live(app.container)).toContain('Austritt zurückgenommen.');
    expect(input(app.container, 'left_on').value).toBe('');
    expect(cancelButton(section)).toBeNull();
    expect(app.text()).not.toContain('Austritt zum');
    expect(document.activeElement?.textContent).toBe('Austritt');
  });

  it('names the account in the question when the member has one', async () => {
    const { section } = await openPage('2026-12-31', undefined, { account: true });
    await click(cancelButton(section));
    expect(openDialog().textContent).toContain(de.members.leave.cancelTextAccount.replace('{{date}}', '31.12.2026'));
    expect(openDialog().textContent).toContain('Zugang bleibt aktiv');
  });

  it('waits for the account lookup before it asks', async () => {
    // The account API answers only when released, then with an account.
    const ref: { id?: string } = {};
    let release = () => {};
    const loaded = new Promise<void>((r) => (release = r));
    const { m, section } = await openPage('2026-12-31', (method, url) => {
      if (method !== 'GET') return undefined;
      if (url === '/api/v1/accounts/invites') return loaded.then(() => jsonResponse({ invites: [] }));
      if (url !== '/api/v1/accounts') return undefined;
      return loaded.then(() =>
        jsonResponse({
          accounts: [
            {
              id: 'acc-1',
              display_name: 'Kassenwart',
              created_at: '2026-10-01T09:00:00Z',
              member_id: ref.id,
              status: 'active',
              disabled_at: null,
              disabled_reason: null,
              locked_roles: [],
              member_left_on: '2026-12-31',
            },
          ],
        }),
      );
    });
    ref.id = m.id;
    const button = cancelButton(section)!;
    expect(button.getAttribute('aria-disabled')).toBe('true');
    button.focus();
    await click(button);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(document.activeElement).toBe(button);

    release();
    await flush();
    await flush();
    expect(cancelButton(section)!.hasAttribute('aria-disabled')).toBe(false);
    await click(cancelButton(section));
    expect(openDialog().textContent).toContain(de.members.leave.cancelTextAccount.replace('{{date}}', '31.12.2026'));
  });

  it.each([
    ['without the right to read accounts', 403],
    ['when the account lookup fails', 500],
  ])('asks neutrally %s', async (_, code) => {
    const { section } = await openPage('2026-12-31', (method, url) =>
      method === 'GET' && url.startsWith('/api/v1/accounts') ? jsonResponse({ error: code === 403 ? 'forbidden' : 'internal' }, code) : undefined,
    );
    expect(cancelButton(section)!.hasAttribute('aria-disabled')).toBe(false);
    await click(cancelButton(section));
    expect(openDialog().textContent).toContain(de.members.leave.cancelText.replace('{{date}}', '31.12.2026'));
    expect(openDialog().textContent).not.toContain('Zugang');
  });

  it('changes nothing when "Abbrechen" is chosen', async () => {
    const { mock, section } = await openPage('2026-12-31');
    cancelButton(section)!.focus();
    await click(cancelButton(section));
    await click(byText(openDialog(), 'button', 'Abbrechen'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(requests(mock).some((r) => r.startsWith('DELETE'))).toBe(false);
    expect(document.activeElement).toBe(cancelButton(section));
  });

  it('says why on 403 and keeps the date', async () => {
    const { app, section } = await openPage('2026-12-31', (method, url) =>
      method === 'DELETE' && url.endsWith('/leave') ? jsonResponse({ error: 'forbidden' }, 403) : undefined,
    );
    await click(cancelButton(section));
    await click(byText(openDialog(), 'button', 'Zurücknehmen'));
    await flush();
    expect(section.querySelector('[aria-live]')?.textContent).toBe(de.members.leave.cancelForbidden);
    expect(input(app.container, 'left_on').value).toBe('2026-12-31');
    expect(cancelButton(section)).toBeTruthy();
  });

  it('says so on 409 member_left and loads the member again', async () => {
    // The reload after the 409 answers only when released.
    const ref: { id?: string; db?: Map<string, ApiMember> } = {};
    let release = () => {};
    const reloaded = new Promise<void>((r) => (release = r));
    const { app, db, m, mock, section } = await openPage('2026-12-31', (method, url) =>
      method === 'GET' && url === `/api/v1/members/${ref.id}` && ref.db?.get(ref.id!)?.status === 'left'
        ? reloaded.then(() => jsonResponse(ref.db!.get(ref.id!)))
        : undefined,
    );
    Object.assign(ref, { id: m.id, db });
    // Meanwhile the leaving day has come.
    db.set(m.id, { ...m, left_on: '2026-10-22', status: 'left', erase_after: '2036-12-31' });
    cancelButton(section)!.focus();
    await click(cancelButton(section));
    await click(byText(openDialog(), 'button', 'Zurücknehmen'));
    await flush();
    release();
    await flush();
    await flush();
    expect(section.querySelector('[aria-live]')?.textContent).toBe(de.members.leave.cancelLeft);
    expect(requests(mock).filter((r) => r === `GET /api/v1/members/${m.id}`)).toHaveLength(2);
    expect(app.container.querySelector('section[aria-label="Mitgliedschaft"]')?.textContent).toContain('Ausgetreten');
    expect(cancelButton(section)).toBeNull();
    // The button vanished only after the reload; the section keeps the focus.
    expect(document.activeElement).toBe(section.querySelector('h2'));
  });

  it.each([
    ['without a date', null],
    ['once the member has left', '2025-06-30'],
  ])('offers nothing to undo %s', async (_, left_on) => {
    const { section } = await openPage(left_on);
    expect(cancelButton(section)).toBeNull();
  });

  it('has the texts in de and en', () => {
    for (const key of ['cancel', 'cancelTitle', 'cancelText', 'cancelTextAccount', 'cancelConfirm', 'cancelDone', 'cancelForbidden', 'cancelLeft'] as const) {
      expect(de.members.leave[key], key).toBeTruthy();
      expect(en.members.leave[key], key).toBeTruthy();
    }
    expect(de.members.leave.hint).not.toContain('nicht zurücknehmen');
    expect(en.members.leave.hint).not.toContain('not undo');
  });
});

describe('privacy', () => {
  it('keeps names and dates out of storage, URLs, router state, title and console', async () => {
    const spies = (['log', 'info', 'warn', 'error', 'debug'] as const).map((m) => vi.spyOn(console, m));
    const existing = apiMember('Grace', 'Hopper', { joined_on: '2019-05-06' });
    const { mock } = stubMembersApi({ members: [existing] });
    const app = await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();

    // Create
    await click(byText(app.container, 'main a', 'Person einrichten'));
    await flush();
    await type(input(app.container, 'given_name'), 'Ada');
    await type(input(app.container, 'family_name'), 'Lovelace');
    await type(input(app.container, 'joined_on'), '2021-04-01');
    await click(byText(app.container, 'button', 'Anlegen'));
    await flush();
    await flush();
    // From the new person page back to the list.
    await click(byText(app.container, 'main a', 'Abbrechen'));
    await flush();
    // Filter, edit, leave
    await click(app.container.querySelector('[role="radiogroup"] input[value="all"]'));
    await click(byText(app.container, 'main li[data-person] a', 'Hopper'));
    await flush();
    await type(input(app.container, 'family_name'), 'Murray Hopper');
    await click(byText(app.container, 'button', 'Speichern'));
    await flush();
    await type(input(app.container, 'left_on'), '2025-06-30');
    await click(byText(app.container, 'button', 'Austritt erfassen'));
    await flush();
    expect(app.text()).toContain('Gespeichert bis einschließlich');

    const secrets = ['Ada', 'Lovelace', 'Grace', 'Hopper', 'Murray', '2021', '2019', '2025', '2035', '06-30'];
    const places = {
      urls: requests(mock).join('\n'),
      locations: JSON.stringify(app.locations.map(({ pathname, search, hash, state }) => ({ pathname, search, hash, state }))),
      localStorage: JSON.stringify({ ...window.localStorage }),
      sessionStorage: JSON.stringify({ ...window.sessionStorage }),
      title: document.title,
    };
    for (const [where, content] of Object.entries(places)) {
      for (const secret of secrets) expect(content, `${secret} in ${where}`).not.toContain(secret);
    }
    // Only ids and the status filter appear in the addresses.
    for (const loc of app.locations) {
      expect(`${loc.pathname}${loc.search}`).toMatch(/^\/verwaltung\/personen(?:\/neu|\/[0-9a-f-]{36})?(?:\?status=(?:left|all))?$/);
    }
    for (const spy of spies) expect(spy).not.toHaveBeenCalled();
  });

  it('member sources do not log or use browser storage', () => {
    const sources = import.meta.glob(
      [
        '../lib/members.ts',
        '../lib/people.ts',
        '../lib/use-api-error.ts',
        '../components/member-form.tsx',
        '../components/page-heading.tsx',
        './member*.tsx',
        './people.tsx',
        '!./*.test.tsx',
      ],
      { query: '?raw', import: 'default', eager: true },
    ) as Record<string, string>;
    expect(Object.keys(sources)).toHaveLength(8);
    for (const [file, content] of Object.entries(sources)) {
      expect(content, file).not.toMatch(/\bconsole\.|localStorage|sessionStorage|indexedDB|caches\./);
    }
  });
});
