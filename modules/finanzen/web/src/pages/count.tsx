import { useQueryClient } from '@tanstack/react-query';
import { Printer } from 'lucide-react';
import { type FormEvent, type KeyboardEvent, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { openPrintout, PopupBlockedError } from '@vereinos/ui/lib/printout';
import { cn } from '@vereinos/ui/lib/utils';
import { keys, useAccounts, useCategories, useCountPreview, useCounts, useMe } from '@/api/hooks';
import { AreaChip } from '@/components/area-chip';
import { CloseBoxSection } from '@/components/close-box';
import { FourEyesHint } from '@/components/four-eyes-hint';
import { StatusBanners } from '@/components/banners';
import { Field } from '@/components/field';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { LOCK_NOTE_ID, useRestoreLocked } from '@/components/restore-banner';
import { NoOwnCashBox } from '@/components/sub-cash';
import { ChangeError, Empty, ErrorView, Loading, NoAccessPage } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { useApprovalNotice } from '@/lib/approval-notice';
import {
  countArea,
  countBody,
  type CountErrors,
  type CountForm,
  countRule,
  countTotal,
  dayError,
  DENOMINATIONS,
  emptyCount,
  forgetCount,
  hasCountErrors,
  invalidPieces,
  keepCount,
  keepDay,
  keptCount,
  keptDay,
  lineCategory,
  MAX_PIECES,
  MAX_REASON,
  offeredCategories,
  ruleDirection,
  rowTotal,
  validateCount,
} from '@/lib/count';
import { formatDay, formatTime } from '@/lib/format';
import { formatCents, formatSigned } from '@/lib/money';
import { categoryName } from '@/lib/names';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/rights';
import { type Account, type Count, type CountPreview, isRequested } from '@/types';

const OFFLINE_NOTE_ID = 'count-offline';
const NEGATIVE_NOTE_ID = 'count-negative';
const WHY_NOTE_ID = 'count-why';
const FINAL_NOTE_ID = 'count-final';

/** A denomination as on the coin or note: "500 €", "0,50 €". */
function denominationText(cents: number, lang: string): string {
  return new Intl.NumberFormat(lang, { style: 'currency', currency: 'EUR', minimumFractionDigits: cents % 100 === 0 ? 0 : 2 }).format(cents / 100);
}

/** A difference with its sign and its word, not by colour alone: "+3,00 € Überschuss". */
function useDiffText() {
  const { t, i18n } = useTranslation();
  return (diff: number) => {
    const amount = diff > 0 ? `+${formatCents(diff, i18n.language)}` : formatSigned(diff, i18n.language);
    return t(diff > 0 ? 'count.surplus' : diff < 0 ? 'count.shortfall' : 'count.even', { amount });
  };
}

/** The value once it has stood still for ms: a screen reader hears the sums after a pause, not at each digit. */
function useSettled<T>(value: T, ms: number): T {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const id = window.setTimeout(() => setSettled(value), ms);
    return () => window.clearTimeout(id);
  }, [value, ms]);
  return settled;
}

const diffColour = (diff: number) => (diff > 0 ? 'text-primary' : diff < 0 ? 'text-error' : '');

/**
 * Counting a cash box (/count?account=<id>), phone first: the pieces of
 * the 15 denominations against the balance of the cash book at the end
 * of the day, with a bar of the sums that stays at the bottom. An open
 * till books the surplus as the takings of the day, a ledger a cash
 * difference with a reason; the server decides and keeps the count.
 * The pieces stay in memory while the app is loaded (keptCount), so one
 * can book a missing expense and come back; a reload starts afresh.
 * Only the cash boxes the session may book on are offered. With four
 * eyes on (F4d-vii) a ledger box with a difference is requested instead:
 * the note stands above "Zählung beantragen", and an answer 202 shows
 * the waiting message, also when four eyes went on after the page loaded.
 */
export function CountPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  if (!may.book) return may.scoped ? <NoOwnCashBox text={t('subCash.noOwnCount')} /> : <NoAccessPage text={t('noAccess.count')} />;
  return <Counting />;
}

function Counting() {
  const { t } = useTranslation();
  const today = useMe().data?.today ?? '';
  const own = usePermissions().bookAccounts;
  const [params, setParams] = useSearchParams();
  const accounts = useAccounts(null);
  const tills = useMemo(
    () =>
      (accounts.data?.accounts ?? []).filter(
        (a) => a.active && a.kind === 'CASH' && a.cash_mode !== null && (own === 'all' || own.includes(a.id)),
      ),
    [accounts.data, own],
  );
  const account = tills.find((a) => a.id === params.get('account')) ?? tills[0] ?? null;
  const [day, setDayState] = useState<string | null>(keptDay);
  const setDay = (d: string) => {
    keepDay(d);
    setDayState(d);
  };
  const [saved, setSaved] = useState<Count | null>(null);
  // The waiting message of a count with a difference (202): code and whether the role learnt of it.
  const [requested, setRequested] = useState<{ code: string; notified: boolean; until: string } | null>(null);
  const counted = day ?? today;

  const header = <PageHeader title={t('count.title')} help="/hilfe/finanzen-zaehlen#zaehlen" />;
  if (accounts.isError) {
    return (
      <>
        {header}
        <ErrorView error={accounts.error} retry={() => void accounts.refetch()} />
      </>
    );
  }
  if (accounts.isPending || !today) {
    return (
      <>
        {header}
        <Loading />
      </>
    );
  }
  // The account of the count, also once it is closed and no longer among the tills.
  const savedAccount = saved && accounts.data.accounts.find((a) => a.id === saved.account_id);
  if (saved && savedAccount) {
    return (
      <Counted
        count={saved}
        account={savedAccount}
        onRecount={() => {
          setDay(today);
          setSaved(null);
          setParams({ account: savedAccount.id }, { replace: true });
        }}
      />
    );
  }
  if (requested) return <Requested {...requested} />;
  if (!account) {
    return (
      <>
        {header}
        <Empty title={t('count.noTillTitle')} text={t('count.noTillText')}>
          <HelpLink href="/hilfe/finanzen-einrichten#konten" label={t('count.noTillHelp')} className="-ms-3" />
        </Empty>
      </>
    );
  }
  return (
    <>
      {header}
      <StatusBanners />
      <div role="group" aria-labelledby="count-account" className="flex flex-col gap-2">
        <span id="count-account" className="text-label-large">
          {t('count.account')}
        </span>
        <div className="flex flex-wrap gap-2">
          {tills.map((a) => (
            <button
              key={a.id}
              type="button"
              aria-pressed={a.id === account.id}
              onClick={() => setParams({ account: a.id }, { replace: true })}
              className={cn(
                'text-label-large border-outline inline-flex min-h-12 items-center rounded-small border px-4 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring',
                a.id === account.id ? 'bg-secondary-container text-on-secondary-container border-transparent' : 'text-on-surface-variant',
              )}
            >
              {t('ledger.accountChip', { code: a.code, name: a.name })}
            </button>
          ))}
        </div>
      </div>
      {/* A new account starts a new count: the pieces of another box do not carry over. */}
      <CountSheet
        key={account.id}
        account={account}
        day={counted}
        today={today}
        onDay={setDay}
        onSaved={setSaved}
        onRequested={(notified, until) => setRequested({ code: account.code, notified, until })}
      />
    </>
  );
}

function CountSheet({
  account,
  day,
  today,
  onDay,
  onSaved,
  onRequested,
}: {
  account: Account;
  day: string;
  today: string;
  onDay: (day: string) => void;
  onSaved: (c: Count) => void;
  onRequested: (notified: boolean, until: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const qc = useQueryClient();
  const online = useOnline();
  const locked = useRestoreLocked();
  const diffText = useDiffText();
  const fourEyes = useMe().data?.four_eyes === true;
  const notice = useApprovalNotice();
  const future = day > today || !/^\d{4}-\d{2}-\d{2}$/.test(day);
  const preview = useCountPreview(account.id, future ? null : day);
  const p = preview.data;
  const categories = useCategories();
  const [form, setForm] = useState<CountForm>(() => keptCount(account.id) ?? emptyCount());
  const [errors, setErrors] = useState<CountErrors>({});
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const sending = useRef(false);
  const formRef = useRef<HTMLFormElement>(null);
  const inputs = useRef<(HTMLInputElement | null)[]>([]);
  useEffect(() => keepCount(account.id, form), [account.id, form]);

  const dayErr = dayError(day, today, p?.last_counted_on ?? null);
  const total = countTotal(form.pieces);
  const badPieces = invalidPieces(form.pieces);
  const diff = p ? total - p.book_cents : 0;
  const rule = p ? countRule(p.mode, diff) : ({ kind: 'none' } as const);
  const offered = offeredCategories(categories.data ?? [], ruleDirection(rule));
  const category = p ? lineCategory(form, offered, p.mode) : undefined;
  const ready = !!p && !dayErr && !preview.isFetching;
  // Until a field is filled nothing was counted yet: no line, no shortfall.
  const touched = Object.values(form.pieces).some((v) => v.trim() !== '');
  // Pieces that do not parse count as 0; the field says so first, not a shortfall.
  const blocked = rule.kind === 'negative' && badPieces.length === 0;
  // Four eyes holds a difference of a ledger box until a second person confirms it.
  const gated = fourEyes && !!p && touched && !dayErr && rule.kind === 'difference';
  const announce = useSettled(p && touched ? t('count.announce', { counted: formatCents(total, lang), diff: diffText(diff) }) : '', 1000);

  const change = (next: Partial<CountForm>, clear: (keyof CountErrors)[] = []) => {
    setForm((f) => ({ ...f, ...next }));
    if (clear.length) setErrors((e) => ({ ...e, ...Object.fromEntries(clear.map((k) => [k, undefined])) }));
  };

  const nextField = (e: KeyboardEvent<HTMLInputElement>, i: number) => {
    if (e.key !== 'Enter') return;
    e.preventDefault();
    const next = inputs.current[i + 1];
    if (!next) return;
    next.focus({ preventScroll: true });
    next.scrollIntoView?.({ block: 'nearest' });
  };

  const save = (e: FormEvent) => {
    e.preventDefault();
    if (sending.current || locked || !online || !ready || !touched || !p) return;
    const found = validateCount(form, p, offered, account);
    setErrors(found);
    if (hasCountErrors(found)) {
      window.setTimeout(() => (formRef.current?.querySelector('[aria-invalid="true"]') as HTMLElement | null)?.focus(), 0);
      return;
    }
    sending.current = true;
    setBusy(true);
    setError(null);
    void (async () => {
      try {
        const c = await api.saveCount(account.id, countBody(form, p, offered, account));
        forgetCount(account.id);
        if (isRequested(c)) {
          onRequested(c.notified, c.approval.expires_at);
          void qc.invalidateQueries({ queryKey: keys.approvals });
          return;
        }
        onSaved(c);
        for (const k of [keys.accounts, keys.entries, keys.overview, keys.counts]) void qc.invalidateQueries({ queryKey: k });
      } catch (err) {
        setError(err);
        // The balance moved since the preview: load it again, the pieces stay.
        if (err instanceof ApiError && err.code === 'count_changed') await qc.invalidateQueries({ queryKey: keys.countPreview(account.id, day) });
      } finally {
        sending.current = false;
        setBusy(false);
      }
    })();
  };

  const why = [!touched ? WHY_NOTE_ID : '', locked ? LOCK_NOTE_ID : '', !online ? OFFLINE_NOTE_ID : '', touched && blocked ? NEGATIVE_NOTE_ID : ''].filter(Boolean).join(' ') || undefined;
  const year = future ? Number(today.slice(0, 4)) : Number(day.slice(0, 4));

  return (
    <>
      <div className="flex flex-col gap-3">
        <div className="flex flex-col gap-1">
          <p className="text-body-large">{t('count.mode', { mode: t(`accounts.cashMode.${account.cash_mode ?? 'LEDGER'}`) })}</p>
          <p className="text-body-medium text-on-surface-variant">{t(`count.modeHint.${account.cash_mode ?? 'LEDGER'}`)}</p>
        </div>
        {p && (
          <p className="text-body-medium text-on-surface-variant">
            {p.last_counted_on ? t('count.lastCounted', { day: formatDay(p.last_counted_on, lang) }) : t('count.neverCounted')}
          </p>
        )}
        <Field label={t('count.day')} hint={t('count.dayHint')} error={dayErr ? t(dayErr) : undefined} className="max-w-60">
          <Input
            type="date"
            min={p?.last_counted_on ?? undefined}
            max={today}
            value={day}
            onChange={(e) => {
              onDay(e.target.value);
              setError(null);
            }}
          />
        </Field>
      </div>
      <form ref={formRef} noValidate onSubmit={save} className="grid grid-cols-1 items-start gap-4 medium:grid-cols-2">
        <section aria-labelledby="count-pieces" className="flex min-w-0 flex-col gap-2">
          <h2 id="count-pieces" className="text-title-large">
            {t('count.pieces')}
          </h2>
          <p className="text-body-medium text-on-surface-variant">{t('count.start')}</p>
          <p id="count-pieces-error" aria-live="polite" className="text-body-small text-error empty:hidden">
            {badPieces.length > 0 ? t('count.piecesInvalid', { max: MAX_PIECES.toLocaleString(lang) }) : ''}
          </p>
          <ol className="flex flex-col gap-2">
            {DENOMINATIONS.map((d, i) => {
              const value = form.pieces[String(d)] ?? '';
              const bad = badPieces.includes(d);
              const id = `count-${d}`;
              return (
                <li key={d} className="grid grid-cols-[4.5rem_minmax(0,6.5rem)_minmax(0,1fr)] items-center gap-3">
                  <label htmlFor={id} className="text-title-medium text-end tabular-nums">
                    {denominationText(d, lang)}
                    <span className="sr-only">{t('count.piecesSuffix')}</span>
                  </label>
                  <Input
                    id={id}
                    ref={(el) => {
                      inputs.current[i] = el;
                    }}
                    inputMode="numeric"
                    pattern="[0-9]*"
                    enterKeyHint={i < DENOMINATIONS.length - 1 ? 'next' : 'done'}
                    autoComplete="off"
                    maxLength={7}
                    placeholder="0"
                    value={value}
                    aria-invalid={bad || undefined}
                    aria-describedby={bad ? 'count-pieces-error' : undefined}
                    className="scroll-mb-[calc(var(--vos-nav-inset-bottom,0px)+10rem)] text-end tabular-nums medium:scroll-mb-4"
                    onKeyDown={(e) => nextField(e, i)}
                    onChange={(e) => change({ pieces: { ...form.pieces, [String(d)]: e.target.value } }, ['pieces', 'blocked'])}
                  />
                  <span className="text-body-large text-end break-all tabular-nums">{formatCents(rowTotal(form.pieces, d), lang)}</span>
                </li>
              );
            })}
          </ol>
        </section>
        {/* Below 600 px the parts of the result are items of the form, so the bar sticks over the pieces; from 600 px a column beside them. */}
        <div className="contents medium:sticky medium:top-4 medium:flex medium:min-w-0 medium:flex-col medium:gap-4">
          <section
            aria-labelledby="count-result"
            className="bg-surface-container text-on-surface border-outline-variant sticky bottom-[calc(var(--vos-nav-inset-bottom,0px)+0.5rem)] z-10 rounded-large border p-3 shadow-md medium:static medium:shadow-none"
          >
            <h2 id="count-result" className="sr-only">
              {t('count.result')}
            </h2>
            <dl className="text-body-medium grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1">
              <dt>{t('count.counted')}</dt>
              <dd className="text-title-medium text-end break-all tabular-nums">{formatCents(total, lang)}</dd>
              <dt>{t('count.book')}</dt>
              <dd className="text-title-medium text-end break-all tabular-nums">{p ? formatCents(p.book_cents, lang) : '–'}</dd>
              <dt>{t('count.diff')}</dt>
              <dd className={cn('text-title-medium text-end break-words tabular-nums', p && diffColour(diff))}>
                {p ? diffText(diff) : '–'}
              </dd>
            </dl>
          </section>
          <p aria-live="polite" aria-atomic="true" className="sr-only">
            {announce}
          </p>
          {future ? null : preview.isPending ? (
            <Loading />
          ) : preview.isError ? (
            <ErrorView error={preview.error} retry={() => void preview.refetch()} />
          ) : (
            p && <Derivation p={p} />
          )}
          {p && touched && !dayErr && rule.kind === 'takings' && (
            <section aria-labelledby="count-line" className="flex flex-col gap-3">
              <h2 id="count-line" className="text-title-medium">
                {t('count.takingsTitle', { amount: formatCents(diff, lang) })}
              </h2>
              <p className="text-body-medium text-on-surface-variant">{t('count.takingsHint', { day: formatDay(p.day, lang) })}</p>
              <LineFields form={form} change={change} errors={errors} offered={offered} category={category} account={account} />
              <HelpLink href="/hilfe/finanzen-zaehlen#tageslosung" label={t('count.takingsHelp')} className="-ms-3 self-start" />
            </section>
          )}
          {p && touched && !dayErr && rule.kind === 'difference' && (
            <section aria-labelledby="count-line" className="flex flex-col gap-3">
              <h2 id="count-line" className="text-title-medium">
                {t('count.differenceTitle', { diff: diffText(diff) })}
              </h2>
              <p className="text-body-medium text-on-surface-variant">
                {t(`${gated ? 'countApproval' : 'count'}.${diff > 0 ? 'differenceHintIn' : 'differenceHintOut'}`)}
              </p>
              <Field label={t('count.reason')} hint={t('count.reasonHint')} error={errors.reason ? t(errors.reason, { max: MAX_REASON }) : undefined}>
                <Input enterKeyHint="done" autoComplete="off" value={form.reason} onChange={(e) => change({ reason: e.target.value }, ['reason'])} />
              </Field>
              <LineFields form={form} change={change} errors={errors} offered={offered} category={category} account={account} />
              <HelpLink href="/hilfe/finanzen-zaehlen#differenz" label={t('count.differenceHelp')} className="-ms-3 self-start" />
            </section>
          )}
          {p && touched && !dayErr && blocked && (
            <Alert id={NEGATIVE_NOTE_ID} role="alert" variant="destructive">
              <AlertDescription className="flex flex-col items-start gap-2">
                <span>{t('count.negative', { amount: formatCents(-diff, lang) })}</span>
                <span>{t('count.negativeBack')}</span>
                <Button asChild variant="outline">
                  <Link to={`/book?account=${encodeURIComponent(account.id)}`}>{t('count.toBook')}</Link>
                </Button>
              </AlertDescription>
            </Alert>
          )}
          {locked && (
            <Alert role="status" variant="destructive">
              <AlertDescription>{t('count.locked')}</AlertDescription>
            </Alert>
          )}
          {!online && (
            <p id={OFFLINE_NOTE_ID} className="text-body-medium text-on-surface-variant">
              {t('count.offline')}
            </p>
          )}
          <ChangeError error={error} context="count" />
          {p && !dayErr && (
            <p id={FINAL_NOTE_ID} className="text-body-medium text-on-surface-variant">
              {t(p.mode === 'OPEN_TILL' ? 'count.finalTill' : gated ? 'countApproval.final' : 'count.final', { day: formatDay(p.day, lang) })}
            </p>
          )}
          {!touched && (
            <p id={WHY_NOTE_ID} className="text-body-medium text-on-surface-variant">
              {t('count.why')}
            </p>
          )}
          {gated && <FourEyesHint text={t('countApproval.hint', { notice })} />}
          <Button type="submit" className="self-start" disabled={busy || !online || locked || !ready || !touched || blocked} aria-describedby={why}>
            {t(gated ? 'countApproval.request' : 'count.save')}
          </Button>
        </div>
      </form>
      <CountList account={account} year={year} />
    </>
  );
}

/** Category and area of the one line a count books. */
function LineFields({
  form,
  change,
  errors,
  offered,
  category,
  account,
}: {
  form: CountForm;
  change: (next: Partial<CountForm>, clear?: (keyof CountErrors)[]) => void;
  errors: CountErrors;
  offered: ReturnType<typeof offeredCategories>;
  category: ReturnType<typeof lineCategory>;
  account: Account;
}) {
  const { t, i18n } = useTranslation();
  return (
    <>
      <Field label={t('form.category')} error={errors.category ? t(errors.category) : undefined}>
        <Select value={category?.id ?? ''} onChange={(e) => change({ categoryId: e.target.value }, ['category', 'area'])}>
          <option value="">{t('form.categoryChoose')}</option>
          {offered.map((c) => (
            <option key={c.id} value={c.id}>
              {categoryName(c, i18n.language)}
            </option>
          ))}
        </Select>
      </Field>
      <AreaChip value={countArea(form, category, account)} error={errors.area ? t(errors.area) : undefined} onChange={(area) => change({ area }, ['area'])} />
    </>
  );
}

/** How the cash book comes to its balance, to fold out. */
function Derivation({ p }: { p: CountPreview }) {
  const { t, i18n } = useTranslation();
  const money = (cents: number) => formatCents(cents, i18n.language);
  const rows: [string, string][] = [
    [t('count.derivation.opening', { year: p.day.slice(0, 4) }), money(p.opening_cents)],
    [t('count.derivation.in'), `+${money(p.in_cents)}`],
    [t('count.derivation.takings'), `+${money(p.takings_cents)}`],
    [t('count.derivation.out'), formatSigned(-p.out_cents, i18n.language)],
    [t('count.derivation.transferIn'), `+${money(p.transfer_in_cents)}`],
    [t('count.derivation.transferOut'), formatSigned(-p.transfer_out_cents, i18n.language)],
  ];
  return (
    <details className="border-outline-variant rounded-medium border px-3">
      <summary className="text-label-large flex min-h-12 cursor-pointer items-center">{t('count.derivation.title')}</summary>
      <dl className="text-body-medium grid grid-cols-[minmax(0,1fr)_auto] gap-x-3 gap-y-1 pb-3">
        {rows.map(([label, value]) => (
          <div key={label} className="contents">
            <dt>{label}</dt>
            <dd className="text-end tabular-nums">{value}</dd>
          </div>
        ))}
        <dt className="text-title-small">{t('count.derivation.book', { day: formatDay(p.day, i18n.language) })}</dt>
        <dd className="text-title-small text-end tabular-nums">{money(p.book_cents)}</dd>
      </dl>
    </details>
  );
}

/** Prints the report of a count in a window opened in the click; says when that worked or the pop-up was blocked. */
function usePrint(account: Account) {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [failure, setFailure] = useState<unknown>(null);
  const print = async (count: Count) => {
    if (busy) return;
    setBusy(true);
    setMessage(null);
    setFailure(null);
    try {
      await openPrintout(() => api.countReport(account.id, count.id));
      setMessage(t('count.printed'));
    } catch (e) {
      setFailure(e);
    } finally {
      setBusy(false);
    }
  };
  const feedback = (
    <>
      <Message text={message} />
      {failure instanceof PopupBlockedError ? (
        <Alert role="alert" variant="destructive">
          <AlertDescription>{t('count.popupBlocked')}</AlertDescription>
        </Alert>
      ) : (
        <ChangeError error={failure} />
      )}
    </>
  );
  return { print, busy, feedback };
}

/**
 * After 201: what was counted, the difference and the number of the
 * entry, the report to print; with finanzen.einrichten and
 * finanzen.buchen "Kasse schließen" (the count is the last one, so the
 * box may close on it). Once closed, the message stands at the top and
 * takes the focus, as the button is gone, and links to the cash book of
 * the account the balance went to. onRecount starts a new count of the
 * box today, the way out of a refused closing.
 */
function Counted({ count, account, onRecount }: { count: Count; account: Account; onRecount: () => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const diffText = useDiffText();
  const online = useOnline();
  const may = usePermissions();
  const { print, busy, feedback } = usePrint(account);
  // target null: the closing was requested and waits for a second person.
  const [closed, setClosed] = useState<{ message: string; target: string | null } | null>(null);
  return (
    <>
      <PageHeader title={t('count.doneTitle')} help="/hilfe/finanzen-zaehlen#bericht" />
      {closed && (
        <Message text={closed.message} focus waiting={closed.target === null}>
          <Button asChild variant="outline">
            {closed.target === null ? (
              <Link to="/approvals">{t('closeBox.toApprovals')}</Link>
            ) : (
              <Link to={`/?account=${encodeURIComponent(closed.target)}&year=${count.counted_on.slice(0, 4)}`}>{t('closeBox.toLedger')}</Link>
            )}
          </Button>
        </Message>
      )}
      <section aria-labelledby="counted-title" className="bg-primary-container text-on-primary-container flex max-w-xl flex-col gap-3 rounded-large p-4">
        <h2 id="counted-title" className="text-title-medium">
          {t('count.doneSummary', { code: account.code, name: account.name, day: formatDay(count.counted_on, lang) })}
        </h2>
        <dl className="text-body-large grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1">
          <dt>{t('count.counted')}</dt>
          <dd className="text-end break-all tabular-nums">{formatCents(count.counted_cents, lang)}</dd>
          <dt>{t('count.book')}</dt>
          <dd className="text-end break-all tabular-nums">{formatCents(count.book_cents, lang)}</dd>
          <dt>{t('count.diff')}</dt>
          <dd className="text-end break-words tabular-nums">{diffText(count.diff_cents)}</dd>
        </dl>
        {count.entry ? (
          <>
            <p className="text-body-large">{t('count.number')}</p>
            <p className="text-display-small break-all tabular-nums">{count.entry.doc_no}</p>
          </>
        ) : (
          <p className="text-body-large">{t('count.noEntry')}</p>
        )}
      </section>
      <div className="flex flex-col items-stretch gap-2 medium:flex-row medium:items-center">
        <Button disabled={busy || !online} onClick={() => void print(count)}>
          <Printer aria-hidden="true" />
          {t(count.mode === 'OPEN_TILL' ? 'count.printReport' : 'count.printRecord')}
        </Button>
        <Button asChild variant="outline">
          <Link to={`/?account=${encodeURIComponent(account.id)}&year=${count.counted_on.slice(0, 4)}`}>{t('count.finish')}</Link>
        </Button>
        <HelpLink href="/hilfe/finanzen-zaehlen#bericht" label={t('count.reportHelp')} className="-ms-3 self-start medium:ms-0" />
      </div>
      {feedback}
      {may.cashBox && closed === null && (
        <CloseBoxSection
          account={account}
          state={{ kind: 'ready', count }}
          hint={t('closeBox.hint')}
          recount={onRecount}
          onDone={(message, target) => setClosed({ message, target })}
        />
      )}
    </>
  );
}

/**
 * After 202 (F4d-vii): the count with a difference waits for a second
 * person; nothing is saved, so there is nothing to print. The message
 * says until when, who has to act and what not to do meanwhile, and
 * takes the focus, as the form is gone.
 */
function Requested({ code, notified, until }: { code: string; notified: boolean; until: string }) {
  const { t, i18n } = useTranslation();
  return (
    <>
      <PageHeader title={t('countApproval.requestedTitle')} help="/hilfe/finanzen-vier-augen#zaehlung" />
      <Message text={t('countApproval.requested', { code })} focus waiting>
        <p className="text-body-medium">{t('countApproval.until', { until: formatTime(until, i18n.language) })}</p>
        <p className="text-body-medium">{t(notified ? 'countApproval.next.sent' : 'countApproval.next.tell')}</p>
        <p className="text-body-medium">{t('countApproval.keep')}</p>
        <p className="text-body-medium">{t('countApproval.notCounted')}</p>
        <Button asChild variant="outline">
          <Link to="/approvals">{t('countApproval.toApprovals')}</Link>
        </Button>
      </Message>
    </>
  );
}

/** The counts of the account in the year, newest first, each to print again. */
function CountList({ account, year }: { account: Account; year: number }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const counts = useCounts(account.id, year);
  const online = useOnline();
  const diffText = useDiffText();
  const { print, busy, feedback } = usePrint(account);
  return (
    <section aria-labelledby="counts-title" className="flex flex-col gap-3">
      <h2 id="counts-title" className="text-title-large">
        {t('count.listTitle', { year })}
      </h2>
      {feedback}
      {counts.isPending ? (
        <Loading />
      ) : counts.isError ? (
        <ErrorView error={counts.error} retry={() => void counts.refetch()} />
      ) : counts.data.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('count.listEmpty')}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {counts.data.map((c) => (
            <li key={c.id} className="bg-surface-container-low border-outline-variant flex flex-wrap items-center justify-between gap-3 rounded-medium border p-3">
              <dl className="text-body-medium grid min-w-0 grid-cols-[auto_minmax(0,1fr)] gap-x-3">
                <dt>{t('count.listDay')}</dt>
                <dd>{formatDay(c.counted_on, lang)}</dd>
                <dt>{t('count.counted')}</dt>
                <dd className="tabular-nums">{formatCents(c.counted_cents, lang)}</dd>
                <dt>{t('count.diff')}</dt>
                <dd className="tabular-nums">{diffText(c.diff_cents)}</dd>
                <dt>{t('count.listNumber')}</dt>
                <dd className="break-all">{c.entry?.doc_no ?? t('count.listNoNumber')}</dd>
              </dl>
              <Button
                variant="outline"
                disabled={busy || !online}
                aria-label={t('count.printAgain', { day: formatDay(c.counted_on, lang) })}
                onClick={() => void print(c)}
              >
                <Printer aria-hidden="true" />
                {t('count.print')}
              </Button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
