// Unit tests of the screenshot paths (node:test, no browser):
// `pnpm --filter @vereinos/e2e unit`, run by scripts/check.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { Shots, folderMap, slug, testFolders } from './shots.ts';

const SELFTEST = ['Selbsttest', 'Selbsttest: absichtlich gescheitert', 'Selbsttest: danach grün'];

test('two tests of one file get different folders', () => {
  const [a, b] = testFolders(SELFTEST);
  assert.equal(new Shots('selftest', 'selftest', a!).dir, 'screenshots/selftest/selftest/selbsttest');
  assert.equal(new Shots('selftest', 'selftest', b!).dir, 'screenshots/selftest/selftest/selbsttest-absichtlich-gescheitert');
});

test('a test alone in its file gets a folder as well', () => {
  assert.deepEqual(testFolders(['KI']), ['ki']);
  assert.equal(new Shots('core/ki', 'desktop-hell', 'ki').dir, 'screenshots/core/ki/desktop-hell/ki');
});

test('the same slug gets -2, -3 … in the order of the file', () => {
  assert.deepEqual(testFolders(['Update: alt', 'Update alt', 'Update – alt!', 'Neu']), ['update-alt', 'update-alt-2', 'update-alt-3', 'neu']);
  // Equal titles (in different describe blocks) are told apart as well.
  assert.deepEqual(testFolders(['Lager', 'Lager']), ['lager', 'lager-2']);
  // A title whose slug is already taken by a suffix moves on to the next free one.
  assert.deepEqual(testFolders(['a-2', 'a', 'A']), ['a-2', 'a', 'a-3']);
});

test('folderMap numbers per file, by test id', () => {
  const file = (prefix: string) => [
    { id: `${prefix}1`, title: 'Lager' },
    { id: `${prefix}2`, title: 'Lager!' },
  ];
  assert.deepEqual(folderMap([file('a'), file('b')]), { a1: 'lager', a2: 'lager-2', b1: 'lager', b2: 'lager-2' });
});

test('step numbers count per test from 01', () => {
  const a = new Shots('imkerei/lager', 'mobile-hell', 'lager');
  const b = new Shots('imkerei/lager', 'mobile-hell', 'lager-leer');
  assert.equal(a.next('Übersicht'), 'screenshots/imkerei/lager/mobile-hell/lager/01-ubersicht.png');
  assert.equal(a.next('Dialog offen'), 'screenshots/imkerei/lager/mobile-hell/lager/02-dialog-offen.png');
  assert.equal(b.next('Übersicht'), 'screenshots/imkerei/lager/mobile-hell/lager-leer/01-ubersicht.png');
});

test('the failure screenshot lies in the folder of the test', () => {
  const s = new Shots('selftest', 'selftest', 'selbsttest-absichtlich-gescheitert');
  s.next('Prüfseite');
  assert.equal(s.failure(), 'screenshots/selftest/selftest/selbsttest-absichtlich-gescheitert/02-fehler.png');
  assert.equal(new Shots('selftest', 'selftest', 'selbsttest').failure(), 'screenshots/selftest/selftest/selbsttest/01-fehler.png');
});

test('umlauts and ß become ASCII', () => {
  assert.equal(slug('Später, Jetzt nicht und nicht mögliches Update'), 'spater-jetzt-nicht-und-nicht-mogliches-update');
  assert.equal(slug('Größe ändern: Übersicht'), 'grosse-andern-ubersicht');
  assert.equal(slug('Straße'), 'strasse');
  assert.equal(slug('../../etc'), 'etc');
  assert.equal(slug('…'), 'schritt');
  assert.match(slug('x'.repeat(80)), /^x{48}$/);
});
