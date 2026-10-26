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
}

/** A conversation as events and POST answers carry it, without the per-person fields. */
export type ConversationCore = Omit<Conversation, 'last_message' | 'last_read_message_id' | 'unread'>;

export interface Message {
  id: number;
  conversation_id: number;
  author: string | null;
  body: string;
  reply_to: number | null;
  edited_at: string | null;
  deleted_at: string | null;
  created_at: string;
}

export interface Me {
  subject: string;
  name: string | null;
  core_url: string;
}

export interface Person {
  subject: string;
  name: string;
}

export interface ReadState {
  conversation_id: number;
  last_read_message_id: number;
  unread: number;
}

/** Most messages a page holds; fewer mean there is nothing older. */
export const PAGE = 50;
/** Longest message the server takes, in characters (code points). */
export const MAX_MESSAGE = 4000;

/** A failed call: HTTP status (0 without answer) and the server's error code. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
  ) {
    super(code);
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
    const code = (data as { error?: unknown } | null)?.error;
    throw new ApiError(resp.status, typeof code === 'string' ? code : 'internal');
  }
  return data as T;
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
  send: (id: number, body: string) => request<Message>('POST', `/api/v1/conversations/${id}/messages`, { body }),
  read: (id: number, messageId: number) =>
    request<ReadState>('POST', `/api/v1/conversations/${id}/read`, { message_id: messageId }),
  direct: (subject: string) => request<ConversationCore>('POST', '/api/v1/conversations/direct', { subject }),
  logout: () => request<void>('POST', '/logout'),
};

/** Length as the server counts it: code points, not UTF-16 units. */
export function length(text: string): number {
  return [...text].length;
}
