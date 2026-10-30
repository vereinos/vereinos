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
  Inspection,
  InspectionInput,
  Me,
  UserFeedType,
} from '@/types';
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

  hives: (apiaryId: string) => request<Hive[]>('GET', `/api/hives?apiaryId=${id(apiaryId)}`),
  hive: (hiveId: string) => request<Hive>('GET', `/api/hives/${id(hiveId)}`),
  createHive: (input: HiveInput) => request<{ id: string }>('POST', '/api/hives', input),
  updateHive: (hiveId: string, input: HiveInput) => request<Hive>('PATCH', `/api/hives/${id(hiveId)}`, input),
  /** DELETE keeps the hive as ARCHIVED (deleting for good comes later). */
  archiveHive: (hiveId: string) => request<Hive>('DELETE', `/api/hives/${id(hiveId)}`),

  inspections: (hiveId: string) => request<Inspection[]>('GET', `/api/inspections?hiveId=${id(hiveId)}`),
  inspection: (inspectionId: string) => request<Inspection>('GET', `/api/inspections/${id(inspectionId)}`),
  createInspection: (input: InspectionInput) => request<{ id: string }>('POST', '/api/inspections', input),
  updateInspection: (inspectionId: string, input: Omit<InspectionInput, 'hiveId'>) =>
    request<{ id: string }>('PATCH', `/api/inspections/${id(inspectionId)}`, input),
  /** Without revertFrames the boxes stay as they are; with it the frames of its FRAME actions go back. */
  deleteInspection: (inspectionId: string, revertFrames = false) =>
    request<void>('DELETE', `/api/inspections/${id(inspectionId)}${revertFrames ? '?revertFrames=true' : ''}`),

  frameSizes: () => request<FrameSize[]>('GET', '/api/frame-sizes'),
  /** Replaces all boxes; the answer is the hive. */
  replaceBoxes: (hiveId: string, boxes: BoxInput[]) => request<Hive>('PUT', `/api/hives/${id(hiveId)}/boxes`, { boxes }),

  actions: (hiveId: string) => request<Action[]>('GET', `/api/actions?hiveId=${id(hiveId)}`),
  createAction: (input: ActionInput & { hiveId: string; date?: string }) => request<Action>('POST', '/api/actions', input),
  updateAction: (actionId: string, input: ActionInput & { date?: string }) =>
    request<Action>('PUT', `/api/actions/${id(actionId)}`, input),
  deleteAction: (actionId: string) => request<void>('DELETE', `/api/actions/${id(actionId)}`),

  /** At an apiary of someone else: the feed types of its keeper (from EDITOR on, else []). */
  feedTypes: (apiaryId: string) => request<UserFeedType[]>('GET', `/api/users/feed-types?apiaryId=${id(apiaryId)}`),
};
