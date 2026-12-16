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

describe('imkerei sources', () => {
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

  // session.ts keeps a time stamp; drafts.ts the local drafts ("Später")
  // without notes or persons, cleared at every 401 (lib/drafts.ts); queue.ts
  // the offline queue and its snapshots (2g-i), with fixed retention;
  // honey.ts the last label sheet and "Jetzt nicht" of the honey
  // introduction, no data of the server (3c-ii); sales.ts the last channel
  // of the quick sale and the time of "Jetzt nicht" of its setup (3e-ii);
  // follow-up.ts the mark of the follow-up wizard of a harvest (W3).
  it('keep no API data in the browser', () => {
    const allowed = ['./lib/session.ts', './lib/drafts.ts', './lib/queue.ts', './lib/honey.ts', './lib/sales.ts', './lib/follow-up.ts', './lib/varroa.ts'];
    for (const [file, content] of Object.entries(sources)) {
      if (file.startsWith('./test/') || allowed.includes(file)) continue;
      expect(content, file).not.toMatch(/localStorage|sessionStorage|indexedDB|persistQueryClient/);
    }
  });
});
