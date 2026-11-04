import { afterEach, describe, expect, it, vi } from 'vitest';
import { apiCall, apiGetOrNull } from './api';

function answer(body: string, status = 200) {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(body, { status, headers: { 'Content-Type': 'application/json' } })));
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('apiGetOrNull', () => {
  it('gives the JSON null of an empty state as null', async () => {
    answer('null');
    await expect(apiGetOrNull('/x')).resolves.toBeNull();
  });

  it('still rejects an answer that is no JSON', async () => {
    answer('<html>');
    await expect(apiGetOrNull('/x')).rejects.toMatchObject({ status: 200, code: 'invalid_response' });
  });

  it('throws the error code like apiCall', async () => {
    answer('{"error":"not_found"}', 404);
    await expect(apiGetOrNull('/x')).rejects.toMatchObject({ status: 404, code: 'not_found' });
  });
});

describe('apiCall', () => {
  it('rejects the JSON null', async () => {
    answer('null');
    await expect(apiCall('GET', '/x')).rejects.toMatchObject({ status: 200, code: 'invalid_response' });
  });

  it('returns the parsed answer', async () => {
    answer('{"a":1}');
    await expect(apiCall('GET', '/x')).resolves.toEqual({ a: 1 });
  });
});
