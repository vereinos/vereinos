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
  DISCONNECT_HELP,
  INBOX_HELP,
  type InboxBookErrors,
  type InboxBookForm,
  inboxApi,
  inboxKeys,
  LINK_HELP,
  linkOffered,
  needsReload,
  openConflict,
  sourceName,
} from '@/lib/inbox';
import { formatCents } from '@/lib/money';
import { categoryName } from '@/lib/names';
import { useOnline } from '@/lib/online';
import { type Area, IGNORE_REASONS, type IgnoreReason, type InboxProposal, type InboxSource, type UnlinkWhy } from '@/types';
import { AreaChip } from './area-chip';
import { Choice } from './choice';
import { ConfirmDialog } from './confirm-dialog';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { InboxError } from './inbox-error';
import { CutoffHint, EntryFacts, LinkSection, ToEntry, ToEntryById, ToSource } from './inbox-link';
import { GuidedSteps } from './inbox-steps';
import { signedAmount, stateLabel } from './inbox-list';
import { Message } from './message';
import { HelpLink } from './page';

/** Loads the proposal anew and gives it back (undefined if that failed). */
type Reload = () => ReloadResult;
type ReloadResult = Promise<InboxProposal | undefined>;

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
 * cash book where there is one: locked, or for a reader a bank line booked
 * already ("Schon gebucht?" shows it to those who decide; the guided
 * reversal explains a revision to reverse and a reversal of the source).
 * An ignored one says so plainly, and not at all where Ignored explains it.
 */
function Blocked({ p, decide }: { p: InboxProposal; decide: boolean }) {
  const { t } = useTranslation();
  const block = bookBlock(p);
  if (!block || block.kind === 'reverse' || block.kind === 'reversal' || (block.kind === 'lineKey' && decide)) return null;
  const ignored = p.state === 'IGNORED' && block.kind === 'locked' && block.reason === 'decided';
  if (ignored && ignoredExplained(p, decide)) return null;
  const key = ignored ? 'inbox.entry.block.ignored' : block.kind === 'locked' ? `inbox.entry.block.${block.reason}` : 'inbox.entry.block.lineKey';
  const entryId = block.kind === 'locked' && block.reason === 'decided' ? p.entry_id : null;
  const match = block.kind === 'lineKey' ? p.proposal.line_key_entry : null;
  const quiet = block.kind === 'lineKey' || (block.kind === 'locked' && block.reason === 'decided');
  return (
    <Alert variant={quiet ? 'default' : 'destructive'}>
      {quiet ? <Info aria-hidden="true" /> : <CircleAlert aria-hidden="true" />}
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

/**
 * The booking of the proposal: one line over the whole amount, filled from
 * the proposal; beside "Buchen" goes extra ("Ignorieren"). While the
 * cutoff of the source can change, a hint says the first booking or link
 * fixes it (no question).
 */
function BookForm({
  p,
  onBooked,
  onError,
  onReload,
  extra,
  source,
}: {
  p: InboxProposal;
  onBooked: (docNo: string) => void;
  onError: (e: unknown) => void;
  onReload: Reload;
  extra?: ReactNode;
  source: InboxSource | undefined;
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
      <CutoffHint source={source} />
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
        <p className="text-body-medium mb-4" data-inbox-duplicate-same="">
          {t('inbox.duplicate.same')}
        </p>
        <ul className="mb-4 flex flex-col gap-2" data-inbox-duplicates="">
          {p.proposal.duplicates.map((d) => (
            <li key={d.id} className="bg-surface-container rounded-small p-3">
              <EntryFacts e={d} />
            </li>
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
  return p.state === 'IGNORED' && (p.reason === 'before_cutoff' || p.reason === 'disconnected' || (p.reopen !== null && (p.reopen !== 'ok' || decide)));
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
  if (p.reason === 'disconnected') {
    return (
      <Alert data-inbox-disconnected-row="">
        <Info aria-hidden="true" />
        <div className="flex min-w-0 flex-col items-start gap-1">
          <AlertDescription>{t('inbox.reopen.disconnected')}</AlertDescription>
          <div className="flex flex-wrap items-center gap-1">
            <ToSource module={p.source}>{t('inbox.reopen.toDisconnected')}</ToSource>
            <HelpLink href={`${DISCONNECT_HELP}#wieder-anschliessen`} label={t('inbox.disconnected.help')} />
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

/** Where the help of a reason why a link cannot be removed leads. */
const UNLINK_WHY_HELP: Record<UnlinkWhy, string> = {
  newer_rev: `${LINK_HELP}#geaendert`,
  reversed: `${LINK_HELP}#storno`,
  closed_year: '/hilfe/finanzen-abschluss#wiederoeffnen',
};

/**
 * Why a link cannot be removed and the next step that leads on: to the
 * row that took over (the newer revision, the reversal), where the guided
 * steps are, or what a closed year leaves to do.
 */
function UnlinkWhyNote({ why, next }: { why: UnlinkWhy; next: InboxProposal['unlink_next'] }) {
  const { t } = useTranslation();
  const to = why !== 'closed_year' && next ? why : null;
  const nextText = why === 'closed_year' ? 'closed_year' : to && (next?.state === 'NEW' ? why : `${why}Done`);
  return (
    <Alert data-inbox-unlink-why={why}>
      <Info aria-hidden="true" />
      <div className="flex min-w-0 flex-col items-start gap-1">
        <AlertDescription>
          {t(`inbox.unlink.why.${why}`)}
          {nextText && <span data-inbox-unlink-next="">{` ${t(`inbox.unlink.next.${nextText}`)}`}</span>}
        </AlertDescription>
        <div className="flex flex-col items-start">
          {to && next && (
            <Link to={`/inbox/${next.n}`} className="text-primary text-label-large inline-flex min-h-12 items-center underline underline-offset-4" data-inbox-unlink-to="">
              {t(`inbox.unlink.to.${to}`)}
            </Link>
          )}
          <HelpLink href={UNLINK_WHY_HELP[why]} label={t(`inbox.unlink.helpWhy.${why}`)} className="-ms-3" />
        </div>
      </div>
    </Alert>
  );
}

/**
 * A linked proposal, for those who decide: "Verknüpfung lösen" with a
 * question, or why the link cannot be removed and where it goes on.
 * Nothing is deleted: the entry stays in the cash book, the proposal is
 * open again. Without the entry (it does not load) the question goes
 * without its number.
 */
function Linked({
  p,
  onDone,
  onError,
  onReload,
}: {
  p: InboxProposal;
  onDone: (text: string) => void;
  onError: (e: unknown) => void;
  onReload: Reload;
}) {
  const { t } = useTranslation();
  const online = useOnline();
  const qc = useQueryClient();
  const entry = useEntry(p.state === 'MATCHED' && p.unlink === 'ok' ? p.entry_id : null);
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  if (p.state !== 'MATCHED' || p.unlink === null) return null;
  const help = <HelpLink href={`${LINK_HELP}#loesen`} label={t('inbox.unlink.help')} className="-ms-3" />;
  const docNo = entry.data?.doc_no;
  const unlink = async () => {
    setBusy(true);
    try {
      await inboxApi.unlink(p.n);
      setAsking(false);
      await qc.invalidateQueries({ queryKey: inboxKeys.all });
      void qc.invalidateQueries({ queryKey: keys.entries });
      await onReload();
      onDone(t('inbox.unlink.done'));
    } catch (e) {
      setAsking(false);
      onError(e);
      if (needsReload(e)) await onReload();
    } finally {
      setBusy(false);
    }
  };
  return (
    <section aria-labelledby="inbox-unlink" className="flex flex-col items-start gap-2" data-inbox-unlink="">
      <h2 id="inbox-unlink" className="text-title-large">
        {t('inbox.unlink.title')}
      </h2>
      {p.unlink !== 'ok' ? (
        <UnlinkWhyNote why={p.unlink} next={p.unlink_next} />
      ) : (
        <>
          <p className="text-body-medium">{docNo ? t('inbox.unlink.hint', { docNo }) : t('inbox.unlink.hintPlain')}</p>
          {/* While the entry loads its number is a moment away; the button waits for it unless loading failed. */}
          <Button variant="outline" disabled={busy || !online || entry.isLoading} onClick={() => setAsking(true)}>
            {t('inbox.unlink.open')}
          </Button>
          {!online && (
            <p className="text-body-medium text-on-surface-variant" data-inbox-unlink-offline="">
              {t('inbox.unlink.offline')}
            </p>
          )}
          <ConfirmDialog
            open={asking}
            title={t('inbox.unlink.askTitle')}
            lead={
              <p className="text-body-large" data-inbox-unlink-lead="">
                {t('inbox.unlink.lead')}
              </p>
            }
            text={docNo ? t('inbox.unlink.ask', { docNo }) : t('inbox.unlink.askPlain')}
            confirm={t('inbox.unlink.confirm')}
            tone="default"
            busy={busy}
            hold
            onConfirm={() => void unlink()}
            onCancel={() => setAsking(false)}
            extra={help}
          />
          {/* One help at a time: while the question is open it carries it. */}
          {!asking && help}
        </>
      )}
    </section>
  );
}

/** Where a refusal shows: beside the guided reversal, in "Schon gebucht?", or on top of the page. */
type At = 'page' | 'link' | 'steps';

/** Codes that name a step of the guided reversal. */
const STEP_CODES = ['reverse_first', 'use_match'];

/**
 * A proposal on a page of its own (phone first): the entry of the source,
 * its conflict, why it cannot be booked, the guided reversal of a booked
 * revision, and for those who decide "Schon gebucht?" with linking, the
 * booking form and "Ignorieren". Every decision sends the hash of the
 * version shown; a 409 for a changed proposal loads it anew and says why,
 * beside the part it concerns.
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
  const [failure, setFailure] = useState<{ error: unknown; at: At } | null>(null);
  /** Said once a proposal is open again (ignore taken back, link removed). */
  const [openAgain, setOpenAgain] = useState<string | null>(null);
  const block = bookBlock(p);
  const open = p.state === 'NEW';
  const guided = open && !p.proposal.locked && p.proposal.reverse !== null;
  const leave = async (done: string) => {
    await qc.invalidateQueries({ queryKey: inboxKeys.all });
    void navigate(backTo, { state: { done } });
  };
  const decided = async (text: string) => {
    setFailure(null);
    await leave(text);
  };
  const linked = (docNo: string) => {
    void qc.invalidateQueries({ queryKey: keys.entries });
    void decided(t('inbox.link.done', { docNo }));
  };
  /** A refusal at, or beside the steps when it names one; with reload a stale proposal loads anew (the booking form does that itself). */
  const fail =
    (at: At, reload = false) =>
    (e: unknown) => {
      const code = e instanceof ApiError ? (e.code ?? '') : '';
      setFailure(e === null ? null : { error: e, at: guided && STEP_CODES.includes(code) ? 'steps' : at });
      if (reload && needsReload(e)) void onReload();
    };
  const errorAt = (at: At) => (failure?.at === at ? failure.error : null);
  const ignore = decide && open && !openConflict(p) && <IgnoreButton p={p} onDone={(text) => void decided(text)} onError={fail('page')} onReload={onReload} />;
  return (
    <div className="flex flex-col gap-4">
      {openAgain && open && <Message text={openAgain} focus />}
      <EntryData p={p} source={source} />
      <InboxError error={errorAt('page')} />
      {p.conflict_payload && <Conflict p={p} decide={decide} onDone={(text) => void decided(text)} onError={fail('page', true)} />}
      <Blocked p={p} decide={decide} />
      <Ignored
        p={p}
        source={source}
        decide={decide}
        onDone={(text) => {
          setFailure(null);
          setOpenAgain(text);
        }}
        onError={(e) => setFailure(e === null ? null : { error: e, at: 'page' })}
        onReload={onReload}
      />
      {decide && (
        <Linked
          p={p}
          onDone={(text) => {
            setFailure(null);
            setOpenAgain(text);
          }}
          onError={(e) => setFailure(e === null ? null : { error: e, at: 'page' })}
          onReload={onReload}
        />
      )}
      {guided && (
        <GuidedSteps
          p={p}
          source={source}
          decide={decide}
          backTo={backTo}
          error={errorAt('steps')}
          onReload={onReload}
          onLinked={linked}
          onFailed={fail('steps', true)}
        />
      )}
      {open && !p.proposal.locked && p.reverses !== null && p.proposal.reverse === null && (
        <Alert data-inbox-no-booked="">
          <Info aria-hidden="true" />
          <AlertDescription>{t('inbox.steps.noBooked')}</AlertDescription>
        </Alert>
      )}
      {open && !block && p.proposal.closed_year && <p className="text-body-medium">{t('inbox.entry.closedYear')}</p>}
      {open && !block && p.proposal.future && (
        <p className="text-body-medium">
          {t('inbox.entry.future')} ({formatDay(p.date, i18n.language)})
        </p>
      )}
      {linkOffered(p, decide) && <LinkSection p={p} source={source} onDone={linked} onFailed={fail('link', true)} error={errorAt('link')} />}
      {decide && open && !block && (
        <BookForm
          p={p}
          onBooked={(docNo) => void leave(t('inbox.book.done', { docNo }))}
          onError={fail('page')}
          onReload={onReload}
          extra={ignore}
          source={source}
        />
      )}
      {decide && open && block && ignore && <div className="flex flex-wrap items-center gap-2">{ignore}</div>}
    </div>
  );
}
