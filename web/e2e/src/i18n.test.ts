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

test('the core packages are read from web/, the modules from modules/<id>/web', () => {
  assert.equal(texts('app', 'en')('app.name'), 'VereinOS');
  assert.equal(texts('imkerei', 'en')('app.name'), 'Beekeeping');
  assert.throws(() => texts('../app'), /not a package/);
  assert.throws(() => texts('gibt-es-nicht'), /ENOENT/);
});
