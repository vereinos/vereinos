import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Plus, Trash2 } from 'lucide-react';
import { type FormEvent, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { cn } from '@vereinos/ui/lib/utils';
import { keys, useAccounts, useCategories, useCostCenters, useMe } from '@/api/hooks';
import { AreaChip } from '@/components/area-chip';
import { StatusBanners } from '@/components/banners';
import { useForgetDraft } from '@/components/draft-list';
import { Field } from '@/components/field';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { LOCK_NOTE_ID, useRestoreLocked } from '@/components/restore-banner';
import { NoOwnCashBox } from '@/components/sub-cash';
import { ChangeError, Empty, ErrorView, Loading, NoAccessPage } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import {
  activeLines,
  type BookForm,
  bookBody,
  draftPayload,
  emptyForm,
  emptyLine,
  type FormErrors,
  type FormLine,
  fits,
  formOf,
  hasErrors,
  lineArea,
  MAX_LINES,
  MAX_TEXT,
  total,
  validate,
} from '@/lib/booking';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { categoryName } from '@/lib/names';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/rights';
import { type Account, BOOK_KINDS, type Category, type Draft, type Entry } from '@/types';

const HELP = '/hilfe/finanzen#buchen';

/** Moves the focus to the first field with an error once it is drawn. */
function focusFirstError(form: HTMLElement | null) {
  window.setTimeout(() => (form?.querySelector('[aria-invalid="true"]') as HTMLElement | null)?.focus(), 0);
}

/**
 * Booking (/book), phone first: kind, account, day, amount, text,
 * category and the area chip, or up to 20 lines when split; a transfer
 * has a target account and no area. "Als Entwurf speichern" keeps the
 * form on the server however incomplete (/book?draft=<id>); booking from
 * it sends draft_id. After 201 the numbers stand large for the paper.
 * Account and target offer only the accounts the session may book on.
 */
export function BookPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  if (!may.book) return may.scoped ? <NoOwnCashBox text={t('subCash.noOwnBook')} /> : <NoAccessPage text={t('noAccess.book')} />;
  return <BookForms />;
}

function BookForms() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const today = useMe().data?.today ?? '';
  const may = usePermissions();
  const [params, setParams] = useSearchParams();
  const draftId = params.get('draft');
  const accounts = useAccounts(null);
  const categories = useCategories();
  const costCenters = useCostCenters();
  const draft = useQuery({ queryKey: keys.draft(draftId ?? ''), queryFn: () => api.draft(draftId!), enabled: draftId !== null, gcTime: 0 });
  const forget = useForgetDraft();
  const qc = useQueryClient();
  const own = may.bookAccounts;
  const active = useMemo(
    () => (accounts.data?.accounts ?? []).filter((a) => a.active && (own === 'all' || own.includes(a.id))),
    [accounts.data, own],
  );
  const catMap = useMemo(() => new Map((categories.data ?? []).map((c) => [c.id, c])), [categories.data]);
  const [form, setForm] = useState<BookForm | null>(null);
  const [booked, setBooked] = useState<Entry[] | null>(null);
  const [draftError, setDraftError] = useState<unknown>(null);
  // The target of the draft is no own account: left empty, the field says why.
  const [foreignTo, setForeignTo] = useState(false);
  // The draft whose content is in the form; a draft saved here is not loaded again.
  const applied = useRef<string | null>(null);
  const ready = accounts.isSuccess && categories.isSuccess && costCenters.isSuccess && today !== '';

  useEffect(() => {
    if (!ready || form) return;
    const asked = active.find((a) => a.id === params.get('account'));
    const first = asked ?? active[0];
    if (first && !draftId) setForm(emptyForm(first.id, today));
  }, [ready, form, active, params, draftId, today]);

  useEffect(() => {
    if (!ready || !draftId || applied.current === draftId) return;
    if (draft.isSuccess) {
      applied.current = draftId;
      const d = draft.data;
      const account = active.find((a) => a.id === d.account_id);
      const next = formOf(d.payload, d.account_id, today, lang, catMap, account);
      const foreign = may.scoped && next.toAccountId !== '' && !active.some((a) => a.id === next.toAccountId);
      setForm(foreign ? { ...next, toAccountId: '' } : next);
      setForeignTo(foreign && next.kind === 'TRANSFER');
      setDraftError(null);
    } else if (draft.isError) {
      applied.current = draftId;
      setDraftError(draft.error);
      setForeignTo(false);
      if (draft.error instanceof ApiError && draft.error.code === 'draft_not_found') forget(draftId);
      setForm((f) => f ?? (active[0] ? emptyForm(active[0].id, today) : null));
    }
  }, [ready, draftId, draft.isSuccess, draft.isError, draft.data, draft.error, active, today, lang, catMap, forget, may.scoped]);

  const header = <PageHeader title={t('book.title')} help={HELP} />;
  if (accounts.isError || categories.isError || costCenters.isError) {
    return (
      <>
        {header}
        <ErrorView error={accounts.error ?? categories.error ?? costCenters.error} />
      </>
    );
  }
  if (!ready || (draftId !== null && draft.isPending)) {
    return (
      <>
        {header}
        <Loading />
      </>
    );
  }
  if (active.length === 0) {
    return (
      <>
        {header}
        <Empty title={t('ledger.emptyTitle')} text={t('ledger.emptyText')} />
      </>
    );
  }
  if (booked) {
    return (
      <Booked
        entries={booked}
        onNext={() => {
          const kind = form?.kind ?? 'IN';
          setForm(emptyForm(form?.accountId ?? active[0]!.id, today, kind));
          setBooked(null);
          applied.current = null;
          setParams(form ? { account: form.accountId } : {}, { replace: true });
        }}
      />
    );
  }
  if (!form) return null;
  return (
    <>
      {header}
      <StatusBanners />
      <ChangeError error={draftError} />
      <Editor
        form={form}
        setForm={setForm}
        draftId={draftId && applied.current === draftId && !draftError ? draftId : null}
        categories={categories.data}
        catMap={catMap}
        costCenters={(costCenters.data ?? []).filter((c) => c.active)}
        accounts={active}
        foreignTo={foreignTo}
        today={today}
        onDraftSaved={(saved) => {
          const id = saved.id;
          applied.current = id;
          // Seeded, so the page does not load the draft it just saved.
          qc.setQueryData(keys.draft(id), saved);
          setDraftError(null);
          setParams({ draft: id }, { replace: true });
        }}
        onDraftGone={(id) => {
          forget(id);
          applied.current = null;
          setParams({ account: form.accountId }, { replace: true });
        }}
        onBooked={setBooked}
      />
    </>
  );
}

function Editor({
  form,
  setForm,
  draftId,
  categories,
  catMap,
  costCenters,
  accounts,
  foreignTo,
  today,
  onDraftSaved,
  onDraftGone,
  onBooked,
}: {
  form: BookForm;
  setForm: (f: BookForm) => void;
  draftId: string | null;
  categories: Category[];
  catMap: ReadonlyMap<string, Category>;
  costCenters: { id: string; name: string }[];
  accounts: Account[];
  foreignTo: boolean;
  today: string;
  onDraftSaved: (saved: Draft) => void;
  onDraftGone: (id: string) => void;
  onBooked: (entries: Entry[]) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const online = useOnline();
  const qc = useQueryClient();
  const locked = useRestoreLocked();
  const formRef = useRef<HTMLFormElement>(null);
  const sending = useRef(false);
  const [busy, setBusy] = useState(false);
  const [errors, setErrors] = useState<FormErrors>({ lines: [] });
  const [error, setError] = useState<unknown>(null);
  const [message, setMessage] = useState<string | null>(null);
  const account = accounts.find((a) => a.id === form.accountId);
  const transfer = form.kind === 'TRANSFER';
  const lines = activeLines(form);
  const offered = categories.filter((c) => c.active && fits(c, form.kind));

  const change = (next: Partial<BookForm>) => {
    setForm({ ...form, ...next });
    setMessage(null);
  };
  const changeLine = (i: number, next: Partial<FormLine>, clear: (keyof FormErrors['lines'][number])[] = []) => {
    change({ lines: form.lines.map((l, j) => (j === i ? { ...l, ...next } : l)) });
    const cleared = Object.fromEntries(clear.map((k) => [k, undefined]));
    setErrors({ ...errors, lines: errors.lines.map((e, j) => (j === i ? { ...e, ...cleared } : e)) });
  };
  const lineError = (i: number, k: keyof FormErrors['lines'][number]) => {
    const key = errors.lines[i]?.[k];
    return key ? t(key) : undefined;
  };

  const run = async (fn: () => unknown) => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    setMessage(null);
    try {
      await fn();
    } catch (err) {
      setError(err);
      if (draftId && err instanceof ApiError && err.code === 'draft_not_found') onDraftGone(draftId);
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };

  const book = (e: FormEvent) => {
    e.preventDefault();
    if (sending.current || locked) return;
    const found = validate(form, today, catMap, account);
    setErrors(found);
    if (hasErrors(found)) {
      focusFirstError(formRef.current);
      return;
    }
    void run(async () => {
      const answer = await api.book(bookBody(form, catMap, account, draftId ?? undefined));
      await Promise.all([
        qc.invalidateQueries({ queryKey: keys.entries }),
        qc.invalidateQueries({ queryKey: keys.drafts }),
        qc.invalidateQueries({ queryKey: keys.overview }),
      ]);
      onBooked(answer.entries);
    });
  };

  const saveDraft = () => {
    void run(async () => {
      const payload = draftPayload(form, catMap, account);
      const saved = draftId ? await api.updateDraft(draftId, form.accountId, payload) : await api.createDraft(form.accountId, payload);
      await qc.invalidateQueries({ queryKey: keys.drafts });
      onDraftSaved(saved);
      setMessage(t('drafts.saved', { date: formatDay(saved.expires_on, lang) }));
    });
  };

  const setKind = (kind: BookForm['kind']) => {
    change({
      kind,
      lines: form.lines.map((l) => {
        const c = catMap.get(l.categoryId);
        return c && kind !== 'TRANSFER' && fits(c, kind) ? l : { ...l, categoryId: '' };
      }),
    });
    setErrors({ lines: [] });
  };

  const lineFields = (l: FormLine, i: number, suffix?: string) => (
    <>
      <Field label={t('form.amount')} suffix={suffix} error={lineError(i, 'amount')}>
        <Input inputMode="decimal" autoComplete="off" value={l.amount} onChange={(e) => changeLine(i, { amount: e.target.value }, ['amount'])} />
      </Field>
      {!transfer && (
        <>
          <Field label={t('form.category')} suffix={suffix} error={lineError(i, 'category')}>
            <Select
              value={l.categoryId}
              onChange={(e) => changeLine(i, { categoryId: e.target.value }, ['category', 'area'])}
            >
              <option value="">{t('form.categoryChoose')}</option>
              {offered.map((c) => (
                <option key={c.id} value={c.id}>
                  {categoryName(c, lang)}
                </option>
              ))}
            </Select>
          </Field>
          <AreaChip
            value={lineArea(l, catMap, account)}
            suffix={suffix}
            error={lineError(i, 'area')}
            onChange={(area) => changeLine(i, { area }, ['area'])}
          />
          <Field label={t('form.costCenter')} suffix={suffix}>
            <Select value={l.costCenterId} onChange={(e) => changeLine(i, { costCenterId: e.target.value })}>
              <option value="">{t('form.costCenterNone')}</option>
              {costCenters.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
          </Field>
        </>
      )}
    </>
  );

  return (
    <form ref={formRef} noValidate onSubmit={book} className="flex max-w-xl flex-col gap-4">
      <fieldset className="flex flex-col gap-2">
        <legend className="text-label-large mb-1">{t('form.kind')}</legend>
        <div className="flex flex-wrap gap-2">
          {BOOK_KINDS.map((k) => (
            <label
              key={k}
              className={cn(
                'text-label-large border-outline inline-flex min-h-12 cursor-pointer items-center gap-2 rounded-small border px-4 has-[:focus-visible]:outline-3 has-[:focus-visible]:outline-ring',
                form.kind === k ? 'bg-secondary-container text-on-secondary-container border-transparent' : '',
              )}
            >
              <input type="radio" name="kind" className="accent-primary size-5" checked={form.kind === k} onChange={() => setKind(k)} />
              {t(`form.kindName.${k}`)}
            </label>
          ))}
        </div>
      </fieldset>
      <Field label={transfer ? t('form.fromAccount') : t('form.account')}>
        <Select
          value={form.accountId}
          onChange={(e) => change({ accountId: e.target.value, toAccountId: form.toAccountId === e.target.value ? '' : form.toAccountId })}
        >
          {accounts.map((a) => (
            <option key={a.id} value={a.id}>
              {t('ledger.accountChip', { code: a.code, name: a.name })}
            </option>
          ))}
        </Select>
      </Field>
      {transfer && (
        <Field
          label={t('form.toAccount')}
          hint={foreignTo && form.toAccountId === '' ? t('book.toForeign') : undefined}
          error={errors.toAccount ? t(errors.toAccount) : undefined}
        >
          <Select
            value={form.toAccountId}
            onChange={(e) => {
              change({ toAccountId: e.target.value });
              setErrors({ ...errors, toAccount: undefined });
            }}
          >
            <option value="">{t('form.toAccountChoose')}</option>
            {accounts
              .filter((a) => a.id !== form.accountId)
              .map((a) => (
                <option key={a.id} value={a.id}>
                  {t('ledger.accountChip', { code: a.code, name: a.name })}
                </option>
              ))}
          </Select>
        </Field>
      )}
      <Field label={t('form.day')} error={errors.bookedOn ? t(errors.bookedOn) : undefined}>
        <Input
          type="date"
          max={today}
          value={form.bookedOn}
          onChange={(e) => {
            change({ bookedOn: e.target.value });
            setErrors({ ...errors, bookedOn: undefined });
          }}
        />
      </Field>
      {!form.split && lineFields(form.lines[0]!, 0)}
      <Field label={t('form.text')} hint={t('form.textHint')} error={errors.text ? t(errors.text, { max: MAX_TEXT }) : undefined}>
        <Input
          value={form.text}
          maxLength={MAX_TEXT}
          autoComplete="off"
          onChange={(e) => {
            change({ text: e.target.value });
            setErrors({ ...errors, text: undefined });
          }}
        />
      </Field>
      {!transfer && <HelpLink href="/hilfe/finanzen#bereich" label={t('area.help')} className="-ms-3 self-start" />}
      {!transfer && !form.split && (
        <Button type="button" variant="outline" className="self-start" onClick={() => change({ split: true, lines: [form.lines[0]!, emptyLine()] })}>
          {t('form.split')}
        </Button>
      )}
      {!transfer && form.split && (
        <section aria-labelledby="split-title" className="flex flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 id="split-title" className="text-title-medium">
              {t('form.lines')}
            </h2>
            <p aria-live="polite" className="text-title-medium tabular-nums">
              {t('form.total', { amount: formatCents(total(form), lang) })}
            </p>
          </div>
          <ol className="flex flex-col gap-3">
            {lines.map((l, i) => (
              <li key={l.key} className="bg-surface-container-low border-outline-variant flex flex-col gap-3 rounded-medium border p-4">
                <div className="flex items-center justify-between gap-2">
                  <h3 className="text-title-small">{t('form.line', { n: i + 1 })}</h3>
                  {lines.length > 2 && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={t('form.removeLine', { n: i + 1 })}
                      onClick={() => {
                        change({ lines: form.lines.filter((_, j) => j !== i) });
                        setErrors({ ...errors, lines: errors.lines.filter((_, j) => j !== i) });
                      }}
                    >
                      <Trash2 aria-hidden="true" />
                    </Button>
                  )}
                </div>
                {lineFields(l, i, t('form.lineSuffix', { n: i + 1 }))}
              </li>
            ))}
          </ol>
          {errors.total && <p className="text-body-small text-error">{t(errors.total, { max: MAX_LINES })}</p>}
          <div className="flex flex-wrap gap-2">
            <Button
              type="button"
              variant="outline"
              disabled={lines.length >= MAX_LINES}
              aria-describedby={lines.length >= MAX_LINES ? 'lines-full' : undefined}
              onClick={() => change({ lines: [...form.lines, emptyLine()] })}
            >
              <Plus aria-hidden="true" />
              {t('form.addLine')}
            </Button>
            <Button type="button" variant="ghost" onClick={() => change({ split: false, lines: form.lines.slice(0, 1) })}>
              {t('form.unsplit')}
            </Button>
          </div>
          {lines.length >= MAX_LINES && (
            <p id="lines-full" className="text-body-small text-on-surface-variant">
              {t('form.linesFull', { max: MAX_LINES })}
            </p>
          )}
        </section>
      )}
      {locked && (
        <Alert role="status" variant="destructive">
          <AlertDescription>{t('book.locked')}</AlertDescription>
        </Alert>
      )}
      <ChangeError error={error} />
      <Message text={message} />
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={busy || !online || locked} aria-describedby={locked ? LOCK_NOTE_ID : undefined}>
          {draftId ? t('book.submitDraft') : t('book.submit')}
        </Button>
        <Button type="button" variant="outline" disabled={busy || !online} onClick={saveDraft}>
          {t('drafts.save')}
        </Button>
      </div>
    </form>
  );
}

/** After 201: the numbers large, to write on the paper receipt. */
function Booked({ entries, onNext }: { entries: Entry[]; onNext: () => void }) {
  const { t, i18n } = useTranslation();
  const first = entries[0]!;
  return (
    <>
      <PageHeader title={t('book.done')} help={HELP} />
      <section aria-labelledby="booked-numbers" className="bg-primary-container text-on-primary-container flex flex-col gap-3 rounded-large p-4">
        <p id="booked-numbers" className="text-body-large">
          {t(entries.length > 1 ? 'book.numbersPair' : 'book.number')}
        </p>
        <ul className="flex flex-col gap-2">
          {entries.map((e) => (
            <li key={e.id} className="flex flex-col">
              {entries.length > 1 && <span className="text-label-large">{t(`ledger.kind.${e.kind}`)}</span>}
              <span className="text-display-small break-all tabular-nums">{e.doc_no}</span>
            </li>
          ))}
        </ul>
        <p className="text-body-medium">
          {t('book.summary', { date: formatDay(first.booked_on, i18n.language), amount: formatCents(first.amount_cents, i18n.language) })}
        </p>
      </section>
      <div className="flex flex-wrap gap-2">
        <Button onClick={onNext}>{t('book.next')}</Button>
        <Button asChild variant="outline">
          <Link to={`/?account=${encodeURIComponent(first.account_id)}&year=${first.year}`}>{t('book.toLedger')}</Link>
        </Button>
      </div>
    </>
  );
}
