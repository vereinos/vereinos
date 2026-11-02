import type {
  Action,
  ActionInput,
  Apiary,
  ApiaryInput,
  ApiaryList,
  BoxInput,
  FrameSize,
  Hive,
  HiveInput,
  HiveSettings,
  Inspection,
  InspectionInput,
  Me,
  SplitInput,
  SplitResult,
  UserFeedType,
  UserFeedTypeInput,
} from '@/types';
import { endOfLocalDay } from './schedule';
import { signIn } from './session';

/**
 * A failed call: the HTTP status, 0 without an answer (no network). The
 * server's text is never shown; the UI picks its own message by status.
 */
export class ApiError extends Error {
  constructor(readonly status: number) {
    super(`HTTP ${status}`);
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  let resp: Response;
  try {
    resp = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: body === undefined ? { Accept: 'application/json' } : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0);
  }
  if (resp.status === 401) {
    signIn();
    throw new ApiError(401);
  }
  if (!resp.ok) throw new ApiError(resp.status);
  if (resp.status === 204 || !(resp.headers.get('Content-Type') ?? '').includes('json')) {
    return undefined as T;
  }
  return (await resp.json()) as T;
}

const id = encodeURIComponent;

export const api = {
  me: () => request<Me>('GET', '/api/me'),
  apiaries: () => request<ApiaryList>('GET', '/api/apiaries'),
  apiary: (apiaryId: string) => request<Apiary>('GET', `/api/apiaries/${id(apiaryId)}`),
  createApiary: (input: ApiaryInput) => request<Apiary>('POST', '/api/apiaries', input),
  updateApiary: (apiaryId: string, input: ApiaryInput) =>
    request<Apiary>('PATCH', `/api/apiaries/${id(apiaryId)}`, input),
  deleteApiary: (apiaryId: string) => request<void>('DELETE', `/api/apiaries/${id(apiaryId)}`),

  /** All hives of the apiary, archived, dead and sold ones too; the page splits them. */
  hives: (apiaryId: string) => request<Hive[]>('GET', `/api/hives?apiaryId=${id(apiaryId)}&includeInactive=true`),
  /** All hives of every apiary the person may read, archived ones too (the server filters only ACTIVE otherwise). */
  allHives: () => request<Hive[]>('GET', '/api/hives?includeInactive=true'),
  hive: (hiveId: string) => request<Hive>('GET', `/api/hives/${id(hiveId)}`),
  createHive: (input: HiveInput) => request<{ id: string }>('POST', '/api/hives', input),
  updateHive: (hiveId: string, input: HiveInput) => request<Hive>('PATCH', `/api/hives/${id(hiveId)}`, input),
  /** settings replace all settings of the hive, so they go whole. */
  updateHiveSettings: (hiveId: string, settings: HiveSettings) =>
    request<Hive>('PATCH', `/api/hives/${id(hiveId)}`, { settings }),
  /** DELETE keeps the hive as ARCHIVED. */
  archiveHive: (hiveId: string) => request<Hive>('DELETE', `/api/hives/${id(hiveId)}`),
  /** The server does not know the status before archiving: back to ACTIVE. */
  restoreHive: (hiveId: string) => request<Hive>('PATCH', `/api/hives/${id(hiveId)}`, { status: 'ACTIVE' }),
  /** Owners only; with boxes, inspections, actions and quick checks. Treatments stay held for the medicine record. */
  deleteHivePermanently: (hiveId: string) => request<void>('DELETE', `/api/hives/${id(hiveId)}/permanent`),

  inspections: (hiveId: string) => request<Inspection[]>('GET', `/api/inspections?hiveId=${id(hiveId)}`),
  inspection: (inspectionId: string) => request<Inspection>('GET', `/api/inspections/${id(inspectionId)}`),
  createInspection: (input: InspectionInput) => request<{ id: string }>('POST', '/api/inspections', input),
  updateInspection: (inspectionId: string, input: Omit<InspectionInput, 'hiveId'>) =>
    request<{ id: string }>('PATCH', `/api/inspections/${id(inspectionId)}`, input),
  /** Without revertFrames the boxes stay as they are; with it the frames of its FRAME actions go back. */
  deleteInspection: (inspectionId: string, revertFrames = false) =>
    request<void>('DELETE', `/api/inspections/${id(inspectionId)}${revertFrames ? '?revertFrames=true' : ''}`),

  /**
   * A planned inspection: always SCHEDULED and all day. Without a status the
   * server would take "today 12:00" in the afternoon as COMPLETED.
   */
  planInspection: (input: { hiveId: string; date: string; notes?: string }) =>
    request<{ id: string }>('POST', '/api/inspections', {
      hiveId: input.hiveId,
      date: input.date,
      isAllDay: true,
      status: 'SCHEDULED',
      ...(input.notes ? { notes: input.notes } : {}),
    }),
  /** OVERDUE never turns SCHEDULED again on its own, so the status goes along. */
  rescheduleInspection: (inspectionId: string, input: { date: string; isAllDay?: boolean }) =>
    request<{ id: string }>('PATCH', `/api/inspections/${id(inspectionId)}`, {
      date: input.date,
      ...(input.isAllDay === undefined ? {} : { isAllDay: input.isAllDay }),
      status: 'SCHEDULED',
    }),
  cancelInspection: (inspectionId: string) =>
    request<{ id: string }>('PATCH', `/api/inspections/${id(inspectionId)}`, { status: 'CANCELLED' }),
  /**
   * What is due at an apiary up to the end of the local day: OVERDUE, and
   * SCHEDULED up to endDate (yesterday's too, which the server marks only
   * after midnight UTC). Oldest first; the page splits by the local day.
   */
  dueOfApiary: async (apiaryId: string, now: Date = new Date()) => {
    const [overdue, scheduled] = await Promise.all([
      request<Inspection[]>('GET', `/api/inspections/status/overdue?apiaryId=${id(apiaryId)}`),
      request<Inspection[]>(
        'GET',
        `/api/inspections?apiaryId=${id(apiaryId)}&status=SCHEDULED&endDate=${id(endOfLocalDay(now))}`,
      ),
    ]);
    const seen = new Set<string>();
    return [...overdue, ...scheduled]
      .filter((i) => !seen.has(i.id) && !!seen.add(i.id))
      .sort((a, b) => a.date.localeCompare(b.date));
  },

  frameSizes: () => request<FrameSize[]>('GET', '/api/frame-sizes'),
  /** Replaces all boxes; the answer is the hive. */
  replaceBoxes: (hiveId: string, boxes: BoxInput[]) => request<Hive>('PUT', `/api/hives/${id(hiveId)}/boxes`, { boxes }),

  actions: (hiveId: string) => request<Action[]>('GET', `/api/actions?hiveId=${id(hiveId)}`),
  createAction: (input: ActionInput & { hiveId: string; date?: string }) => request<Action>('POST', '/api/actions', input),
  updateAction: (actionId: string, input: ActionInput & { date?: string }) =>
    request<Action>('PUT', `/api/actions/${id(actionId)}`, input),
  deleteAction: (actionId: string) => request<void>('DELETE', `/api/actions/${id(actionId)}`),
  /** A SPLIT changes only date and notes, on both halves; details never go (updateSplitActionPair). */
  updateSplitAction: (actionId: string, input: { date: string; notes: string }) =>
    request<unknown>('PUT', `/api/actions/${id(actionId)}`, { type: 'SPLIT', date: input.date, notes: input.notes }),

  /** A split (Ableger): frames of brood boxes go into a new hive. */
  splitHive: (hiveId: string, input: SplitInput) => request<SplitResult>('POST', `/api/hives/${id(hiveId)}/split`, input),
  /** Undo at the mother; force also deletes a daughter with records of its own (owners only). */
  undoSplit: (motherId: string, splitId: string, force = false) =>
    request<unknown>('DELETE', `/api/hives/${id(motherId)}/splits/${id(splitId)}${force ? '?force=true' : ''}`),

  /** At an apiary of someone else: the feed types of its keeper (from EDITOR on, else []). */
  feedTypes: (apiaryId: string) => request<UserFeedType[]>('GET', `/api/users/feed-types?apiaryId=${id(apiaryId)}`),
  /** The own feed types by label, archived ones too (no apiaryId). */
  ownFeedTypes: () => request<UserFeedType[]>('GET', '/api/users/feed-types'),
  /** POST never sends archived: the server refuses it there. */
  createFeedType: (input: UserFeedTypeInput) => request<UserFeedType>('POST', '/api/users/feed-types', input),
  updateFeedType: (feedTypeId: string, input: UserFeedTypeInput | { archived: boolean }) =>
    request<UserFeedType>('PUT', `/api/users/feed-types/${id(feedTypeId)}`, input),
  /** Feedings keep name, density and sugar; only the link goes. */
  deleteFeedType: (feedTypeId: string) => request<void>('DELETE', `/api/users/feed-types/${id(feedTypeId)}`),
};
