import { useCallback, useEffect, useId, useMemo, useRef, useState, type ReactNode, type Ref } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Check, ChevronLeft, ChevronRight, Copy, Pencil, Plus, Trash2 } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ClubEventDialog } from '@/components/club-event-dialog';
import { ConfirmDialog } from '@/components/department-dialogs';
import { Dialog } from '@/components/dialog';
import { HelpLink } from '@/components/help-link';
import { Hint } from '@/components/hint';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import {
  addDays,
  createClubEvent,
  createFeed,
  DATE_PARAM,
  deleteClubEvent,
  deleteFeed,
  getClubEvent,
  getFeed,
  isoDay,
  listEvents,
  monthDays,
  MONTH_VIEW,
  onDay,
  parseDay,
  replaceClubEvent,
  RIGHT_CALENDAR_MANAGE,
  SOURCE_PARAM,
  VIEW_PARAM,
  weekStart,
  type CalendarEvent,
  type CalendarPage as Page,
  type CalendarSource,
  type ClubEvent,
  type ClubEventInput,
  type Feed,
} from '@/lib/calendar';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import { RIGHT_ACCOUNTS_READ, RIGHT_ROLES_READ } from '@/lib/roles';
import { useAuth } from '@/lib/auth-context';
import { inLang } from '@/lib/notifications';
import { Description } from '@/components/description';

// While a week or month loads (or failed), the chips of the last one stay, so the page does not jump.
type Load = { state: 'loading'; sources?: CalendarSource[] } | { state: 'error'; sources?: CalendarSource[] } | { state: 'ready'; page: Page };

const lastSources = (l: Load) => (l.state === 'ready' ? l.page.sources : l.sources);

const chipClass =
  'inline-flex min-h-12 items-center rounded-small border px-4 text-label-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';
// At least 48 px high, like the links of the desk tiles.
const linkClass =
  'inline-flex min-h-12 items-center self-start rounded-small text-title-medium text-primary underline-offset-4 wrap-anywhere hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/** What the dialogs of club events show. */
type Editing = { kind: 'none' } | { kind: 'new' } | { kind: 'edit'; event: ClubEvent } | { kind: 'delete'; event: CalendarEvent };

/**
 * The events of the account, a week as an agenda by days or a month as a
 * grid with the events of the chosen day, and the subscription link
 * (docs/kalender.md). With core.calendar.manage it creates, changes and
 * deletes the club's own events.
 */
export function CalendarPage() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const grants = useGrants();
  const canManage = grantsHave(grants, RIGHT_CALENDAR_MANAGE);
  const [params, setParams] = useSearchParams();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [editing, setEditing] = useState<Editing>({ kind: 'none' });
  const [notice, setNotice] = useState({ text: '', n: 0 });
  const [actionError, setActionError] = useState('');
  const createRef = useRef<HTMLButtonElement>(null);
  const [focusCreate, setFocusCreate] = useState(false);
  const todayKey = isoDay(new Date());
  const month = params.get(VIEW_PARAM) === MONTH_VIEW;
  const chosen = parseDay(params.get(DATE_PARAM));
  // Midnight: onDay takes the start of a day.
  const anchor = chosen ?? addDays(new Date(), 0);
  const days = month ? monthDays(anchor) : Array.from({ length: 7 }, (_, i) => addDays(weekStart(anchor), i));
  const first = days[0]!;
  const firstKey = isoDay(first);
  const span = days.length;
  const wanted = params.get(SOURCE_PARAM);

  // quiet keeps what is shown while it loads: after a change in a dialog.
  const reload = useCallback(async (from: Date, length: number, signal?: AbortSignal, quiet = false) => {
    if (!quiet) setLoad((l) => ({ state: 'loading', sources: lastSources(l) }));
    try {
      const page = await listEvents(from, addDays(from, length), signal);
      if (!signal?.aborted) setLoad({ state: 'ready', page });
    } catch {
      if (!signal?.aborted && !quiet) setLoad((l) => ({ state: 'error', sources: lastSources(l) }));
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void reload(parseDay(firstKey) ?? new Date(), span, controller.signal);
    return () => controller.abort();
  }, [reload, firstKey, span]);

  useEffect(() => {
    if (!focusCreate) return;
    createRef.current?.focus();
    setFocusCreate(false);
  }, [focusCreate, load]);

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
  const toDay = (d: Date | null) =>
    update((p) => {
      if (d) p.set(DATE_PARAM, isoDay(d));
      else p.delete(DATE_PARAM);
    });
  const toSource = (id: string | null) =>
    update((p) => {
      if (id) p.set(SOURCE_PARAM, id);
      else p.delete(SOURCE_PARAM);
    });
  const toView = (m: boolean) =>
    update((p) => {
      if (m) p.set(VIEW_PARAM, MONTH_VIEW);
      else p.delete(VIEW_PARAM);
    });

  const announce = (text: string) => setNotice((s) => ({ text, n: s.n + 1 }));
  const refresh = () => reload(first, span, undefined, true);

  async function edit(e: CalendarEvent) {
    setActionError('');
    try {
      setEditing({ kind: 'edit', event: await getClubEvent(e.id) });
    } catch {
      setActionError(t('calendar.event.loadError'));
    }
  }
  async function save(input: ClubEventInput) {
    if (editing.kind === 'edit') await replaceClubEvent(editing.event.id, input);
    else await createClubEvent(input);
    const was = editing.kind;
    setEditing({ kind: 'none' });
    announce(t(was === 'edit' ? 'calendar.event.saved' : 'calendar.event.created'));
    await refresh();
  }
  async function remove(): Promise<string> {
    if (editing.kind !== 'delete') return '';
    try {
      await deleteClubEvent(editing.event.id);
    } catch (err) {
      if (!(err instanceof ApiError && err.status === 404)) return t('calendar.event.deleteError');
    }
    setEditing({ kind: 'none' });
    announce(t('calendar.event.deleted'));
    await refresh();
    setFocusCreate(true);
    return '';
  }

  const shown = page ? page.events.filter((e) => !source || e.source === source) : [];
  // The day of the month whose events show below the grid.
  const selected = anchor;
  const listDays = month ? [selected] : days;
  const agenda = listDays.map((day) => ({ day, events: shown.filter((e) => onDay(e, day)) })).filter((d) => d.events.length > 0);
  const monthEmpty = month && page !== undefined && !days.some((d) => d.getMonth() === anchor.getMonth() && shown.some((e) => onDay(e, d)));
  const range = new Intl.DateTimeFormat(lang, { day: 'numeric', month: 'short', year: 'numeric' });
  const monthName = new Intl.DateTimeFormat(lang, { month: 'long', year: 'numeric' });
  const dayName = new Intl.DateTimeFormat(lang, { weekday: 'long', day: 'numeric', month: 'long' });
  const move = (n: number) => (month ? new Date(anchor.getFullYear(), anchor.getMonth() + n, 1) : addDays(weekStart(anchor), 7 * n));
  const createButton = (ref?: Ref<HTMLButtonElement>) => (
    <Button
      ref={ref}
      className={cn('self-start', wrapButtonClass)}
      onClick={() => {
        setActionError('');
        setEditing({ kind: 'new' });
      }}
    >
      <Plus aria-hidden="true" />
      {t('calendar.event.new')}
    </Button>
  );

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('calendar.title')}</PageHeading>
        <Description className="text-body-large text-on-surface-variant">{t('calendar.intro')}</Description>
        <HelpLink href={helpHref('kalender')}>{t('calendar.help')}</HelpLink>
      </header>

      <div role="group" aria-label={t('calendar.view')} className="flex flex-wrap gap-2">
        <Chip pressed={!month} onClick={() => toView(false)}>
          {t('calendar.viewWeek')}
        </Chip>
        <Chip pressed={month} onClick={() => toView(true)}>
          {t('calendar.viewMonth')}
        </Chip>
      </div>

      <nav aria-label={t(month ? 'calendar.monthNav' : 'calendar.weekNav')} className="flex flex-col gap-2">
        <p className="text-title-medium" aria-live="polite">
          {month ? monthName.format(anchor) : t('calendar.week', { from: range.format(days[0]!), to: range.format(days[6]!) })}
        </p>
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" className={wrapButtonClass} onClick={() => toDay(move(-1))}>
            <ChevronLeft aria-hidden="true" />
            {t(month ? 'calendar.previousMonth' : 'calendar.previous')}
          </Button>
          <Button variant="outline" className={wrapButtonClass} onClick={() => toDay(null)}>
            {t('calendar.today')}
          </Button>
          <Button variant="outline" className={wrapButtonClass} onClick={() => toDay(move(1))}>
            {t(month ? 'calendar.nextMonth' : 'calendar.next')}
            <ChevronRight aria-hidden="true" />
          </Button>
        </div>
      </nav>

      {canManage && createButton(createRef)}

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

      <p role="status" aria-live="polite" className={cn('text-body-medium text-on-surface-variant', !notice.text && 'sr-only')}>
        <span key={notice.n}>{notice.text}</span>
      </p>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {actionError}
      </div>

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
          <Button variant="outline" className={wrapButtonClass} onClick={() => void reload(first, span)}>
            {t('calendar.retry')}
          </Button>
        </div>
      )}

      {page && month && (
        <MonthGrid days={days} month={anchor.getMonth()} events={shown} selected={selected} todayKey={todayKey} onSelect={(d) => toDay(d)} />
      )}
      {monthEmpty && !source && (
        <div className="flex flex-col items-start gap-2">
          <p className="text-body-large text-on-surface-variant">{t('calendar.emptyMonth')}</p>
          {canManage && createButton()}
        </div>
      )}
      {page && !month && agenda.length === 0 && !source && <p className="text-body-large text-on-surface-variant">{t('calendar.empty')}</p>}
      {page && (month ? monthEmpty : agenda.length === 0) && source && (
        <div className="flex flex-col items-start gap-2">
          <p className="text-body-large text-on-surface-variant">
            {t(month ? 'calendar.emptySourceMonth' : 'calendar.emptySource', { source: names.get(source) ?? source })}
          </p>
          <Button variant="outline" className={wrapButtonClass} onClick={() => toSource(null)}>
            {t('calendar.showAll')}
          </Button>
        </div>
      )}
      {page && month && !monthEmpty && agenda.length === 0 && (
        <p className="text-body-large text-on-surface-variant">{t('calendar.emptyDay', { day: dayName.format(selected) })}</p>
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
                    <EventEntry
                      event={e}
                      day={day}
                      sourceName={names.get(e.source) ?? e.source}
                      onEdit={canManage && e.editable ? () => void edit(e) : undefined}
                      onDelete={
                        canManage && e.editable
                          ? () => {
                              setActionError('');
                              setEditing({ kind: 'delete', event: e });
                            }
                          : undefined
                      }
                    />
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      )}
      {page?.more && <p className="text-body-medium text-on-surface-variant">{t(month ? 'calendar.moreMonth' : 'calendar.more')}</p>}

      {canManage && (
        <>
          <ClubEventDialog
            open={editing.kind === 'new' || editing.kind === 'edit'}
            event={editing.kind === 'edit' ? editing.event : undefined}
            day={chosen ?? new Date()}
            canRoles={grantsHave(grants, RIGHT_ROLES_READ)}
            canAccounts={grantsHave(grants, RIGHT_ACCOUNTS_READ)}
            onClose={() => setEditing({ kind: 'none' })}
            onSave={save}
          />
          <ConfirmDialog
            open={editing.kind === 'delete'}
            title={t('calendar.event.deleteTitle')}
            text={t('calendar.event.deleteText', { title: editing.kind === 'delete' ? inLang(editing.event.title, lang) : '' })}
            confirmLabel={t('calendar.event.delete')}
            onClose={() => setEditing({ kind: 'none' })}
            onConfirm={remove}
          />
        </>
      )}

      <FeedCard />
    </div>
  );
}

/**
 * The month as a grid of whole weeks from Monday. Each day is a button that
 * shows its events below the grid; narrow screens show a dot per event,
 * wider ones the titles.
 */
function MonthGrid({
  days,
  month,
  events,
  selected,
  todayKey,
  onSelect,
}: {
  days: Date[];
  month: number;
  events: CalendarEvent[];
  selected: Date;
  todayKey: string;
  onSelect: (d: Date) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const weekday = new Intl.DateTimeFormat(lang, { weekday: 'short' });
  const full = new Intl.DateTimeFormat(lang, { weekday: 'long', day: 'numeric', month: 'long' });
  const selectedKey = isoDay(selected);
  return (
    // On 360 px the grid reaches into the side gutter, so each day stays a 48 px target.
    <div className="-mx-3 flex flex-col gap-1 medium:mx-0" data-month>
      <div aria-hidden="true" className="grid grid-cols-7 text-center text-label-medium text-on-surface-variant">
        {days.slice(0, 7).map((d) => (
          <span key={d.getDay()}>{weekday.format(d)}</span>
        ))}
      </div>
      <ol className="grid grid-cols-7 gap-px overflow-hidden rounded-large bg-outline-variant">
        {days.map((d) => {
          const key = isoDay(d);
          const on = events.filter((e) => onDay(e, d));
          const other = d.getMonth() !== month;
          const label = [full.format(d), key === todayKey ? t('calendar.todayMark') : '', t('calendar.dayEvents', { count: on.length })]
            .filter(Boolean)
            .join(', ');
          return (
            <li key={key} className="flex">
              <button
                type="button"
                aria-pressed={key === selectedKey}
                data-date={key}
                onClick={() => onSelect(d)}
                className={cn(
                  'flex min-h-12 w-full min-w-0 flex-col items-center gap-1 p-1 text-body-medium medium:min-h-24 medium:items-stretch',
                  'focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring',
                  key === selectedKey ? 'bg-secondary-container text-on-secondary-container' : 'bg-surface hover:bg-surface-container-high',
                  other && key !== selectedKey && 'text-on-surface-variant',
                )}
              >
                <span className="sr-only">{label}</span>
                <span
                  aria-hidden="true"
                  className={cn(
                    'inline-flex size-7 items-center justify-center self-center rounded-full medium:self-start',
                    key === todayKey && 'bg-primary text-on-primary',
                  )}
                >
                  {d.getDate()}
                </span>
                {on.length > 0 && (
                  <>
                    <span aria-hidden="true" className="flex flex-wrap justify-center gap-0.5 medium:hidden">
                      {on.slice(0, 3).map((e) => (
                        <span key={e.id} className="size-1.5 rounded-full bg-primary" />
                      ))}
                    </span>
                    <span className="hidden flex-col gap-0.5 medium:flex">
                      {on.slice(0, 3).map((e) => (
                        <span key={e.id} className="truncate rounded-extra-small bg-primary-container px-1 text-left text-label-small text-on-primary-container">
                          {inLang(e.title, lang)}
                        </span>
                      ))}
                      {on.length > 3 && <span className="text-left text-label-small">{t('calendar.moreInDay', { count: on.length - 3 })}</span>}
                    </span>
                  </>
                )}
              </button>
            </li>
          );
        })}
      </ol>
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

/** One event: when, what, where and from which module, with "Ändern" and "Löschen" for a club event the account may change. Texts are text, never HTML. */
function EventEntry({
  event: e,
  day,
  sourceName,
  onEdit,
  onDelete,
}: {
  event: CalendarEvent;
  day: Date;
  sourceName: string;
  onEdit?: () => void;
  onDelete?: () => void;
}) {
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
      {(onEdit || onDelete) && (
        <span className="flex flex-wrap gap-2">
          {onEdit && (
            <Button variant="outline" className={wrapButtonClass} onClick={onEdit} aria-label={t('calendar.event.editLabel', { title })}>
              <Pencil aria-hidden="true" />
              {t('calendar.event.edit')}
            </Button>
          )}
          {onDelete && (
            <Hint name="calendar.deleteEvent">
              <Button variant="ghost" className={wrapButtonClass} onClick={onDelete} aria-label={t('calendar.event.deleteLabel', { title })}>
                <Trash2 aria-hidden="true" />
                {t('calendar.event.delete')}
              </Button>
            </Hint>
          )}
        </span>
      )}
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
          <Hint name="calendar.renewFeed">
            <Button variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => setAsk('renew')}>
              {t('calendar.feed.renew')}
            </Button>
          </Hint>
          <Hint name="calendar.stopFeed">
            <Button variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => setAsk('stop')}>
              {t('calendar.feed.stop')}
            </Button>
          </Hint>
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
