// The one place that writes inspections, quick checks, varroa counts, actions and harvest drafts (deleting an
// inspection too), and every step of a batch inspection but deleting it. A command is plain
// JSON, so the offline queue (lib/queue.ts) keeps it as it is. A new record
// gets its ID here, in the browser: the module takes a repeat of the same
// command as the same record (200 instead of 201), so sending it again after
// a lost answer never stores it twice.
import type { ActionInput, Batch, HarvestCreate, InspectionInput, QuickCheckInput, SaleInput } from '@/types';
import type { VarroaCountInput } from '@/types/varroa';
import { ACCOUNT_HEADER, ApiError, request } from './api';

export type SaveKind =
  | 'inspection.create'
  | 'inspection.update'
  | 'inspection.delete'
  | 'quickCheck.create'
  | 'varroaCount.create'
  | 'batch.create'
  | 'batch.start'
  | 'batch.skip'
  | 'batch.leaveOut'
  | 'batch.inspect'
  | 'plan.create'
  | 'plan.reschedule'
  | 'plan.cancel'
  | 'plan.record'
  | 'sale.create'
  | 'action.create'
  | 'harvest.create';

export interface SaveCommand {
  /** The ID of the command itself, not of the record. */
  id: string;
  kind: SaveKind;
  method: 'POST' | 'PATCH' | 'DELETE';
  path: string;
  body: Record<string, unknown>;
  /** When the input was made, as an ISO instant. */
  createdAt: string;
}

/** What the module answers to the first three: the record in short (the steps of a batch inspection answer otherwise). */
export interface Saved {
  id: string;
  /** Set by useSubmit when the command went into the offline queue instead. */
  queued?: boolean;
  /** For a queued step of a batch inspection: the batch on the device after it (lib/batch-local.ts). */
  batch?: Batch;
}

/** The answer of useSubmit when the command waits in the offline queue. */
export const isQueued = (r: unknown): r is Saved & { queued: true } => (r as Saved | undefined)?.queued === true;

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

let lastAt = 0;

/**
 * createdAt rises strictly, at least 1 ms per command: the queue sends by
 * createdAt, then by the random id, and create and start of one click must
 * not swap.
 */
function command(kind: SaveKind, method: SaveCommand['method'], path: string, body: Record<string, unknown>): SaveCommand {
  lastAt = Math.max(Date.now(), lastAt + 1);
  return { id: newId(), kind, method, path, body, createdAt: new Date(lastAt).toISOString() };
}

/** Plain JSON: undefined fields go now, not on the way. */
const plain = (v: object): Record<string, unknown> => JSON.parse(JSON.stringify(v)) as Record<string, unknown>;

export type InspectionCreate = Partial<InspectionInput> & Pick<InspectionInput, 'hiveId' | 'date'> & { id?: string };

/** POST /api/inspections; an ID given stays, else it gets a new one. */
export function createInspectionCommand(input: InspectionCreate): SaveCommand {
  return command('inspection.create', 'POST', '/api/inspections', plain({ ...input, id: input.id ?? newId() }));
}

/**
 * PATCH /api/inspections/{id}. ifUpdatedAt, the updatedAt the edit started
 * from: the module answers 409 when someone changed the inspection since,
 * instead of overwriting that change. ifOpen (the round completing a
 * planned inspection): 409 when it is completed or cancelled by now.
 */
export function updateInspectionCommand(
  id: string,
  patch: Partial<Omit<InspectionInput, 'hiveId'>>,
  ifUpdatedAt?: string,
  { ifOpen }: { ifOpen?: true } = {},
): SaveCommand {
  return command('inspection.update', 'PATCH', `/api/inspections/${encodeURIComponent(id)}`, plain({ ...patch, ifUpdatedAt, ifOpen }));
}

/**
 * DELETE /api/inspections/{id} (2g-ii-c-ii-b-iii). ifUpdatedAt: the module
 * answers 409 when someone changed the inspection since. The id of the
 * command goes along as commandId: the module keeps it in a tombstone, so
 * a repeat after a lost answer is 200 again, while a delete by someone
 * else stays 404. id keeps the id of a command built before.
 */
export function deleteInspectionCommand(inspectionId: string, { revertFrames, ifUpdatedAt }: { revertFrames: boolean; ifUpdatedAt?: string }, id?: string): SaveCommand {
  const cmd = command('inspection.delete', 'DELETE', '', {});
  if (id !== undefined) cmd.id = id;
  const q = new URLSearchParams({ revertFrames: String(revertFrames) });
  if (ifUpdatedAt !== undefined) q.set('ifUpdatedAt', ifUpdatedAt);
  q.set('commandId', cmd.id);
  return { ...cmd, path: `/api/inspections/${encodeURIComponent(inspectionId)}?${q.toString()}` };
}

/** The query of a path, empty without one. */
export const queryOf = (path: string) => new URLSearchParams(path.includes('?') ? path.slice(path.indexOf('?') + 1) : '');

/** The path of a delete with another ifUpdatedAt ("Trotzdem löschen"); the rest stays. */
export function withIfUpdatedAt(path: string, ifUpdatedAt: string): string {
  const q = queryOf(path);
  q.set('ifUpdatedAt', ifUpdatedAt);
  return `${path.split('?')[0]}?${q.toString()}`;
}

/** An edit of an existing inspection (with ifUpdatedAt), not the completion of a planned one by the round. */
export const isEdit = (cmd: Pick<SaveCommand, 'kind' | 'body'>) => cmd.kind === 'inspection.update' && typeof cmd.body.ifUpdatedAt === 'string';

/** A planned inspection: always SCHEDULED, an ID of its own like a new inspection. */
export type PlanInput = { hiveId: string; date: string; isAllDay: boolean; notes?: string; id?: string };

/** POST /api/inspections of a plan (status SCHEDULED); a repeat answers 200. */
export function planCreateCommand(input: PlanInput): SaveCommand {
  return command('plan.create', 'POST', '/api/inspections', plain({ ...input, status: 'SCHEDULED', id: input.id ?? newId() }));
}

/**
 * A new day for a planned inspection. ifOpen: the module answers 409 when
 * it is completed or cancelled by now, instead of planning it again.
 */
export function planRescheduleCommand(id: string, patch: { date: string; isAllDay?: boolean }): SaveCommand {
  return command('plan.reschedule', 'PATCH', `/api/inspections/${encodeURIComponent(id)}`, plain({ ...patch, status: 'SCHEDULED', ifOpen: true }));
}

/** Cancels a planned inspection; on one cancelled already a repeat is 200, on a completed one 409. */
export function planCancelCommand(id: string): SaveCommand {
  return command('plan.cancel', 'PATCH', `/api/inspections/${encodeURIComponent(id)}`, { status: 'CANCELLED', ifOpen: true });
}

/**
 * A planned inspection recorded without network: the whole form as
 * PATCH. ifOpen: the module answers 409 when it is completed or cancelled
 * by now with another content; ifUpdatedAt, when known, also when the plan
 * changed elsewhere. A kind of its own, so it is never taken for an edit
 * (isEdit).
 */
export function planRecordCommand(id: string, input: Partial<Omit<InspectionInput, 'hiveId'>>, ifUpdatedAt?: string): SaveCommand {
  return command('plan.record', 'PATCH', `/api/inspections/${encodeURIComponent(id)}`, plain({ ...input, ifOpen: true, ifUpdatedAt }));
}

/** POST /api/quick-checks with an ID of its own, like an inspection. */
export function createQuickCheckCommand(input: QuickCheckInput & { id?: string }): SaveCommand {
  return command('quickCheck.create', 'POST', '/api/quick-checks', plain({ ...input, id: input.id ?? newId() }));
}

/** POST /api/varroa-counts; the ID comes with the input, so a repeat finds the stored count. */
export function createVarroaCountCommand(input: VarroaCountInput): SaveCommand {
  return command('varroaCount.create', 'POST', '/api/varroa-counts', plain(input));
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

/**
 * POST /api/sales of the quick sale: the ID of the command is the clientId,
 * so a repeat from the offline queue, even days later, finds the sale
 * written then instead of booking it twice. Only items, quantities,
 * prices, channel, payment and day; a sale with a customer never waits.
 */
export function saleCreateCommand(input: Omit<SaleInput, 'clientId'>): SaveCommand {
  const cmd = command('sale.create', 'POST', '/api/sales', {});
  return { ...cmd, body: plain({ ...input, clientId: cmd.id }) };
}

/** A new action of its own at a hive (POST /api/actions); the date is that of the dialog. */
export type ActionCreate = ActionInput & { hiveId: string; date?: string };

/**
 * POST /api/actions of an action of its own: the ID of the command is the
 * clientId, as for a sale, so a repeat finds the action written then and
 * books its stock once.
 */
export function actionCreateCommand(input: ActionCreate): SaveCommand {
  const cmd = command('action.create', 'POST', '/api/actions', {});
  return { ...cmd, body: plain({ ...input, clientId: cmd.id }) };
}

/** POST /api/harvests of a new draft, with the ID of the command as clientId. */
export function harvestCreateCommand(input: HarvestCreate): SaveCommand {
  const cmd = command('harvest.create', 'POST', '/api/harvests', {});
  return { ...cmd, body: plain({ ...input, clientId: cmd.id }) };
}

const batchPath = (batchId: string) => `/api/batch-inspections/${encodeURIComponent(batchId)}`;

/** POST /api/batch-inspections with the id of the client: a repeat answers the stored batch. */
export function batchCreateCommand(input: { id: string; name: string; apiaryId: string; hiveIds: string[] }): SaveCommand {
  return command('batch.create', 'POST', '/api/batch-inspections', plain({ id: input.id, name: input.name, apiaryId: input.apiaryId, hiveIds: input.hiveIds }));
}

export function batchStartCommand(batchId: string): SaveCommand {
  return command('batch.start', 'POST', `${batchPath(batchId)}/start`, {});
}

/** "Jetzt nicht" for the current hive hiveId, with an action id of its own: a repeat skips once. */
export function batchSkipCommand(batchId: string, hiveId: string): SaveCommand {
  return command('batch.skip', 'POST', `${batchPath(batchId)}/skip`, { hiveId, actionId: newId() });
}

/** "Volk auslassen"; a hive left out already answers 200 again. */
export function batchLeaveOutCommand(batchId: string, hiveId: string): SaveCommand {
  return command('batch.leaveOut', 'DELETE', `${batchPath(batchId)}/hives/${encodeURIComponent(hiveId)}`, {});
}

/** The batch a command of a batch inspection belongs to, else null. */
export function batchOf(cmd: Pick<SaveCommand, 'kind' | 'path' | 'body'>): string | null {
  if (cmd.kind === 'batch.create') return typeof cmd.body.id === 'string' ? cmd.body.id : null;
  if (!cmd.kind.startsWith('batch.')) return null;
  const m = /^\/api\/batch-inspections\/([^/]+)\//.exec(cmd.path);
  return m ? decodeURIComponent(m[1]!) : null;
}

/**
 * Sends cmd. 200 (a repeat) and 201 are both success; a failure is an
 * ApiError as for every call, 0 without network. The offline sync sends
 * with signIn false: a 401 there stops it without leaving the page. It
 * also gives the account of the queue, so the entries of one person never
 * go out under the session of another.
 */
export function submit<T = Saved>(cmd: SaveCommand, { signIn, account }: { signIn?: boolean; account?: string } = {}): Promise<T> {
  return request<T>(cmd.method, cmd.path, cmd.method === 'DELETE' ? undefined : cmd.body, {
    signIn,
    headers: account === undefined ? undefined : { [ACCOUNT_HEADER]: account },
  });
}

/** The ID of the record a command creates or changes; for a step of a batch inspection the batch. */
export function recordId(cmd: SaveCommand): string {
  if (cmd.method === 'POST' && typeof cmd.body.id === 'string') return cmd.body.id;
  const batch = batchOf(cmd);
  if (batch !== null) return batch;
  return decodeURIComponent(cmd.path.split('?')[0]!.split('/').pop() ?? '');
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
