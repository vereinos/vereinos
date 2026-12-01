import { beforeEach, describe, expect, it } from 'vitest';
import { createI18n } from './i18n';
import { FakeServer } from './test/fake-server';
import { renderApp, type Rendered, until } from './test/helpers';
import { InboxFake, proposal } from './test/inbox-fake';
import { RIGHT_BOOK, RIGHT_READ, RIGHT_SUB_CASH } from './types';

const t = createI18n('de').t;

let server: FakeServer;
let inbox: InboxFake;
beforeEach(() => {
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_BOOK];
  server.addEntry({ account_id: 'acc-bank', text: 'Beitrag Verein' });
  inbox = new InboxFake(server);
});

const notice = (app: Rendered) => app.container.querySelector<HTMLElement>('[data-inbox-notice]');
const conflict = { conflict_sha256: 'c'.repeat(64), conflict_at: '2026-11-24T08:00:00Z', conflict_payload: { count: 7 } };

/** The page with its own content loaded, and the count asked for. */
async function page(path: string, ready: string): Promise<Rendered> {
  const app = await renderApp({ path });
  await until(() => app.text().includes(ready) && inbox.callsTo('GET', '/api/inbox/summary').length > 0);
  return app;
}

describe('the hint on the overview and the cash book', () => {
  it.each([
    ['the cash book', '/', 'Beitrag Verein'],
    ['the overview', '/overview?year=2026', t('overview.year')],
  ])('%s names what waits and links to the inbox', async (_, path, ready) => {
    inbox.items = [proposal(1), proposal(2), proposal(3, conflict), proposal(4, { state: 'BOOKED' })];
    const app = await page(path, ready);
    await until(() => !!notice(app));
    expect(notice(app)!.textContent).toContain(t('inbox.notice.text', { what: `${t('inbox.notice.open', { count: 3 })} und ${t('inbox.notice.conflicts', { count: 1 })}` }));
    expect(notice(app)!.querySelector('a')?.getAttribute('href')).toBe('/inbox');
    expect(notice(app)!.querySelector('a')?.textContent).toBe(t('inbox.notice.link'));
  });

  it('names a single suggestion in the singular, and says nothing while nothing waits', async () => {
    inbox.items = [proposal(1)];
    const app = await page('/', 'Beitrag Verein');
    await until(() => !!notice(app));
    expect(notice(app)!.textContent).toContain(t('inbox.notice.text', { what: '1 Vorschlag' }));
    inbox.items = [proposal(2, { state: 'IGNORED' })];
    const none = await page('/overview?year=2026', t('overview.year'));
    await until(() => inbox.callsTo('GET', '/api/inbox/summary').length === 2);
    expect(notice(none)).toBeNull();
  });

  it('a failed count hides the line without an error on the page', async () => {
    inbox.items = [proposal(1)];
    inbox.failNext('GET', /^\/api\/inbox\/summary$/, 500);
    const app = await page('/', 'Beitrag Verein');
    await until(() => !app.container.querySelector('[aria-busy="true"]'));
    expect(notice(app)).toBeNull();
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
  });

  it('a sub cash box never asks', async () => {
    server.rights = [RIGHT_SUB_CASH];
    server.subCash = ['acc-bank'];
    inbox.items = [proposal(1)];
    const app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Beitrag Verein'));
    expect(inbox.calls).toEqual([]);
    expect(notice(app)).toBeNull();
  });
});
