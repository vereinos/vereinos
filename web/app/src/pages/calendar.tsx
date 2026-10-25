import { useCallback, useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Check, ChevronLeft, ChevronRight, Copy } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Dialog } from '@/components/dialog';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import {
  addDays,
  createFeed,
  DATE_PARAM,
  deleteFeed,
  getFeed,
  isoDay,
  listEvents,
  onDay,
  parseDay,
  SOURCE_PARAM,
  weekStart,
  type CalendarEvent,
  type CalendarPage as Page,
  type CalendarSource,
  type Feed,
} from '@/lib/calendar';
import { useAuth } from '@/lib/auth-context';
import { inLang } from '@/lib/notifications';

// While a week loads (or failed), the chips of the last one stay, so the page does not jump.
type Load = { state: 'loading'; sources?: CalendarSource[] } | { state: 'error'; sources?: CalendarSource[] } | { state: 'ready'; page: Page };

const lastSources = (l: Load) => (l.state === 'ready' ? l.page.sources : l.sources);

const chipClass =
  'inline-flex min-h-12 items-center rounded-small border px-4 text-label-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';
// At least 48 px high, like the links of the desk tiles.
const linkClass =
  'inline-flex min-h-12 items-center self-start rounded-small text-title-medium text-primary underline-offset-4 wrap-anywhere hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/** The events of the account, one week as an agenda by days, and the subscription link (docs/kalender.md). */
export function CalendarPage() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const [params, setParams] = useSearchParams();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const todayKey = isoDay(new Date());
  const monday = weekStart(parseDay(params.get(DATE_PARAM)) ?? new Date());
  const mondayKey = isoDay(monday);
  const wanted = params.get(SOURCE_PARAM);

  const reload = useCallback(async (from: Date, signal?: AbortSignal) => {
    setLoad((l) => ({ state: 'loading', sources: lastSources(l) }));
    try {
      const page = await listEvents(from, addDays(from, 7), signal);
      if (!signal?.aborted) setLoad({ state: 'ready', page });
    } catch {
      if (!signal?.aborted) setLoad((l) => ({ state: 'error', sources: lastSources(l) }));
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void reload(parseDay(mondayKey) ?? new Date(), controller.signal);
    return () => controller.abort();
  }, [reload, mondayKey]);

  const page = load.state === 'ready' ? load.page : undefined;
  const sources = lastSources(load);
  // A filter for a source the account does not see (any more) shows all.
  const source = sources && wanted && !sources.some((s) => s.id === wanted) ? null : wanted;
  const names = useMemo(() => new Map(sources?.map((s) => [s.id, inLang(s.name, lang) || s.id])), [sources, lang]);

  function update(change: (p: URLSearchParams) => void) {
    const next = new URLSearchParams(params);
    change(next);
    setParams(next, { replace: true });
  }
  const toWeek = (d: Date | null) =>
    update((p) => {
      if (d) p.set(DATE_PARAM, isoDay(d));
      else p.delete(DATE_PARAM);
    });
  const toSource = (id: string | null) =>
    update((p) => {
      if (id) p.set(SOURCE_PARAM, id);
      else p.delete(SOURCE_PARAM);
    });

  const days = Array.from({ length: 7 }, (_, i) => addDays(monday, i));
  const shown = page ? page.events.filter((e) => !source || e.source === source) : [];
  const agenda = days.map((day) => ({ day, events: shown.filter((e) => onDay(e, day)) })).filter((d) => d.events.length > 0);
  const range = new Intl.DateTimeFormat(lang, { day: 'numeric', month: 'short', year: 'numeric' });
  const dayName = new Intl.DateTimeFormat(lang, { weekday: 'long', day: 'numeric', month: 'long' });

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('calendar.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('calendar.intro')}</p>
      </header>

      <nav aria-label={t('calendar.weekNav')} className="flex flex-col gap-2">
        <p className="text-title-medium" aria-live="polite">
          {t('calendar.week', { from: range.format(monday), to: range.format(addDays(monday, 6)) })}
        </p>
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" className={wrapButtonClass} onClick={() => toWeek(addDays(monday, -7))}>
            <ChevronLeft aria-hidden="true" />
            {t('calendar.previous')}
          </Button>
          <Button variant="outline" className={wrapButtonClass} onClick={() => toWeek(null)}>
            {t('calendar.today')}
          </Button>
          <Button variant="outline" className={wrapButtonClass} onClick={() => toWeek(addDays(monday, 7))}>
            {t('calendar.next')}
            <ChevronRight aria-hidden="true" />
          </Button>
        </div>
      </nav>

      {sources && sources.length > 0 && (
        <div role="group" aria-label={t('calendar.filter')} className="flex flex-wrap gap-2">
          <Chip pressed={!source} onClick={() => toSource(null)}>
            {t('calendar.all')}
          </Chip>
          {sources.map((s) => (
            <Chip key={s.id} pressed={source === s.id} onClick={() => toSource(source === s.id ? null : s.id)}>
              {names.get(s.id) ?? s.id}
            </Chip>
          ))}
        </div>
      )}

      {load.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('calendar.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-body-large text-error">
            {t('calendar.loadError')}
          </p>
          <Button variant="outline" className={wrapButtonClass} onClick={() => void reload(monday)}>
            {t('calendar.retry')}
          </Button>
        </div>
      )}
      {page && agenda.length === 0 && !source && <p className="text-body-large text-on-surface-variant">{t('calendar.empty')}</p>}
      {page && agenda.length === 0 && source && (
        <div className="flex flex-col items-start gap-2">
          <p className="text-body-large text-on-surface-variant">{t('calendar.emptySource', { source: names.get(source) ?? source })}</p>
          <Button variant="outline" className={wrapButtonClass} onClick={() => toSource(null)}>
            {t('calendar.showAll')}
          </Button>
        </div>
      )}
      {page && agenda.length > 0 && (
        <div className="flex flex-col gap-4">
          {agenda.map(({ day, events }) => (
            <section key={isoDay(day)} aria-labelledby={`day-${isoDay(day)}`} className="flex flex-col gap-2" data-day={isoDay(day)}>
              <h2 id={`day-${isoDay(day)}`} className="text-title-large">
                {dayName.format(day)}
                {isoDay(day) === todayKey && <span className="text-on-surface-variant"> · {t('calendar.todayMark')}</span>}
              </h2>
              <ul className="flex flex-col gap-1 rounded-large bg-surface-container-low p-2">
                {events.map((e) => (
                  <li key={e.id}>
                    <EventEntry event={e} day={day} sourceName={names.get(e.source) ?? e.source} />
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      )}
      {page?.more && <p className="text-body-medium text-on-surface-variant">{t('calendar.more')}</p>}

      <FeedCard />
    </div>
  );
}

function Chip({ pressed, onClick, children }: { pressed: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      onClick={onClick}
      className={cn(
        chipClass,
        pressed
          ? 'gap-2 border-transparent bg-secondary-container pl-2 text-on-secondary-container'
          : 'border-outline-variant text-on-surface-variant hover:bg-on-surface/8',
      )}
    >
      {/* As the M3 filter chip: a chosen chip shows a check mark, not only a colour. */}
      {pressed && <Check aria-hidden="true" className="size-[18px]" />}
      {children}
    </button>
  );
}

/** One event: when, what, where and from which module. Texts are text, never HTML. */
function EventEntry({ event: e, day, sourceName }: { event: CalendarEvent; day: Date; sourceName: string }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  let when = t('calendar.allDay');
  if (!e.allDay && e.start && e.end) {
    const sameDay = isoDay(e.start) === isoDay(day) && isoDay(new Date(e.end.getTime() - 1)) === isoDay(day);
    const fmt = new Intl.DateTimeFormat(lang, sameDay ? { timeStyle: 'short' } : { dateStyle: 'short', timeStyle: 'short' });
    when = fmt.formatRange(e.start, e.end);
  }
  const title = inLang(e.title, lang);
  return (
    <div className="flex flex-col gap-1 rounded-medium px-3 py-2">
      <span className="flex flex-wrap items-center gap-x-3 gap-y-1 text-label-large text-on-surface-variant">
        <span>{when}</span>
        <span className="wrap-anywhere">{sourceName}</span>
      </span>
      {e.url ? (
        e.url.startsWith('/') ? (
          <Link to={e.url} className={linkClass}>
            {title}
          </Link>
        ) : (
          <a href={e.url} rel="noopener noreferrer" className={linkClass}>
            {title}
          </a>
        )
      ) : (
        <span className="text-title-medium wrap-anywhere">{title}</span>
      )}
      {e.location && <span className="text-body-medium wrap-anywhere">{t('calendar.location', { location: e.location })}</span>}
      {e.text && <span className="text-body-medium text-on-surface-variant wrap-anywhere">{inLang(e.text, lang)}</span>}
    </div>
  );
}

type FeedLoad = { state: 'loading' } | { state: 'error' } | { state: 'ready'; feed: Feed };
type Ask = 'none' | 'renew' | 'stop';

/** "Kalender-Abo": the secret iCal link, shown once, with renewing and ending (both ask first). */
function FeedCard() {
  const { t, i18n } = useTranslation();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog: reauthDialog } = useReauth(totp);
  const headingId = useId();
  const linkId = useId();
  const linkRef = useRef<HTMLInputElement>(null);
  const createRef = useRef<HTMLButtonElement>(null);
  // Where the focus goes once the card shows the result of an action.
  const [focusNext, setFocusNext] = useState<'link' | 'create' | null>(null);
  const [load, setLoad] = useState<FeedLoad>({ state: 'loading' });
  const [busy, setBusy] = useState(false);
  const [ask, setAsk] = useState<Ask>('none');
  const [error, setError] = useState('');
  const [status, setStatus] = useState({ text: '', n: 0 });

  const reload = useCallback(async (signal?: AbortSignal) => {
    setLoad({ state: 'loading' });
    try {
      const feed = await getFeed(signal);
      if (!signal?.aborted) setLoad({ state: 'ready', feed });
    } catch {
      if (!signal?.aborted) setLoad({ state: 'error' });
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void reload(controller.signal);
    return () => controller.abort();
  }, [reload]);

  useEffect(() => {
    if (!focusNext) return;
    (focusNext === 'link' ? linkRef : createRef).current?.focus();
    setFocusNext(null);
  }, [focusNext, load]);

  const announce = (text: string) => setStatus((s) => ({ text, n: s.n + 1 }));

  async function run(action: () => Promise<Feed>, failed: string, done: { focus: 'link' | 'create'; say: string }) {
    if (busy) return;
    setAsk('none');
    setBusy(true);
    setError('');
    try {
      setLoad({ state: 'ready', feed: await action() });
      setFocusNext(done.focus);
      announce(t(done.say));
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) setError(t(failed));
    } finally {
      setBusy(false);
    }
  }
  // A new link needs a freshly confirmed sign-in (403 reauth_required).
  const create = () => run(() => withReauth(createFeed), 'calendar.feed.createError', { focus: 'link', say: 'calendar.feed.ready' });
  const stop = () =>
    run(
      async () => {
        await deleteFeed();
        return { active: false };
      },
      'calendar.feed.stopError',
      { focus: 'create', say: 'calendar.feed.stopped' },
    );

  async function copy(url: string) {
    let text: string;
    try {
      await navigator.clipboard.writeText(url);
      text = t('calendar.feed.copied');
    } catch {
      text = t('calendar.feed.copyFailed');
    }
    announce(text);
  }

  const feed = load.state === 'ready' ? load.feed : undefined;
  const since = feed?.createdAt ? new Intl.DateTimeFormat(i18n.language, { dateStyle: 'long' }).format(feed.createdAt) : '';

  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-3 rounded-large bg-surface-container p-4" data-feed>
      <h2 id={headingId} className="text-title-large">
        {t('calendar.feed.title')}
      </h2>
      <p className="text-body-medium">{t('calendar.feed.intro')}</p>
      {load.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('calendar.feed.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-body-medium text-error">
            {t('calendar.feed.loadError')}
          </p>
          <Button variant="outline" className={wrapButtonClass} onClick={() => void reload()}>
            {t('calendar.retry')}
          </Button>
        </div>
      )}
      {feed && !feed.active && (
        <Button ref={createRef} className={cn('self-start', wrapButtonClass)} aria-disabled={busy || undefined} onClick={() => void create()}>
          {t('calendar.feed.create')}
        </Button>
      )}
      {feed?.active && feed.url && (
        <div className="flex flex-col gap-2">
          <label htmlFor={linkId} className="text-label-large">
            {t('calendar.feed.link')}
          </label>
          <div className="flex flex-col items-start gap-2 medium:flex-row medium:items-center">
            <input
              ref={linkRef}
              id={linkId}
              readOnly
              value={feed.url}
              onFocus={(e) => e.currentTarget.select()}
              className="min-h-12 w-full min-w-0 rounded-small border border-outline bg-surface px-3 text-body-medium text-on-surface"
              translate="no"
            />
            <Button variant="outline" className={wrapButtonClass} onClick={() => void copy(feed.url ?? '')}>
              <Copy aria-hidden="true" />
              {t('calendar.feed.copy')}
            </Button>
          </div>
          <p className="text-body-medium text-on-surface-variant">{t('calendar.feed.once')}</p>
          <p className="text-body-medium text-on-surface-variant">{t('calendar.feed.where')}</p>
        </div>
      )}
      <p role="status" aria-live="polite" className={cn('text-body-medium text-on-surface-variant', !status.text && 'sr-only')}>
        <span key={status.n}>{status.text}</span>
      </p>
      {feed?.active && !feed.url && <p className="text-body-medium">{t('calendar.feed.active', { date: since })}</p>}
      {feed?.active && (
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => setAsk('renew')}>
            {t('calendar.feed.renew')}
          </Button>
          <Button variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => setAsk('stop')}>
            {t('calendar.feed.stop')}
          </Button>
        </div>
      )}
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
      <Confirm
        open={ask === 'renew'}
        title={t('calendar.feed.renewTitle')}
        text={t('calendar.feed.renewText')}
        confirm={t('calendar.feed.renew')}
        onClose={() => setAsk('none')}
        onConfirm={() => void create()}
      />
      <Confirm
        open={ask === 'stop'}
        title={t('calendar.feed.stopTitle')}
        text={t('calendar.feed.stopText')}
        confirm={t('calendar.feed.stop')}
        onClose={() => setAsk('none')}
        onConfirm={() => void stop()}
      />
      {reauthDialog}
    </section>
  );
}

function Confirm({
  open,
  title,
  text,
  confirm,
  onClose,
  onConfirm,
}: {
  open: boolean;
  title: string;
  text: string;
  confirm: string;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  const cancel = useRef<HTMLButtonElement>(null);
  // Runs after Dialog has focused its heading (child effects run first).
  useEffect(() => {
    if (open) cancel.current?.focus();
  }, [open]);
  return (
    <Dialog open={open} title={title} onClose={onClose}>
      <p className="text-body-medium">{text}</p>
      <div className="flex flex-wrap justify-end gap-2">
        <Button ref={cancel} variant="ghost" className={wrapButtonClass} onClick={onClose}>
          {t('auth.cancel')}
        </Button>
        <Button variant="destructive" className={wrapButtonClass} onClick={onConfirm}>
          {confirm}
        </Button>
      </div>
    </Dialog>
  );
}
