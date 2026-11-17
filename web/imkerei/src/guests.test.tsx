import { describe, expect, it } from 'vitest';
import de from './locales/de.json';
import { apiary, FakeServer, hive, ME } from './test/fake-server';
import { button, click, flush, queryButton, renderApp, type Rendered, type } from './test/helpers';
import { RIGHT_HELP, type ApiaryRole } from './types';

const S = de.sharing;

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** The texts of the section headings and person options in the dialog, in their order. */
function people(d: HTMLElement): string[] {
  const fieldset = d.querySelector('fieldset')!;
  return [...fieldset.querySelectorAll('h3, label')].map((e) => (e.tagName === 'H3' ? `# ${e.textContent}` : (e.textContent ?? '').trim()));
}

function owner() {
  const server = new FakeServer().install();
  server.apiaries = [apiary()];
  server.members = { a1: [] };
  return server;
}

describe('"Helfer hinzufügen" with own helpers', () => {
  it('shows "Meine Helfer" first, guests marked, then "Weitere Mitglieder", with one search and one choice', async () => {
    const server = owner();
    server.helpers = [
      { userId: 'sub-tom', name: 'Tom Gartenfreund', guest: true },
      { userId: 'sub-max', name: 'Max Imker', guest: false },
    ];
    server.directory = [
      { userId: 'sub-clara', name: 'Clara Wabenfee' },
      { userId: 'sub-dora', name: 'Dora Drohn' },
    ];
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await click(button(container, S.add));
    const d = dialog();
    expect(people(d)).toEqual([
      `# ${S.myHelpers}`,
      `Tom Gartenfreund${S.guest}`,
      'Max Imker',
      `# ${S.otherMembers}`,
      'Clara Wabenfee',
      'Dora Drohn',
    ]);
    expect(d.textContent).not.toContain(S.noHelpers);
    // One radio group: choosing in one section leaves none chosen in the other.
    const names = new Set([...d.querySelectorAll<HTMLInputElement>('fieldset:first-of-type input[type="radio"]')].map((r) => r.name));
    expect(names.size).toBe(1);

    const search = d.querySelector<HTMLInputElement>('input[type="search"]')!;
    await type(search, 'a');
    expect(people(d)).toEqual([`# ${S.myHelpers}`, `Tom Gartenfreund${S.guest}`, 'Max Imker', `# ${S.otherMembers}`, 'Clara Wabenfee', 'Dora Drohn']);
    await type(search, 'tom');
    expect(people(d)).toEqual([`# ${S.myHelpers}`, `Tom Gartenfreund${S.guest}`, `# ${S.otherMembers}`]);

    const tom = [...d.querySelectorAll('label')].find((l) => l.textContent?.includes('Tom'))!.querySelector('input')!;
    await click(tom);
    await click(button(d, S.addConfirm));
    expect(server.lastBody('POST', '/api/apiaries/a1/members')).toEqual({ userId: 'sub-tom', role: 'VIEWER' });
    expect(document.querySelector('dialog[open]')).toBeNull();
  });

  it('without own helpers says where to invite them, with a link to "Meine Helfer" of the core', async () => {
    const server = owner();
    server.directory = [{ userId: 'sub-clara', name: 'Clara Wabenfee' }];
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await click(button(container, S.add));
    const d = dialog();
    expect(d.textContent).toContain(S.noHelpers);
    const link = [...d.querySelectorAll('a')].find((a) => a.textContent === S.myHelpersLink);
    expect(link?.getAttribute('href')).toBe(`${ME.coreUrl}/konto/helfer`);
    expect(people(d)).toEqual([`# ${S.myHelpers}`, `# ${S.otherMembers}`, 'Clara Wabenfee']);
  });

  it('with nobody to choose still shows the hint', async () => {
    const server = owner();
    server.directory = [];
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await click(button(container, S.add));
    expect(dialog().textContent).toContain(S.nobodyToAdd);
    expect(dialog().textContent).not.toContain('Keine weiteren Mitglieder im Verzeichnis.');
    expect(dialog().textContent).toContain(S.noHelpers);
  });

  it('explains "Gast" once below the list while a guest can be chosen, and not without one', async () => {
    const server = owner();
    server.helpers = [
      { userId: 'sub-tom', name: 'Tom Gartenfreund', guest: true },
      { userId: 'sub-gina', name: 'Gina Gast', guest: true },
      { userId: 'sub-max', name: 'Max Imker', guest: false },
    ];
    server.directory = [{ userId: 'sub-clara', name: 'Clara Wabenfee' }];
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await click(button(container, S.add));
    const d = dialog();
    const hints = () => [...d.querySelectorAll('p')].filter((p) => p.textContent === S.guestHint);
    expect(hints()).toHaveLength(1);
    const hint = hints()[0]!;
    expect(hint.className).toContain('text-body-medium');
    expect(hint.className).toContain('text-on-surface-variant');
    // Below the list: after the last person.
    const labels = [...d.querySelector('fieldset')!.querySelectorAll('label')];
    expect(labels.at(-1)!.compareDocumentPosition(hint) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    await type(d.querySelector<HTMLInputElement>('input[type="search"]')!, 'max');
    expect(hints()).toHaveLength(0);
  });

  it('has no guest hint without guests', async () => {
    const server = owner();
    server.helpers = [{ userId: 'sub-max', name: 'Max Imker', guest: false }];
    server.directory = [{ userId: 'sub-clara', name: 'Clara Wabenfee' }];
    const { container } = await renderApp({ path: '/apiaries/a1' });
    await click(button(container, S.add));
    expect(dialog().textContent).not.toContain(S.guestHint);
  });
});

describe('the help right alone', () => {
  function nav(app: Rendered) {
    return [...(app.container.querySelector('vos-nav')?.children ?? [])].map((a) => a.textContent);
  }

  function helper(role: ApiaryRole) {
    const server = new FakeServer().install();
    server.me = { ...server.me, rights: [RIGHT_HELP] };
    server.apiaries = [apiary({ role, isShared: true, ownerName: 'Anna Imkerin' })];
    server.hives = [hive()];
    return server;
  }

  it('shows "Heute" and "Stände" in the menu, and the start is "Heute" (helper-home.test.tsx)', async () => {
    helper('EDITOR');
    const app = await renderApp({ path: '/' });
    await flush();
    expect(nav(app)).toEqual(['Heute', 'Stände']);
    expect(app.path()).toBe('/');
    expect(app.container.querySelector('h1')?.textContent).toBe('Heute');
  });

  it.each([
    ['EDITOR', true],
    ['VIEWER', false],
  ] as const)('as %s the hive has the write buttons: %s', async (role, want) => {
    helper(role);
    const app = await renderApp({ path: '/hives/h1' });
    await flush();
    expect(queryButton(app.container, 'Aktion erfassen') !== undefined).toBe(want);
  });
});
