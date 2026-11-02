// The one place that writes inspections and quick checks, also those of a
// batch inspection. A command is plain
// JSON, so the offline queue (lib/queue.ts) keeps it as it is. A new record
// gets its ID here, in the browser: the module takes a repeat of the same
// command as the same record (200 instead of 201), so sending it again after
// a lost answer never stores it twice.
import type { InspectionInput, QuickCheckInput } from '@/types';
import { ApiError, request } from './api';

export type SaveKind = 'inspection.create' | 'inspection.update' | 'quickCheck.create' | 'batch.inspect';

export interface SaveCommand {
  /** The ID of the command itself, not of the record. */
  id: string;
  kind: SaveKind;
  method: 'POST' | 'PATCH';
  path: string;
  body: Record<string, unknown>;
  /** When the input was made, as an ISO instant. */
  createdAt: string;
}

/** What the module answers to the first three: the record in short (batch.inspect: BatchInspected). */
export interface Saved {
  id: string;
  /** Set by useSubmit when the command went into the offline queue instead. */
  queued?: boolean;
}

const hex = (bytes: Uint8Array) => [...bytes].map((b) => b.toString(16).padStart(2, '0')).join('');

/**
 * A random UUID v4. crypto.randomUUID exists only in a secure context
 * (https or localhost); on a plain http address in the club's network the
 * same comes from crypto.getRandomValues.
 */
export function newId(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID();
  const b = crypto.getRandomValues(new Uint8Array(16));
  b[6] = (b[6]! & 0x0f) | 0x40;
  b[8] = (b[8]! & 0x3f) | 0x80;
  const h = hex(b);
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

function command(kind: SaveKind, method: SaveCommand['method'], path: string, body: Record<string, unknown>): SaveCommand {
  return { id: newId(), kind, method, path, body, createdAt: new Date().toISOString() };
}

/** Plain JSON: undefined fields go now, not on the way. */
const plain = (v: object): Record<string, unknown> => JSON.parse(JSON.stringify(v)) as Record<string, unknown>;

export type InspectionCreate = Partial<InspectionInput> & Pick<InspectionInput, 'hiveId' | 'date'> & { id?: string };

/** POST /api/inspections; an ID given stays, else it gets a new one. */
export function createInspectionCommand(input: InspectionCreate): SaveCommand {
  return command('inspection.create', 'POST', '/api/inspections', plain({ ...input, id: input.id ?? newId() }));
}

export function updateInspectionCommand(id: string, patch: Partial<Omit<InspectionInput, 'hiveId'>>): SaveCommand {
  return command('inspection.update', 'PATCH', `/api/inspections/${encodeURIComponent(id)}`, plain(patch));
}

/** POST /api/quick-checks with an ID of its own, like an inspection. */
export function createQuickCheckCommand(input: QuickCheckInput & { id?: string }): SaveCommand {
  return command('quickCheck.create', 'POST', '/api/quick-checks', plain({ ...input, id: input.id ?? newId() }));
}

/**
 * POST /api/batch-inspections/{id}/inspect: the inspection of the current
 * hive of a batch, with an ID of its own like a new inspection.
 */
export function batchInspectCommand(batchId: string, input: InspectionCreate): SaveCommand {
  return command(
    'batch.inspect',
    'POST',
    `/api/batch-inspections/${encodeURIComponent(batchId)}/inspect`,
    plain({ ...input, id: input.id ?? newId() }),
  );
}

/** Names the account the offline queue was bound to; the module answers 412 to another one. */
export const ACCOUNT_HEADER = 'X-Imkerei-Account';

/**
 * Sends cmd. 200 (a repeat) and 201 are both success; a failure is an
 * ApiError as for every call, 0 without network. The offline sync sends
 * with signIn false: a 401 there stops it without leaving the page. It
 * also gives the account of the queue, so the entries of one person never
 * go out under the session of another.
 */
export function submit<T = Saved>(cmd: SaveCommand, { signIn, account }: { signIn?: boolean; account?: string } = {}): Promise<T> {
  return request<T>(cmd.method, cmd.path, cmd.body, { signIn, headers: account === undefined ? undefined : { [ACCOUNT_HEADER]: account } });
}

/** The ID of the record a command creates or changes. */
export function recordId(cmd: SaveCommand): string {
  if (cmd.method === 'POST' && typeof cmd.body.id === 'string') return cmd.body.id;
  return decodeURIComponent(cmd.path.split('/').pop() ?? '');
}

/**
 * Keeps what was built for an input per scope (a form, a hive of the
 * round) until it went through: trying again with the same input gets the
 * same value, with the same ID. A new input, a success or 409 (the ID is
 * taken) make the next one new.
 */
export class Held<T> {
  private held = new Map<string, { input: string; value: T }>();

  for(scope: string, input: unknown, build: () => T): T {
    const key = JSON.stringify(input);
    const hit = this.held.get(scope);
    if (hit && hit.input === key) return hit.value;
    const value = build();
    this.held.set(scope, { input: key, value });
    return value;
  }

  settle(scope: string, error?: unknown): void {
    if (error === undefined || error === null || (error instanceof ApiError && error.status === 409)) this.held.delete(scope);
  }
}

/** The command of an input per scope (Held). */
export class Commands extends Held<SaveCommand> {}
