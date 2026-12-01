import { useQueryClient } from '@tanstack/react-query';
import { CircleAlert, Info } from 'lucide-react';
import { type FormEvent, type ReactNode, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { keys, useAccounts, useCategories, useCostCenters, useEntry, useMe } from '@/api/hooks';
import { ApiError } from '@/lib/api';
import { formatDay } from '@/lib/format';
import {
  bookBlock,
  bookBody,
  bookFormOf,
  checkBookForm,
  conflictDiff,
  DECIDE_HELP,
  INBOX_HELP,
  type InboxBookErrors,
  type InboxBookForm,
  inboxApi,
  inboxKeys,
  needsReload,
  openConflict,
  sourceName,
} from '@/lib/inbox';
import { formatCents } from '@/lib/money';
import { categoryName } from '@/lib/names';
import { useOnline } from '@/lib/online';
import { type Area, IGNORE_REASONS, type IgnoreReason, type InboxProposal, type InboxSource } from '@/types';
import { AreaChip } from './area-chip';
import { Choice } from './choice';
import { ConfirmDialog } from './confirm-dialog';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { InboxError } from './inbox-error';
import { signedAmount, stateLabel } from './inbox-list';
import { Message } from './message';
import { HelpLink } from './page';

/** Loads the proposal anew and gives it back (undefined if that failed). */
type Reload = () => ReloadResult;
type ReloadResult = Promise<InboxProposal | undefined>;

/** A link to an entry of the cash book by its account and year. */
function ToEntry({ docNo, accountId, year }: { docNo: string; accountId: string; year: string | number }) {
  const { t } = useTranslation();
  return (
    <Link to={`/?account=${encodeURIComponent(accountId)}&year=${year}`} className="text-primary text-label-large inline-flex min-h-12 items-center underline underline-offset-4">
      {t('inbox.entry.toEntry', { docNo })}
    </Link>
  );
}

/** A link to an entry known only by its ID: its account and year come from GET /api/entries/{id}. */
function ToEntryById({ id }: { id: string }) {
  const entry = useEntry(id);
  if (!entry.data) return null;
  return <ToEntry docNo={entry.data.doc_no} accountId={entry.data.account_id} year={entry.data.year} />;
}

/** A link to the card of the source on the inbox page, where its cutoff changes. */
function ToSource({ module, children }: { module: string; children: ReactNode }) {
  return (
    <Link to={`/inbox#quelle-${encodeURIComponent(module)}`} className="text-primary text-label-large inline-flex min-h-12 items-center underline underline-offset-4">
      {children}
    </Link>
  );
}

/** What the source delivered, with what it suggests and only the line_key of bank_ref. */
function EntryData({ p, source }: { p: InboxProposal; source: InboxSource | undefined }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const categories = useCategories();
  const kind = source?.kinds?.find((k) => k.kind === p.kind);
  const category = p.category_hint ? categories.data?.find((c) => c.key === p.category_hint) : undefined;
  const hints = [
    t('inbox.entry.hintAccount', { name: t(`inbox.entry.accountHint.${p.account_hint}`) }),
    p.area_hint ? t(`area.name.${p.area_hint}`) : '',
    !p.category_hint
      ? ''
      : category
        ? t('inbox.entry.hintCategory', { name: categoryName(category, lang) })
        : categories.data
          ? t('inbox.entry.hintCategoryUnknown', { key: p.category_hint })
          : '',
  ].filter(Boolean);
  const rows: [string, string][] = [
    [t('inbox.entry.source'), sourceName(source?.name, p.source, lang)],
    [t('inbox.entry.kind'), kind ? sourceName(kind.name, p.kind, lang) : p.kind],
    [t('inbox.entry.date'), formatDay(p.date, lang)],
    [t('inbox.entry.amount'), `${signedAmount(p, lang)} (${t(p.direction === 'IN' ? 'inbox.list.income' : 'inbox.list.expense')})`],
    [t('inbox.entry.text'), p.text],
    [t('inbox.entry.count'), String(p.count)],
    [t('inbox.entry.hints'), hints.join(', ')],
  ];
  if (p.doc_ref) rows.push([t('inbox.entry.docRef'), p.doc_ref]);
  if (p.bank_ref?.line_key) rows.push([t('inbox.entry.lineKey'), p.bank_ref.line_key]);
  rows.push([t('inbox.entry.state'), stateLabel(p, t)]);
  return (
    <section aria-labelledby="inbox-entry-data" className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
      <h2 id="inbox-entry-data" className="text-title-medium">
        {t('inbox.entry.data')}
      </h2>
      <dl className="grid grid-cols-1 gap-x-4 gap-y-1 sm:grid-cols-[auto_1fr]">
        {rows.map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="text-body-small sm:text-body-medium text-on-surface-variant">{k}</dt>
            <dd className="text-body-large sm:text-body-medium mb-2 break-words sm:mb-0">{v}</dd>
          </div>
        ))}
      </dl>
      <p className="text-body-small text-on-surface-variant">{t('inbox.entry.hintsText')}</p>
    </section>
  );
}

/** The fields in which the delivered version differs, side by side, and the decision while it is open. */
function Conflict({ p, decide, onDone, onError }: { p: InboxProposal; decide: boolean; onDone: (text: string) => void; onError: (e: unknown) => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const online = useOnline();
  const [busy, setBusy] = useState(false);
  const open = openConflict(p);
  const show = (field: string, v: string | number | null) => {
    if (v === null) return t('inbox.conflict.none');
    if (field === 'amount_cents' && typeof v === 'number') return formatCents(v, lang);
    if (field === 'date' && typeof v === 'string') return formatDay(v, lang);
    return String(v);
  };
  const run = async (decision: 'keep' | 'ignore') => {
    if (busy || !p.conflict_sha256) return;
    setBusy(true);
    try {
      await inboxApi.conflict(p.n, p.conflict_sha256, decision);
      onDone(t(decision === 'keep' ? 'inbox.conflict.kept' : 'inbox.conflict.ignored'));
    } catch (e) {
      onError(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <section aria-labelledby="inbox-conflict" className="border-outline-variant flex flex-col gap-3 rounded-medium border p-4" data-inbox-conflict="">
      <div className="flex flex-nowrap items-center gap-1">
        <h2 id="inbox-conflict" className="text-title-medium">
          {t('inbox.conflict.title')}
        </h2>
        <HelpLink href={`${DECIDE_HELP}#konflikt`} label={t('inbox.conflict.help')} iconOnly className="shrink-0" />
      </div>
      <p className="text-body-medium">{t(open ? 'inbox.conflict.text' : 'inbox.conflict.decided')}</p>
      <ul className="flex flex-col gap-2">
        {conflictDiff(p).map((d) => (
          <li key={d.field} className="bg-surface-container-low rounded-small flex flex-col gap-1 p-3">
            <span className="text-label-large">{t(`inbox.conflict.fields.${d.field}`)}</span>
            <span className="grid grid-cols-[auto_1fr] gap-x-3 text-body-medium">
              <span className="text-on-surface-variant">{t('inbox.conflict.stored')}</span>
              <span className="break-words">{show(d.field, d.stored)}</span>
              <span className="text-on-surface-variant">{t('inbox.conflict.delivered')}</span>
              <span className="break-words">{show(d.field, d.delivered)}</span>
            </span>
          </li>
        ))}
      </ul>
      {decide && open && (
        <div className="flex flex-col gap-4 md:flex-row">
          <div className="flex flex-col items-start gap-1 md:flex-1">
            <Button className="whitespace-normal" disabled={busy || !online} onClick={() => void run('keep')}>
              {t('inbox.conflict.keep')}
            </Button>
            <p className="text-body-small text-on-surface-variant">{t('inbox.conflict.keepHint')}</p>
          </div>
          {p.state === 'NEW' && (
            <div className="flex flex-col items-start gap-1 md:flex-1">
              <Button variant="outline" disabled={busy || !online} onClick={() => void run('ignore')}>
                {t('inbox.conflict.ignore')}
              </Button>
              <p className="text-body-small text-on-surface-variant">{t('inbox.conflict.ignoreHint')}</p>
            </div>
          )}
        </div>
      )}
    </section>
  );
}

/**
 * Why the proposal cannot be booked here, with a link to the entry in the
 * cash book where there is one. An ignored one says so plainly, and not
 * at all where Ignored explains it.
 */
function Blocked({ p, decide }: { p: InboxProposal; decide: boolean }) {
  const { t } = useTranslation();
  const block = bookBlock(p);
  if (!block) return null;
  const ignored = p.state === 'IGNORED' && block.kind === 'locked' && block.reason === 'decided';
  if (ignored && ignoredExplained(p, decide)) return null;
  const key = ignored ? 'inbox.entry.block.ignored' : block.kind === 'locked' ? `inbox.entry.block.${block.reason}` : `inbox.entry.block.${block.kind}`;
  const entryId = block.kind === 'reverse' || block.kind === 'lineKey' ? block.entryId : block.kind === 'locked' && block.reason === 'decided' ? p.entry_id : null;
  const match = block.kind === 'lineKey' ? p.proposal.line_key_entry : null;
  return (
    <Alert variant={block.kind === 'locked' && block.reason === 'decided' ? 'default' : 'destructive'}>
      {block.kind === 'locked' && block.reason === 'decided' ? <Info aria-hidden="true" /> : <CircleAlert aria-hidden="true" />}
      <div className="flex min-w-0 flex-col items-start gap-1">
        <AlertDescription>{t(key)}</AlertDescription>
        {match ? (
          <ToEntry docNo={match.doc_no} accountId={match.account_id} year={match.booked_on.slice(0, 4)} />
        ) : (
          entryId && <ToEntryById id={entryId} />
        )}
      </div>
    </Alert>
  );
}

/** A possible duplicate with amount and text of its entry, linked to the cash book. */
function Duplicate({ d, accountLabel }: { d: InboxProposal['proposal']['duplicates'][number]; accountLabel: (id: string) => string }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const entry = useEntry(d.id).data;
  return (
    <li className="bg-surface-container rounded-small flex flex-col gap-1 p-3 text-body-medium">
      <span className="grid grid-cols-[auto_1fr] gap-x-3">
        <span className="text-on-surface-variant">{t('inbox.duplicate.docNo')}</span>
        <span className="tabular-nums">{d.doc_no}</span>
        <span className="text-on-surface-variant">{t('inbox.duplicate.account')}</span>
        <span className="break-words">{accountLabel(d.account_id)}</span>
        <span className="text-on-surface-variant">{t('inbox.duplicate.day')}</span>
        <span>{formatDay(d.booked_on, lang)}</span>
        {entry && (
          <>
            <span className="text-on-surface-variant">{t('inbox.duplicate.amount')}</span>
            <span className="tabular-nums">{formatCents(entry.amount_cents, lang)}</span>
            <span className="text-on-surface-variant">{t('inbox.duplicate.entryText')}</span>
            <span className="break-words">{entry.text}</span>
          </>
        )}
      </span>
      <ToEntry docNo={d.doc_no} accountId={d.account_id} year={d.booked_on.slice(0, 4)} />
    </li>
  );
}

/**
 * The booking of the proposal: one line over the whole amount, filled from
 * the proposal; beside "Buchen" goes extra ("Ignorieren"). Before the
 * first booking of a source a hint says it fixes the cutoff (no question).
 */
function BookForm({
  p,
  onBooked,
  onError,
  onReload,
  extra,
  firstBooking = false,
}: {
  p: InboxProposal;
  onBooked: (docNo: string) => void;
  onError: (e: unknown) => void;
  onReload: Reload;
  extra?: ReactNode;
  /** Nothing of the source is booked or linked yet: say that this booking fixes its cutoff. */
  firstBooking?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const online = useOnline();
  const qc = useQueryClient();
  const today = useMe().data?.today ?? '';
  const accounts = useAccounts(null);
  const categories = useCategories();
  const costCenters = useCostCenters();
  const formRef = useRef<HTMLFormElement>(null);
  const formId = useId();
  const [form, setForm] = useState<InboxBookForm>(() => bookFormOf(p));
  const [errors, setErrors] = useState<InboxBookErrors>({});
  const [busy, setBusy] = useState(false);
  const [duplicates, setDuplicates] = useState(false);
  const shown = useRef(p.payload_sha256);

  // A changed proposal (loaded anew after 409) fills the form afresh.
  useEffect(() => {
    if (shown.current === p.payload_sha256) return;
    shown.current = p.payload_sha256;
    setForm(bookFormOf(p));
    setErrors({});
  }, [p]);

  const active = (accounts.data?.accounts ?? []).filter((a) => a.active);
  const offered = (categories.data ?? []).filter((c) => c.active && (c.direction === p.direction || c.direction === 'BOTH'));
  const accountLabel = (id: string) => {
    const a = (accounts.data?.accounts ?? []).find((x) => x.id === id);
    return a ? t('ledger.accountChip', { code: a.code, name: a.name }) : id;
  };
  const change = (next: Partial<InboxBookForm>, clear: (keyof InboxBookErrors)[]) => {
    setForm({ ...form, ...next });
    setErrors(Object.fromEntries(Object.entries(errors).filter(([k]) => !clear.includes(k as keyof InboxBookErrors))));
  };

  const send = async (confirm: boolean) => {
    if (busy) return;
    setBusy(true);
    onError(null);
    try {
      const done = await inboxApi.book(p.n, bookBody(p, form, confirm));
      await Promise.all([
        qc.invalidateQueries({ queryKey: inboxKeys.all }),
        qc.invalidateQueries({ queryKey: keys.entries }),
        qc.invalidateQueries({ queryKey: keys.overview }),
      ]);
      onBooked(done.entry?.doc_no ?? '');
    } catch (e) {
      setDuplicates(false);
      onError(e);
      if (needsReload(e)) {
        const fresh = await onReload();
        if (e instanceof ApiError && e.code === 'possible_duplicate' && fresh && fresh.proposal.duplicates.length > 0) {
          onError(null);
          setDuplicates(true);
        }
      }
    } finally {
      setBusy(false);
    }
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const found = checkBookForm(form, p.date, today);
    setErrors(found);
    if (Object.keys(found).length > 0) {
      window.setTimeout(() => (formRef.current?.querySelector('[aria-invalid="true"]') as HTMLElement | null)?.focus(), 0);
      return;
    }
    if (p.proposal.duplicates.length > 0) setDuplicates(true);
    else void send(false);
  };

  const err = (k: keyof InboxBookErrors) => (errors[k] ? t(errors[k]!) : undefined);
  return (
    <section aria-labelledby="inbox-book" className="flex flex-col gap-3">
      <h2 id="inbox-book" className="text-title-large">
        {t('inbox.book.title')}
      </h2>
      <form ref={formRef} id={formId} noValidate onSubmit={submit} className="grid max-w-4xl grid-cols-1 gap-4 md:grid-cols-2">
        <p className="text-body-large md:col-span-2">
          {t('inbox.book.amount', { amount: formatCents(p.amount_cents, lang), kind: t(p.direction === 'IN' ? 'inbox.list.income' : 'inbox.list.expense') })}
        </p>
        <Field label={t('inbox.book.account')} error={err('accountId')}>
          <Select value={form.accountId} onChange={(e) => change({ accountId: e.target.value }, ['accountId'])}>
            <option value="">{t('inbox.book.accountChoose')}</option>
            {active.map((a) => (
              <option key={a.id} value={a.id}>
                {t('ledger.accountChip', { code: a.code, name: a.name })}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t('inbox.book.day')} hint={t('inbox.book.dayHint')} error={err('bookedOn')}>
          <Input type="date" min={p.date} max={today || undefined} value={form.bookedOn} onChange={(e) => change({ bookedOn: e.target.value }, ['bookedOn'])} />
        </Field>
        <Field label={t('inbox.book.text')} error={err('text')}>
          <Input value={form.text} maxLength={140} autoComplete="off" onChange={(e) => change({ text: e.target.value }, ['text'])} />
        </Field>
        <Field label={t('inbox.book.category')} error={err('categoryId')}>
          <Select
            value={form.categoryId}
            onChange={(e) => {
              const c = offered.find((x) => x.id === e.target.value);
              change({ categoryId: e.target.value, area: form.area || (c?.default_area ?? '') }, ['categoryId', 'area']);
            }}
          >
            <option value="">{t('inbox.book.categoryChoose')}</option>
            {offered.map((c) => (
              <option key={c.id} value={c.id}>
                {categoryName(c, lang)}
              </option>
            ))}
          </Select>
        </Field>
        <div className="md:col-span-2">
          <AreaChip value={form.area as Area | ''} error={err('area')} onChange={(area) => change({ area }, ['area'])} />
        </div>
        <Field label={t('inbox.book.costCenter')}>
          <Select value={form.costCenterId} onChange={(e) => change({ costCenterId: e.target.value }, [])}>
            <option value="">{t('inbox.book.costCenterNone')}</option>
            {(costCenters.data ?? [])
              .filter((c) => c.active)
              .map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
          </Select>
        </Field>
        {p.proposal.duplicates.length > 0 && <p className="text-body-medium text-on-surface-variant md:col-span-2">{t('inbox.book.duplicateHint')}</p>}
      </form>
      {firstBooking && (
        <Alert data-inbox-first-booking="">
          <Info aria-hidden="true" />
          <div className="flex min-w-0 flex-col items-start gap-1">
            <AlertDescription>{t('inbox.book.firstBooking')}</AlertDescription>
            <ToSource module={p.source}>{t('inbox.book.checkCutoff')}</ToSource>
          </div>
        </Alert>
      )}
      {/* Beside the form, not in it: "Ignorieren" opens a dialog with a form of its own. */}
      <div className="flex flex-wrap items-center gap-2" data-inbox-actions="">
        <Button type="submit" form={formId} disabled={busy || !online}>
          {t('inbox.book.submit')}
        </Button>
        {extra}
      </div>
      <ConfirmDialog
        open={duplicates}
        title={t('inbox.duplicate.title')}
        text={t('inbox.duplicate.text')}
        confirm={t('inbox.duplicate.confirm')}
        tone="default"
        busy={busy}
        hold
        onConfirm={() => void send(true)}
        onCancel={() => setDuplicates(false)}
        extra={<HelpLink href={`${DECIDE_HELP}#doppelbuchung`} iconOnly label={t('inbox.duplicate.help')} />}
      >
        <ul className="mb-4 flex flex-col gap-2" data-inbox-duplicates="">
          {p.proposal.duplicates.map((d) => (
            <Duplicate key={d.id} d={d} accountLabel={accountLabel} />
          ))}
        </ul>
      </ConfirmDialog>
    </section>
  );
}

/** "Ignorieren" with one of the four fixed reasons. */
function IgnoreButton({ p, onDone, onError, onReload }: { p: InboxProposal; onDone: (text: string) => void; onError: (e: unknown) => void; onReload: Reload }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState<IgnoreReason | ''>('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const submit = async () => {
    if (!reason) return;
    setBusy(true);
    setError(null);
    try {
      await inboxApi.ignore(p.n, p.payload_sha256, reason);
      onDone(t('inbox.ignore.done'));
    } catch (e) {
      if (needsReload(e)) {
        setOpen(false);
        onError(e);
        await onReload();
      } else setError(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <Button
        variant="outline"
        onClick={() => {
          setReason('');
          setError(null);
          setOpen(true);
        }}
      >
        {t('inbox.ignore.open')}
      </Button>
      <FormDialog
        open={open}
        title={t('inbox.ignore.title')}
        submit={t('inbox.ignore.submit')}
        busy={busy}
        hold
        disabled={!reason}
        error={null}
        onSubmit={() => void submit()}
        onClose={() => setOpen(false)}
        extra={<HelpLink href={`${DECIDE_HELP}#ignorieren`} iconOnly label={t('inbox.ignore.help')} />}
      >
        <p className="text-body-medium" data-inbox-final="">
          {t('inbox.ignore.final')}
        </p>
        <Choice
          legend={t('inbox.ignore.legend')}
          value={reason}
          onChange={setReason}
          options={IGNORE_REASONS.map((r) => ({ value: r, label: t(`inbox.reason.${r}`), hint: t(`inbox.ignore.hint.${r}`) }))}
        />
        <InboxError error={error} />
      </FormDialog>
    </>
  );
}

/** Ignored shows something for p: the hint on the cutoff, why it cannot be taken back, or "Zurücknehmen". */
function ignoredExplained(p: InboxProposal, decide: boolean): boolean {
  return p.state === 'IGNORED' && (p.reason === 'before_cutoff' || (p.reopen !== null && (p.reopen !== 'ok' || decide)));
}

/**
 * An ignored proposal: before the cutoff a hint to the cutoff of its
 * source (a link to its card while the cutoff can change), else for
 * those who decide "Ignorieren zurücknehmen" with a question, or why it
 * cannot be taken back.
 */
function Ignored({
  p,
  source,
  decide,
  onDone,
  onError,
  onReload,
}: {
  p: InboxProposal;
  source: InboxSource | undefined;
  decide: boolean;
  onDone: (text: string) => void;
  onError: (e: unknown) => void;
  onReload: Reload;
}) {
  const { t } = useTranslation();
  const online = useOnline();
  const qc = useQueryClient();
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  if (p.state !== 'IGNORED') return null;
  if (p.reason === 'before_cutoff') {
    const fixed = source?.cutoff_fixed ?? false;
    return (
      <Alert data-inbox-before-cutoff="">
        <Info aria-hidden="true" />
        <div className="flex min-w-0 flex-col items-start gap-1">
          <AlertDescription>{t(fixed ? 'inbox.reopen.beforeCutoffFixed' : 'inbox.reopen.beforeCutoff')}</AlertDescription>
          {/* The help beside the link, not beside the text: at 360 px the text keeps the whole width. */}
          <div className="flex flex-wrap items-center gap-1">
            {!fixed && <ToSource module={p.source}>{t('inbox.reopen.toSource')}</ToSource>}
            {/* Alone on its row (cutoff fixed) the help says what it is. */}
            <HelpLink href={`${INBOX_HELP}#stichtag`} iconOnly={!fixed} label={t('inbox.cutoff.help')} className={fixed ? '-ms-3' : 'shrink-0'} />
          </div>
        </div>
      </Alert>
    );
  }
  if (p.reopen === null) return null;
  if (p.reopen !== 'ok') {
    return (
      <Alert data-inbox-reopen-why={p.reopen}>
        <Info aria-hidden="true" />
        <AlertDescription>{t(`inbox.reopen.why.${p.reopen}`)}</AlertDescription>
      </Alert>
    );
  }
  if (!decide) return null;
  const reopen = async () => {
    setBusy(true);
    try {
      await inboxApi.reopen(p.n);
      setAsking(false);
      await qc.invalidateQueries({ queryKey: inboxKeys.all });
      await onReload();
      onDone(t('inbox.reopen.done'));
    } catch (e) {
      setAsking(false);
      onError(e);
      if (needsReload(e)) await onReload();
    } finally {
      setBusy(false);
    }
  };
  return (
    <section aria-labelledby="inbox-reopen" className="flex flex-col items-start gap-2" data-inbox-reopen="">
      <div className="flex flex-nowrap items-center gap-1">
        <h2 id="inbox-reopen" className="text-title-large">
          {t('inbox.reopen.title')}
        </h2>
        <HelpLink href={`${DECIDE_HELP}#zuruecknehmen`} iconOnly label={t('inbox.reopen.help')} className="shrink-0" />
      </div>
      <p className="text-body-medium">{t('inbox.reopen.hint')}</p>
      <Button variant="outline" disabled={busy || !online} onClick={() => setAsking(true)}>
        {t('inbox.reopen.open')}
      </Button>
      <ConfirmDialog
        open={asking}
        title={t('inbox.reopen.askTitle')}
        text={t(p.reason === 'conflict' ? 'inbox.reopen.askConflict' : 'inbox.reopen.ask')}
        confirm={t('inbox.reopen.confirm')}
        tone="default"
        busy={busy}
        hold
        onConfirm={() => void reopen()}
        onCancel={() => setAsking(false)}
        extra={<HelpLink href={`${DECIDE_HELP}#zuruecknehmen`} iconOnly label={t('inbox.reopen.help')} />}
      />
    </section>
  );
}

/**
 * A proposal on a page of its own (phone first): the entry of the source,
 * its conflict, why it cannot be booked, and for those who decide the
 * booking form and "Ignorieren". Every decision sends the hash of the
 * version shown; a 409 for a changed proposal loads it anew and says why.
 */
export function InboxEntry({
  p,
  source,
  decide,
  backTo,
  onReload,
}: {
  p: InboxProposal;
  source: InboxSource | undefined;
  decide: boolean;
  backTo: string;
  onReload: Reload;
}) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [error, setError] = useState<unknown>(null);
  const [reopened, setReopened] = useState<string | null>(null);
  const block = bookBlock(p);
  const open = p.state === 'NEW';
  const leave = async (done: string) => {
    await qc.invalidateQueries({ queryKey: inboxKeys.all });
    void navigate(backTo, { state: { done } });
  };
  const decided = async (text: string) => {
    setError(null);
    await leave(text);
  };
  const ignore = decide && open && !openConflict(p) && <IgnoreButton p={p} onDone={(text) => void decided(text)} onError={setError} onReload={onReload} />;
  return (
    <div className="flex flex-col gap-4">
      {reopened && open && <Message text={reopened} focus />}
      <EntryData p={p} source={source} />
      <InboxError error={error} />
      {p.conflict_payload && (
        <Conflict
          p={p}
          decide={decide}
          onDone={(text) => void decided(text)}
          onError={(e) => {
            setError(e);
            if (needsReload(e)) void onReload();
          }}
        />
      )}
      <Blocked p={p} decide={decide} />
      <Ignored
        p={p}
        source={source}
        decide={decide}
        onDone={(text) => {
          setError(null);
          setReopened(text);
        }}
        onError={setError}
        onReload={onReload}
      />
      {open && !block && p.proposal.closed_year && <p className="text-body-medium">{t('inbox.entry.closedYear')}</p>}
      {open && !block && p.proposal.future && (
        <p className="text-body-medium">
          {t('inbox.entry.future')} ({formatDay(p.date, i18n.language)})
        </p>
      )}
      {decide && open && !block && (
        <BookForm
          p={p}
          onBooked={(docNo) => void leave(t('inbox.book.done', { docNo }))}
          onError={setError}
          onReload={onReload}
          extra={ignore}
          firstBooking={source !== undefined && !source.cutoff_fixed}
        />
      )}
      {decide && open && block && ignore && <div className="flex flex-wrap items-center gap-2">{ignore}</div>}
    </div>
  );
}
