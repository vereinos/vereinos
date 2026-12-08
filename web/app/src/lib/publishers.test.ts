import { describe, expect, it } from 'vitest';
import { catalogUrlProblem, fingerprintGroups, fingerprintOf, keyBlob, publisherNameProblem, toPublishers } from './publishers';

const KEY = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8g';
// ssh-keygen -l of KEY.
const FINGERPRINT = 'SHA256:mKqU+0K8OhKmA8bBQi9Rz0Q5l7/g160hIP+rJYSTNj4';

describe('publishers', () => {
  it.each([
    ['', 'empty'],
    ['vereinos', 'vereinos'],
    ['vereinos-x', 'vereinos'],
    ['ab', 'form'],
    ['Imker', 'form'],
    ['imker-', 'form'],
    ['1imker', 'form'],
    ['a'.repeat(33), 'form'],
    ['imkerbund', null],
    ['acme-2', null],
  ])('checks the short name %j', (name, want) => {
    expect(publisherNameProblem(name)).toBe(want);
  });

  it.each([
    ['', 'empty'],
    ['http://katalog.example/c.json', 'https'],
    ['ftp://katalog.example/c.json', 'https'],
    ['katalog.example/c.json', 'form'],
    ['https://user:pw@katalog.example/c.json', 'form'],
    ['https://katalog.example/c.json?x=1', 'form'],
    ['https://katalog.example/c.json?', 'form'],
    ['https://katalog.example/c.json#a', 'form'],
    [`https://katalog.example/${'a'.repeat(512)}`, 'form'],
    ['https://katalog.example/c.json', null],
    ['https://katalog.example:8443/imker/catalog.json', null],
  ])('checks the address %j', (url, want) => {
    expect(catalogUrlProblem(url)).toBe(want);
  });

  it('takes an ed25519 key with or without a comment of one or more words and computes its fingerprint as ssh-keygen does', async () => {
    for (const k of [KEY, `${KEY} imker@example`, `  ${KEY}\n`, `${KEY} a b`, `${KEY} testverein catalog (Wegwerf-Testschluessel)`]) {
      const blob = keyBlob(k);
      expect(blob).not.toBeNull();
      expect(await fingerprintOf(blob!)).toBe(FINGERPRINT);
    }
    expect(fingerprintGroups(FINGERPRINT)).toBe('SHA256: mKqU +0K8 OhKm A8bB Qi9R z0Q5 l7/g 160h IP+r JYST Nj4');
  });

  it.each([
    ['', 'empty'],
    ['ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQ', 'other type'],
    ['ssh-ed25519', 'no blob'],
    ['ssh-ed25519 !!!', 'not base64'],
    ['ssh-ed25519 AAAAC3NzaC1lZDI1NTE5', 'too short'],
    [`${KEY} a\nb`, 'line break in the comment'],
    [`${KEY}\n${KEY}`, 'two lines'],
    ['ssh-ed25519 AAAAB3NzaC1yc2EAAAADAQABAAAAIAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8g', 'blob of another type'],
  ])('refuses the key %j (%s)', (k) => {
    expect(keyBlob(k)).toBeNull();
  });

  it('reads the list and refuses a malformed one', () => {
    const one = {
      publisher: 'imkerbund',
      source: 'browser',
      url: 'https://katalog.example/c.json',
      fingerprint: FINGERPRINT,
      issued: null,
      last_fetch_at: '2026-12-01T03:00:00Z',
      last_fetch_result: 'ok',
      modules: [{ id: 'stock', name: { de: 'Stockkarte' } }],
    };
    expect(toPublishers({ publishers: [one] })).toEqual([
      {
        publisher: 'imkerbund',
        source: 'browser',
        url: 'https://katalog.example/c.json',
        fingerprint: FINGERPRINT,
        issued: null,
        lastFetchAt: '2026-12-01T03:00:00Z',
        lastFetchResult: 'ok',
        modules: [{ id: 'stock', name: { de: 'Stockkarte' } }],
      },
    ]);
    for (const bad of [{ publisher: 'vereinos' }, { source: 'elsewhere' }, { last_fetch_result: 'kaputt' }, { modules: null }]) {
      expect(() => toPublishers({ publishers: [{ ...one, ...bad }] })).toThrow();
    }
    expect(() => toPublishers({})).toThrow();
  });
});
