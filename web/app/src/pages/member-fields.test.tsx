import { describe, expect, it } from 'vitest';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import { DETAIL_FIELDS } from '@/lib/member-fields';
import { click, flush, jsonResponse, rightsOnly, unmountAll } from '@/test/render';
import { apiMember, byText, renderMembersApp, requests, stubMembersApi, type } from '@/test/members';

const main = () => document.querySelector('main')!;
const input = (name: string) => main().querySelector<HTMLInputElement>(`input[name="${name}"]`);
const select = (name: string) => main().querySelector<HTMLSelectElement>(`select[name="${name}"]`);

function bodies(mock: ReturnType<typeof stubMembersApi>['mock'], method: string, path: string): unknown[] {
  return mock.mock.calls
    .filter(([url, init]) => init?.method === method && String(url) === path)
    .map(([, init]) => JSON.parse(String(init?.body)) as unknown);
}

const hint = () =>
  [...main().querySelectorAll('section')].find((s) => s.textContent?.includes('Welche Angaben braucht euer Verein?'));

describe('member form with optional fields', () => {
  it('the assistant asks only for the number of the optional fields and fills in the suggestion', async () => {
    const { mock } = stubMembersApi({ fields: { fields: ['member_number', 'email', 'country'], nextNumber: '11' } });
    await renderMembersApp({ path: '/verwaltung/personen/neu' });
    await flush();
    await flush();
    expect(input('member_number')?.value).toBe('11');
    // Address, mail and the rest are added later on the person page.
    for (const off of ['email', 'phone', 'street', 'postal_code', 'city', 'birth_date']) expect(input(off), off).toBeNull();
    expect(select('country')).toBeNull();

    await type(input('given_name'), 'Ada');
    await type(input('family_name'), 'Lovelace');
    await type(input('member_number'), '12');
    for (let i = 0; i < 3; i++) {
      await click(main().querySelector('button[data-wizard-next]'));
      await flush();
    }
    await click(main().querySelector('input[name="access"][value="none"]'));
    await click(main().querySelector('button[data-wizard-next]'));
    await flush();
    await click(byText(main(), 'button', 'Einrichten'));
    await flush();
    expect(bodies(mock, 'POST', '/api/v1/members')).toEqual([
      { given_name: 'Ada', family_name: 'Lovelace', joined_on: expect.any(String) as string, member_number: '12' },
    ]);
    expect(requests(mock)).toContain('GET /api/v1/members/next-number');
  });

  it('asks for no number without the field', async () => {
    const { mock } = stubMembersApi({ fields: { fields: ['email', 'birth_date'], birthDateAllowed: false } });
    await renderMembersApp({ path: '/verwaltung/personen/neu' });
    await flush();
    await flush();
    expect(input('member_number')).toBeNull();
    expect(requests(mock)).not.toContain('GET /api/v1/members/next-number');
  });

  it('edits the fields the core sends, erases with null and shows field rules', async () => {
    const m = apiMember('Ada', 'Lovelace', { member_number: '7', email: 'ada@example.org', birth_date: null });
    const { mock } = stubMembersApi({
      members: [m],
      override: (method, _url, init) => {
        const b = JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>;
        if (method === 'PATCH' && b.member_number === '7 b') {
          return jsonResponse({ error: 'invalid', fields: { member_number: 'invalid_chars' } }, 400);
        }
        return undefined;
      },
    });
    await renderMembersApp({ path: `/verwaltung/personen/${m.id}` });
    await flush();
    expect(input('member_number')?.value).toBe('7');
    expect(input('email')?.value).toBe('ada@example.org');
    expect(input('birth_date')?.type).toBe('date');
    expect(input('phone')).toBeNull();

    await type(input('member_number'), '7 b');
    await click(byText(main(), 'button', 'Speichern'));
    await flush();
    const number = input('member_number')!;
    expect(number.getAttribute('aria-invalid')).toBe('true');
    expect(document.getElementById(number.getAttribute('aria-describedby')!)?.textContent).toBe(
      'Nur Buchstaben, Ziffern und - . / ohne Leerzeichen.',
    );

    await type(input('member_number'), '7');
    await type(input('email'), '');
    await type(input('birth_date'), '1990-02-03');
    await click(byText(main(), 'button', 'Speichern'));
    await flush();
    expect(bodies(mock, 'PATCH', `/api/v1/members/${m.id}`).at(-1)).toEqual({ email: null, birth_date: '1990-02-03' });
  });
});

describe('settings page "Angaben zu Mitgliedern"', () => {
  it('lists every field off by default with its purpose and turns fields on', async () => {
    const { mock, fields } = stubMembersApi();
    await renderMembersApp({ path: '/verwaltung/verein/angaben-mitglieder' });
    await flush();
    const switches = [...main().querySelectorAll<HTMLInputElement>('input[role="switch"]')];
    expect(switches.map((s) => s.name)).toEqual([...DETAIL_FIELDS]);
    expect(switches.every((s) => !s.checked)).toBe(true);
    expect(main().textContent).toContain('Für Jugend- und Altersgruppen und Ehrungen.');
    // Every field names its retention.
    expect(main().textContent?.split('Frist: wird mit dem Mitglied gelöscht').length).toBe(DETAIL_FIELDS.length + 1);
    await click(input('email'));
    await click(input('birth_date'));
    await click(byText(main(), 'button', 'Speichern'));
    await flush();
    expect(bodies(mock, 'PUT', '/api/v1/members/fields')).toEqual([{ fields: ['email', 'birth_date'], dry_run: false }]);
    expect(fields.fields).toEqual(['email', 'birth_date']);
    expect(main().textContent).toContain('Gespeichert. Eingeschaltete Angaben erscheinen jetzt beim Anlegen und Bearbeiten');
  });

  it('says nothing is erased when no member has a value', async () => {
    const { mock, fields } = stubMembersApi({ fields: { fields: ['email', 'phone'], affected: 0 } });
    await renderMembersApp({ path: '/verwaltung/verein/angaben-mitglieder' });
    await flush();
    await click(input('phone'));
    await click(byText(main(), 'button', 'Speichern'));
    await flush();
    const dialog = document.querySelector('dialog[open]')!;
    expect(dialog.textContent).toContain('Angaben ausschalten?');
    expect(dialog.textContent).toContain('Telefon: Bei keinem Mitglied ist dazu etwas gespeichert.');
    expect(dialog.textContent).not.toContain('0 Mitglieder');
    await click(byText(dialog, 'button', 'Ausschalten'));
    await flush();
    expect(bodies(mock, 'PUT', '/api/v1/members/fields').at(-1)).toEqual({ fields: ['email'], dry_run: false });
    expect(fields.fields).toEqual(['email']);
    expect(main().textContent).toContain('Gespeichert. Eingeschaltete Angaben');
  });

  it('names how many members lose values before turning a field off, and asks', async () => {
    const { mock, fields } = stubMembersApi({ fields: { fields: ['email', 'phone'], affected: 3 } });
    await renderMembersApp({ path: '/verwaltung/verein/angaben-mitglieder' });
    await flush();
    await click(input('phone'));
    await click(byText(main(), 'button', 'Speichern'));
    await flush();
    const dialog = document.querySelector('dialog[open]')!;
    expect(dialog.textContent).toContain('Telefon: Diese Angaben werden bei 3 Mitgliedern sofort und endgültig gelöscht.');
    expect(bodies(mock, 'PUT', '/api/v1/members/fields')).toEqual([{ fields: ['email'], dry_run: true }]);
    expect(fields.fields).toEqual(['email', 'phone']);

    // Cancel changes nothing.
    await click(byText(dialog, 'button', 'Abbrechen'));
    expect(fields.fields).toEqual(['email', 'phone']);

    await click(byText(main(), 'button', 'Speichern'));
    await flush();
    await click(byText(document.querySelector('dialog[open]')!, 'button', 'Ausschalten und löschen'));
    await flush();
    expect(bodies(mock, 'PUT', '/api/v1/members/fields').at(-1)).toEqual({ fields: ['email'], dry_run: false });
    expect(fields.fields).toEqual(['email']);
    expect(main().textContent).toContain('bei 3 Mitgliedern gelöscht');
  });

  it('asks for a fresh confirmation when the core wants one', async () => {
    stubMembersApi({
      fields: { fields: ['email'], affected: 1 },
      override: (method, url, init) =>
        method === 'PUT' && url === '/api/v1/members/fields' && !(JSON.parse(String(init?.body)) as { dry_run: boolean }).dry_run
          ? jsonResponse({ error: 'reauth_required' }, 403)
          : undefined,
    });
    await renderMembersApp({ path: '/verwaltung/verein/angaben-mitglieder' });
    await flush();
    await click(input('email'));
    await click(byText(main(), 'button', 'Speichern'));
    await flush();
    await click(byText(document.querySelector('dialog[open]')!, 'button', 'Ausschalten und löschen'));
    await flush();
    expect(document.querySelector('dialog[open]')?.textContent).toContain('Mit Passkey bestätigen');
  });

  it('is linked from Verwaltung → Verein', async () => {
    stubMembersApi();
    await renderMembersApp({ path: '/verwaltung/verein' });
    await flush();
    expect(main().querySelector('a[href="/verwaltung/verein/angaben-mitglieder"]')?.textContent).toContain('Angaben zu Mitgliedern');
  });
});

describe('hint on the member list', () => {
  it('offers to set up, and "Später" hides it until the next sign-in', async () => {
    const { fields } = stubMembersApi({ fields: { wizard: 'open' } });
    await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    const card = hint()!;
    expect(card.querySelector('a[href="/verwaltung/verein/angaben-mitglieder"]')?.textContent).toBe('Einrichten');
    expect(card.textContent).toContain('Auch nach „Jetzt nicht“ findest du das jederzeit unter Verwaltung → Verein → Angaben zu Mitgliedern.');
    await click(byText(card, 'button', 'Später'));
    await flush();
    expect(fields.wizard).toBe('later');
    expect(hint()).toBeUndefined();

    // Reloaded in the same session: still hidden.
    unmountAll();
    await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(hint()).toBeUndefined();

    // A new sign-in (new session storage) shows it again.
    window.sessionStorage.clear();
    unmountAll();
    await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(hint()).toBeDefined();
  });

  it('"Jetzt nicht" hides it for good', async () => {
    const { fields } = stubMembersApi({ fields: { wizard: 'open' } });
    await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    await click(byText(hint()!, 'button', 'Jetzt nicht'));
    await flush();
    expect(fields.wizard).toBe('dismissed');
    window.sessionStorage.clear();
    unmountAll();
    await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(hint()).toBeUndefined();
  });

  it('is not shown without the right to set up the club', async () => {
    const { mock } = stubMembersApi({ fields: { wizard: 'open' }, rights: rightsOnly('core.members.read', 'core.members.write') });
    await renderMembersApp({ path: '/verwaltung/personen' });
    await flush();
    expect(hint()).toBeUndefined();
    expect(requests(mock)).not.toContain('GET /api/v1/members/fields/wizard');
  });
});

describe('texts', () => {
  it('has every text of the optional fields in de and en', () => {
    for (const lang of [de, en]) {
      for (const f of DETAIL_FIELDS) {
        expect(lang.memberFields.label[f], f).toBeTruthy();
        expect(lang.memberFields.purpose[f], f).toBeTruthy();
      }
      expect(lang.roles.right.core_members_birthdate).toBeTruthy();
      expect(lang.roles.rightShort.core_members_birthdate).toBeTruthy();
    }
  });
});
