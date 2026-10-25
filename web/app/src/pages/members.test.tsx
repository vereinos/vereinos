import { describe, expect, it } from 'vitest';
import { click, expectForbidden, flush, jsonResponse, SIGNED_IN, SIGNED_OUT } from '@/test/render';
import {
  apiMember,
  byText,
  type,
  memberRequests,
  renderMembersApp,
  requests,
  rowNames,
  stubMembersApi,
} from '@/test/members';

function radio(root: Element, value: string) {
  return root.querySelector<HTMLInputElement>(`[role="radiogroup"] input[value="${value}"]`);
}

function countText(root: Element) {
  return root.querySelector('main p[aria-live="polite"][aria-atomic="true"]')?.textContent;
}

describe('member list', () => {
  it('sorts by family name with umlauts at their base letter, then by given name', async () => {
    stubMembersApi({
      members: [
        apiMember('Zoe', 'Zander'),
        apiMember('Aylin', 'Özdemir'),
        apiMember('Paul', 'Pohl'),
        apiMember('Otto', 'Oberhuber'),
        apiMember('Berta', 'Becker'),
        apiMember('Anton', 'Becker'),
      ],
    });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    expect(rowNames(app.container)).toEqual([
      'Becker, Anton',
      'Becker, Berta',
      'Oberhuber, Otto',
      'Özdemir, Aylin',
      'Pohl, Paul',
      'Zander, Zoe',
    ]);
  });

  it('switches the filter without a new request and keeps it in the URL', async () => {
    const { mock } = stubMembersApi({
      members: [
        apiMember('Anna', 'Aktiv'),
        apiMember('Bert', 'Aktiv'),
        apiMember('Carl', 'Weg', { left_on: '2025-06-30' }),
        apiMember('Dora', 'Bald', { left_on: '2027-01-31' }),
      ],
    });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    const before = memberRequests(mock).length;
    expect(before).toBe(1);
    expect(radio(app.container, 'active')?.checked).toBe(true);
    expect(countText(app.container)).toBe('3 Mitglieder');
    // Leaving in the future: still active, with the date shown.
    expect(app.text()).toContain(`Austritt zum 31.01.2027`);

    await click(radio(app.container, 'left'));
    expect(app.current().search).toBe('?status=left');
    expect(rowNames(app.container)).toEqual(['Weg, Carl']);
    expect(countText(app.container)).toBe('1 Mitglied');
    expect(app.text()).toContain('Ausgetreten am 30.06.2025');

    await click(radio(app.container, 'all'));
    expect(app.current().search).toBe('?status=all');
    expect(countText(app.container)).toBe('4 Mitglieder');

    await click(radio(app.container, 'active'));
    expect(app.current().search).toBe('');
    expect(memberRequests(mock)).toHaveLength(before);
  });

  it('opens with the filter from the URL', async () => {
    stubMembersApi({ members: [apiMember('Carl', 'Weg', { left_on: '2025-06-30' }), apiMember('Anna', 'Da')] });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder?status=left' });
    await flush();
    expect(radio(app.container, 'left')?.checked).toBe(true);
    expect(rowNames(app.container)).toEqual(['Weg, Carl']);
  });

  it('shows 50 rows, then 50 more, and moves the focus to the first new row', async () => {
    const members = Array.from({ length: 120 }, (_, i) => apiMember('Vorname', `Name ${i + 1}`));
    members.push(apiMember('Alt', 'Ausgetreten', { left_on: '2024-01-01' }));
    stubMembersApi({ members });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    const rows = () => app.container.querySelectorAll('main ul > li > a');
    expect(rows()).toHaveLength(50);
    expect(countText(app.container)).toBe('50 von 120');

    await click(byText(app.container, 'button', 'Weitere anzeigen'));
    expect(rows()).toHaveLength(100);
    expect(countText(app.container)).toBe('100 von 120');
    expect(document.activeElement).toBe(rows()[50]);
    // Numeric collation: "Name 51" follows "Name 50".
    expect(rows()[50]?.textContent).toContain('Name 51, Vorname');

    await click(byText(app.container, 'button', 'Weitere anzeigen'));
    expect(rows()).toHaveLength(120);
    expect(countText(app.container)).toBe('120 Mitglieder');
    expect(document.activeElement).toBe(rows()[100]);
    expect(() => byText(app.container, 'button', 'Weitere anzeigen')).toThrow();
  });

  it('links each row to the member, with only id and filter in URL and state', async () => {
    const m = apiMember('Anna', 'Aktiv');
    stubMembersApi({ members: [m] });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    const link = app.container.querySelector<HTMLAnchorElement>('main ul a')!;
    expect(link.getAttribute('href')).toBe(`/verwaltung/mitglieder/${m.id}`);
    await click(link);
    await flush();
    expect(app.current()).toMatchObject({ pathname: `/verwaltung/mitglieder/${m.id}`, state: { status: 'active' } });
    expect(app.container.querySelector('h1')?.textContent).toBe('Mitglied bearbeiten');
    expect(app.container.querySelector('nav [aria-current="page"]')?.textContent).toContain('Mitglieder');
  });
});

describe('member list states', () => {
  it('loading: role="status"', async () => {
    stubMembersApi({ override: (_, url) => (url.startsWith('/api/v1/members') ? new Promise<Response>(() => {}) : undefined) });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    expect(byText(app.container, '[role="status"]', 'Mitglieder werden geladen').tagName).toBe('P');
    expect(document.activeElement).toBe(app.container.querySelector('h1'));
    expect(document.title).toBe('Mitglieder – VereinOS');
  });

  it('empty register: explains and offers the first member', async () => {
    stubMembersApi();
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    expect(app.text()).toContain('Für ein Mitglied brauchst du nur Vorname, Nachname und Eintrittsdatum');
    expect(byText(app.container, 'a', 'Erstes Mitglied anlegen').getAttribute('href')).toBe('/verwaltung/mitglieder/neu');
    expect(app.container.querySelector('main ul')).toBeNull();
  });

  it('empty filter: own text', async () => {
    stubMembersApi({ members: [apiMember('Anna', 'Aktiv')] });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder?status=left' });
    await flush();
    expect(countText(app.container)).toBe('Keine ausgetretenen Mitglieder.');
    expect(app.text()).not.toContain('Erstes Mitglied anlegen');
  });

  it('error: alert, and "try again" loads again', async () => {
    let fail = true;
    const { mock } = stubMembersApi({
      members: [apiMember('Anna', 'Aktiv')],
      override: (_, url) =>
        fail && url.startsWith('/api/v1/members') ? jsonResponse({ error: 'internal' }, 500) : undefined,
    });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain(
      'Die Mitgliederliste konnte nicht geladen werden',
    );
    fail = false;
    await click(byText(app.container, 'button', 'Erneut versuchen'));
    await flush();
    expect(rowNames(app.container)).toEqual(['Aktiv, Anna']);
    expect(memberRequests(mock)).toHaveLength(2);
  });

  it('403: no permission to see members', async () => {
    stubMembersApi({
      override: (_, url) => (url.startsWith('/api/v1/members') ? jsonResponse({ error: 'forbidden' }, 403) : undefined),
    });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    // A missing permission is an expected state, not a system error: no error colours.
    expectForbidden(app.container);
  });

  it('401: reads the session again and shows the sign-in page', async () => {
    let session: unknown = SIGNED_IN;
    const { mock } = stubMembersApi({
      override: (_, url) => {
        if (url === '/api/v1/auth/status') return jsonResponse(session);
        if (url.startsWith('/api/v1/members')) {
          session = SIGNED_OUT;
          return jsonResponse({ error: 'unauthenticated' }, 401);
        }
        return undefined;
      },
    });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    await flush();
    expect(requests(mock).filter((r) => r === 'GET /api/v1/auth/status')).toHaveLength(2);
    expect(app.current().pathname).toBe('/anmelden');
    expect(app.container.querySelector('h1')?.textContent).toBe('Anmelden');
  });

  it('truncated: says the list is incomplete', async () => {
    stubMembersApi({
      override: (_, url) =>
        url.startsWith('/api/v1/members?')
          ? jsonResponse({ members: Array.from({ length: 500 }, (_, i) => apiMember('A', `N${i}`)) })
          : undefined,
    });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    expect(app.container.querySelector('[role="note"]')?.textContent).toBe(
      'Liste unvollständig: Es werden nur die ersten 10.000 Mitglieder angezeigt.',
    );
  });
});

describe('member list layout', () => {
  // 48px touch targets: min-h-12 (48px) or more, or the shared Button (min-h-12).
  const TALL = /(?:^|\s)(?:min-h-(?:1[2-9]|[2-9]\d)|size-1[2-9])(?:\s|$)/;

  it('rows, filter segments and buttons are at least 48px high', async () => {
    stubMembersApi({ members: Array.from({ length: 60 }, (_, i) => apiMember('A', `N${i}`)) });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    const targets = [
      ...app.container.querySelectorAll('main ul a, main [role="radiogroup"] label, main button, main a'),
    ];
    // 50 rows, 3 filter segments, "add member" and "show more"
    expect(targets).toHaveLength(55);
    for (const el of targets) expect(el.className, el.outerHTML.slice(0, 80)).toMatch(TALL);
  });

  it('nothing is wider than a 360px screen: no fixed widths, long names wrap', async () => {
    stubMembersApi({ members: [apiMember('A', 'X'.repeat(100))] });
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    const html = app.container.querySelector('main')!.innerHTML;
    expect(html).not.toMatch(/\b(?:min-)?w-(?:\[|\d{2,})/);
    expect(app.container.querySelector('main ul a > span')?.className).toContain('wrap-anywhere');
    // The filter fills the width below 600px and its segments may shrink.
    expect(app.container.querySelector('[role="radiogroup"]')?.className).toMatch(/(?:^|\s)w-full(?:\s|$)/);
  });
});

describe('member pages in both languages', () => {
  for (const language of ['de', 'en'] as const) {
    it(`render in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const left = apiMember('Carl', 'Weg', { left_on: '2025-06-30' });
      stubMembersApi({ members: [apiMember('Anna', 'Aktiv'), apiMember('Dora', 'Bald', { left_on: '2027-01-31' }), left] });
      const list = await renderMembersApp({ path: '/verwaltung/mitglieder?status=all', language, i18nOptions });
      await flush();
      const edit = await renderMembersApp({ path: `/verwaltung/mitglieder/${left.id}`, language, i18nOptions });
      await flush();
      const create = await renderMembersApp({ path: '/verwaltung/mitglieder/neu', language, i18nOptions });
      await flush();
      await type(create.container.querySelector('input[name="joined_on"]'), '');
      await click(create.container.querySelector('button[type="submit"]'));

      expect(missing).toEqual([]);
      const en = language === 'en';
      expect(list.text()).toContain(en ? 'Leaving on Jan 31, 2027' : 'Austritt zum 31.01.2027');
      expect(list.text()).toContain(en ? 'Left on Jun 30, 2025' : 'Ausgetreten am 30.06.2025');
      expect(list.container.querySelector('nav [aria-current="page"]')?.textContent).toContain(
        en ? 'Members' : 'Mitglieder',
      );
      expect(edit.text()).toContain(en ? 'Kept until Dec 31, 2035 inclusive' : 'Gespeichert bis einschließlich 31.12.2035');
      expect(create.text()).toContain(en ? 'Please fill in this field.' : 'Bitte fülle dieses Feld aus.');
    });
  }
});
