// Unit tests of the texts of the flows (node:test, no browser):
// `pnpm --filter @vereinos/e2e unit`, run by scripts/check.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { texts } from './i18n.ts';

test('texts are German by default and English on request', () => {
  assert.equal(texts('topbar')('apps'), texts('topbar', 'de')('apps'));
  assert.equal(texts('chat', 'en')('list.title'), 'Conversations');
  assert.notEqual(texts('chat')('list.title'), 'Conversations');
});

test('a missing text names the file', () => {
  assert.throws(() => texts('chat', 'en')('gibt.es.nicht'), /en\.json of chat has no text gibt\.es\.nicht/);
});

test('only a language code picks the file', () => {
  assert.throws(() => texts('chat', '../de'), /not a language code/);
});
