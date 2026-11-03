import { describe, expect, it } from 'vitest';
import * as queue from './lib/queue';

// Acceptance rule (Kontobindung): entries change only through withOwnQueue
// of lib/queue.ts, which takes the lock and checks the account. Five times a
// new write forgot the check; this test lets no new one past it.
const sources = import.meta.glob(['./**/*.{ts,tsx}', '!./**/*.test.{ts,tsx}', '!./test/**'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

const QUEUE = './lib/queue.ts';

const code = (source: string) => source.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '');

/** Any access to the store commands or the database itself: only lib/queue.ts has them. */
const STORE_ACCESS = /objectStore\(\s*['"`]commands['"`]|transaction\([^)]*['"`]commands['"`]|indexedDB\s*\.\s*open\b/;

/** A transaction that may write commands: on it alone, among others, or on all stores. */
const COMMANDS_WRITE =
  /transaction\(\s*(?:['"`]commands['"`]|\[[^\]]*['"`]commands['"`][^\]]*\]|STORES)\s*,\s*['"`]readwrite['"`]|store\(\s*['"`]commands['"`]\s*,\s*['"`]readwrite['"`]/;

/**
 * The writer withOwnQueue hands out, and the cleanups without the account
 * check: clearAll (another account empties the store, under the lock),
 * prune and the normalizing in initQueue (the 14 days hold for another
 * person's entries too).
 */
const ALLOWED_WRITERS = ['ownWriter', 'clearAll', 'prune', 'initQueue'];

/** The raw writers that were exported before withOwnQueue; none may come back. */
const RAW_WRITERS = ['putCommand', 'updateCommand', 'removeCommand', 'removeCommands', 'removeCommandInto', 'removeGroup', 'ownWriter'];

/** The top-level declarations of a module as [name, text]. */
function declarations(source: string): [string, string][] {
  const parts = code(source).split(/\n(?=(?:export\s+)?(?:async\s+)?(?:function|const|let|class|interface|type)\s)/);
  return parts.map((p) => [/^(?:export\s+)?(?:async\s+)?(?:function|const|let|class|interface|type)\s+(\w+)/.exec(p)?.[1] ?? '', p]);
}

/** The declarations of source that write the store commands. */
const commandWriters = (source: string) => declarations(source).flatMap(([name, text]) => (COMMANDS_WRITE.test(text) ? [name] : []));

/** The declarations that use the writer outside of withOwnQueue. */
const writerUsers = (source: string) =>
  declarations(source).flatMap(([name, text]) => (name !== 'ownWriter' && /\bownWriter\b/.test(text) ? [name] : []));

const rawExports = (module: object) => RAW_WRITERS.filter((name) => name in module);

describe('the offline queue has one writer', () => {
  it('found the sources and the queue', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(10);
    expect(commandWriters(sources[QUEUE]!)).toContain('ownWriter');
  });

  for (const [file, content] of Object.entries(sources)) {
    if (file === QUEUE) continue;
    it(`${file} does not open the database or the store commands`, () => {
      expect(code(content)).not.toMatch(STORE_ACCESS);
    });
  }

  it('lib/queue.ts writes commands only in the writer of withOwnQueue and the cleanups', () => {
    expect(commandWriters(sources[QUEUE]!).filter((name) => !ALLOWED_WRITERS.includes(name))).toEqual([]);
    expect(writerUsers(sources[QUEUE]!)).toEqual(['withOwnQueue']);
  });

  it('putMeta writes meta only', () => {
    const putMeta = declarations(sources[QUEUE]!).find(([name]) => name === 'putMeta')![1];
    expect(putMeta).toMatch(/store\('meta', 'readwrite'\)/);
    expect(putMeta).not.toMatch(COMMANDS_WRITE);
  });

  it('lib/queue.ts exports no raw writer', () => {
    expect(rawExports(queue)).toEqual([]);
    for (const name of RAW_WRITERS) expect(queue).not.toHaveProperty(name);
  });

  it('catches the shapes it looks for', () => {
    expect("const tx = db.transaction('commands', 'readwrite');").toMatch(COMMANDS_WRITE);
    expect("db.transaction(['commands', 'snapshots'], 'readwrite')").toMatch(COMMANDS_WRITE);
    expect('db.transaction(STORES, "readwrite")').toMatch(COMMANDS_WRITE);
    expect("await store('commands', 'readwrite')").toMatch(COMMANDS_WRITE);
    expect("db.transaction('commands', 'readonly')").not.toMatch(COMMANDS_WRITE);
    expect("db.transaction(['commands', 'snapshots'], 'readonly')").not.toMatch(COMMANDS_WRITE);
    expect("db.transaction('snapshots', 'readwrite')").not.toMatch(COMMANDS_WRITE);

    expect("tx.objectStore('commands').delete(id)").toMatch(STORE_ACCESS);
    expect("db.transaction(['snapshots', 'commands'], 'readonly')").toMatch(STORE_ACCESS);
    expect("indexedDB.open('imkerei-offline', 1)").toMatch(STORE_ACCESS);
    expect("tx.objectStore('snapshots')").not.toMatch(STORE_ACCESS);
  });

  it('a write in lib/sync.ts or an exported raw writer turns it red', () => {
    const sync = `${sources['./lib/sync.ts']!}\nasync function sneak(db: IDBDatabase) {\n  db.transaction('commands', 'readwrite');\n}\n`;
    expect(code(sync)).toMatch(STORE_ACCESS);

    const writer = "export async function updateCommand(entry: QueueEntry) {\n  const db = await database();\n  db!.transaction('commands', 'readwrite');\n}\n";
    expect(commandWriters(`${sources[QUEUE]!}\n${writer}`)).toContain('updateCommand');
    expect(writerUsers(`${sources[QUEUE]!}\nexport const leak = () => ownWriter;\n`)).toContain('leak');
    expect(rawExports({ ...queue, updateCommand: () => undefined })).toEqual(['updateCommand']);
  });
});
