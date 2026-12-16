import { describe, expect, it } from 'vitest';
import { api } from './lib/api';

// Acceptance rule (2c-i, 2c-ii, 2g-ii-b, 2g-ii-c-ii-b-iii): inspections
// (deleting them too), quick checks and every step of a batch inspection
// but deleting it are written only through lib/save.ts, so the offline
// queue has one place to hook in.
const sources = import.meta.glob(['./**/*.{ts,tsx}', '!./**/*.test.{ts,tsx}', '!./test/**'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

/** A method followed by one of the paths, as request('POST', '/api/…') or fetch(… { method: 'PATCH' }) would have them. */
const PATHS = String.raw`\/api\/(?:inspections|quick-checks|batch-inspections\/[^\s'"]*?\/inspect)\b`;
const WRITE = new RegExp(String.raw`['"](?:POST|PATCH)['"][\s\S]{0,80}${PATHS}|${PATHS}[^\n]*\n?[^\n]*method:\s*['"](?:POST|PATCH)`);

/**
 * Any write to /api/batch-inspections…: POST, PATCH or PUT on any of its
 * paths, DELETE on all but the batch itself (/api/batch-inspections/${…}).
 */
const BATCH_WRITE = new RegExp(
  String.raw`['"](?:POST|PATCH|PUT)['"][\s\S]{0,80}\/api\/batch-inspections\b` +
    String.raw`|['"]DELETE['"][\s\S]{0,80}\/api\/batch-inspections(?!\/\$\{[^}]*\}[\`'"])`,
);

/** A DELETE of an inspection (2g-ii-c-ii-b-iii): only lib/save.ts builds it, so the queue can take it. */
const DELETE_INSPECTION = new RegExp(String.raw`['"]DELETE['"][\s\S]{0,80}\/api\/inspections\b`);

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
      expect(code(content)).not.toMatch(BATCH_WRITE);
      expect(code(content)).not.toMatch(DELETE_INSPECTION);
    });
  }

  it('lib/save.ts writes the steps of a batch inspection', () => {
    expect(code(sources['./lib/save.ts']!)).toMatch(BATCH_WRITE);
  });

  it('the API client has no writes of a batch inspection but deleting it', () => {
    for (const gone of ['createBatch', 'startBatch', 'skipBatchHive', 'cancelBatchHive']) expect(api).not.toHaveProperty(gone);
    expect(api).toHaveProperty('deleteBatch');
  });

  it('the API client does not delete inspections itself', () => {
    expect(api).not.toHaveProperty('deleteInspection');
    expect("request<void>('DELETE', `/api/inspections/${id(inspectionId)}`)").toMatch(DELETE_INSPECTION);
    expect("request<void>('DELETE', `/api/actions/${id(actionId)}`)").not.toMatch(DELETE_INSPECTION);
  });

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

  it('catches a write of a batch inspection in the shapes it looks for', () => {
    expect("request<Batch>('POST', '/api/batch-inspections', input)").toMatch(BATCH_WRITE);
    expect("request<Batch>('POST', `/api/batch-inspections/${id(batchId)}/start`)").toMatch(BATCH_WRITE);
    expect("request<BatchCurrent>('POST', `/api/batch-inspections/${id(batchId)}/skip`, skip)").toMatch(BATCH_WRITE);
    expect("request<Batch>('DELETE', `/api/batch-inspections/${id(batchId)}/hives/${id(hiveId)}`)").toMatch(BATCH_WRITE);
    expect("request<Batch>('PATCH', `/api/batch-inspections/${id(batchId)}`, { name })").toMatch(BATCH_WRITE);
    expect("request<void>('DELETE', `/api/batch-inspections/${id(batchId)}`)").not.toMatch(BATCH_WRITE);
    expect("request<Batch>('GET', `/api/batch-inspections/${id(batchId)}`)").not.toMatch(BATCH_WRITE);
  });
});
