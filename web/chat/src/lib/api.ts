/** Types and calls of the chat API (modules/chat/README.md). */

export interface Member {
  subject: string;
  role: 'lead' | 'member';
}

export interface Conversation {
  id: number;
  kind: 'direct' | 'group';
  name: string;
  description: string;
  created_at: string;
  members: Member[];
  last_message: { id: number; created_at: string } | null;
  last_read_message_id: number;
  unread: number;
  /** The person hears nothing of it through the core (no notifications). */
  muted: boolean;
  /** ID of the club role a role group is bound to; null for other conversations. */
  role: string | null;
}

/** A conversation as events and POST answers carry it, without the per-person fields. */
export type ConversationCore = Omit<Conversation, 'last_message' | 'last_read_message_id' | 'unread' | 'muted'>;

/** Answer to muting, also the event "muted" to the person's other tabs. */
export interface MuteState {
  conversation_id: number;
  muted: boolean;
}

/** A file of a message. Only JPEG, PNG and WebP count as image. */
export interface Attachment {
  id: number;
  name: string;
  type: string;
  size: number;
  image: boolean;
  thumbnail: boolean;
  /** Size of the preview image in pixels, read by the server from its header. */
  thumbnail_width?: number;
  thumbnail_height?: number;
}

export interface Message {
  id: number;
  conversation_id: number;
  author: string | null;
  body: string;
  reply_to: number | null;
  edited_at: string | null;
  deleted_at: string | null;
  created_at: string;
  attachments: Attachment[];
}

/** A message found by the search; the excerpt marks the matched words with SNIPPET_MARK. */
export interface Hit {
  message_id: number;
  conversation_id: number;
  author_subject: string | null;
  created_at: string;
  snippet: string;
}

/** Characters of the Private Use Area around the matched words of a snippet. */
export const SNIPPET_MARK = { start: '\uE000', end: '\uE001' } as const;

export interface Me {
  subject: string;
  name: string | null;
  core_url: string;
  files: { max_bytes: number; chunk_bytes: number };
}

export interface Person {
  subject: string;
  name: string;
}

/** A role the person holds, with the group bound to it (or null). */
export interface Role {
  id: string;
  name: string;
  conversation: number | null;
}

export interface ReadState {
  conversation_id: number;
  last_read_message_id: number;
  unread: number;
}

/** Most messages a page holds; fewer mean there is nothing older. */
export const PAGE = 50;
/** Messages loaded on each side of a message jumped to from the search. */
export const AROUND = 25;
/** Hits of a search page. */
export const SEARCH_PAGE = 20;
/** Shortest and longest search text the server takes, in characters. */
export const MIN_QUERY = 2;
export const MAX_QUERY = 200;
/** Longest group name and description the server takes, in characters (code points). */
export const MAX_NAME = 80;
export const MAX_DESCRIPTION = 500;
/** Longest message the server takes, in characters (code points). */
export const MAX_MESSAGE = 4000;
/** Most files of one message. */
export const MAX_ATTACHMENTS = 10;

/** A failed call: HTTP status (0 without answer) and the server's error code. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    /** Bytes the server has of an upload (409 offset_mismatch). */
    readonly received?: number,
    /** The group already bound to the role (409 role_taken, for its members only). */
    readonly conversation?: number,
  ) {
    super(code);
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  // Writing calls need the JSON type even without a body (DELETE).
  const json = body !== undefined || method !== 'GET';
  return send<T>(path, {
    method,
    headers: json ? { 'Content-Type': 'application/json' } : { Accept: 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}

/** Sends one request and turns errors into ApiError; `received` comes along with 409. */
async function send<T>(path: string, init: RequestInit): Promise<T> {
  let resp: Response;
  try {
    resp = await fetch(path, { credentials: 'same-origin', ...init });
  } catch {
    throw new ApiError(0, 'network');
  }
  if (resp.status === 204) return undefined as T;
  let data: unknown = null;
  try {
    data = await resp.json();
  } catch {
    // no JSON body
  }
  if (!resp.ok) {
    const d = data as { error?: unknown; received?: unknown; conversation?: unknown } | null;
    const code = d?.error;
    throw new ApiError(
      resp.status,
      typeof code === 'string' ? code : 'internal',
      typeof d?.received === 'number' ? d.received : undefined,
      typeof d?.conversation === 'number' ? d.conversation : undefined,
    );
  }
  return data as T;
}

/** Answer to a piece of an upload: what arrived, or the finished attachment. */
export type PieceResult = { received: number } | { attachment: Attachment };

function put(body: Blob): RequestInit {
  return { method: 'PUT', headers: { 'Content-Type': 'application/octet-stream' }, body };
}

export const api = {
  me: () => request<Me>('GET', '/api/v1/me'),
  conversations: () => request<{ conversations: Conversation[] }>('GET', '/api/v1/conversations'),
  people: () => request<{ people: Person[] }>('GET', '/api/v1/people'),
  messages: (id: number, before?: number) =>
    request<{ messages: Message[] }>(
      'GET',
      `/api/v1/conversations/${id}/messages?limit=${PAGE}${before ? `&before=${before}` : ''}`,
    ),
  /** The messages after the ID after (exclusive), oldest first. */
  messagesAfter: (id: number, after: number, limit = PAGE) =>
    request<{ messages: Message[] }>('GET', `/api/v1/conversations/${id}/messages?limit=${limit}&after=${after}`),
  /** The messages before the ID before (exclusive), oldest first. */
  messagesBefore: (id: number, before: number, limit = PAGE) =>
    request<{ messages: Message[] }>('GET', `/api/v1/conversations/${id}/messages?limit=${limit}&before=${before}`),
  /** Messages of the own conversations with the words of q, newest first; nothing is stored. */
  search: (q: string, before: number | null, signal: AbortSignal) =>
    send<{ hits: Hit[]; next_before: number | null }>(
      `/api/v1/search?q=${encodeURIComponent(q)}&limit=${SEARCH_PAGE}${before ? `&before=${before}` : ''}`,
      { method: 'GET', headers: { Accept: 'application/json' }, signal },
    ),
  send: (id: number, body: string, attachments: number[] = []) =>
    request<Message>(
      'POST',
      `/api/v1/conversations/${id}/messages`,
      attachments.length ? { body, attachments } : { body },
    ),
  createUpload: (conversation: number, name: string, size: number) =>
    request<{ id: number; chunk_bytes: number }>('POST', `/api/v1/conversations/${conversation}/uploads`, {
      name,
      size,
    }),
  putPiece: (id: number, offset: number, piece: Blob, signal?: AbortSignal) =>
    send<PieceResult>(`/api/v1/uploads/${id}?offset=${offset}`, { ...put(piece), signal }),
  putThumbnail: (id: number, image: Blob) => send<void>(`/api/v1/uploads/${id}/thumbnail`, put(image)),
  cancelUpload: (id: number) => request<void>('DELETE', `/api/v1/uploads/${id}`),
  read: (id: number, messageId: number) =>
    request<ReadState>('POST', `/api/v1/conversations/${id}/read`, { message_id: messageId }),
  direct: (subject: string) => request<ConversationCore>('POST', '/api/v1/conversations/direct', { subject }),
  /** The roles of the person (without admin); 503 roles_unavailable without the role directory. */
  roles: () => request<{ roles: Role[] }>('GET', '/api/v1/roles'),
  /** A group bound to role: its members are the holders of the role. */
  createRoleGroup: (role: string, name: string, description = '') =>
    request<ConversationCore>(
      'POST',
      '/api/v1/conversations/groups',
      description === '' ? { role, name } : { role, name, description },
    ),
  /** A group by hand; the person creating it leads it, members are the others. */
  createGroup: (name: string, description: string, members: string[]) =>
    request<ConversationCore>('POST', '/api/v1/conversations/groups', { name, description, members }),
  /** Name and description of a group (lead only); 400 nothing_to_change without either. */
  updateGroup: (id: number, change: { name?: string; description?: string }) =>
    request<ConversationCore>('PATCH', `/api/v1/conversations/${id}`, change),
  /** Adds subject to group id (lead only); new members see the whole history. */
  addMember: (id: number, subject: string) =>
    request<ConversationCore>('POST', `/api/v1/conversations/${id}/members`, { subject }),
  /** Removes subject from group id: the lead removes others, anyone may leave. */
  removeMember: (id: number, subject: string) =>
    request<void>('DELETE', `/api/v1/conversations/${id}/members/${encodeURIComponent(subject)}`),
  /** Makes subject the lead of group id; the caller (the lead) becomes a member. */
  transferLead: (id: number, subject: string) =>
    request<ConversationCore>('PUT', `/api/v1/conversations/${id}/lead`, { subject }),
  /** A sign of life of this device: the server counts the person present for 60 s. */
  presence: () => request<void>('POST', '/api/v1/presence', {}),
  mute: (id: number, muted: boolean) => request<MuteState>('PUT', `/api/v1/conversations/${id}/mute`, { muted }),
  logout: () => request<void>('POST', '/logout'),
};

/** Where a file and its preview image are downloaded. */
export function fileUrl(id: number, thumbnail = false): string {
  return `/api/v1/files/${id}${thumbnail ? '/thumbnail' : ''}`;
}

/** Length as the server counts it: code points, not UTF-16 units. */
export function length(text: string): number {
  return [...text].length;
}
