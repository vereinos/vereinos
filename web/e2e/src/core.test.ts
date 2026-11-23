// Unit tests of the helpers of the core flows (node:test, no browser):
// `pnpm --filter @vereinos/e2e unit`, run by scripts/check.
import assert from 'node:assert/strict';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, utimesSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { AUTH_BURST, NO_OWNER_MS, lockIn, take } from './core.ts';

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

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** A lock directory as another holder would have left it. */
function foreignLock(dir: string, owner: string | undefined, ageMs = 0): string {
  const lock = path.join(dir, 'turn.lock');
  mkdirSync(lock);
  if (owner !== undefined) writeFileSync(path.join(lock, 'owner'), owner);
  const at = new Date(Date.now() - ageMs);
  utimesSync(lock, at, at);
  return lock;
}

/**
 * Whether lockIn gets the lock within ms. If not, the foreign lock is then
 * removed, so the waiting call ends too.
 */
async function takesWithin(dir: string, ms: number): Promise<boolean> {
  const got = lockIn(dir, 'turn', async () => true);
  const within = await Promise.race([got, sleep(ms).then(() => false)]);
  if (!within) {
    rmSync(path.join(dir, 'turn.lock'), { recursive: true, force: true });
    await got;
  }
  return within;
}

test('lockIn: one holder at a time, released afterwards', async () => {
  const dir = mkdtempSync(path.join(tmpdir(), 'vos-lock-'));
  let inside = 0;
  let most = 0;
  const turn = () =>
    lockIn(dir, 'turn', async () => {
      inside++;
      most = Math.max(most, inside);
      await sleep(30);
      inside--;
    });
  await Promise.all([turn(), turn(), turn()]);
  assert.equal(most, 1);
  assert.equal(existsSync(path.join(dir, 'turn.lock')), false);
});

test('lockIn: the lock of a living holder is never broken, however old', async () => {
  const dir = mkdtempSync(path.join(tmpdir(), 'vos-lock-'));
  foreignLock(dir, `${process.pid} other`, 3_600_000);
  assert.equal(await takesWithin(dir, 400), false);
});

test('lockIn: the lock of a dead holder is broken', async () => {
  const dir = mkdtempSync(path.join(tmpdir(), 'vos-lock-'));
  foreignLock(dir, '2147483646 dead');
  assert.equal(await takesWithin(dir, 2000), true);
});

for (const [name, owner] of [
  ['missing', undefined],
  ['empty', ''],
] as const) {
  test(`lockIn: owner file ${name}: wait while new, break after NO_OWNER_MS`, async () => {
    const fresh = mkdtempSync(path.join(tmpdir(), 'vos-lock-'));
    foreignLock(fresh, owner);
    assert.equal(await takesWithin(fresh, 400), false);
    const old = mkdtempSync(path.join(tmpdir(), 'vos-lock-'));
    foreignLock(old, owner, NO_OWNER_MS + 1000);
    assert.equal(await takesWithin(old, 2000), true);
  });
}

test('lockIn: a lock taken over by another is not removed on release', async () => {
  const dir = mkdtempSync(path.join(tmpdir(), 'vos-lock-'));
  const lock = path.join(dir, 'turn.lock');
  await lockIn(dir, 'turn', async () => {
    writeFileSync(path.join(lock, 'owner'), `${process.pid} other`);
  });
  assert.equal(readFileSync(path.join(lock, 'owner'), 'utf8'), `${process.pid} other`);
});
