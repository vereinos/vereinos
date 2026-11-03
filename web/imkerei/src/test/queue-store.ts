// For building a test: writes the store commands directly, without the
// lock and the account check of withOwnQueue (lib/queue.ts), e.g. for
// entries another tab or another person left behind, or a state a run
// would reach. The app never writes this way (queue-own.test.ts).
import { database, type QueueEntry, type QueueKind, type QueueLabel, refreshQueue, type Snapshot } from '@/lib/queue';
import type { SaveCommand } from '@/lib/save';

async function write(change: (commands: IDBObjectStore, snapshots: IDBObjectStore) => void): Promise<void> {
  const db = await database();
  if (!db) throw new Error('no queue');
  const tx = db.transaction(['commands', 'snapshots'], 'readwrite');
  change(tx.objectStore('commands'), tx.objectStore('snapshots'));
  await new Promise<void>((resolve, reject) => {
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
}

/** Puts cmd in as enqueue would, whoever's the entries are (no limit); base only when none is there. */
export async function seedCommand(
  cmd: SaveCommand & { kind: QueueKind },
  label: QueueLabel,
  hiveId: string,
  { group, base }: { group?: string; base?: Snapshot } = {},
): Promise<QueueEntry> {
  const entry: QueueEntry = { ...cmd, state: 'waiting', label, hiveId, ...(group === undefined ? {} : { group }), attempts: 0, nextTryAt: 0 };
  await write((commands, snapshots) => {
    commands.put(entry);
    if (!base) return;
    const there = snapshots.getKey(base.key);
    there.onsuccess = () => {
      if (there.result === undefined) snapshots.put(base);
    };
  });
  await refreshQueue();
  return entry;
}

/** Writes entry as it is. */
export function patchCommand(entry: QueueEntry): Promise<void> {
  return write((commands) => void commands.put(entry));
}

/** Removes entry id. */
export function dropCommand(id: string): Promise<void> {
  return write((commands) => void commands.delete(id));
}
