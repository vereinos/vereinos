// Unit tests of the helpers of the core flows (node:test, no browser):
// `pnpm --filter @vereinos/e2e unit`, run by scripts/check.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { AUTH_BURST, take } from './core.ts';

const perMs = 10 / 60_000; // 10 a minute, without the margin

test('take: a fresh bucket lets the burst through at once, then one per 6 s', () => {
  let b = undefined;
  for (let i = 0; i < AUTH_BURST; i++) {
    const r = take(b, 1, 0, AUTH_BURST, perMs);
    assert.equal(r.wait, 0, `request ${i + 1}`);
    b = r.bucket;
  }
  const sixth = take(b, 1, 0, AUTH_BURST, perMs);
  assert.equal(sixth.wait, 6000);
  // A request promised for later counts: the next one waits behind it.
  assert.equal(take(sixth.bucket, 2, 0, AUTH_BURST, perMs).wait, 18_000);
});

test('take: the bucket refills over time, never beyond the burst', () => {
  const empty = { tokens: 0, at: 0 };
  assert.equal(take(empty, 2, 12_000, AUTH_BURST, perMs).wait, 0);
  assert.equal(take(empty, 1, 6_000, AUTH_BURST, perMs).wait, 0);
  const late = take(empty, AUTH_BURST + 1, 3_600_000, AUTH_BURST, perMs);
  assert.equal(late.wait, 6000);
});
