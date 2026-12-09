import { describe, expect, it } from 'vitest';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, stubApi } from '@/test/render';
import { PHONE, setDevice } from '@/test/media';
import { stubWebAuthn } from '@/test/webauthn';

const MEMBER = { id: 'm-1', given_name: 'Anna', family_name: 'Imkerin', joined_on: '2020-01-01', left_on: null, status: 'active' };
const PREVIEW = 'GET /api/v1/members/m-1/erase-preview';
const ERASE = 'POST /api/v1/members/m-1/erase';
const RIGHTS = rightsOnly('core.members.read', 'core.privacy.manage');

function button(container: ParentNode, text: string) {
  const b = [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}" in ${container.textContent}`);
  return b as HTMLElement;
}
const openDialog = () => document.querySelector('dialog[open]') as HTMLDialogElement;
const section = (c: HTMLElement) => c.querySelector('[data-erase-section]') as HTMLElement;

/** Routes for the confirmation with a passkey; fresh() tells whether it happened. */
function reauth() {
  let confirmed = false;
  return {
    fresh: () => confirmed,
    routes: {
      'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
      'POST /api/v1/auth/reauth/finish': () => {
        confirmed = true;
        return jsonResponse({});
      },
    },
  };
}

async function openPage() {
  const app = await renderApp({ path: '/verwaltung/mitglieder/m-1' });
  await flush();
  await flush();
  return app;
}

describe('erase on request', () => {
  it('shows the notice instead of the button on a phone', async () => {
    setDevice(PHONE);
    const mock = stubApi({ rights: RIGHTS, routes: { 'GET /api/v1/members/m-1': () => jsonResponse(MEMBER) } });
    const app = await openPage();
    const s = section(app.container);
    expect(s.querySelector('h2')?.textContent).toBe('Löschen auf Antrag');
    expect(s.querySelectorAll('[data-desktop-only="members"]')).toHaveLength(1);
    expect([...s.querySelectorAll('button')].map((b) => b.textContent?.trim())).toEqual(['Trotzdem in der Desktop-Ansicht öffnen']);
    expect(app.container.querySelector<HTMLInputElement>('main input')?.value).toBe('Anna');
    expect(calls(mock)).not.toContain(PREVIEW);
  });

  it('names modules, what stays and that it is final; Cancel has the focus and calls nothing', async () => {
    const mock = stubApi({
      rights: RIGHTS,
      routes: {
        'GET /api/v1/members/m-1': () => jsonResponse(MEMBER),
        [PREVIEW]: () => jsonResponse({ account: true, modules: ['chat', 'imkerei'] }),
      },
    });
    const app = await openPage();
    expect(section(app.container).querySelector('h2')?.textContent).toBe('Löschen auf Antrag');
    await click(button(section(app.container), 'Mitglied löschen …'));
    await flush();
    const dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Mitglied endgültig löschen?');
    const goes = dialog.querySelector('[data-erase-goes]')?.textContent ?? '';
    expect(goes).toContain('seinen Zugang');
    expect(goes).toContain('chat, imkerei');
    const stays = dialog.querySelector('[data-erase-stays]')?.textContent ?? '';
    expect(stays).toContain('gesetzlich aufbewahren');
    expect(stays).toContain('Bestandsbuch der Imkerei');
    expect(stays).toContain('Löschprotokoll');
    expect(stays).toContain('ohne Namen');
    expect(dialog.textContent).toContain('nicht rückgängig');
    expect(dialog.textContent).not.toContain('Anna');
    expect(document.activeElement?.textContent).toBe('Abbrechen');

    await click(button(dialog, 'Abbrechen'));
    await flush();
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(calls(mock)).not.toContain(ERASE);
  });

  it('without an account names the modules that know members and what they keep', async () => {
    stubApi({
      rights: RIGHTS,
      routes: {
        'GET /api/v1/members/m-1': () => jsonResponse(MEMBER),
        [PREVIEW]: () => jsonResponse({ account: false, modules: ['beitraege'] }),
      },
    });
    const app = await openPage();
    await click(button(section(app.container), 'Mitglied löschen …'));
    await flush();
    const dialog = openDialog();
    const goes = dialog.querySelector('[data-erase-goes]')?.textContent;
    expect(goes).not.toContain('Zugang');
    expect(goes).toContain('beitraege');
    expect(dialog.querySelector('[data-erase-stays]')?.textContent).toContain('aufbewahren');
  });

  it('without an account and without such modules names no module and nothing a module keeps', async () => {
    stubApi({
      rights: RIGHTS,
      routes: {
        'GET /api/v1/members/m-1': () => jsonResponse(MEMBER),
        [PREVIEW]: () => jsonResponse({ account: false, modules: [] }),
      },
    });
    const app = await openPage();
    await click(button(section(app.container), 'Mitglied löschen …'));
    await flush();
    const dialog = openDialog();
    expect(dialog.querySelector('[data-erase-goes]')?.textContent).not.toContain('Zugang');
    expect(dialog.querySelector('[data-erase-stays]')?.textContent).not.toContain('Bestandsbuch');
  });

  it('confirms, then asks for a fresh confirmation, erases and goes to the list with a notice', async () => {
    stubWebAuthn();
    const r = reauth();
    const mock = stubApi({
      rights: RIGHTS,
      routes: {
        ...r.routes,
        'GET /api/v1/members/m-1': () => jsonResponse(MEMBER),
        'GET /api/v1/members': () => jsonResponse({ members: [], limit: 500, offset: 0 }),
        [PREVIEW]: () => jsonResponse({ account: true, modules: ['imkerei'] }),
        [ERASE]: () => (r.fresh() ? jsonResponse({ erasure: 'e-1' }) : jsonResponse({ error: 'reauth_required' }, 403)),
      },
    });
    const app = await openPage();
    await click(button(section(app.container), 'Mitglied löschen …'));
    await flush();
    expect(calls(mock)).not.toContain(ERASE);
    expect(calls(mock)).not.toContain('POST /api/v1/auth/reauth/begin');
    await click(button(openDialog(), 'Endgültig löschen'));
    await flush();
    const reauthDialog = openDialog();
    expect(reauthDialog.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    await click(button(reauthDialog, 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    await flush();
    expect(calls(mock).filter((c) => c === ERASE)).toHaveLength(2);
    expect(app.container.querySelector('h1')?.textContent).toBe('Mitglieder');
    expect(app.container.textContent).toContain('Mitglied gelöscht.');
  });

  it('explains a refusal and stays on the page', async () => {
    for (const [answer, text] of [
      [jsonResponse({ error: 'self' }, 409), 'dein eigenes Mitglied'],
      [jsonResponse({ error: 'last_admin' }, 409), 'letzte mit Administration'],
      [jsonResponse({ error: 'forbidden' }, 403), 'nicht entziehen darfst'],
    ] as const) {
      stubApi({
        rights: RIGHTS,
        routes: {
          'GET /api/v1/members/m-1': () => jsonResponse(MEMBER),
          [PREVIEW]: () => jsonResponse({ account: true, modules: [] }),
          [ERASE]: () => answer.clone(),
        },
      });
      const app = await openPage();
      await click(button(section(app.container), 'Mitglied löschen …'));
      await flush();
      await click(button(openDialog(), 'Endgültig löschen'));
      await flush();
      expect(section(app.container).querySelector('[aria-live="assertive"]')?.textContent).toContain(text);
      expect(app.container.querySelector('h1')?.textContent).not.toBe('Mitglieder');
    }
  });

  it('has no section without core.privacy.manage', async () => {
    const mock = stubApi({
      rights: rightsOnly('core.members.read', 'core.members.write'),
      routes: { 'GET /api/v1/members/m-1': () => jsonResponse(MEMBER) },
    });
    const app = await openPage();
    expect(app.container.querySelector('h1')?.textContent).toBeTruthy();
    expect(section(app.container)).toBeNull();
    expect(calls(mock).some((c) => c.includes('/erase'))).toBe(false);
  });
});
