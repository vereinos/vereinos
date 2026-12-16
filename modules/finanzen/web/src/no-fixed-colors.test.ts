import { describe, expect, it } from 'vitest';

// Acceptance rule: colours only come from the M3 tokens in @vereinos/ui
// (as modules/chat/web/src/no-fixed-colors.test.ts).
const sources = import.meta.glob(['./**/*.{ts,tsx,css}', '!./**/*.test.{ts,tsx}'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

const PALETTE =
  /\b(?:bg|text|border|ring|outline|fill|stroke|from|via|to|shadow|accent|decoration|divide|caret|placeholder)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|black|white)(?:-\d{2,3})?\b/;

describe('finanzen sources', () => {
  it('found files to check', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(10);
  });

  for (const [file, content] of Object.entries(sources)) {
    it(`${file} uses no fixed colours`, () => {
      expect(content).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
      expect(content).not.toMatch(/\b(?:rgba?|hsla?|oklch|oklab|hwb)\(/);
      expect(content).not.toMatch(PALETTE);
    });
  }

  it('never set HTML from strings', () => {
    for (const [file, content] of Object.entries(sources)) {
      if (file.startsWith('./test/')) continue;
      expect(content, file).not.toMatch(/dangerouslySetInnerHTML|innerHTML\s*=|insertAdjacentHTML|outerHTML\s*=/);
    }
  });

  // session.ts keeps a time stamp of the last sign-in, inbox-hint.ts the
  // flag "Jetzt nicht" and the draft of "Später" (module ID and cutoff day)
  // of the inbox wizard, read-notice.ts whether the notice "Entscheiden
  // braucht Leserecht" was acknowledged, import-draft.ts the mapping of
  // the import wizard in sessionStorage of the tab (never the file),
  // nothing else: the module keeps no data on the device (no names, no
  // amounts of entries).
  it('keep no API data in the browser', () => {
    const allowed = ['./lib/session.ts', './lib/inbox-hint.ts', './lib/read-notice.ts', './lib/import-draft.ts'];
    for (const [file, content] of Object.entries(sources)) {
      if (file.startsWith('./test/') || allowed.includes(file)) continue;
      expect(content, file).not.toMatch(/localStorage|sessionStorage|indexedDB|persistQueryClient|caches\./);
    }
    const hint = sources['./lib/inbox-hint.ts']!;
    expect(hint).not.toMatch(/sessionStorage|indexedDB/);
    expect([...hint.matchAll(/'(finanzen\.[a-z.]+)'/g)].map((m) => m[1])).toEqual(['finanzen.inbox.wizard', 'finanzen.inbox.draft']);
    expect(hint).toMatch(/return \{ module, cutoff \};/);
    const notice = sources['./lib/read-notice.ts']!;
    expect(notice).not.toMatch(/sessionStorage|indexedDB/);
    expect([...notice.matchAll(/'(finanzen\.[a-zA-Z.]+)'/g)].map((m) => m[1])).toEqual(['finanzen.readNotice']);
    expect([...notice.matchAll(/setItem\(([^)]*)\)/g)].map((m) => m[1])).toEqual(["KEY, 'seen'"]);
    // The import: one key per year in sessionStorage, written only with the cleaned draft; never localStorage.
    const draft = sources['./lib/import-draft.ts']!;
    expect(draft).not.toMatch(/localStorage|indexedDB/);
    expect([...draft.matchAll(/'(finanzen\.[a-zA-Z.]+)'/g)].map((m) => m[1])).toEqual(['finanzen.import.draft.']);
    expect([...draft.matchAll(/setItem\(([^)]*)\)/g)].map((m) => m[1])).toEqual(['PREFIX + year, JSON.stringify(clean']);
  });
});
