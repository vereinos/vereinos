import {
  AROUND,
  api,
  ApiError,
  type Attachment,
  type Conversation,
  type ConversationCore,
  type Me,
  type Message,
  type MuteState,
  PAGE,
  type Person,
  type ReadState,
  type Role,
  MAX_ATTACHMENTS,
} from './api';
import { goTo } from './navigate';
import * as renew from './renew';
import { uploadFile } from './upload';

/**
 * State of the chat in this tab, held in memory only, and the live
 * connection: the conversations, the open histories, the names of the
 * directory, Server-Sent Events and the silent renewal of the session.
 */

export type Phase = 'loading' | 'ready' | 'signed-out' | 'expired' | 'failed';

export type People =
  | { status: 'loading' }
  | { status: 'ok'; list: Person[]; names: ReadonlyMap<string, string> }
  | { status: 'unavailable' };

/**
 * The roles of the person, loaded when a page needs them. "unavailable"
 * without the role directory of the core (503 roles_unavailable) or on
 * another failure: the pages then leave role groups out, without an error.
 */
export type Roles = { status: 'loading' } | { status: 'ok'; list: Role[] } | { status: 'unavailable' };

/** What createRoleGroup did: the group's ID, or the error with the group bound already. */
export type RoleGroupResult = { id: number } | { error: string; conversation?: number };

export interface History {
  messages: Message[];
  loaded: boolean;
  hasOlder: boolean;
  loadingOlder: boolean;
  /**
   * The history ends before the newest message: it was opened at a
   * message from the search. New messages are not added until it reaches
   * the newest again (loadNewer, loadLatest).
   */
  hasNewer: boolean;
  loadingNewer: boolean;
}

/** A history that reaches the newest message. */
function latest(messages: Message[]): History {
  return { messages, loaded: true, hasOlder: messages.length >= PAGE, loadingOlder: false, hasNewer: false, loadingNewer: false };
}

/** A file picked for the next message of a conversation. */
export interface PendingFile {
  /** Local key, stable while the file is listed. */
  key: number;
  name: string;
  size: number;
  status: 'queued' | 'uploading' | 'done' | 'error';
  /** Bytes the server has. */
  received: number;
  /** Error code: file_too_large, quota_exceeded, storage_full, network, … */
  error?: string;
  /** After an error: the upload can start again (retryFile) without picking the file anew. */
  retry?: boolean;
  /** It looks like an image (photos may carry place and device), see isImage. */
  image: boolean;
  attachment?: Attachment;
}

/** Endings of picture formats that may carry EXIF data. */
const IMAGE_ENDING = /\.(heic|heif|jpe?g|png|webp|avif|tiff?)$/i;

/**
 * Whether file looks like an image: by the type the browser reports, or,
 * where it reports none or a generic one (some phones do for HEIC photos
 * from the gallery), by the ending of its name.
 */
export function isImage(file: Pick<File, 'name' | 'type'>): boolean {
  if (file.type.startsWith('image/')) return true;
  if (file.type !== '' && file.type !== 'application/octet-stream') return false;
  return IMAGE_ENDING.test(file.name);
}

/** What attach could not do: count files did not fit in the message. */
export interface AttachNotice {
  code: 'too_many_files';
  count: number;
}

/** Upload errors that another attempt cannot mend. */
const FINAL_ERRORS = new Set(['file_too_large', 'quota_exceeded', 'storage_full', 'not_signed_in']);

export interface ChatState {
  phase: Phase;
  me: Me | null;
  /** Conversations of the person, the latest message first. */
  conversations: Conversation[];
  conversationsLoaded: boolean;
  histories: ReadonlyMap<number, History>;
  people: People;
  roles: Roles;
  /** Files picked per conversation, until the message is sent. */
  uploads: ReadonlyMap<number, PendingFile[]>;
  /** POST /logout failed: the session cookie may stay valid up to an hour. */
  logoutFailed: boolean;
}

/** What to show for a person. */
export type Name =
  | { kind: 'name'; name: string }
  | { kind: 'former' } // not in the directory (anymore), or erased
  | { kind: 'unavailable' } // directory not reachable
  | { kind: 'loading' };

/** Least time between two read pointers of one conversation. */
export const READ_INTERVAL = 1000;
/** Least time between two loads of the directory for an unknown subject. */
export const PEOPLE_INTERVAL = 60_000;
/**
 * Reconnect delays of the event stream after it was closed: doubling from
 * BACKOFF_FIRST up to BACKOFF_MAX, each waited for 50 to 100 % at random.
 */
export const BACKOFF_FIRST = 2000;
export const BACKOFF_MAX = 60_000;
/**
 * A visible tab reports a sign of life this often; the server counts the
 * person present for 60 s after the last one.
 */
export const PRESENCE_INTERVAL = 25_000;
/**
 * A tab hidden this long closes its event stream, to spare connections.
 * Visible again, it reconnects and loads anew.
 */
export const HIDDEN_CLOSE = 60_000;

const EVENTS_URL = '/api/v1/events';
const CLOSED = 2; // EventSource.CLOSED
const EVENT_TYPES = [
  'message.created',
  'message.updated',
  'message.deleted',
  'conversation.updated',
  'conversation.removed',
  'read',
  'muted',
  'reset',
] as const;

const initialState: ChatState = {
  phase: 'loading',
  me: null,
  conversations: [],
  conversationsLoaded: false,
  histories: new Map(),
  people: { status: 'loading' },
  roles: { status: 'loading' },
  uploads: new Map(),
  logoutFailed: false,
};

function sortConversations(list: Conversation[]): Conversation[] {
  return [...list].sort((a, b) => (b.last_message?.id ?? 0) - (a.last_message?.id ?? 0) || b.id - a.id);
}

export interface ChatOptions {
  now?: () => number;
}

export class ChatStore {
  private state: ChatState = initialState;
  private readonly listeners = new Set<() => void>();
  private readonly now: () => number;

  private source: EventSource | null = null;
  private reconnectTimer: ReturnType<typeof setTimeout> | undefined;
  private backoff = 0;

  private readonly readAt = new Map<number, number>();
  private readonly readTimers = new Map<number, ReturnType<typeof setTimeout>>();
  private peopleAt = 0;
  private peopleLoading: Promise<void> | null = null;
  private rolesLoading: Promise<void> | null = null;
  private rolesAsked = false;

  /** Unsent texts per conversation, in memory only. */
  private readonly drafts = new Map<number, string>();
  /** Running uploads by file key: to stop them, and their server ID to cancel. */
  private readonly transfers = new Map<number, { abort: AbortController; id?: number }>();
  private readonly pumping = new Set<number>();
  /** The picked files by key, while they wait, upload or may be tried again. */
  private readonly picked = new Map<number, File>();
  private fileKey = 0;
  private route = '/';
  private renewing = false;
  private waitForVisible: (() => void) | null = null;
  private disposed = false;
  /** Runs out after HIDDEN_CLOSE in a hidden tab. */
  private hiddenTimer: ReturnType<typeof setTimeout> | undefined;
  /** The stream was closed because the tab is hidden. */
  private asleep = false;
  /** Sends POST /presence every PRESENCE_INTERVAL while the tab is visible. */
  private presenceTimer: ReturnType<typeof setInterval> | undefined;

  constructor(options: ChatOptions = {}) {
    this.now = options.now ?? (() => Date.now());
    window.addEventListener('storage', this.onStorage);
    document.addEventListener('visibilitychange', this.onVisibility);
  }

  // --- React binding ---

  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  };

  getState = () => this.state;

  private set(patch: Partial<ChatState>) {
    if (this.disposed) return;
    this.state = { ...this.state, ...patch };
    for (const l of this.listeners) l();
  }

  // --- start and stop ---

  private started: Promise<string | null> | null = null;

  /**
   * Loads everything and connects, once (React may call it twice). Returns
   * the route to go back to after a silent renewal, if any.
   */
  start(): Promise<string | null> {
    this.started ??= this.run();
    return this.started;
  }

  private async run(): Promise<string | null> {
    const back = renew.take(this.now());
    let me: Me;
    try {
      me = await api.me();
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) this.unauthorized();
      else this.set({ phase: 'failed' });
      return back.route;
    }
    // Only the account that wrote the draft gets it back.
    if (back.draft && back.draft.subject === me.subject) this.drafts.set(back.draft.conversation, back.draft.text);
    renew.clearSignedOut();
    this.set({ me, phase: 'ready', logoutFailed: false });
    void this.loadPeople();
    await this.loadConversations();
    this.connect();
    this.onVisibility();
    return back.route;
  }

  /** Tries again after "failed". */
  retry() {
    this.started = null;
    this.set({ phase: 'loading' });
    void this.start();
  }

  dispose() {
    this.stopUploads();
    this.closeStream();
    for (const t of this.readTimers.values()) clearTimeout(t);
    this.readTimers.clear();
    clearTimeout(this.hiddenTimer);
    this.stopPresence();
    window.removeEventListener('storage', this.onStorage);
    document.removeEventListener('visibilitychange', this.onVisibility);
    if (this.waitForVisible) document.removeEventListener('visibilitychange', this.waitForVisible);
    this.disposed = true;
  }

  // --- names ---

  nameOf(subject: string | null): Name {
    if (subject === null) return { kind: 'former' };
    const { me, people } = this.state;
    if (me && subject === me.subject && me.name) return { kind: 'name', name: me.name };
    switch (people.status) {
      case 'loading':
        return { kind: 'loading' };
      case 'unavailable':
        return { kind: 'unavailable' };
      case 'ok': {
        const name = people.names.get(subject);
        return name === undefined ? { kind: 'former' } : { kind: 'name', name };
      }
    }
  }

  /** The other person of a direct conversation; null if there is none left. */
  partnerOf(c: Pick<Conversation, 'members'>): string | null {
    const me = this.state.me?.subject;
    return c.members.find((m) => m.subject !== me)?.subject ?? null;
  }

  loadPeople(): Promise<void> {
    if (this.peopleLoading) return this.peopleLoading;
    this.peopleAt = this.now();
    this.peopleLoading = (async () => {
      try {
        const { people } = await api.people();
        this.set({ people: { status: 'ok', list: people, names: new Map(people.map((p) => [p.subject, p.name])) } });
      } catch (e) {
        if (this.isUnauthorized(e)) return;
        // 503 directory_unavailable and anything else: names not available.
        this.set({ people: { status: 'unavailable' } });
      } finally {
        this.peopleLoading = null;
      }
    })();
    return this.peopleLoading;
  }

  /**
   * Loads the roles of the person anew (one load at a time). The list
   * shown stays while it loads; it is held in memory only.
   */
  loadRoles(): Promise<void> {
    this.rolesAsked = true;
    this.rolesLoading ??= (async () => {
      try {
        const { roles } = await api.roles();
        this.set({ roles: { status: 'ok', list: roles } });
      } catch (e) {
        if (this.isUnauthorized(e)) return;
        this.set({ roles: { status: 'unavailable' } });
      } finally {
        this.rolesLoading = null;
      }
    })();
    return this.rolesLoading;
  }

  /** Loads the roles once, for pages that only show their names. */
  ensureRoles() {
    if (!this.rolesAsked) void this.loadRoles();
  }

  private loadPeopleForUnknown(subjects: string[]) {
    const { people } = this.state;
    if (people.status === 'loading') return;
    if (people.status === 'ok' && subjects.every((s) => people.names.has(s))) return;
    if (this.now() - this.peopleAt < PEOPLE_INTERVAL) return;
    void this.loadPeople();
  }

  // --- conversations and messages ---

  conversation(id: number): Conversation | undefined {
    return this.state.conversations.find((c) => c.id === id);
  }

  async loadConversations() {
    try {
      const { conversations } = await api.conversations();
      this.set({ conversations: sortConversations(conversations), conversationsLoaded: true });
    } catch (e) {
      if (this.isUnauthorized(e)) return;
      this.set({ conversationsLoaded: true });
    }
  }

  private setConversation(id: number, change: (c: Conversation) => Conversation) {
    const list = this.state.conversations.map((c) => (c.id === id ? change(c) : c));
    this.set({ conversations: sortConversations(list) });
  }

  private setHistory(id: number, history: History | null) {
    const next = new Map(this.state.histories);
    if (history) next.set(id, history);
    else next.delete(id);
    this.set({ histories: next });
  }

  private readonly historyLoading = new Set<number>();

  /** Loads the newest page of conversation id; it replaces what is there. */
  async loadHistory(id: number) {
    await this.loadExclusive(id, async () => latest((await api.messages(id)).messages));
  }

  /**
   * Loads the history of conversation id around message m (AROUND on
   * each side, m included), for a jump from the search.
   */
  async loadAround(id: number, m: number) {
    await this.loadExclusive(id, async () => {
      const [{ messages: upTo }, { messages: after }] = await Promise.all([
        api.messagesBefore(id, m + 1, AROUND),
        api.messagesAfter(id, m, AROUND),
      ]);
      return {
        messages: [...upTo, ...after],
        loaded: true,
        hasOlder: upTo.length >= AROUND,
        loadingOlder: false,
        hasNewer: after.length >= AROUND,
        loadingNewer: false,
      };
    });
  }

  /** Whether a history of conversation id is being loaded anew. */
  historyBusy(id: number): boolean {
    return this.historyLoading.has(id);
  }

  /** Runs one load of a whole history of id at a time; a failure leaves an empty one. */
  private async loadExclusive(id: number, load: () => Promise<History>) {
    if (this.historyLoading.has(id)) return;
    this.historyLoading.add(id);
    try {
      this.setHistory(id, await load());
    } catch (e) {
      if (this.isUnauthorized(e)) return;
      if (e instanceof ApiError && e.status === 404) {
        this.forget(id);
        return;
      }
      this.setHistory(id, latest([]));
    } finally {
      this.historyLoading.delete(id);
    }
  }

  /** Loads the messages after the last one of a history that ends before the newest. */
  async loadNewer(id: number) {
    const h = this.state.histories.get(id);
    const last = h?.messages.at(-1);
    if (!h || !last || !h.hasNewer || h.loadingNewer) return;
    this.setHistory(id, { ...h, loadingNewer: true });
    try {
      const { messages } = await api.messagesAfter(id, last.id);
      const cur = this.state.histories.get(id);
      if (!cur) return;
      const known = new Set(cur.messages.map((m) => m.id));
      this.setHistory(id, {
        ...cur,
        messages: [...cur.messages, ...messages.filter((m) => !known.has(m.id))],
        hasNewer: messages.length >= PAGE,
        loadingNewer: false,
      });
    } catch (e) {
      if (this.isUnauthorized(e)) return;
      const cur = this.state.histories.get(id);
      if (cur) this.setHistory(id, { ...cur, loadingNewer: false });
    }
  }

  async loadOlder(id: number) {
    const h = this.state.histories.get(id);
    const first = h?.messages[0];
    if (!h || !first || !h.hasOlder || h.loadingOlder) return;
    this.setHistory(id, { ...h, loadingOlder: true });
    try {
      const { messages } = await api.messages(id, first.id);
      const cur = this.state.histories.get(id);
      if (!cur) return;
      const known = new Set(cur.messages.map((m) => m.id));
      this.setHistory(id, {
        ...cur,
        messages: [...messages.filter((m) => !known.has(m.id)), ...cur.messages],
        hasOlder: messages.length >= PAGE,
        loadingOlder: false,
      });
    } catch (e) {
      if (this.isUnauthorized(e)) return;
      const cur = this.state.histories.get(id);
      if (cur) this.setHistory(id, { ...cur, loadingOlder: false });
    }
  }

  /**
   * Sends text with the uploaded files of the conversation; returns null
   * or the error code. Draft and files stay on failure. While a file is
   * uploading or has failed nothing is sent, so no file is left out
   * unnoticed: a failed one must be removed or tried again first.
   */
  async send(id: number, text: string): Promise<string | null> {
    const files = this.state.uploads.get(id) ?? [];
    if (files.some((f) => f.status === 'queued' || f.status === 'uploading')) return 'uploading';
    if (files.some((f) => f.status === 'error')) return 'failed_files';
    const ids = files.flatMap((f) => (f.status === 'done' && f.attachment ? [f.attachment.id] : []));
    try {
      const m = await api.send(id, text, ids);
      this.drafts.delete(id);
      this.setUploads(id, (list) => list.filter((f) => !files.includes(f)));
      // Far back in the history (from the search): the own message shows with the newest ones.
      if (this.state.histories.get(id)?.hasNewer) void this.loadHistory(id);
      else this.addMessage(m);
      return null;
    } catch (e) {
      if (this.isUnauthorized(e)) return 'not_signed_in';
      return e instanceof ApiError ? e.code : 'internal';
    }
  }

  /** Mutes or unmutes conversation id for this person; returns null or the error code. */
  async setMuted(id: number, muted: boolean): Promise<string | null> {
    try {
      this.applyMuted(await api.mute(id, muted));
      return null;
    } catch (e) {
      if (this.isUnauthorized(e)) return 'not_signed_in';
      return e instanceof ApiError ? e.code : 'internal';
    }
  }

  private applyMuted(st: MuteState) {
    this.setConversation(st.conversation_id, (c) => ({ ...c, muted: st.muted }));
  }

  /** Opens (or finds) the direct conversation with subject; returns its id or the error code. */
  async startDirect(subject: string): Promise<{ id: number } | { error: string }> {
    try {
      const c = await api.direct(subject);
      this.upsert(c);
      return { id: c.id };
    } catch (e) {
      if (this.isUnauthorized(e)) return { error: 'not_signed_in' };
      return { error: e instanceof ApiError ? e.code : 'internal' };
    }
  }

  /**
   * Creates the group of role (or finds that it is bound already) and
   * takes it into the list and the roles.
   */
  async createRoleGroup(role: string, name: string, description: string): Promise<RoleGroupResult> {
    try {
      const c = await api.createRoleGroup(role, name, description);
      this.upsert(c);
      this.bindRole(role, c.id);
      return { id: c.id };
    } catch (e) {
      if (this.isUnauthorized(e)) return { error: 'not_signed_in' };
      if (!(e instanceof ApiError)) return { error: 'internal' };
      if (e.code === 'role_taken' && e.conversation !== undefined) this.bindRole(role, e.conversation);
      return { error: e.code, conversation: e.conversation };
    }
  }

  /** Creates a group by hand with the chosen members and takes it into the list. */
  async createGroup(name: string, description: string, members: string[]): Promise<{ id: number } | { error: string }> {
    try {
      const c = await api.createGroup(name, description, members);
      this.upsert(c);
      return { id: c.id };
    } catch (e) {
      return { error: this.groupError(e) };
    }
  }

  /**
   * Changes name or description of group id; null on success. Nothing to
   * change counts as success: the group is as asked.
   */
  async updateGroup(id: number, change: { name?: string; description?: string }): Promise<string | null> {
    try {
      this.upsert(await api.updateGroup(id, change));
      return null;
    } catch (e) {
      const code = this.groupError(e, id);
      return code === 'nothing_to_change' ? null : code;
    }
  }

  /** Adds subject to group id; null on success or the error code. */
  async addMember(id: number, subject: string): Promise<string | null> {
    try {
      this.upsert(await api.addMember(id, subject));
      return null;
    } catch (e) {
      return this.groupError(e, id);
    }
  }

  /** Makes subject the lead of group id; null on success or the error code. */
  async transferLead(id: number, subject: string): Promise<string | null> {
    try {
      this.upsert(await api.transferLead(id, subject));
      return null;
    } catch (e) {
      // The member left meanwhile: the list says who is still there.
      if (e instanceof ApiError && e.code === 'not_member') void this.loadConversations();
      return this.groupError(e, id);
    }
  }

  /**
   * Takes subject out of group id; null on success or the error code. Is
   * it the person herself (leaving), the group leaves this tab at once.
   */
  async removeMember(id: number, subject: string): Promise<string | null> {
    const self = subject === this.state.me?.subject;
    try {
      await api.removeMember(id, subject);
    } catch (e) {
      // 404 for another person: she or the person herself is gone already;
      // the list says which.
      if (!self && e instanceof ApiError && e.status === 404) {
        void this.loadConversations();
        return null;
      }
      return this.groupError(e, id);
    }
    if (self) this.forget(id);
    else this.setConversation(id, (c) => ({ ...c, members: c.members.filter((m) => m.subject !== subject) }));
    return null;
  }

  /**
   * The code of a failed group call. 403 forbidden (the lead went
   * meanwhile) loads the list anew, so the page shows the rights as they
   * are; 404 means the person is no longer in the group.
   */
  private groupError(e: unknown, id?: number): string {
    if (this.isUnauthorized(e)) return 'not_signed_in';
    if (!(e instanceof ApiError)) return 'internal';
    if (e.code === 'forbidden') void this.loadConversations();
    if (e.status === 404 && id !== undefined) this.forget(id);
    return e.code;
  }

  private bindRole(role: string, conversation: number) {
    const { roles } = this.state;
    if (roles.status !== 'ok') return;
    this.set({
      roles: { status: 'ok', list: roles.list.map((r) => (r.id === role ? { ...r, conversation } : r)) },
    });
  }

  // --- files ---

  private setUploads(id: number, change: (list: PendingFile[]) => PendingFile[]) {
    const next = new Map(this.state.uploads);
    const list = change(next.get(id) ?? []);
    if (list.length) next.set(id, list);
    else next.delete(id);
    this.set({ uploads: next });
  }

  private setFile(id: number, key: number, patch: Partial<PendingFile>) {
    this.setUploads(id, (list) => list.map((f) => (f.key === key ? { ...f, ...patch } : f)));
  }

  /**
   * Adds files to the next message of conversation id and uploads them one
   * after the other. Only as many as fit in MAX_ATTACHMENTS are added; the
   * notice tells how many did not. Files over the limit of the server are
   * listed with the error at once, without uploading.
   */
  attach(id: number, files: File[]): AttachNotice | null {
    const room = Math.max(0, MAX_ATTACHMENTS - (this.state.uploads.get(id)?.length ?? 0));
    const taken = files.slice(0, room);
    const max = this.state.me?.files?.max_bytes ?? Infinity;
    const added = taken.map((file): PendingFile => {
      const key = ++this.fileKey;
      const base = { key, name: file.name, size: file.size, received: 0, image: isImage(file) };
      if (file.size > max) return { ...base, status: 'error', error: 'file_too_large' };
      this.picked.set(key, file);
      return { ...base, status: 'queued' };
    });
    if (added.length) {
      this.setUploads(id, (list) => [...list, ...added]);
      void this.pump(id);
    }
    const skipped = files.length - taken.length;
    return skipped > 0 ? { code: 'too_many_files', count: skipped } : null;
  }

  /** Starts the upload of a file again after an error that another attempt may mend. */
  retryFile(id: number, key: number) {
    const f = this.state.uploads.get(id)?.find((x) => x.key === key);
    if (!f?.retry || !this.picked.has(key)) return;
    this.setFile(id, key, { status: 'queued', received: 0, error: undefined, retry: undefined });
    void this.pump(id);
  }

  /** Uploads the queued files of conversation id, one at a time. */
  private async pump(id: number) {
    if (this.pumping.has(id)) return;
    this.pumping.add(id);
    try {
      for (;;) {
        const next = this.state.uploads.get(id)?.find((f) => f.status === 'queued');
        const file = next && this.picked.get(next.key);
        if (!next || !file) return;
        await this.transfer(id, next.key, file);
      }
    } finally {
      this.pumping.delete(id);
    }
  }

  private async transfer(id: number, key: number, file: File) {
    const t: { abort: AbortController; id?: number } = { abort: new AbortController() };
    this.transfers.set(key, t);
    this.setFile(id, key, { status: 'uploading' });
    try {
      const attachment = await uploadFile(id, file, {
        signal: t.abort.signal,
        onCreated: (uploadId) => (t.id = uploadId),
        onProgress: (received) => this.setFile(id, key, { received }),
      });
      if (t.abort.signal.aborted) {
        void api.cancelUpload(attachment.id).catch(() => {});
        return;
      }
      this.picked.delete(key);
      this.setFile(id, key, { status: 'done', received: file.size, attachment });
    } catch (e) {
      if (t.abort.signal.aborted) {
        if (t.id !== undefined) void api.cancelUpload(t.id).catch(() => {});
        return;
      }
      const code = e instanceof ApiError ? (e.status === 401 ? 'not_signed_in' : e.code) : 'internal';
      const retry = !FINAL_ERRORS.has(code);
      if (!retry) this.picked.delete(key);
      this.setFile(id, key, { status: 'error', error: code, retry });
      if (this.isUnauthorized(e)) return;
      // What the server has of it would only wait for the hour to pass.
      if (t.id !== undefined) void api.cancelUpload(t.id).catch(() => {});
    } finally {
      this.transfers.delete(key);
    }
  }

  /** Takes a file off the next message; a running upload stops, an uploaded file is deleted. */
  removeFile(id: number, key: number) {
    const f = this.state.uploads.get(id)?.find((x) => x.key === key);
    if (!f) return;
    this.picked.delete(key);
    const t = this.transfers.get(key);
    if (t) t.abort.abort();
    else if (f.attachment) void api.cancelUpload(f.attachment.id).catch(() => {});
    this.setUploads(id, (list) => list.filter((x) => x.key !== key));
  }

  private stopUploads() {
    for (const t of this.transfers.values()) t.abort.abort();
    this.picked.clear();
  }

  draft(id: number): string {
    return this.drafts.get(id) ?? '';
  }

  setDraft(id: number, text: string) {
    if (text === '') this.drafts.delete(id);
    else this.drafts.set(id, text);
  }

  setRoute(route: string) {
    this.route = route;
  }

  /**
   * Moves the read pointer of conversation id to its newest message, if
   * something is unread; at most once per READ_INTERVAL, the last call
   * within it runs when the interval is over. The caller checks that the
   * tab is visible and the newest message in view.
   */
  markRead(id: number) {
    const c = this.conversation(id);
    const h = this.state.histories.get(id);
    const newest = h?.messages.at(-1);
    if (!c || !h || !newest || h.hasNewer || c.unread === 0 || newest.id <= c.last_read_message_id) return;
    const wait = (this.readAt.get(id) ?? -Infinity) + READ_INTERVAL - this.now();
    if (wait > 0) {
      if (!this.readTimers.has(id)) {
        this.readTimers.set(
          id,
          setTimeout(() => {
            this.readTimers.delete(id);
            if (document.visibilityState === 'visible') this.markRead(id);
          }, wait),
        );
      }
      return;
    }
    this.readAt.set(id, this.now());
    api.read(id, newest.id).then(
      (st) => this.applyRead(st),
      (e: unknown) => void this.isUnauthorized(e),
    );
  }

  private applyRead(st: ReadState) {
    this.setConversation(st.conversation_id, (c) => ({
      ...c,
      last_read_message_id: Math.max(c.last_read_message_id, st.last_read_message_id),
      unread: st.unread,
    }));
  }

  private addMessage(m: Message) {
    const h = this.state.histories.get(m.conversation_id);
    // A history that ends before the newest message gets it with loadNewer.
    if (h && !h.hasNewer && !h.messages.some((x) => x.id === m.id)) {
      const messages = [...h.messages, m].sort((a, b) => a.id - b.id);
      this.setHistory(m.conversation_id, { ...h, messages });
    }
  }

  private replaceMessage(m: Message) {
    const h = this.state.histories.get(m.conversation_id);
    if (h && h.messages.some((x) => x.id === m.id)) {
      this.setHistory(m.conversation_id, { ...h, messages: h.messages.map((x) => (x.id === m.id ? m : x)) });
    }
  }

  private upsert(c: ConversationCore) {
    const known = this.conversation(c.id);
    if (known) {
      this.setConversation(c.id, (old) => ({ ...old, ...c }));
      return;
    }
    this.set({
      conversations: sortConversations([
        ...this.state.conversations,
        { ...c, last_message: null, last_read_message_id: 0, unread: 0, muted: false },
      ]),
    });
    // New to this tab, maybe with history (a group one was added to, a
    // direct conversation one had left): the list knows latest and unread.
    void this.loadConversations();
  }

  private forget(id: number) {
    this.set({ conversations: this.state.conversations.filter((c) => c.id !== id) });
    this.setHistory(id, null);
    this.drafts.delete(id);
    for (const f of this.state.uploads.get(id) ?? []) this.removeFile(id, f.key);
  }

  // --- events ---

  private connect() {
    if (this.source || this.disposed || this.asleep || this.state.phase !== 'ready') return;
    const es = new EventSource(EVENTS_URL);
    this.source = es;
    es.addEventListener('open', () => {
      this.backoff = 0;
    });
    for (const type of EVENT_TYPES) {
      es.addEventListener(type, (ev) => {
        if (this.source !== es) return;
        let data: unknown;
        try {
          data = JSON.parse((ev as MessageEvent<string>).data);
        } catch {
          return;
        }
        this.onEvent(type, data);
      });
    }
    // The server ends every stream after 18 to 20 min; the browser
    // reconnects by itself (CONNECTING) with Last-Event-ID. CLOSED means it
    // gave up: 401, 503 (from the chat or the core) or no network.
    // EventSource cannot read Retry-After; the backoff from 2 s is enough.
    es.addEventListener('error', () => {
      if (es.readyState === CLOSED) void this.onClosed(es);
    });
  }

  private closeStream() {
    clearTimeout(this.reconnectTimer);
    this.reconnectTimer = undefined;
    this.source?.close();
    this.source = null;
  }

  private async onClosed(es: EventSource) {
    if (this.source !== es) return;
    this.closeStream();
    try {
      const me = await api.me();
      this.set({ me });
    } catch (e) {
      if (this.isUnauthorized(e)) return;
    }
    this.backoff = this.backoff === 0 ? BACKOFF_FIRST : Math.min(this.backoff * 2, BACKOFF_MAX);
    // Jitter, so tabs that lost the server together do not come back together.
    const wait = this.backoff * (0.5 + 0.5 * Math.random());
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = undefined;
      this.connect();
    }, wait);
  }

  private onEvent(type: (typeof EVENT_TYPES)[number], data: unknown) {
    switch (type) {
      case 'message.created': {
        const m = data as Message;
        const c = this.conversation(m.conversation_id);
        if (!c) {
          void this.loadConversations();
          return;
        }
        this.addMessage(m);
        const foreign = m.author !== this.state.me?.subject && m.deleted_at === null;
        this.setConversation(c.id, (old) => ({
          ...old,
          last_message:
            old.last_message && old.last_message.id >= m.id ? old.last_message : { id: m.id, created_at: m.created_at },
          unread: foreign && m.id > old.last_read_message_id ? old.unread + 1 : old.unread,
        }));
        return;
      }
      case 'message.updated':
        this.replaceMessage(data as Message);
        return;
      case 'message.deleted': {
        const m = data as Message;
        const before = this.state.histories.get(m.conversation_id)?.messages.find((x) => x.id === m.id);
        this.replaceMessage(m);
        // A deleted unread message no longer counts (the server agrees on reload).
        if (before && before.deleted_at === null && m.author !== this.state.me?.subject) {
          this.setConversation(m.conversation_id, (c) => ({
            ...c,
            unread: m.id > c.last_read_message_id ? Math.max(0, c.unread - 1) : c.unread,
          }));
        }
        return;
      }
      case 'conversation.updated': {
        const c = data as ConversationCore;
        this.upsert(c);
        this.loadPeopleForUnknown(c.members.map((m) => m.subject));
        return;
      }
      case 'conversation.removed':
        this.forget((data as { id: number }).id);
        return;
      case 'read':
        this.applyRead(data as ReadState);
        return;
      case 'muted':
        this.applyMuted(data as MuteState);
        return;
      case 'reset':
        // Too much missed (or something deleted): load anew, like Zulip.
        this.reload();
        return;
    }
  }

  /** Loads the list anew; the open history loads again as it is gone. */
  private reload() {
    this.set({ histories: new Map() });
    void this.loadConversations();
  }

  /**
   * After the tab slept: loads the list anew and brings the open history
   * up to date in place, so the view keeps its messages and its scroll
   * position. Other histories load again when opened.
   */
  private wake() {
    const open = /^\/c\/(\d+)$/.exec(this.route);
    const id = open ? Number(open[1]) : 0;
    const keep = this.state.histories.get(id);
    this.set({ histories: keep?.loaded ? new Map([[id, keep]]) : new Map() });
    void this.loadConversations();
    if (keep?.loaded) void this.refreshHistory(id);
  }

  /**
   * Loads the messages of history id again from its oldest one on, which
   * also brings edits and deletions in between. Far too much missed: the
   * newest page instead, as after reset.
   */
  private async refreshHistory(id: number) {
    const h = this.state.histories.get(id);
    if (!h) return;
    const fresh: Message[] = [];
    let caughtUp = false;
    try {
      let after = (h.messages[0]?.id ?? 0) - 1;
      for (let pages = Math.ceil(h.messages.length / PAGE) + 1; after >= 0 && pages > 0; pages--) {
        const { messages } = await api.messagesAfter(id, after);
        fresh.push(...messages);
        caughtUp = messages.length < PAGE;
        if (caughtUp) break;
        after = messages.at(-1)?.id ?? after;
      }
    } catch (e) {
      if (this.isUnauthorized(e)) return;
      if (e instanceof ApiError && e.status === 404) {
        this.forget(id);
        return;
      }
    }
    const newest = fresh.at(-1)?.id;
    if (!caughtUp || newest === undefined) {
      this.setHistory(id, null);
      void this.loadHistory(id);
      return;
    }
    const cur = this.state.histories.get(id);
    if (!cur) return;
    // Messages the new stream brought while this loaded.
    const later = cur.messages.filter((m) => m.id > newest);
    this.setHistory(id, { ...cur, messages: [...fresh, ...later], hasNewer: false, loadingNewer: false });
  }

  /**
   * Visible: signs of life go out now and every PRESENCE_INTERVAL. Hidden:
   * they stop, and after HIDDEN_CLOSE the stream closes. Visible again: a
   * new stream, the list loads anew and the open history catches up in
   * place (events in between may be missed), see wake.
   */
  private onVisibility = () => {
    if (this.disposed) return;
    if (document.visibilityState === 'visible') {
      clearTimeout(this.hiddenTimer);
      this.hiddenTimer = undefined;
      this.startPresence();
      if (!this.asleep) return;
      this.asleep = false;
      if (this.state.phase !== 'ready') return;
      this.wake();
      this.connect();
      return;
    }
    this.stopPresence();
    if (this.hiddenTimer !== undefined || this.asleep) return;
    this.hiddenTimer = setTimeout(() => {
      this.hiddenTimer = undefined;
      if (document.visibilityState === 'visible' || this.state.phase !== 'ready') return;
      this.asleep = true;
      this.backoff = 0;
      this.closeStream();
    }, HIDDEN_CLOSE);
  };

  // --- presence ---

  private startPresence() {
    if (this.presenceTimer !== undefined || this.state.phase !== 'ready') return;
    void this.sendPresence();
    this.presenceTimer = setInterval(() => void this.sendPresence(), PRESENCE_INTERVAL);
  }

  private stopPresence() {
    clearInterval(this.presenceTimer);
    this.presenceTimer = undefined;
  }

  /** POST /presence; a failure shows nothing, 401 renews the session. */
  private async sendPresence() {
    if (this.state.phase !== 'ready' || document.visibilityState !== 'visible') return;
    try {
      await api.presence();
    } catch (e) {
      this.isUnauthorized(e);
    }
  }

  // --- session ---

  private isUnauthorized(e: unknown): boolean {
    if (e instanceof ApiError && e.status === 401) {
      this.unauthorized();
      return true;
    }
    return false;
  }

  /**
   * The session is over (it lives one hour). Renew it silently through
   * /login?silent=1, unless the person signed out, this tab tried within
   * the last two minutes (then "session expired") or the tab is hidden
   * (then when it becomes visible).
   */
  unauthorized() {
    this.closeStream();
    this.stopPresence();
    if (this.renewing || this.disposed) return;
    if (renew.isSignedOut()) {
      this.set({ phase: 'signed-out' });
      return;
    }
    if (renew.triedRecently(this.now())) {
      this.set({ phase: 'expired' });
      return;
    }
    if (document.visibilityState === 'visible') {
      this.renewNow();
      return;
    }
    if (this.waitForVisible) return;
    this.waitForVisible = () => {
      if (document.visibilityState !== 'visible' || !this.waitForVisible) return;
      document.removeEventListener('visibilitychange', this.waitForVisible);
      this.waitForVisible = null;
      this.unauthorized();
    };
    document.addEventListener('visibilitychange', this.waitForVisible);
  }

  private renewNow() {
    this.renewing = true;
    const open = /^\/c\/(\d+)$/.exec(this.route);
    const id = open ? Number(open[1]) : 0;
    const text = id ? this.draft(id) : '';
    const subject = this.state.me?.subject;
    renew.save(this.now(), this.route, text && subject ? { subject, conversation: id, text } : null);
    goTo('/login?silent=1');
  }

  /** Signs out of the chat (not of the club): no silent renewal in any tab until the next sign-in. */
  async logout() {
    this.closeStream();
    this.stopPresence();
    // Before the request, so no other tab renews in between.
    renew.setSignedOut();
    const ok = await this.sendLogout();
    this.signedOut(!ok);
  }

  /** Repeats POST /logout after it failed; nothing else changes. */
  async retryLogout() {
    if (await this.sendLogout()) this.set({ logoutFailed: false });
  }

  /** POST /logout; false on a network error or an answer other than 2xx. */
  private async sendLogout(): Promise<boolean> {
    try {
      await api.logout();
      return true;
    } catch {
      return false;
    }
  }

  private signedOut(logoutFailed = false) {
    this.closeStream();
    this.stopPresence();
    this.stopUploads();
    this.drafts.clear();
    this.rolesAsked = false;
    this.set({
      phase: 'signed-out',
      conversations: [],
      histories: new Map(),
      people: { status: 'loading' },
      roles: { status: 'loading' },
      uploads: new Map(),
      logoutFailed,
    });
  }

  private onStorage = (e: StorageEvent) => {
    if (e.key === renew.KEYS.signedOut && e.newValue !== null && this.state.phase !== 'signed-out') this.signedOut();
  };
}
