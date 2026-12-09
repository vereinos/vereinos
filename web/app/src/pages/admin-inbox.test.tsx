import { act } from 'react';
import { beforeAll, describe, expect, it } from 'vitest';
import { ADMIN_DESTINATIONS } from '@/components/destinations';
import { apiMember, byText, renderMembersApp, type } from '@/test/members';
import { calls, click, flush, jsonResponse, rightsOnly, stubApi, warmUp } from '@/test/render';
import { DRAFT_KEY } from '@/lib/inbox-admin';

const ADMIN = '/api/v1/inbox/admin';
const INBOX_ONLY = rightsOnly('core.inbox.manage');

function entry(id: string, doc: string, given: string, family: string, reason: string, title = 'Einladung MV') {
  return {
    id,
    documentId: doc,
    memberId: `m-${id}`,
    givenName: given,
    familyName: family,
    title: { de: title },
    filename: 'einladung.pdf',
    way: reason === 'unopened' ? 'digital' : 'print',
    reason,
    deliveredAt: '2026-10-20T08:00:00Z',
    listedAt: '2026-10-20T08:00:00Z',
  };
}

// The first test, whichever it is, takes 4-6 times as long as the next
// ones (docs/tests-unter-last.md).
beforeAll(() => warmUp('/verwaltung/postfach', INBOX_ONLY));

const live = (root: Element) => [...root.querySelectorAll('main [aria-live]')].map((e) => e.textContent).join(' ');

describe('start page of the administration', () => {
  const docSummary = (id: string, postalOpen: number) => ({
    id,
    source: 'core.board',
    kind: 'notice',
    title: { de: id },
    createdAt: '2026-10-20T08:00:00Z',
    recipients: 3,
    digital: 2,
    print: 1,
    opened: 0,
    postalOpen,
  });

  it('shows the inbox tile with the open letters to an account with only core.inbox.manage', async () => {
    const mock = stubApi({
      rights: INBOX_ONLY,
      routes: {
        [`GET ${ADMIN}/documents`]: () => jsonResponse({ items: [docSummary('doc1', 1), docSummary('doc2', 0), docSummary('doc3', 1)] }),
      },
    });
    const app = await renderMembersApp({ path: '/verwaltung' });
    await flush();
    // The count comes from the numbers of the documents: no names travel for it.
    expect(calls(mock).filter((c) => c.includes('/print-list'))).toEqual([]);
    const tiles = [...app.container.querySelectorAll<HTMLAnchorElement>('main ul a')];
    expect(tiles.map((a) => a.getAttribute('href'))).toEqual(['/verwaltung/postfach']);
    expect(tiles[0]!.textContent).toContain('Postfach');
    expect(tiles[0]!.textContent).toContain('2 Briefe offen');
    expect(app.container.querySelector('[data-rights-problem]')).toBeNull();
    expect(ADMIN_DESTINATIONS.length).toBeLessThanOrEqual(7);
    await click(tiles[0]!);
    await flush();
    expect(app.current().pathname).toBe('/verwaltung/postfach');
    expect(app.container.querySelector('h1')?.textContent).toBe('Postfach');
  });

  it('keeps the inbox tile without a count when the print list is empty', async () => {
    stubApi({ rights: INBOX_ONLY, routes: { [`GET ${ADMIN}/documents`]: () => jsonResponse({ items: [docSummary('doc1', 0)] }) } });
    const app = await renderMembersApp({ path: '/verwaltung' });
    await flush();
    const tile = app.container.querySelector('main ul a');
    expect(tile?.textContent).toContain('Postfach');
    expect(tile?.textContent).not.toContain('offen');
    expect(tile?.textContent).not.toContain('gezählt');
  });

  it('says quietly on the tile when the open letters cannot be counted', async () => {
    stubApi({ rights: INBOX_ONLY, routes: { [`GET ${ADMIN}/documents`]: () => jsonResponse({ error: 'internal' }, 500) } });
    const app = await renderMembersApp({ path: '/verwaltung' });
    await flush();
    const tile = app.container.querySelector('main ul a');
    expect(tile?.textContent).toContain('Postfach');
    expect(tile?.textContent).toContain('Offene Briefe konnten nicht gezählt werden.');
  });

  it('has no inbox tile without the right', async () => {
    stubApi({ rights: rightsOnly('core.members.read') });
    const app = await renderMembersApp({ path: '/verwaltung' });
    await flush();
    expect(app.container.querySelector('main a[href="/verwaltung/postfach"]')).toBeNull();
  });
});

describe('inbox of the board', () => {
  it('shows "Dokument zustellen", the print list in short and the documents with a link to the record', async () => {
    stubApi({
      rights: INBOX_ONLY,
      routes: {
        [`GET ${ADMIN}/print-list`]: () => jsonResponse({ items: [entry('d1', 'doc1', 'Anna', 'A', 'no_account')] }),
        [`GET ${ADMIN}/documents`]: () =>
          jsonResponse({
            items: [
              {
                id: 'doc1',
                source: 'core.board',
                kind: 'invitation',
                title: { de: 'Einladung MV' },
                createdAt: '2026-10-20T08:00:00Z',
                recipients: 3,
                digital: 2,
                print: 1,
                opened: 1,
                postalOpen: 1,
              },
            ],
          }),
      },
    });
    const app = await renderMembersApp({ path: '/verwaltung/postfach' });
    await flush();
    expect(app.container.querySelector('main a[href="/verwaltung/postfach/zustellen"]')?.textContent).toBe('Dokument zustellen');
    expect(app.text()).toContain('1 Brief wartet darauf, per Post verschickt zu werden.');
    const doc = app.container.querySelector<HTMLAnchorElement>('main a[href="/verwaltung/postfach/doc1"]');
    expect(doc?.textContent).toContain('Einladung MV');
    expect(doc?.textContent).toContain('von Vorstand');
    expect(doc?.textContent).toContain('3 Empfänger: 2 digital, 1 per Post, 1 geöffnet.');
    expect(doc?.textContent).toContain('1 Brief noch offen.');
  });

  it('is forbidden without core.inbox.manage, without asking the API', async () => {
    const mock = stubApi({ rights: rightsOnly('core.members.read') });
    const app = await renderMembersApp({ path: '/verwaltung/postfach/druckliste' });
    await flush();
    expect(app.container.querySelector('main [data-forbidden]')).not.toBeNull();
    expect(calls(mock).filter((c) => c.includes('/inbox/admin'))).toEqual([]);
  });
});

describe('print list', () => {
  const items = () => [
    entry('d1', 'doc1', 'Anna', 'Alt', 'no_account'),
    entry('d2', 'doc1', 'Bea', 'Berg', 'no_consent'),
    entry('d3', 'doc2', '', '', 'unopened', 'Beitragsbescheid'),
  ];

  async function open(postal: (id: string) => Response) {
    const mock = stubApi({
      rights: INBOX_ONLY,
      routes: {
        [`GET ${ADMIN}/print-list`]: () => jsonResponse({ items: items() }),
        [`POST ${ADMIN}/deliveries/d1/postal`]: () => postal('d1'),
        [`POST ${ADMIN}/deliveries/d2/postal`]: () => postal('d2'),
        [`POST ${ADMIN}/deliveries/d3/postal`]: () => postal('d3'),
      },
    });
    const app = await renderMembersApp({ path: '/verwaltung/postfach/druckliste' });
    await flush();
    return { app, mock };
  }

  const entries = (root: Element) => [...root.querySelectorAll<HTMLElement>('[data-entry]')].map((e) => e.dataset.entry);
  const box = (root: Element, id: string) => root.querySelector<HTMLInputElement>(`[data-entry="${id}"] input[type="checkbox"]`)!;

  it('groups by document with reasons in everyday words and the PDF to print', async () => {
    const { app } = await open(() => jsonResponse({}));
    const groups = [...app.container.querySelectorAll('main section h2')].map((h) => h.textContent);
    expect(groups).toEqual(['Einladung MV', 'Beitragsbescheid']);
    expect(app.text()).toContain('Alt, Anna');
    expect(app.text()).toContain('Hat keinen Zugang zum Portal (oder der Zugang ist gesperrt) und bekommt Dokumente darum immer per Post.');
    expect(app.text()).toContain('Hat Zugang, aber nicht in die digitale Zustellung eingewilligt. Bekommt das Dokument per Post.');
    expect(app.text()).toContain('Hat das Dokument nach der Frist nicht geöffnet und bekommt es zusätzlich per Post.');
    expect(app.text()).toContain('Gelöschtes Mitglied');
    const download = byText<HTMLAnchorElement>(app.container, 'main a', 'PDF zum Drucken herunterladen');
    expect(download.getAttribute('href')).toBe(`${ADMIN}/documents/doc1/file`);
  });

  it('tells where the addresses come from', async () => {
    const { app } = await open(() => jsonResponse({}));
    expect(app.text()).toContain('Anschriften stehen noch nicht in VereinOS');
  });

  it('asks with the number of letters before marking, and Cancel marks nothing', async () => {
    const { app, mock } = await open(() => jsonResponse({}));
    await click(box(app.container, 'd1'));
    await click(box(app.container, 'd3'));
    await click(byText(app.container, 'main button', 'Als per Post versandt markieren'));
    const dialog = app.container.querySelector<HTMLDialogElement>('dialog')!;
    expect(dialog.textContent).toContain('2 Briefe als per Post verschickt markieren? Das lässt sich nicht zurücknehmen');
    await click(byText(dialog, 'button', 'Abbrechen'));
    await flush();
    expect(calls(mock).filter((c) => c.startsWith('POST'))).toEqual([]);
    expect(entries(app.container)).toEqual(['d1', 'd2', 'd3']);
  });

  it('marks two chosen entries one after the other, and they are gone', async () => {
    const { app, mock } = await open(() => jsonResponse({}));
    await click(box(app.container, 'd1'));
    await click(box(app.container, 'd3'));
    await click(byText(app.container, 'main button', 'Als per Post versandt markieren'));
    await click(byText(app.container, 'dialog button', 'Ja, 2 Briefe markieren'));
    await flush();
    expect(calls(mock).filter((c) => c.startsWith('POST'))).toEqual([
      `POST ${ADMIN}/deliveries/d1/postal`,
      `POST ${ADMIN}/deliveries/d3/postal`,
    ]);
    expect(entries(app.container)).toEqual(['d2']);
    expect(live(app.container)).toContain('2 Posten als versandt markiert.');
  });

  it('shows a 409 not_listed at its entry and goes on with the others', async () => {
    const { app, mock } = await open((id) => (id === 'd1' ? jsonResponse({ error: 'not_listed' }, 409) : jsonResponse({})));
    await click(app.container.querySelector('main label input[type="checkbox"]')); // "Alle auswählen"
    expect(box(app.container, 'd2').checked).toBe(true);
    await click(byText(app.container, 'main button', 'Als per Post versandt markieren'));
    await click(byText(app.container, 'dialog button', 'Ja, 3 Briefe markieren'));
    await flush();
    expect(calls(mock).filter((c) => c.startsWith('POST'))).toHaveLength(3);
    expect(entries(app.container)).toEqual(['d1']);
    expect(app.container.querySelector('[data-entry="d1"] [aria-live]')?.textContent).toBe(
      'Dieser Posten steht nicht mehr auf der Druckliste.',
    );
    expect(live(app.container)).toContain('2 Posten als versandt markiert, 1 nicht.');
  });

  it('prints with the browser', async () => {
    const { app } = await open(() => jsonResponse({}));
    let printed = 0;
    window.print = () => {
      printed++;
    };
    await click(byText(app.container, 'main button', 'Liste drucken'));
    expect(printed).toBe(1);
  });
});

describe('delivery record', () => {
  it('shows the times of all five steps and "–" for the gaps', async () => {
    stubApi({
      rights: INBOX_ONLY,
      routes: {
        [`GET ${ADMIN}/documents/doc1/protocol`]: () =>
          jsonResponse({
            document: {
              id: 'doc1',
              source: 'core.board',
              kind: 'invitation',
              title: { de: 'Einladung MV' },
              filename: 'einladung.pdf',
              size: 1000,
              sha256: 'ab'.repeat(32),
              printAfterDays: 7,
              createdAt: '2026-10-20T08:00:00Z',
              retainUntil: '2029-12-31',
            },
            deliveries: [
              {
                ...entry('d1', 'doc1', 'Anna', 'Alt', 'unopened'),
                hintAt: '2026-10-20T08:01:00Z',
                openedAt: '2026-10-28T09:00:00Z',
                listedAt: '2026-10-27T08:00:00Z',
                postalAt: '2026-10-27T10:00:00Z',
              },
              { ...entry('d2', 'doc1', '', '', 'no_account'), reason: 'no_account' },
            ],
          }),
      },
    });
    const app = await renderMembersApp({ path: '/verwaltung/postfach/doc1' });
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Zustellprotokoll');
    expect(app.text()).toContain('Einladung MV');
    expect(app.text()).toContain('Aufbewahrt bis 31.12.2029');
    expect(app.container.querySelector('details')?.open).toBe(false);
    expect(app.container.querySelector('details')?.textContent).toContain('ab'.repeat(32));

    const steps = (id: string) =>
      [...app.container.querySelectorAll(`[data-delivery="${id}"] [data-step]`)].map((s) => [
        s.querySelector('dt')?.textContent,
        s.querySelector('dd')?.textContent,
      ]);
    const full = steps('d1');
    expect(full.map(([label]) => label)).toEqual(['Zugestellt', 'Hinweis versandt', 'Geöffnet', 'Auf der Druckliste', 'Per Post verschickt']);
    expect(full.every(([, at]) => at && at !== '–')).toBe(true);
    expect(app.container.querySelectorAll('[data-delivery="d1"] time')).toHaveLength(5);
    expect(steps('d2').map(([, at]) => at)).toEqual([expect.not.stringMatching(/^–$/), '–', '–', expect.not.stringMatching(/^–$/), '–']);
    expect(app.container.querySelector('[data-delivery="d2"] h3')?.textContent).toBe('Gelöschtes Mitglied');
    expect(app.container.querySelector('[data-delivery="d2"]')?.textContent).toContain('Per Post: kein Zugang zum Portal');
  });
});

describe('wizard "Dokument zustellen"', () => {
  const pdfFile = () => new File(['%PDF-1.7\n'], 'Einladung MV.pdf', { type: 'application/pdf' });

  async function chooseFile(root: Element, file: File) {
    const input = root.querySelector<HTMLInputElement>('main input[type="file"]')!;
    await act(async () => {
      Object.defineProperty(input, 'files', { value: [file], configurable: true });
      input.dispatchEvent(new Event('change', { bubbles: true }));
    });
  }

  const next = (root: Element) => click(byText(root, 'main button', 'Weiter'));

  function stub(
    deliver: () => Response | Promise<Response> = () => jsonResponse({ id: 'doc9', digital: 12, print: 5 }, 201),
    recipients: () => Response | Promise<Response> = () => jsonResponse({ digital: 12, noAccount: 3, noConsent: 2 }),
  ) {
    return stubApi({
      rights: INBOX_ONLY,
      routes: {
        [`POST ${ADMIN}/recipients`]: recipients,
        [`POST ${ADMIN}/documents`]: deliver,
        [`GET ${ADMIN}/print-list`]: () => jsonResponse({ items: [] }),
        [`GET ${ADMIN}/documents`]: () => jsonResponse({ items: [] }),
      },
    });
  }

  async function toSummary() {
    const app = await renderMembersApp({ path: '/verwaltung/postfach/zustellen' });
    await flush();
    await chooseFile(app.container, pdfFile());
    await next(app.container);
    await type(app.container.querySelector('main input[name="title"]'), 'Einladung zur MV 2027');
    await next(app.container);
    await next(app.container);
    await flush();
    return app;
  }

  async function sentMeta(mock: ReturnType<typeof stubApi>) {
    const sends = mock.mock.calls.filter(([url, init]) => String(url) === `${ADMIN}/documents` && init?.method === 'POST');
    return Promise.all(
      sends.map(async ([, init]) => JSON.parse(await ((init!.body as FormData).get('meta') as Blob).text()) as Record<string, unknown>),
    );
  }

  it('checks the file in the browser', async () => {
    stub();
    const app = await renderMembersApp({ path: '/verwaltung/postfach/zustellen' });
    await flush();
    await chooseFile(app.container, new File(['x'], 'brief.docx'));
    expect(live(app.container)).toContain('Das ist keine PDF-Datei.');
    await chooseFile(app.container, new File([new Uint8Array(10 * 1024 * 1024 + 1)], 'gross.pdf'));
    expect(live(app.container)).toContain('größer als 10 MB');
    await next(app.container);
    expect(live(app.container)).toContain('Wähl zuerst eine PDF-Datei aus.');
    expect(app.text()).toContain('Schritt 1 von 4');
  });

  it('shows the numbers of the preview and sends exactly once on a double click, again with the same key after an error', async () => {
    let attempt = 0;
    const mock = stub(() =>
      ++attempt === 1 ? jsonResponse({ error: 'internal' }, 500) : jsonResponse({ id: 'doc9', digital: 12, print: 5 }, 201),
    );
    const app = await toSummary();
    expect(app.container.querySelector('[data-preview]')?.textContent).toBe(
      '12 bekommen es digital, 5 per Post (3 ohne Zugang, 2 ohne Einwilligung)',
    );
    expect(app.text()).toContain('Zugestellt ist zugestellt: Das Dokument lässt sich danach nicht mehr ändern.');
    expect(app.text()).toContain('Einladung zur MV 2027');
    expect(calls(mock).filter((c) => c === `POST ${ADMIN}/recipients`)).toHaveLength(1);

    const send = byText<HTMLButtonElement>(app.container, 'main button', 'Jetzt zustellen');
    await act(async () => {
      send.click();
      send.click();
    });
    await flush();
    expect(await sentMeta(mock)).toHaveLength(1);
    expect(live(app.container)).toContain('Das hat nicht geklappt.');

    await click(byText(app.container, 'main button', 'Jetzt zustellen'));
    await flush();
    const metas = await sentMeta(mock);
    expect(metas).toHaveLength(2);
    expect(metas[1]!.key).toBe(metas[0]!.key);
    expect(metas[0]!.key).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    expect(metas[0]).toMatchObject({
      to: { members: 'active' },
      kind: 'invitation',
      title: { de: 'Einladung zur MV 2027' },
      filename: 'Einladung MV.pdf',
      retain_years: 3,
      print_after_days: 7,
    });
    expect(app.text()).toContain('12 digital, 5 per Post.');
    expect(app.text()).toContain('Die Briefe stehen auf der Druckliste.');
    expect(app.container.querySelector('main a[href="/verwaltung/postfach/doc9"]')?.textContent).toBe('Zum Zustellprotokoll');
    expect(app.container.querySelector('main a[href="/verwaltung/postfach/druckliste"]')?.textContent).toBe('Zur Druckliste');
  });

  it('says nothing about the print list when no letter goes by post', async () => {
    stub(() => jsonResponse({ id: 'doc9', digital: 12, print: 0 }, 201));
    const app = await toSummary();
    await click(byText(app.container, 'main button', 'Jetzt zustellen'));
    await flush();
    expect(app.text()).toContain('12 digital, 0 per Post.');
    expect(app.text()).not.toContain('Druckliste');
  });

  it('shows "Wird zugestellt …" while sending', async () => {
    let release: (r: Response) => void = () => undefined;
    stub(() => new Promise<Response>((resolve) => (release = resolve)));
    const app = await toSummary();
    await click(byText(app.container, 'main button', 'Jetzt zustellen'));
    expect(byText(app.container, 'main button', 'Wird zugestellt …').getAttribute('aria-disabled')).toBe('true');
    expect(app.container.querySelector('main [role="status"].sr-only')?.textContent).toBe('Wird zugestellt …');
    await act(async () => release(jsonResponse({ id: 'doc9', digital: 12, print: 5 }, 201)));
    await flush();
    expect(app.text()).toContain('12 digital, 5 per Post.');
  });

  it('offers "Erneut versuchen" and "Zurück zu Empfänger" when the preview fails', async () => {
    let attempt = 0;
    const mock = stub(undefined, () =>
      ++attempt === 1 ? jsonResponse({ error: 'internal' }, 500) : jsonResponse({ digital: 1, noAccount: 0, noConsent: 0 }),
    );
    const app = await toSummary();
    expect(live(app.container) + app.text()).toContain('Das hat nicht geklappt.');
    expect(app.container.querySelector('[data-preview]')).toBeNull();
    await click(byText(app.container, 'main button', 'Erneut versuchen'));
    await flush();
    expect(calls(mock).filter((c) => c === `POST ${ADMIN}/recipients`)).toHaveLength(2);
    expect(app.container.querySelector('[data-preview]')?.textContent).toBe('1 bekommt es digital');
    expect(byText(app.container, 'main button', 'Jetzt zustellen')).toBeTruthy();
  });

  it('leads back to the recipients when nobody would get the document', async () => {
    stub(undefined, () => jsonResponse({ digital: 0, noAccount: 0, noConsent: 0 }));
    const app = await toSummary();
    expect(app.text()).toContain('Niemand würde dieses Dokument bekommen.');
    expect(app.container.querySelector('main button')?.textContent).not.toContain('Jetzt zustellen');
    await click(byText(app.container, 'main button', 'Zurück zu Empfänger'));
    expect(app.text()).toContain('Schritt 3 von 4');
  });

  it('tells how to deliver to a single member', async () => {
    stub();
    const app = await renderMembersApp({ path: '/verwaltung/postfach/zustellen' });
    await flush();
    await chooseFile(app.container, pdfFile());
    await next(app.container);
    await type(app.container.querySelector('main input[name="title"]'), 'Einladung');
    await next(app.container);
    expect(app.text()).toContain('Für ein einzelnes Mitglied öffne die Person unter „Verwaltung → Personen“');
  });

  it.each([
    ['Später', true],
    ['Jetzt nicht', false],
  ])('"%s" leaves the wizard without a call', async (label, keeps) => {
    const mock = stub();
    const app = await renderMembersApp({ path: '/verwaltung/postfach/zustellen' });
    await flush();
    await chooseFile(app.container, pdfFile());
    await next(app.container);
    await type(app.container.querySelector('main input[name="title"]'), 'Entwurf');
    await click(byText(app.container, 'main button', label));
    await flush();
    expect(app.current().pathname).toBe('/verwaltung/postfach');
    expect(calls(mock).filter((c) => c.startsWith('POST'))).toEqual([]);
    const draft = window.sessionStorage.getItem(DRAFT_KEY);
    if (keeps) {
      expect(JSON.parse(draft ?? '{}')).toMatchObject({ title: 'Entwurf', memberId: '' });
      expect(live(app.container)).toContain('Dein Entwurf ist gemerkt');
      const resume = app.container.querySelector<HTMLAnchorElement>('[data-draft] a');
      expect(resume?.textContent).toBe('Entwurf fortsetzen');
      expect(resume?.getAttribute('href')).toBe('/verwaltung/postfach/zustellen');
      expect(app.container.querySelector('[data-draft]')?.textContent).toContain('„Entwurf“');
    } else {
      expect(draft).toBeNull();
      expect(live(app.container)).toContain('Deine Eingaben sind verworfen.');
      expect(app.container.querySelector('[data-draft]')).toBeNull();
    }
    window.sessionStorage.clear();
  });

  it('explains "Später" and "Jetzt nicht" in the wizard', async () => {
    stub();
    const app = await renderMembersApp({ path: '/verwaltung/postfach/zustellen' });
    await flush();
    expect(app.text()).toContain('Später: Titel und Auswahl bleiben in diesem Tab gemerkt');
    expect(app.text()).toContain('Jetzt nicht: verwirft deine Eingaben.');
  });

  it('never takes "all" from a draft into a delivery to one member', async () => {
    window.sessionStorage.setItem(DRAFT_KEY, JSON.stringify({ title: 'An alle', kind: 'notice', memberId: '', all: true, retainYears: 3, printAfterDays: 7 }));
    const mock = stub();
    const app = await renderMembersApp({ path: '/verwaltung/postfach/zustellen?mitglied=m-7' });
    await flush();
    expect(app.text()).not.toContain('Dein Entwurf ist wieder da.');
    await chooseFile(app.container, pdfFile());
    await next(app.container);
    expect(app.container.querySelector<HTMLInputElement>('main input[name="title"]')?.value).toBe('');
    await type(app.container.querySelector('main input[name="title"]'), 'Bestätigung');
    await next(app.container);
    const radios = [...app.container.querySelectorAll<HTMLInputElement>('main input[type="radio"]')];
    expect(radios.map((r) => r.checked)).toEqual([false, true]);
    await next(app.container);
    await flush();
    const preview = mock.mock.calls.find(([url]) => String(url) === `${ADMIN}/recipients`);
    expect(JSON.parse(String(preview?.[1]?.body))).toEqual({ member: 'm-7' });
    // "Jetzt nicht" here leaves the draft for all alone.
    await click(byText(app.container, 'main button', 'Jetzt nicht'));
    await flush();
    expect(JSON.parse(window.sessionStorage.getItem(DRAFT_KEY) ?? '{}')).toMatchObject({ title: 'An alle' });
    window.sessionStorage.clear();
  });

  it('resumes a draft for one member with that member', async () => {
    window.sessionStorage.setItem(DRAFT_KEY, JSON.stringify({ title: 'Für Erika', kind: 'confirmation', memberId: 'm-7', retainYears: 3, printAfterDays: 7 }));
    stub();
    const app = await renderMembersApp({ path: '/verwaltung/postfach' });
    await flush();
    const resume = app.container.querySelector<HTMLAnchorElement>('[data-draft] a');
    expect(resume?.getAttribute('href')).toBe('/verwaltung/postfach/zustellen?mitglied=m-7');
    await click(resume!);
    await flush();
    expect(app.text()).toContain('Dein Entwurf ist wieder da.');
    window.sessionStorage.clear();
  });

  it('brings the draft of "Später" back, without the file', async () => {
    window.sessionStorage.setItem(DRAFT_KEY, JSON.stringify({ title: 'Entwurf', kind: 'notice', all: true, retainYears: 6, printAfterDays: 3 }));
    stub();
    const app = await renderMembersApp({ path: '/verwaltung/postfach/zustellen' });
    await flush();
    expect(app.text()).toContain('Dein Entwurf ist wieder da.');
    await chooseFile(app.container, pdfFile());
    await next(app.container);
    expect(app.container.querySelector<HTMLInputElement>('main input[name="title"]')?.value).toBe('Entwurf');
    window.sessionStorage.clear();
  });

  it('delivers to the preselected member', async () => {
    const mock = stub();
    const app = await renderMembersApp({ path: '/verwaltung/postfach/zustellen?mitglied=m-7' });
    await flush();
    await chooseFile(app.container, pdfFile());
    await next(app.container);
    await type(app.container.querySelector('main input[name="title"]'), 'Bestätigung');
    await next(app.container);
    await next(app.container);
    await flush();
    const preview = mock.mock.calls.find(([url]) => String(url) === `${ADMIN}/recipients`);
    expect(JSON.parse(String(preview?.[1]?.body))).toEqual({ member: 'm-7' });
  });
});

describe('member detail', () => {
  const member = apiMember('Erika', 'Muster');
  const path = `/verwaltung/personen/${member.id}`;
  const consentPath = `${ADMIN}/members/${member.id}/consent`;

  it('has no section "Digitale Zustellung" without core.inbox.manage', async () => {
    const mock = stubApi({
      rights: rightsOnly('core.members.read', 'core.members.write'),
      routes: { [`GET /api/v1/members/${member.id}`]: () => jsonResponse(member) },
    });
    const app = await renderMembersApp({ path });
    await flush();
    expect(app.container.querySelector('[data-delivery-section]')).toBeNull();
    expect(calls(mock).filter((c) => c.includes('/consent'))).toEqual([]);
  });

  it('enters the paper consent after asking, and then says "auf Papier seit …"', async () => {
    const mock = stubApi({
      rights: rightsOnly('core.members.read', 'core.inbox.manage'),
      routes: {
        [`GET /api/v1/members/${member.id}`]: () => jsonResponse(member),
        [`GET ${consentPath}`]: () => jsonResponse({ given: false }),
        [`PUT ${consentPath}`]: () => jsonResponse({ given: true, since: '2026-10-25T08:00:00Z', by: 'admin' }),
      },
    });
    const app = await renderMembersApp({ path });
    await flush();
    const section = app.container.querySelector<HTMLElement>('[data-delivery-section]')!;
    expect(section.querySelector('h2')?.textContent).toBe('Digitale Zustellung');
    expect(section.textContent).toContain('Ausgeschaltet. Dokumente kommen per Post.');
    expect(section.querySelector(`a[href="/verwaltung/postfach/zustellen?mitglied=${member.id}"]`)?.textContent).toBe(
      'Dokument an dieses Mitglied zustellen',
    );

    await click(byText(section, 'button', 'Papier-Einwilligung eintragen'));
    expect(calls(mock).filter((c) => c.startsWith('PUT'))).toEqual([]);
    expect(section.textContent).toContain('Liegt dir die unterschriebene Einwilligung auf Papier vor?');
    expect(section.textContent).toContain('sofern es Zugang zum Portal hat. Ohne Zugang kommt weiter Post.');
    await click(byText(section, 'button', 'Ja, eintragen'));
    await flush();
    const put = mock.mock.calls.find(([, init]) => init?.method === 'PUT');
    expect(String(put?.[0])).toBe(consentPath);
    expect(JSON.parse(String(put?.[1]?.body))).toEqual({ given: true });
    expect(section.textContent).toContain('auf Papier seit 25. Oktober 2026');
    expect(section.textContent).toContain('sonst weiter per Post');
    expect(byText(section, 'button', 'Einwilligung widerrufen')).toBeTruthy();
  });
});

describe('inbox of the member', () => {
  it('names documents of the board "Vom Vorstand"', async () => {
    stubApi({
      routes: {
        'GET /api/v1/inbox': () =>
          jsonResponse({
            items: [
              { id: 'b1', source: 'core.board', kind: 'notice', title: { de: 'Mitteilung' }, filename: 'm.pdf', size: 10, way: 'digital', deliveredAt: '2026-10-20T08:00:00Z' },
              { id: 'm1', source: 'verwaltung', kind: 'invitation', title: { de: 'Einladung' }, filename: 'e.pdf', size: 10, way: 'digital', deliveredAt: '2026-10-19T08:00:00Z' },
            ],
            unopened: 2,
          }),
        'GET /api/v1/inbox/consent': () => jsonResponse({ member: true, given: true, since: '2026-01-01T00:00:00Z', by: 'self', prompt: 'open' }),
      },
    });
    const app = await renderMembersApp({ path: '/postfach' });
    await flush();
    expect(app.container.querySelector('[data-document="b1"]')?.textContent).toContain('Vom Vorstand');
    expect(app.container.querySelector('[data-document="m1"]')?.textContent).not.toContain('Vom Vorstand');
  });
});
