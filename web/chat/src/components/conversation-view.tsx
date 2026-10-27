import { ArrowLeft, BellOff } from 'lucide-react';
import { Fragment, useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import type { Message } from '@/lib/api';
import { useChat } from '@/lib/context';
import { dayKey, dayLabel, messageTime } from '@/lib/format';
import { Attachments } from './attachments';
import { Composer } from './composer';
import { useTitle } from './conversation-list';
import { Menu } from './menu';
import { MessageText } from './message-text';
import { NamesBanner } from './names-banner';
import { useNameText } from './names';

/** Distance from the bottom that still counts as "newest message in view". */
const BOTTOM_SLACK = 48;
/** Distance from the top at which older messages are loaded. */
const TOP_SLACK = 64;

function subscribeVisibility(notify: () => void) {
  document.addEventListener('visibilitychange', notify);
  return () => document.removeEventListener('visibilitychange', notify);
}

function useVisible(): boolean {
  return useSyncExternalStore(subscribeVisibility, () => document.visibilityState === 'visible');
}

export function ConversationView({ id, compact }: { id: number; compact: boolean }) {
  const { t, i18n } = useTranslation();
  const [state, store] = useChat();
  const navigate = useNavigate();
  const title = useTitle();
  const name = useNameText();
  const visible = useVisible();
  const conv = state.conversations.find((c) => c.id === id);
  const history = state.histories.get(id);
  const messages = history?.messages;
  const me = state.me?.subject;

  const log = useRef<HTMLDivElement>(null);
  const atBottom = useRef(true);
  const seen = useRef<{ first?: number; last?: number; fromBottom: number }>({ fromBottom: 0 });
  /** What the live region last said about muting, for this conversation. */
  const [announce, setAnnounce] = useState<{ id: number; text: string } | null>(null);
  /** The conversation whose last mute or unmute failed. */
  const [muteFailed, setMuteFailed] = useState<number | null>(null);

  useEffect(() => {
    if (conv && !history) void store.loadHistory(id);
  }, [store, id, conv, history]);

  useEffect(() => {
    atBottom.current = true;
    seen.current = { fromBottom: 0 };
    setMuteFailed(null);
    setAnnounce(null);
  }, [id]);

  // Keeps the view in place when older messages come in above, and follows
  // new ones at the bottom when it was there (or the message is one's own).
  useLayoutEffect(() => {
    const el = log.current;
    if (!el || !messages) return;
    const first = messages[0]?.id;
    const lastMsg = messages.at(-1);
    const last = lastMsg?.id;
    const s = seen.current;
    if (s.first !== undefined && first !== s.first && last === s.last) {
      el.scrollTop = el.scrollHeight - s.fromBottom;
    } else if (last !== s.last && (atBottom.current || lastMsg?.author === me)) {
      el.scrollTop = el.scrollHeight;
      atBottom.current = true;
    }
    s.first = first;
    s.last = last;
    s.fromBottom = el.scrollHeight - el.scrollTop;
  }, [messages, me]);

  useEffect(() => {
    if (visible && atBottom.current) store.markRead(id);
  }, [store, id, visible, messages?.length, conv?.unread]);

  const onScroll = () => {
    const el = log.current;
    if (!el) return;
    atBottom.current = el.scrollHeight - el.scrollTop - el.clientHeight < BOTTOM_SLACK;
    seen.current.fromBottom = el.scrollHeight - el.scrollTop;
    if (el.scrollTop < TOP_SLACK && history?.hasOlder) void store.loadOlder(id);
    if (atBottom.current && visible) store.markRead(id);
  };

  if (!conv) {
    if (!state.conversationsLoaded) {
      return (
        <p role="status" className="text-body-medium text-on-surface-variant p-4">
          {t('app.loading')}
        </p>
      );
    }
    return (
      <div className="flex flex-col items-start gap-4 p-4">
        <p className="text-body-large">{t('history.notFound')}</p>
        <Button asChild variant="outline">
          <Link to="/">{t('history.back')}</Link>
        </Button>
      </div>
    );
  }

  const authorLabel = (m: Message, own: boolean) => (own ? t('history.you') : name(m.author));

  const toggleMute = async () => {
    const muted = !conv.muted;
    const error = await store.setMuted(id, muted);
    // A failure shows (and announces) itself as an alert, so the status says nothing then.
    setMuteFailed(error ? id : null);
    setAnnounce(error ? null : { id, text: t(muted ? 'history.mutedOn' : 'history.mutedOff') });
  };

  return (
    <section aria-labelledby="conversation-title" className="flex min-h-0 flex-1 flex-col" data-conversation={id}>
      <header className="border-outline-variant flex min-h-16 items-center gap-1 border-b px-2">
        {compact && (
          <Button variant="ghost" size="icon" aria-label={t('history.back')} onClick={() => navigate('/')}>
            <ArrowLeft aria-hidden="true" />
          </Button>
        )}
        <h2 id="conversation-title" className="text-title-large min-w-0 truncate ps-2">
          {title(conv)}
        </h2>
        {conv.muted && (
          <BellOff role="img" aria-label={t('list.muted')} className="text-on-surface-variant size-5 shrink-0" data-muted />
        )}
        <span className="ms-auto" />
        <Menu
          label={t('history.menu')}
          items={[{ label: t(conv.muted ? 'history.unmute' : 'history.mute'), onSelect: () => void toggleMute() }]}
        />
      </header>
      <p role="status" className="sr-only" data-mute-status>
        {announce?.id === id ? announce.text : ''}
      </p>
      {muteFailed === id && (
        <p role="alert" className="text-error text-body-medium px-4 py-2" data-mute-error>
          {t('errors.generic')}
        </p>
      )}
      <NamesBanner />
      <div
        ref={log}
        role="log"
        aria-label={t('history.log')}
        onScroll={onScroll}
        className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto px-3 py-2"
      >
        {history?.hasOlder && (
          <Button
            variant="ghost"
            className="self-center"
            disabled={history.loadingOlder}
            onClick={() => void store.loadOlder(id)}
          >
            {history.loadingOlder ? t('history.loadingOlder') : t('history.older')}
          </Button>
        )}
        {!history?.loaded ? (
          <p role="status" className="text-body-medium text-on-surface-variant m-auto">
            {t('app.loading')}
          </p>
        ) : messages?.length === 0 ? (
          <p className="text-body-medium text-on-surface-variant m-auto">{t('history.empty')}</p>
        ) : (
          messages?.map((m, i) => {
            const prev = messages[i - 1];
            const newDay = !prev || dayKey(prev.created_at) !== dayKey(m.created_at);
            const own = m.author !== null && m.author === me;
            const showAuthor = conv.kind === 'group' && !own && (newDay || prev?.author !== m.author);
            return (
              <Fragment key={m.id}>
                {newDay && (
                  <p className="text-label-medium text-on-surface-variant my-2 self-center" data-day>
                    {dayLabel(m.created_at, i18n.language)}
                  </p>
                )}
                <div className={cn('flex', own ? 'justify-end' : 'justify-start')} data-message={m.id} data-own={own || undefined}>
                  <div
                    className={cn(
                      'max-w-[80%] rounded-large px-3 py-2',
                      own ? 'bg-primary-container text-on-primary-container' : 'bg-surface-container-high text-on-surface',
                    )}
                  >
                    {showAuthor ? (
                      <p className="text-label-medium text-primary" data-author>
                        {authorLabel(m, own)}
                      </p>
                    ) : (
                      <span className="sr-only">{authorLabel(m, own)}: </span>
                    )}
                    {m.deleted_at ? (
                      <p className="text-body-large text-on-surface-variant italic" data-deleted>
                        {t('history.deleted')}
                      </p>
                    ) : (
                      <>
                        <Attachments items={m.attachments ?? []} />
                        {m.body !== '' && (
                          <p className="text-body-large break-words whitespace-pre-wrap" data-body>
                            <MessageText body={m.body} />
                          </p>
                        )}
                      </>
                    )}
                    <p className="text-label-small text-on-surface-variant text-end">
                      <time dateTime={m.created_at}>{messageTime(m.created_at, i18n.language)}</time>
                      {m.edited_at && !m.deleted_at && <> {t('history.edited')}</>}
                    </p>
                  </div>
                </div>
              </Fragment>
            );
          })
        )}
      </div>
      <Composer key={id} conversation={id} />
    </section>
  );
}
