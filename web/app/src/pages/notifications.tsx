import { useCallback, useEffect, useState, type MouseEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { CheckCheck, Settings } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { PageHeading } from '@/components/page-heading';
import { PushHint } from '@/components/push';
import { wrapButtonClass } from '@/components/wrap-button';
import {
  inLang,
  listNotifications,
  markAllRead,
  markRead,
  NOTIFICATION_SETTINGS_PATH,
  type Notification,
} from '@/lib/notifications';

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; items: Notification[]; more: boolean };

const itemClass =
  'flex min-h-12 w-full flex-col gap-1 rounded-medium px-3 py-2 text-start hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/** The notifications of the account, newest first (docs/benachrichtigungen.md). */
export function NotificationsPage() {
  const { t } = useTranslation();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [loadingMore, setLoadingMore] = useState(false);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');

  const reload = useCallback(async (signal?: AbortSignal) => {
    setLoad({ state: 'loading' });
    try {
      const page = await listNotifications(undefined, signal);
      if (!signal?.aborted) setLoad({ state: 'ready', items: page.items, more: page.more });
    } catch {
      if (!signal?.aborted) setLoad({ state: 'error' });
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void reload(controller.signal);
    return () => controller.abort();
  }, [reload]);

  const items = load.state === 'ready' ? load.items : [];
  const anyUnread = items.some((n) => !n.read);

  async function more() {
    const last = items.at(-1);
    if (load.state !== 'ready' || loadingMore || !last) return;
    setLoadingMore(true);
    setError('');
    try {
      const page = await listNotifications(last.id);
      setLoad((l) =>
        l.state === 'ready' ? { state: 'ready', items: [...l.items, ...page.items.filter((n) => !l.items.some((o) => o.id === n.id))], more: page.more } : l,
      );
    } catch {
      setError(t('notifications.moreError'));
    } finally {
      setLoadingMore(false);
    }
  }

  async function readAll() {
    if (busy) return;
    setBusy(true);
    setError('');
    setStatus('');
    try {
      await markAllRead();
      setLoad((l) => (l.state === 'ready' ? { ...l, items: l.items.map((n) => ({ ...n, read: true })) } : l));
      setStatus(t('notifications.readAllDone'));
    } catch {
      setError(t('notifications.readAllError'));
    } finally {
      setBusy(false);
    }
  }

  const markLocal = (id: string) =>
    setLoad((l) => (l.state === 'ready' ? { ...l, items: l.items.map((n) => (n.id === id ? { ...n, read: true } : n)) } : l));

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('notifications.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('notifications.intro')}</p>
      </header>

      <PushHint />

      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          className={wrapButtonClass}
          aria-disabled={busy || !anyUnread || undefined}
          onClick={() => {
            if (anyUnread) void readAll();
          }}
        >
          <CheckCheck aria-hidden="true" />
          {t('notifications.readAll')}
        </Button>
        <Link to={NOTIFICATION_SETTINGS_PATH} className={cn(buttonVariants({ variant: 'ghost' }), wrapButtonClass)}>
          <Settings aria-hidden="true" />
          {t('notifications.toSettings')}
        </Link>
      </div>

      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>

      {load.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('notifications.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-body-large text-error">
            {t('notifications.loadError')}
          </p>
          <Button variant="outline" onClick={() => void reload()}>
            {t('notifications.retry')}
          </Button>
        </div>
      )}
      {load.state === 'ready' && items.length === 0 && (
        <p className="text-body-large text-on-surface-variant">{t('notifications.empty')}</p>
      )}
      {load.state === 'ready' && items.length > 0 && (
        <ul className="flex flex-col gap-1 rounded-large bg-surface-container-low p-2">
          {items.map((n) => (
            <li key={n.id}>
              <NotificationEntry notification={n} onRead={markLocal} />
            </li>
          ))}
        </ul>
      )}
      {load.state === 'ready' && load.more && (
        <Button variant="outline" className={cn('self-start', wrapButtonClass)} aria-disabled={loadingMore || undefined} onClick={() => void more()}>
          {t('notifications.more')}
        </Button>
      )}
    </div>
  );
}

/**
 * One entry. Tapping marks it read and opens its link: a core path in the
 * app, an absolute URL (the module) in the same tab. Unread entries have a
 * dot with a label and a bold title, so not only colour tells them apart.
 * Texts are text, never HTML.
 */
function NotificationEntry({ notification: n, onRead }: { notification: Notification; onRead: (id: string) => void }) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const lang = i18n.language;
  const time = new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeStyle: 'short' });
  const source = n.sourceName ? inLang(n.sourceName, lang) : n.source.startsWith('core.') ? t('notifications.core') : n.source;

  async function read() {
    if (n.read) return;
    try {
      await markRead(n.id);
      onRead(n.id);
    } catch {
      // Opening the link matters more; the entry stays unread and the next
      // tap tries again.
    }
  }

  async function open(e: MouseEvent<HTMLAnchorElement>) {
    // Ctrl/Cmd-click, middle click and the like open a new tab as usual.
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || !n.url) {
      void read();
      return;
    }
    e.preventDefault();
    await read();
    if (n.url.startsWith('/')) navigate(n.url);
    else window.location.assign(n.url);
  }

  const body = (
    <>
      <span className="flex flex-wrap items-center gap-x-3 gap-y-1 text-label-large text-on-surface-variant">
        {!n.read && <span role="img" aria-label={t('notifications.unread')} className="inline-block size-2.5 shrink-0 rounded-full bg-primary" />}
        <span className="wrap-anywhere">{source}</span>
        <time dateTime={n.createdAt.toISOString()}>{time.format(n.createdAt)}</time>
        {n.importance === 'high' && (
          <span className="rounded-small bg-error-container px-2 text-label-medium text-on-error-container">{t('notifications.important')}</span>
        )}
      </span>
      <span className={cn('text-title-medium wrap-anywhere', n.read ? 'font-normal' : 'font-bold')}>{inLang(n.title, lang)}</span>
      {n.text && <span className="text-body-medium text-on-surface-variant wrap-anywhere">{inLang(n.text, lang)}</span>}
    </>
  );

  return n.url ? (
    <a href={n.url} data-read={n.read} className={itemClass} onClick={(e) => void open(e)}>
      {body}
    </a>
  ) : (
    <button type="button" data-read={n.read} className={itemClass} onClick={() => void read()}>
      {body}
    </button>
  );
}
