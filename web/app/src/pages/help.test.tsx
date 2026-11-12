import { describe, expect, it } from 'vitest';
import { SOURCE_LANGUAGES } from '@/i18n';
import { helpHref } from '@/lib/help';
import { calls, click, flush, jsonResponse, renderApp, SIGNED_OUT, stubApi } from '@/test/render';

const page = (lang: 'de' | 'en') => ({
  id: 'domain',
  lang,
  title: lang === 'de' ? 'Domain und Zertifikate' : 'Domain and certificates',
  html:
    lang === 'de'
      ? '<p>Einleitung</p>\n<h2 id="dns">DNS-Einträge</h2>\n<p>Siehe <a href="/hilfe/konfiguration#public-url">Adresse</a>.</p>\n<h2 id="warten">Warten</h2>\n'
      : '<p>Intro</p>\n<h2 id="dns">DNS records</h2>\n<h2 id="warten">Waiting</h2>\n',
  headings: [
    { id: 'dns', title: lang === 'de' ? 'DNS-Einträge' : 'DNS records' },
    { id: 'warten', title: lang === 'de' ? 'Warten' : 'Waiting' },
  ],
});

const LIST = {
  pages: [
    { id: 'domain', title: 'Domain und Zertifikate' },
    { id: 'konfiguration', title: 'Konfiguration ändern' },
  ],
};

describe('help page', () => {
  it('shows /hilfe/domain#dns signed out, with the section and the focus on it', async () => {
    const fetchMock = stubApi({
      status: SIGNED_OUT,
      routes: { 'GET /api/v1/hilfe/domain?lang=de': () => jsonResponse(page('de')) },
    });
    const app = await renderApp({ path: helpHref('domain', 'dns') });
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Domain und Zertifikate');
    const article = app.container.querySelector('article');
    expect(article?.getAttribute('lang')).toBe('de');
    const section = article?.querySelector('#dns');
    expect(section?.textContent).toBe('DNS-Einträge');
    expect(document.activeElement).toBe(section);
    expect(document.title).toContain('Domain und Zertifikate');
    // Not sent to the sign-in page.
    expect(app.text()).not.toContain('Mit Passkey anmelden');
    expect(app.text()).toContain('Zurück zur Oberfläche');
    expect(calls(fetchMock)).toContain('GET /api/v1/hilfe/domain?lang=de');
  });

  it('lets the keyboard reach code blocks, which may scroll sideways', async () => {
    const withCode = { ...page('de'), html: `${page('de').html}<pre><code>sudo vos-core config get supervisor_socket\n</code></pre>\n` };
    stubApi({ status: SIGNED_OUT, routes: { 'GET /api/v1/hilfe/domain?lang=de': () => jsonResponse(withCode) } });
    const app = await renderApp({ path: helpHref('domain') });
    await flush();
    const pre = app.container.querySelector('article pre');
    expect(pre?.getAttribute('tabindex')).toBe('0');
  });

  it('without a section focuses the title', async () => {
    stubApi({ status: SIGNED_OUT, routes: { 'GET /api/v1/hilfe/domain?lang=de': () => jsonResponse(page('de')) } });
    const app = await renderApp({ path: helpHref('domain') });
    await flush();
    expect(document.activeElement).toBe(app.container.querySelector('h1'));
  });

  it('loads the page again in English after the language changes', async () => {
    const fetchMock = stubApi({
      status: SIGNED_OUT,
      routes: {
        'GET /api/v1/hilfe/domain?lang=de': () => jsonResponse(page('de')),
        'GET /api/v1/hilfe/domain?lang=en': () => jsonResponse(page('en')),
      },
    });
    const app = await renderApp({ path: '/hilfe/domain#dns' });
    await flush();
    const english = [...app.container.querySelectorAll('button')].find((b) => b.textContent === 'English');
    expect(english?.getAttribute('lang')).toBe('en');
    english!.focus();
    await click(english!);
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Domain and certificates');
    // The focus stays on the language button, which now offers German.
    expect(document.activeElement).toBe(english);
    expect(english?.textContent).toBe('Deutsch');
    expect(english?.getAttribute('lang')).toBe('de');
    expect(app.container.querySelector('article')?.getAttribute('lang')).toBe('en');
    expect(app.container.querySelector('#dns')?.textContent).toBe('DNS records');
    expect(app.text()).toContain('Back to the interface');
    expect(calls(fetchMock)).toContain('GET /api/v1/hilfe/domain?lang=en');
  });

  it('asks in the interface language and takes lang from the answer when the core falls back', async () => {
    const fetchMock = stubApi({
      status: SIGNED_OUT,
      routes: { 'GET /api/v1/hilfe/domain?lang=fr': () => jsonResponse(page('en')) },
    });
    const app = await renderApp({ path: helpHref('domain'), settings: { scheme: 'system', language: 'fr' } });
    await flush();
    expect(calls(fetchMock)).toContain('GET /api/v1/hilfe/domain?lang=fr');
    expect(app.container.querySelector('article')?.getAttribute('lang')).toBe('en');
    expect(app.container.querySelector('h1')?.textContent).toBe('Domain and certificates');
  });

  it('says so when the core does not answer, and loads again on request', async () => {
    let fail = true;
    stubApi({
      status: SIGNED_OUT,
      routes: {
        'GET /api/v1/hilfe/domain?lang=de': () =>
          fail ? Promise.reject(new TypeError('offline')) : jsonResponse(page('de')),
      },
    });
    const app = await renderApp({ path: '/hilfe/domain' });
    await flush();
    const alert = app.container.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('Die Hilfe lässt sich gerade nicht laden');
    expect(app.container.querySelector('h1')?.textContent).toBe('Hilfe');
    fail = false;
    const retry = [...app.container.querySelectorAll('button')].find((b) => b.textContent === 'Erneut versuchen');
    await click(retry!);
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Domain und Zertifikate');
  });

  it('names an unknown page and links to the list', async () => {
    stubApi({ status: SIGNED_OUT });
    const app = await renderApp({ path: '/hilfe/gibtsnicht' });
    await flush();
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('Diese Hilfeseite gibt es nicht');
    expect(app.container.querySelector('a[href="/hilfe"]')).not.toBeNull();
  });

  it('lists the pages under /hilfe', async () => {
    stubApi({ status: SIGNED_OUT, routes: { 'GET /api/v1/hilfe?lang=de': () => jsonResponse(LIST) } });
    const app = await renderApp({ path: '/hilfe' });
    await flush();
    const links = [...app.container.querySelectorAll('main li a')].map((a) => [a.getAttribute('href'), a.textContent]);
    expect(links).toEqual([
      ['/hilfe/domain', 'Domain und Zertifikate'],
      ['/hilfe/konfiguration', 'Konfiguration ändern'],
    ]);
  });

  it('follows a link between help pages inside the app', async () => {
    stubApi({
      status: SIGNED_OUT,
      routes: {
        'GET /api/v1/hilfe/domain?lang=de': () => jsonResponse(page('de')),
        'GET /api/v1/hilfe/konfiguration?lang=de': () =>
          jsonResponse({
            id: 'konfiguration',
            lang: 'de',
            title: 'Konfiguration ändern',
            html: '<h2 id="public-url">Die öffentliche Adresse</h2>',
            headings: [{ id: 'public-url', title: 'Die öffentliche Adresse' }],
          }),
      },
    });
    const app = await renderApp({ path: '/hilfe/domain' });
    await flush();
    await click(app.container.querySelector('article a[href="/hilfe/konfiguration#public-url"]'));
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Konfiguration ändern');
    expect(document.activeElement).toBe(app.container.querySelector('#public-url'));
  });

  for (const language of SOURCE_LANGUAGES) {
    it(`renders list, page, error and unknown page in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const settings = { scheme: 'system' as const, language };
      stubApi({
        status: SIGNED_OUT,
        routes: {
          [`GET /api/v1/hilfe?lang=${language}`]: () => jsonResponse(LIST),
          [`GET /api/v1/hilfe/domain?lang=${language}`]: () => jsonResponse(page(language)),
          [`GET /api/v1/hilfe/konfiguration?lang=${language}`]: () => Promise.reject(new TypeError('offline')),
        },
      });
      const views = [];
      for (const path of ['/hilfe', '/hilfe/domain', '/hilfe/konfiguration', '/hilfe/gibtsnicht']) {
        views.push(await renderApp({ path, settings, i18nOptions }));
        await flush();
      }
      expect(missing).toEqual([]);
      const de = language === 'de';
      expect(views[0]!.text()).toContain(de ? 'Kurze Anleitungen' : 'Short guides');
      expect(views[1]!.text()).toContain(de ? 'Alle Hilfeseiten' : 'All help pages');
      expect(views[2]!.text()).toContain(de ? 'Erneut versuchen' : 'Try again');
      expect(views[3]!.text()).toContain(de ? 'gibt es nicht' : 'does not exist');
    });
  }

  it('is the only source that sets HTML', () => {
    const sources = import.meta.glob(['../**/*.{ts,tsx}', '!../**/*.test.{ts,tsx}', '!../test/**'], {
      query: '?raw',
      import: 'default',
      eager: true,
    }) as Record<string, string>;
    expect(Object.keys(sources).length).toBeGreaterThan(10);
    const setting = Object.entries(sources)
      .filter(([, content]) => /dangerouslySetInnerHTML|\.innerHTML\s*=|outerHTML\s*=|insertAdjacentHTML/.test(content))
      .map(([file]) => file);
    expect(setting).toEqual(['./help.tsx']);
  });
});
