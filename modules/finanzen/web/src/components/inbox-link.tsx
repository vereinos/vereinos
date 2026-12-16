import { CircleAlert, Info } from 'lucide-react';
import { type FormEvent, type ReactNode, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useAccounts, useEntry } from '@/api/hooks';
import { formatDay } from '@/lib/format';
import {
  CANDIDATE_TEXT_MAX,
  CANDIDATES_MAX,
  CANDIDATES_PAGE,
  type CandidateQuery,
  candidateQueryOf,
  checkCandidateQuery,
  inboxApi,
  LINK_HELP,
  needsReload,
} from '@/lib/inbox';
import { formatCents } from '@/lib/money';
import { useOnline } from '@/lib/online';
import type { EntryMatch, InboxCandidate, InboxProposal, InboxSource } from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { Field } from './field';
import { InboxError } from './inbox-error';
import { Modal } from './modal';
import { HelpLink } from './page';

/** A link to an entry of the cash book by its account and year. */
export function ToEntry({ docNo, accountId, year }: { docNo: string; accountId: string; year: string | number }) {
  const { t } = useTranslation();
  return (
    <Link to={`/?account=${encodeURIComponent(accountId)}&year=${year}`} className="text-primary text-label-large inline-flex min-h-12 items-center underline underline-offset-4">
      {t('inbox.entry.toEntry', { docNo })}
    </Link>
  );
}

/** A link to an entry known only by its ID: its account and year come from GET /api/entries/{id}. */
export function ToEntryById({ id }: { id: string }) {
  const entry = useEntry(id);
  if (!entry.data) return null;
  return <ToEntry docNo={entry.data.doc_no} accountId={entry.data.account_id} year={entry.data.year} />;
}

/** A link to the card of the source on the inbox page, where its cutoff changes. */
export function ToSource({ module, children }: { module: string; children: ReactNode }) {
  return (
    <Link to={`/inbox#quelle-${encodeURIComponent(module)}`} className="text-primary text-label-large inline-flex min-h-12 items-center underline underline-offset-4">
      {children}
    </Link>
  );
}

/** "Konto K1 · Girokonto" of an account ID, the ID while the accounts load. */
export function useAccountLabel(): (id: string) => string {
  const { t } = useTranslation();
  const accounts = useAccounts(null);
  return (id: string) => {
    const a = (accounts.data?.accounts ?? []).find((x) => x.id === id);
    return a ? t('ledger.accountChip', { code: a.code, name: a.name }) : id;
  };
}

/**
 * The hint that the first booking or link of a source fixes its cutoff,
 * with a link to its card; only while it can still change (cutoff_fixed
 * false). In the booking form and the question before a link.
 */
export function CutoffHint({ source }: { source: InboxSource | undefined }) {
  const { t } = useTranslation();
  if (!source || source.cutoff_fixed) return null;
  return (
    <Alert data-inbox-first-booking="">
      <Info aria-hidden="true" />
      <div className="flex min-w-0 flex-col items-start gap-1">
        <AlertDescription>{t('inbox.link.cutoff')}</AlertDescription>
        <ToSource module={source.module}>{t('inbox.book.checkCutoff')}</ToSource>
      </div>
    </Alert>
  );
}

/** An entry to link: from a search with amount and text, else (line_key, duplicate, reversal) they come from GET /api/entries/{id}. */
type Linkable = EntryMatch & Partial<Pick<InboxCandidate, 'amount_cents' | 'text'>>;

/** Number, account, day, amount and text of an entry, with a link into the cash book. */
export function EntryFacts({ e }: { e: Linkable }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const accountLabel = useAccountLabel();
  const loaded = useEntry(e.amount_cents === undefined ? e.id : null).data;
  const amount = e.amount_cents ?? loaded?.amount_cents;
  const text = e.text ?? loaded?.text;
  return (
    <div className="flex flex-col gap-1 text-body-medium">
      <span className="grid grid-cols-[auto_1fr] gap-x-3">
        <span className="text-on-surface-variant">{t('inbox.duplicate.docNo')}</span>
        <span className="tabular-nums">{e.doc_no}</span>
        <span className="text-on-surface-variant">{t('inbox.duplicate.account')}</span>
        <span className="break-words">{accountLabel(e.account_id)}</span>
        <span className="text-on-surface-variant">{t('inbox.duplicate.day')}</span>
        <span>{formatDay(e.booked_on, lang)}</span>
        {amount !== undefined && (
          <>
            <span className="text-on-surface-variant">{t('inbox.duplicate.amount')}</span>
            <span className="tabular-nums">{formatCents(amount, lang)}</span>
          </>
        )}
        {text !== undefined && (
          <>
            <span className="text-on-surface-variant">{t('inbox.duplicate.entryText')}</span>
            <span className="break-words">{text}</span>
          </>
        )}
      </span>
      <ToEntry docNo={e.doc_no} accountId={e.account_id} year={e.booked_on.slice(0, 4)} />
    </div>
  );
}

/** An entry as a card; with onLink a button "Verknüpfen" (for those who decide). */
export function EntryCard({ e, title, text, onLink }: { e: Linkable; title?: string; text?: string; onLink?: (e: Linkable) => void }) {
  const { t } = useTranslation();
  const online = useOnline();
  return (
    <li className="bg-surface-container rounded-medium flex flex-col items-start gap-2 p-3" data-inbox-candidate={e.doc_no}>
      {title && <h3 className="text-title-small">{title}</h3>}
      {text && <p className="text-body-medium">{text}</p>}
      <EntryFacts e={e} />
      {onLink && (
        <Button variant="outline" className="max-w-full shrink py-2 whitespace-normal" disabled={!online} onClick={() => onLink(e)}>
          {t('inbox.link.linkLabel', { docNo: e.doc_no })}
        </Button>
      )}
    </li>
  );
}

/**
 * The question before a link: first what it means (nothing booked, not
 * to be taken back) and, while the cutoff can still change, that it gets
 * fixed; then the entry. "Verknüpfen" is no destructive button; it sends
 * once with the hash of the shown version. An answer that makes the shown
 * proposal stale closes the question and goes to onFailed (the page loads
 * anew and says why); any other error stays in the question.
 */
export function LinkConfirm({
  p,
  source,
  entry,
  onClose,
  onDone,
  onFailed,
}: {
  p: InboxProposal;
  source: InboxSource | undefined;
  entry: Linkable | null;
  onClose: () => void;
  onDone: (docNo: string) => void;
  onFailed: (e: unknown) => void;
}) {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const sent = useRef(false);
  useEffect(() => setError(null), [entry]);
  const send = async () => {
    if (!entry || sent.current) return;
    sent.current = true;
    setBusy(true);
    setError(null);
    try {
      await inboxApi.match(p.n, p.payload_sha256, entry.id);
      onDone(entry.doc_no);
    } catch (e) {
      if (needsReload(e)) onFailed(e);
      else setError(e);
    } finally {
      sent.current = false;
      setBusy(false);
    }
  };
  return (
    <ConfirmDialog
      open={entry !== null}
      title={t('inbox.link.askTitle')}
      text={t('inbox.link.askText')}
      confirm={t('inbox.link.confirm')}
      tone="default"
      busy={busy}
      hold
      onConfirm={() => void send()}
      onCancel={onClose}
      lead={
        entry && (
          <div className="flex flex-col gap-2" data-inbox-link-hints="">
            <Alert>
              <CircleAlert aria-hidden="true" />
              <AlertDescription>{t('inbox.link.final', { docNo: entry.doc_no })}</AlertDescription>
            </Alert>
            <CutoffHint source={source} />
            <HelpLink href={`${LINK_HELP}#verknuepfen`} label={t('inbox.link.help')} className="-ms-3 self-start" />
          </div>
        )
      }
    >
      {entry && (
        <div className="bg-surface-container rounded-medium mb-4 p-3" data-inbox-link-entry="">
          <EntryFacts e={entry} />
        </div>
      )}
      {error !== null && (
        <div className="mb-4">
          <InboxError error={error} />
        </div>
      )}
    </ConfirmDialog>
  );
}

/**
 * The search for an entry to link, as a dialog (filling a phone): a hint
 * first which entries appear, then Von, Bis and Text (filled with the
 * range the server uses), the results as cards, "Mehr laden" up to 50,
 * and when nothing fits what to do next. It searches once on opening.
 */
export function SearchDialog({ p, open, onClose, onPick }: { p: InboxProposal; open: boolean; onClose: () => void; onPick: (c: InboxCandidate) => void }) {
  const { t, i18n } = useTranslation();
  const online = useOnline();
  const id = useId();
  const [form, setForm] = useState<CandidateQuery>(() => candidateQueryOf(p));
  const [errors, setErrors] = useState<ReturnType<typeof checkCandidateQuery>>({});
  const [result, setResult] = useState<{ query: CandidateQuery; entries: InboxCandidate[]; more: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  // Only the answer to the last search counts; an older one arriving late is dropped.
  const last = useRef(0);
  const run = async (q: CandidateQuery) => {
    const nr = ++last.current;
    setBusy(true);
    setError(null);
    try {
      const got = await inboxApi.candidates(p.n, q);
      if (nr === last.current) setResult({ query: q, entries: got.entries, more: got.more });
    } catch (e) {
      if (nr === last.current) setError(e);
    } finally {
      if (nr === last.current) setBusy(false);
    }
  };
  useEffect(() => {
    if (!open) {
      last.current++;
      return;
    }
    const start = candidateQueryOf(p);
    setForm(start);
    setErrors({});
    setResult(null);
    void run(start);
    // Only opening searches afresh: run and p are new on every render.
  }, [open]);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const found = checkCandidateQuery(form);
    setErrors(found);
    if (Object.keys(found).length === 0) void run({ ...form, q: form.q.trim(), limit: CANDIDATES_PAGE });
  };
  const err = (k: keyof typeof errors) => (errors[k] ? t(errors[k]!) : undefined);
  const more = result && result.more && result.query.limit < CANDIDATES_MAX;
  return (
    <Modal
      open={open}
      labelledBy={`${id}-title`}
      onClose={onClose}
      className="max-medium:m-0 max-medium:h-dvh max-medium:max-h-none max-medium:w-full max-medium:max-w-none max-medium:rounded-none"
    >
      <div className="flex flex-col gap-4" data-inbox-search="">
        <h2 id={`${id}-title`} className="text-headline-small">
          {t('inbox.link.searchTitle')}
        </h2>
        <Alert data-inbox-search-hint="">
          <Info aria-hidden="true" />
          <div className="flex min-w-0 flex-col items-start gap-1">
            <AlertDescription>{t('inbox.link.searchHint', { amount: formatCents(p.amount_cents, i18n.language) })}</AlertDescription>
            <HelpLink href={`${LINK_HELP}#suche`} label={t('inbox.link.help')} className="-ms-3" />
          </div>
        </Alert>
        <form noValidate onSubmit={submit} className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Field label={t('inbox.link.from')} error={err('from')}>
            <Input type="date" value={form.from} onChange={(e) => setForm({ ...form, from: e.target.value })} />
          </Field>
          <Field label={t('inbox.link.to')} error={err('to')}>
            <Input type="date" value={form.to} onChange={(e) => setForm({ ...form, to: e.target.value })} />
          </Field>
          <div className="sm:col-span-2">
            <Field label={t('inbox.link.text')} hint={t('inbox.link.textHint')} error={err('q')}>
              <Input value={form.q} maxLength={CANDIDATE_TEXT_MAX} autoComplete="off" onChange={(e) => setForm({ ...form, q: e.target.value })} />
            </Field>
          </div>
          <div className="flex flex-wrap items-center justify-end gap-2 sm:col-span-2">
            <Button type="button" variant="ghost" onClick={onClose}>
              {t('action.cancel')}
            </Button>
            <Button type="submit" disabled={busy || !online}>
              {t('inbox.link.find')}
            </Button>
          </div>
        </form>
        <InboxError error={error} />
        <div role="status" aria-live="polite" className="flex flex-col gap-3">
          {result && result.entries.length > 0 && (
            <>
              <p className="text-title-small">{t('inbox.link.found', { count: result.entries.length })}</p>
              <ul className="flex flex-col gap-2" data-inbox-results="">
                {result.entries.map((c) => (
                  <EntryCard key={c.id} e={c} onLink={() => onPick(c)} />
                ))}
              </ul>
            </>
          )}
          {result && result.entries.length === 0 && (
            <div className="bg-surface-container-low rounded-medium flex flex-col gap-1 p-4" data-inbox-search-empty="">
              <p className="text-title-small">{t('inbox.link.empty')}</p>
              <p className="text-body-medium text-on-surface-variant">{t('inbox.link.emptyNext')}</p>
            </div>
          )}
          {result && result.more && !more && <p className="text-body-medium text-on-surface-variant">{t('inbox.link.narrow')}</p>}
        </div>
        {more && (
          <Button
            variant="outline"
            className="self-start"
            disabled={busy || !online}
            onClick={() => void run({ ...result.query, limit: Math.min(result.query.limit + CANDIDATES_PAGE, CANDIDATES_MAX) })}
          >
            {t('inbox.link.more')}
          </Button>
        )}
      </div>
    </Modal>
  );
}

/**
 * "Schon gebucht?": for those who decide, above the booking form. First
 * the entry with the line_key of the bank line, then possible duplicates,
 * each with "Verknüpfen"; below "Andere Buchung suchen". A link asks
 * first (LinkConfirm); onFailed gets an answer that makes the proposal
 * stale.
 */
export function LinkSection({
  p,
  source,
  onDone,
  onFailed,
  error,
}: {
  p: InboxProposal;
  source: InboxSource | undefined;
  onDone: (docNo: string) => void;
  onFailed: (e: unknown) => void;
  /** The last refusal of a link, shown here beside the cards. */
  error: unknown;
}) {
  const { t } = useTranslation();
  const online = useOnline();
  const [target, setTarget] = useState<Linkable | null>(null);
  const [searching, setSearching] = useState(false);
  const known = p.proposal.line_key_entry;
  const duplicates = p.proposal.duplicates.filter((d) => d.id !== known?.id);
  return (
    <section aria-labelledby="inbox-link" className="border-outline-variant flex flex-col gap-3 rounded-medium border p-4" data-inbox-link="">
      <div className="flex flex-nowrap items-center gap-1">
        <h2 id="inbox-link" className="text-title-large">
          {t('inbox.link.title')}
        </h2>
        <HelpLink href={`${LINK_HELP}#verknuepfen`} iconOnly label={t('inbox.link.help')} className="shrink-0" />
      </div>
      <p className="text-body-medium">{t('inbox.link.intro')}</p>
      <InboxError error={error} />
      {known && (
        <ul className="flex flex-col gap-2" data-inbox-link-known="">
          <EntryCard e={known} title={t('inbox.link.lineKey')} text={t('inbox.link.lineKeyText')} onLink={setTarget} />
        </ul>
      )}
      {duplicates.length > 0 && (
        <>
          <h3 className="text-title-small">{t('inbox.link.duplicates')}</h3>
          <ul className="flex flex-col gap-2" data-inbox-link-duplicates="">
            {duplicates.map((d) => (
              <EntryCard key={d.id} e={d} onLink={setTarget} />
            ))}
          </ul>
        </>
      )}
      {!known && duplicates.length === 0 && <p className="text-body-medium text-on-surface-variant">{t('inbox.link.none')}</p>}
      <Button variant="outline" className="self-start" disabled={!online} onClick={() => setSearching(true)}>
        {t('inbox.link.search')}
      </Button>
      <SearchDialog
        p={p}
        open={searching}
        onClose={() => setSearching(false)}
        onPick={(c) => {
          setSearching(false);
          setTarget(c);
        }}
      />
      <LinkConfirm
        p={p}
        source={source}
        entry={target}
        onClose={() => setTarget(null)}
        onDone={onDone}
        onFailed={(e) => {
          setTarget(null);
          onFailed(e);
        }}
      />
    </section>
  );
}
