import { describe, expect, it } from 'vitest';
import { retry } from './api/hooks';
import { ApiError } from './lib/api';
import { goTo } from './lib/navigate';
import { apiary, FakeServer, hive, inspection } from './test/fake-server';
import { button, click, controls, field, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import { RIGHT_READ } from './types';

const WRITE = /anlegen|erfassen|[Bb]earbeiten|einrichten|hinzufügen|[Ll]öschen|Archivieren/;

describe('sign-in', () => {
  it('a 401 leads to /login exactly once', async () => {
    const server = new FakeServer().install();
    server.fail['*'] = 401;
    const app = await renderApp({ path: '/apiaries/a1' });
    expect(goTo).toHaveBeenCalledTimes(1);
    expect(goTo).toHaveBeenCalledWith('/login');
    expect(app.text()).toContain('Weiter zur Anmeldung');
  });

  it('a 401 right after a sign-in does not loop', async () => {
    window.sessionStorage.setItem('imkerei.sign-in', String(Date.now() - 5_000));
    const server = new FakeServer().install();
    server.fail['*'] = 401;
    const app = await renderApp({ path: '/apiaries' });
    expect(goTo).not.toHaveBeenCalled();
    expect(app.text()).toContain('Anmeldung nicht möglich');
    expect(button(app.container, 'Anmelden').getAttribute('href')).toBe('/login');
  });

  it('a working session clears the mark, so a later 401 may redirect again', async () => {
    window.sessionStorage.setItem('imkerei.sign-in', String(Date.now() - 5_000));
    new FakeServer().install();
    await renderApp({ path: '/apiaries' });
    expect(window.sessionStorage.getItem('imkerei.sign-in')).toBeNull();
  });

  it('loads the top bar from the core address of /api/me', async () => {
    new FakeServer().install();
    const app = await renderApp({ path: '/apiaries' });
    const bar = app.container.querySelector('vos-topbar')!;
    expect(bar.getAttribute('core')).toBe('https://verein.example');
    expect(bar.getAttribute('current')).toBe('imkerei');
    expect(document.head.querySelector('script')?.getAttribute('src')).toBe('https://verein.example/sdk/topbar.v1.js');
  });
});

describe('errors', () => {
  it('403 shows "Keine Berechtigung"', async () => {
    const server = new FakeServer().install();
    server.fail['GET /api/me'] = 403;
    const app = await renderApp({ path: '/apiaries' });
    expect(app.text()).toContain('Keine Berechtigung');
    expect(app.text()).not.toContain('server text');
  });

  it('403 on a page shows "Keine Berechtigung" there', async () => {
    const server = new FakeServer().install();
    server.fail['GET /api/hives/h9'] = 403;
    const app = await renderApp({ path: '/hives/h9' });
    expect(app.text()).toContain('Keine Berechtigung');
  });

  it('404 shows "Nicht gefunden", as does an unknown path', async () => {
    new FakeServer().install();
    let app = await renderApp({ path: '/inspections/nope' });
    expect(app.text()).toContain('Nicht gefunden');
    app = await renderApp({ path: '/gibt/es/nicht' });
    expect(app.text()).toContain('Nicht gefunden');
  });

  it('other failures get a message of their own, never the server text', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.fail['POST /api/hives'] = 400;
    const app = await renderApp({ path: '/hives/create?apiaryId=a1' });
    await type(field(app.container, 'Name'), 'Volk');
    await submit(app.container, 'Anlegen');
    expect(app.text()).toContain('Die Angaben passen so nicht.');
    expect(app.text()).not.toContain('server text');

    server.fail['GET /api/apiaries'] = 500;
    const list = await renderApp({ path: '/apiaries' });
    expect(list.text()).toContain('Die Daten konnten nicht geladen werden.');
    expect(list.text()).not.toContain('server text');
    delete server.fail['GET /api/apiaries'];
    await click(button(list.container, 'Noch einmal versuchen'));
    expect(list.text()).toContain('Garten am Bach');
  });

  it('without network says "Keine Verbindung" and cannot save', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    const app = await renderApp({ path: '/apiaries/create' });
    setOnline(false);
    await click(app.container);
    expect(app.text()).toContain('Keine Verbindung');
    const save = [...app.container.querySelectorAll<HTMLButtonElement>('button[type="submit"]')][0]!;
    expect(save.disabled).toBe(true);

    server.fail['*'] = 0;
    const offline = await renderApp({ path: '/apiaries' });
    expect(offline.text()).toContain('Ohne Netz geht das gerade nicht.');
  });
});

describe('retry', () => {
  it('retries server errors and lost answers online, never 4xx or offline', () => {
    expect(retry(0, new ApiError(503))).toBe(true);
    expect(retry(2, new ApiError(503))).toBe(false);
    expect(retry(0, new ApiError(404))).toBe(false);
    expect(retry(0, new ApiError(0))).toBe(true);
    setOnline(false);
    expect(retry(0, new ApiError(0))).toBe(false);
  });
});

describe('write controls', () => {
  function seed(server: FakeServer, role: 'OWNER' | 'EDITOR' | 'VIEWER') {
    server.apiaries = [apiary({ role, isShared: role !== 'OWNER' })];
    server.hives = [hive()];
    server.inspections = [inspection()];
  }

  for (const path of ['/apiaries', '/apiaries/a1', '/hives/h1', '/inspections/i1']) {
    it(`none without the write right on ${path}`, async () => {
      const server = new FakeServer().install();
      server.me = { ...server.me, rights: [RIGHT_READ] };
      seed(server, 'OWNER');
      const app = await renderApp({ path });
      expect(controls(app.container).filter((c) => WRITE.test(c))).toEqual([]);
    });

    it(`none as VIEWER on ${path}`, async () => {
      const server = new FakeServer().install();
      seed(server, 'VIEWER');
      const app = await renderApp({ path });
      // Creating an apiary of one's own stays possible on the list.
      const allowed = path === '/apiaries' ? ['Stand anlegen'] : [];
      expect(controls(app.container).filter((c) => WRITE.test(c))).toEqual(allowed);
    });
  }

  it('without the write right, the empty list has no create button', async () => {
    const server = new FakeServer().install();
    server.me = { ...server.me, rights: [RIGHT_READ] };
    const app = await renderApp({ path: '/apiaries' });
    expect(app.text()).toContain('Noch keine Stände');
    expect(controls(app.container).filter((c) => WRITE.test(c))).toEqual([]);
  });

  it('forms are refused without the right to write', async () => {
    const server = new FakeServer().install();
    seed(server, 'VIEWER');
    for (const path of ['/apiaries/a1/edit', '/hives/create?apiaryId=a1', '/hives/h1/edit', '/hives/h1/inspections/create', '/inspections/i1/edit']) {
      const app = await renderApp({ path });
      expect(app.text(), path).toContain('Keine Berechtigung');
      expect(app.container.querySelector('form'), path).toBeNull();
    }
  });

  it('editors change hives and inspections, not the apiary', async () => {
    const server = new FakeServer().install();
    seed(server, 'EDITOR');
    let app = await renderApp({ path: '/apiaries/a1' });
    expect(controls(app.container).filter((c) => WRITE.test(c))).toEqual(['Volk anlegen']);
    app = await renderApp({ path: '/hives/h1' });
    expect(controls(app.container).filter((c) => WRITE.test(c))).toEqual([
      'Bearbeiten',
      'Archivieren',
      'Zargen einrichten',
      'Durchsicht erfassen',
      'Zählung erfassen',
      'Aktion erfassen',
    ]);
  });
});
