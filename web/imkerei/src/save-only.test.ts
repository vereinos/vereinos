import { describe, expect, it } from 'vitest';

// Acceptance rule (2c-i, 2c-ii): inspections, quick checks and the
// inspections of a batch are written only through lib/save.ts, so the
// offline queue of 2g has one place to hook in.
const sources = import.meta.glob(['./**/*.{ts,tsx}', '!./**/*.test.{ts,tsx}', '!./test/**'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

/** A method followed by one of the paths, as request('POST', '/api/…') or fetch(… { method: 'PATCH' }) would have them. */
const PATHS = String.raw`\/api\/(?:inspections|quick-checks|batch-inspections\/[^\s'"]*?\/inspect)\b`;
const WRITE = new RegExp(String.raw`['"](?:POST|PATCH)['"][\s\S]{0,80}${PATHS}|${PATHS}[^\n]*\n?[^\n]*method:\s*['"](?:POST|PATCH)`);

const code = (source: string) => source.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '');

describe('writes of inspections and quick checks', () => {
  it('found the sources and the one that writes', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(10);
    expect(code(sources['./lib/save.ts']!)).toMatch(WRITE);
  });

  for (const [file, content] of Object.entries(sources)) {
    if (file === './lib/save.ts') continue;
    it(`${file} does not POST or PATCH them itself`, () => {
      expect(code(content)).not.toMatch(WRITE);
    });
  }

  it('catches a write in the shapes it looks for', () => {
    expect(`request<{ id: string }>('POST', '/api/inspections', input)`).toMatch(WRITE);
    expect("request('PATCH', `/api/inspections/${id(x)}`, { status })").toMatch(WRITE);
    expect(`fetch('/api/quick-checks', {\n  method: 'POST',`).toMatch(WRITE);
    expect(`request<Inspection[]>('GET', '/api/inspections?hiveId=1')`).not.toMatch(WRITE);
    expect("request<BatchInspected>('POST', `/api/batch-inspections/${id(batchId)}/inspect`, body)").toMatch(WRITE);
    expect("fetch(`/api/batch-inspections/${b}/inspect`, {\n  method: 'POST',").toMatch(WRITE);
    expect("request<BatchCurrent>('POST', `/api/batch-inspections/${id(batchId)}/skip`)").not.toMatch(WRITE);
    expect("request<Batch>('POST', '/api/batch-inspections', input)").not.toMatch(WRITE);
  });
});
