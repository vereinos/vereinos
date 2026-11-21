// Hive IDs in links are encoded: an unusual ID never changes the path.
import { describe, expect, it } from 'vitest';
import { saveApiaries, saveHives } from './lib/offline';
import { apiary, FakeServer, hive, ME } from './test/fake-server';
import { bindTab, renderApp, until } from './test/helpers';
import { setOnline } from './test/setup';
import type { VarroaStatus } from './types/varroa';

const ID = 'a/b c';
const CREATE = '/hives/a%2Fb%20c/inspections/create';

function seed(server: FakeServer) {
  server.apiaries = [apiary()];
  server.hives = [hive({ id: ID, name: 'Volk 1' })];
}

function createLinks(root: ParentNode): string[] {
  return [...root.querySelectorAll('a')].map((a) => a.getAttribute('href') ?? '').filter((h) => h.endsWith('/inspections/create'));
}

describe('links to a new inspection', () => {
  it('encode the hive ID at "Behandlung eintragen" and the list of inspections', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.varroaStatus = [
      {
        hiveId: ID,
        apiaryId: 'a1',
        countId: 'c1',
        date: '2026-07-18',
        method: 'NATURAL_FALL',
        value: 12,
        threshold: 10,
        treatmentNeeded: true,
      } satisfies VarroaStatus,
    ];
    const app = await renderApp({ path: `/hives/${encodeURIComponent(ID)}` });
    await until(() => createLinks(app.container).length === 2);
    expect(createLinks(app.container)).toEqual([CREATE, CREATE]);
  });

  it('encode the hive ID on the hive page without network', async () => {
    const before = new Date(Date.now() - 60 * 60_000);
    await bindTab(ME, before);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, before);
    await saveHives('a1', [hive({ id: ID, name: 'Volk 1' })], before);
    const server = new FakeServer().install();
    seed(server);
    server.fail['*'] = 0;
    setOnline(false);
    const app = await renderApp({ path: `/hives/${encodeURIComponent(ID)}` });
    await until(() => createLinks(app.container).length > 0);
    expect(createLinks(app.container)).toEqual([CREATE]);
  });
});
