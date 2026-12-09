import { I18nextProvider } from 'react-i18next';
import { describe, expect, it, onTestFinished, vi } from 'vitest';
import { createI18n, SOURCE_LANGUAGES } from '@/i18n';
import { flush, jsonResponse, render } from '@/test/render';
import { GROUPS } from '@/test/roles';
import { coreSentenceKeys, makeRightSentences, useRightSentences } from './right-sentences';
import { CORE_RIGHTS } from './roles';

function sentences(lang: 'de' | 'en', groups = GROUPS) {
  const i18n = createI18n(lang, { fallbackLng: false });
  return makeRightSentences(groups, i18n.t, lang);
}

describe('makeRightSentences', () => {
  it('says core and module rights in plain words', () => {
    const de = sentences('de');
    expect(de.rightSentence('core.members.write')).toEqual({ right: 'core.members.write', text: 'Mitglieder ändern', module: 'core', named: true });
    // Its own sentence where the short title is no sentence.
    expect(de.rightSentence('core.system.read').text).toBe('Domain und Zertifikate ansehen');
    expect(de.rightSentence('imkerei.staende.lesen')).toEqual({ right: 'imkerei.staende.lesen', text: 'Stände und Völker ansehen', module: 'imkerei', named: true });
    expect(sentences('en').rightSentence('imkerei.staende.lesen').text).toBe('View apiaries and hives');
  });

  it('falls back to English, then to "Another right", never the ID', () => {
    const groups = [
      ...GROUPS.slice(0, 1),
      { module: 'kasse', rights: [{ id: 'kasse.buchen', name: { en: 'Book' }, requires: [] }, { id: 'kasse.x', requires: [] }] },
    ];
    const de = sentences('de', groups);
    expect(de.rightSentence('kasse.buchen').text).toBe('Book');
    expect(de.rightSentence('kasse.x')).toEqual({ right: 'kasse.x', text: 'Weiteres Recht aus „kasse“ (Kennung unter „Details“)', module: 'kasse', named: false });
    // A right of a removed module: under its prefix.
    expect(de.rightSentence('alt.lesen')).toEqual({ right: 'alt.lesen', text: 'Ein weiteres Recht (unter „Details“)', module: 'alt', named: false });
  });

  it('groups the core first, then the modules in catalogue order, each right once', () => {
    const got = sentences('de').groupedSentences([
      'imkerei.staende.schreiben',
      'alt.lesen',
      'alt.schreiben',
      'core.members.write',
      'imkerei.staende.lesen',
      'core.members.read',
      'core.members.read',
    ]);
    expect(got.map((g) => [g.module, g.title, g.sentences.map((s) => s.text)])).toEqual([
      ['core', 'Verein', ['Mitglieder lesen', 'Mitglieder ändern']],
      ['imkerei', 'Imkerei', ['Stände und Völker ansehen', 'Stände pflegen']],
      // Rights of removed modules numbered among themselves.
      ['alt', 'alt', ['Weiteres Recht 1 von 2 (Kennung unter „Details“)', 'Weiteres Recht 2 von 2 (Kennung unter „Details“)']],
    ]);
    expect(sentences('de').groupedSentences([])).toEqual([]);
  });

  for (const lang of SOURCE_LANGUAGES) {
    it(`has a sentence for every core right in ${lang}, never its ID`, () => {
      const i18n = createI18n(lang, { fallbackLng: false });
      const s = makeRightSentences(GROUPS, i18n.t, lang);
      for (const right of CORE_RIGHTS) {
        expect(coreSentenceKeys(right).some((k) => i18n.exists(k, { lng: lang, fallbackLng: false })), right).toBe(true);
        const text = s.rightSentence(right).text;
        expect(text, right).not.toContain('core.');
        expect(text, right).not.toContain('rights.sentence');
        expect(text, right).not.toContain('roles.rightShort');
      }
    });
  }
});

describe('useRightSentences', () => {
  function Probe({ right }: { right: string }) {
    return <p data-probe="">{useRightSentences().rightSentence(right).text}</p>;
  }

  async function show(answer: () => Response) {
    const fetch = vi.fn(async (_url: RequestInfo | URL) => answer());
    vi.stubGlobal('fetch', fetch);
    onTestFinished(() => {
      vi.unstubAllGlobals();
    });
    const i18n = createI18n('de', { fallbackLng: false });
    const r = await render(
      <I18nextProvider i18n={i18n}>
        <Probe right="imkerei.staende.lesen" />
        <Probe right="core.members.write" />
      </I18nextProvider>,
    );
    return { fetch, texts: () => [...r.container.querySelectorAll('[data-probe]')].map((p) => p.textContent) };
  }

  it('names module rights once the catalogue is loaded, core rights at once', async () => {
    const { fetch, texts } = await show(() => jsonResponse({ rights: GROUPS.flatMap((g) => g.rights.map((x) => x.id)), groups: GROUPS }));
    await flush();
    expect(texts()).toEqual(['Stände und Völker ansehen', 'Mitglieder ändern']);
    expect(fetch.mock.calls.map(([url]) => String(url))).toEqual(['/api/v1/roles/rights', '/api/v1/roles/rights']);
  });

  it('shows no ID for a module right when the catalogue fails', async () => {
    const { texts } = await show(() => jsonResponse({ error: 'internal' }, 500));
    await flush();
    expect(texts()).toEqual(['Ein weiteres Recht (unter „Details“)', 'Mitglieder ändern']);
  });
});
