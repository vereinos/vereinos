import { useQueryClient } from '@tanstack/react-query';
import { TriangleAlert } from 'lucide-react';
import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { openPrintout } from '@vereinos/ui/lib/printout';
import { keys, useCollectionPreview, useFeeTypes, useMe, useMembers } from '@/api/hooks';
import { PageMessage, RestoreBanner } from '@/components/collect';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field } from '@/components/field';
import { HelpLink, PageHeader } from '@/components/page';
import { returnReasonText } from '@/components/return-dialog';
import { ErrorView, Loading, NoAccessPage } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { saveFile } from '@/lib/files';
import { formatDay, formatTime } from '@/lib/format';
import { collectionBounds, inDays } from '@/lib/limits';
import { nameOf } from '@/lib/members';
import { formatCents } from '@/lib/money';
import { useOnline } from '@/lib/online';
import { periodLabel } from '@/lib/period';
import { usePermissions } from '@/lib/rights';
import { type CollectionPreview, PRINT_LANGS, type PrintLang, type RecollectItem } from '@/types';

/** How many skipped charges the preview lists before "and n more". */
const SKIPPED_SHOWN = 50;

/**
 * A new collection, as the charge run: the preview of a day (the earliest
 * by default), then a confirmation naming day, count and sum. A changed
 * creditor must be checked first; the server takes the collection only
 * with exactly that change confirmed (409 creditor_unconfirmed loads the
 * preview anew with the box empty). Returned items are collected again
 * only when ticked; each change loads the preview with them, so count and
 * sum fit (409 recollect_invalid clears the ticks and says so). The list
 * of pre-notifications (print or CSV) takes the day of the preview and
 * exactly the ticked items.
 */
export function CollectionNewPage() {
  const may = usePermissions();
  if (!may.collect) return <NoAccessPage />;
  return <NewCollection />;
}

function NewCollection() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const navigate = useNavigate();
  const qc = useQueryClient();
  const me = useMe();
  const members = useMembers();
  const feeTypes = useFeeTypes();
  const [typed, setTyped] = useState('');
  const [queried, setQueried] = useState('');
  const [dateProblem, setDateProblem] = useState<string | undefined>();
  const [confirmed, setConfirmed] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const sending = useRef(false);
  const [error, setError] = useState<unknown>(null);
  const [recollect, setRecollect] = useState<string[]>([]);
  const preview = useCollectionPreview(queried, recollect, true);
  const feeTypeNames = useMemo(() => new Map((feeTypes.data ?? []).map((f) => [f.id, f.name])), [feeTypes.data]);
  const [earliest, setEarliest] = useState('');

  useEffect(() => {
    if (!preview.data) return;
    setEarliest(preview.data.earliest_date);
    if (typed === '') setTyped(preview.data.collection_date);
    // Every new preview needs its own check of a creditor change.
    setConfirmed(false);
  }, [preview.data, preview.dataUpdatedAt]);

  // A ticked item no longer allowed (another day, a change elsewhere): start again without ticks.
  const recollectGone = preview.isError && preview.error instanceof ApiError && preview.error.code === 'recollect_invalid';
  useEffect(() => {
    if (!recollectGone) return;
    setError(preview.error);
    setRecollect([]);
  }, [recollectGone, preview.error]);

  const today = me.data?.today ?? '';
  const bounds = earliest && today ? collectionBounds(earliest, today) : null;
  const range = bounds ? { min: formatDay(bounds.min, lang), max: formatDay(bounds.max, lang) } : null;
  const badDay = preview.isError && preview.error instanceof ApiError && preview.error.code === 'invalid' && queried !== '';
  const fieldError = dateProblem ?? (badDay ? t('error.invalidCollectionDate') : undefined);
  const pv: CollectionPreview | undefined = preview.isError ? undefined : preview.data;

  const tick = (id: string, on: boolean) => {
    setError(null);
    setRecollect((r) => (on ? [...r, id] : r.filter((x) => x !== id)));
  };

  const choose = (day: string) => {
    setTyped(day);
    setError(null);
    if (bounds && inDays(day, bounds)) {
      setDateProblem(undefined);
      // Ticks belong to the preview of one day.
      if (day !== queried) setRecollect([]);
      setQueried(day);
    } else {
      setDateProblem(range ? t('form.dayRange', range) : t('form.dayInvalid'));
    }
  };

  const create = async (p: CollectionPreview) => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    try {
      const c = await api.createCollection({
        collection_date: p.collection_date,
        ...(p.creditor_change ? { creditor_confirmed_at: p.creditor_change.changed_at } : {}),
        ...(recollect.length > 0 ? { recollect_item_ids: recollect } : {}),
      });
      await qc.invalidateQueries({ queryKey: keys.collections });
      void navigate(`/collection?id=${encodeURIComponent(c.id)}`, { state: { created: true } });
    } catch (e) {
      sending.current = false;
      setBusy(false);
      setConfirming(false);
      setError(e);
      if (e instanceof ApiError && (e.code === 'creditor_unconfirmed' || e.code === 'restore_unconfirmed')) {
        setConfirmed(false);
        void preview.refetch();
        void qc.invalidateQueries({ queryKey: keys.settings });
      }
      if (e instanceof ApiError && e.code === 'recollect_invalid') {
        setRecollect([]);
        void preview.refetch();
      }
    }
  };

  const header = (
    <PageHeader
      title={t('collections.newTitle')}
      crumbs={[{ label: t('collections.title'), to: '/collections' }, { label: t('collections.newTitle') }]}
      subtitle={t('collections.newIntro')}
      help="/hilfe/beitraege-einzug#einzug"
    />
  );

  const failed = !badDay && !recollectGone && preview.isError ? preview.error : members.isError ? members.error : null;
  const blocked = !pv || preview.isPlaceholderData || pv.nb_of_txs === 0 || (pv.creditor_change !== null && !confirmed) || pv.restore_locked || busy;
  const returned = pv?.recollect ?? [];
  const warnings = pv?.prenotice_warnings ?? [];

  return (
    <div className="flex flex-col gap-4">
      {header}
      <RestoreBanner />
      <Field label={t('collections.date')} hint={range ? t('collections.dateHint', range) : undefined} error={fieldError} className="sm:max-w-xs">
        <Input type="date" value={typed} min={bounds?.min} max={bounds?.max} onChange={(e) => choose(e.target.value)} />
      </Field>
      <PageMessage error={error} />
      {failed ? (
        <ErrorView error={failed} retry={() => void Promise.all([preview.refetch(), members.refetch()])} />
      ) : !pv || !members.data ? (
        badDay || recollectGone ? null : <Loading />
      ) : (
        <section aria-labelledby="collection-preview" className="bg-surface-container-low border-outline-variant flex flex-col gap-4 rounded-medium border p-4">
          <h2 id="collection-preview" className="text-title-large">
            {t('collections.previewTitle', { day: formatDay(pv.collection_date, lang) })}
          </h2>
          <dl className="grid grid-cols-2 gap-x-4 gap-y-1 sm:max-w-md">
            <dt className="text-on-surface-variant">{t('collections.col.count')}</dt>
            <dd className="text-title-medium text-end tabular-nums">{pv.nb_of_txs}</dd>
            <dt className="text-on-surface-variant">{t('collections.col.total')}</dt>
            <dd className="text-title-medium text-end tabular-nums">{formatCents(pv.ctrl_sum_cents, lang)}</dd>
            <dt className="text-on-surface-variant">{t('collections.col.account')}</dt>
            <dd className="text-end font-mono">{pv.creditor_iban ?? t('collections.noAccount')}</dd>
          </dl>

          {pv.creditor_change && (
            <div className="border-outline flex flex-col gap-2 rounded-medium border p-3">
              <h3 className="text-title-medium">{t('collections.creditorChangeTitle')}</h3>
              <p className="text-body-medium">
                {t('collections.creditorChangeText', { iban: pv.creditor_change.iban_masked, at: formatTime(pv.creditor_change.changed_at, lang) })}
              </p>
              <label className="text-body-large flex min-h-12 items-start gap-3">
                <input type="checkbox" className="accent-primary mt-1 size-5 shrink-0" checked={confirmed} onChange={(e) => setConfirmed(e.target.checked)} />
                <span>{t('collections.creditorChecked')}</span>
              </label>
            </div>
          )}

          {returned.length > 0 && (
            <fieldset className="border-outline-variant flex flex-col gap-2 rounded-medium border p-3">
              <legend className="text-title-medium px-1">{t('collect.recollectTitle')}</legend>
              <p className="text-body-medium text-on-surface-variant">{t('collect.recollectText')}</p>
              {returned.map((r) => (
                <RecollectBox key={r.id} item={r} checked={recollect.includes(r.id)} disabled={busy} onChange={(on) => tick(r.id, on)} />
              ))}
              <HelpLink href="/hilfe/beitraege-einzug#wiedereinzug" className="-ms-3" />
            </fieldset>
          )}

          {warnings.length > 0 && (
            <div className="border-outline flex flex-col gap-2 rounded-medium border p-3">
              <h3 className="text-title-medium">{t('collect.prenoticeTitle')}</h3>
              <p className="text-body-medium">{t('collect.prenoticeText')}</p>
              <ul className="flex flex-col gap-2">
                {warnings.map((w) => (
                  <li key={w.mandate_id} className="text-body-medium flex items-start gap-2">
                    <TriangleAlert aria-hidden="true" className="text-on-surface-variant mt-0.5 size-5 shrink-0" />
                    <span>
                      <span className="sr-only">{t('collect.prenoticeLabel')}: </span>
                      <Link to={`/mandate?id=${encodeURIComponent(w.mandate_id)}`} className="text-primary underline underline-offset-4">
                        {w.mandate_reference}
                      </Link>
                      {': '}
                      {t(`collect.prenotice.${w.reason}`)}
                    </span>
                  </li>
                ))}
              </ul>
              <HelpLink href="/hilfe/beitraege-einzug#wiedereinzug" className="-ms-3" />
            </div>
          )}

          {pv.nb_of_txs > 0 && (
            <PrenoticeList
              day={pv.collection_date}
              loading={preview.isPlaceholderData}
              recollect={recollect}
              onDone={() => void preview.refetch()}
              onRecollectInvalid={() => setRecollect([])}
            />
          )}

          {pv.items.length > 0 && (
            <div className="flex flex-col gap-2">
              <h3 className="text-title-medium">{t('collections.debits')}</h3>
              <ul className="flex flex-col gap-1">
                {pv.items.map((it) => (
                  <li key={it.mandate_reference} className="text-body-medium flex flex-wrap justify-between gap-2 sm:max-w-xl">
                    <span>{t('collections.debitLine', { reference: it.mandate_reference, iban: it.iban, count: it.charges })}</span>
                    <span className="tabular-nums">{formatCents(it.amount_cents, lang)}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}

          {pv.skipped.length > 0 && (
            <div className="flex flex-col gap-2">
              <h3 className="text-title-medium">{t('collections.skipped', { count: pv.skipped.length })}</h3>
              <ul className="flex flex-col gap-2">
                {pv.skipped.slice(0, SKIPPED_SHOWN).map((s) => (
                  <li key={s.charge_id} className="flex flex-col">
                    <span className="text-body-medium">
                      {t('collections.skippedLine', {
                        name: nameOf(members.byId, s.member) ?? t('member.deleted'),
                        feeType: s.reason === 'return_fee' ? t('returns.feeType') : (feeTypeNames.get(s.fee_type_id) ?? t('charges.unknownFeeType')),
                        period: periodLabel(s.period, t, lang),
                        amount: formatCents(s.open_cents, lang),
                      })}
                    </span>
                    <span className="text-body-small text-on-surface-variant">{t(`collections.skip.${s.reason}`)}</span>
                  </li>
                ))}
              </ul>
              {pv.skipped.length > SKIPPED_SHOWN && (
                <p className="text-body-small text-on-surface-variant">{t('collections.skippedMore', { count: pv.skipped.length - SKIPPED_SHOWN })}</p>
              )}
            </div>
          )}

          {pv.nb_of_txs === 0 ? (
            <p className="text-body-medium text-on-surface-variant">{t('collections.nothing')}</p>
          ) : (
            <div className="flex flex-wrap gap-2">
              <Button onClick={() => setConfirming(true)} disabled={blocked}>
                {t('collections.create')}
              </Button>
              <Button asChild variant="ghost">
                <Link to="/collections">{t('action.cancel')}</Link>
              </Button>
            </div>
          )}
          {pv.creditor_change && !confirmed && pv.nb_of_txs > 0 && <p className="text-body-small text-on-surface-variant">{t('collections.creditorFirst')}</p>}
        </section>
      )}

      {pv && (
        <ConfirmDialog
          open={confirming}
          title={t('collections.confirmTitle')}
          text={t('collections.confirmText', { day: formatDay(pv.collection_date, lang), count: pv.nb_of_txs, total: formatCents(pv.ctrl_sum_cents, lang) })}
          confirm={t('collections.confirm')}
          tone="default"
          busy={busy}
          onConfirm={() => void create(pv)}
          onCancel={() => setConfirming(false)}
        />
      )}
    </div>
  );
}

/** One returned item to tick for collecting it again: reference, amount, code with short text and the day it came back. */
function RecollectBox({ item, checked, disabled, onChange }: { item: RecollectItem; checked: boolean; disabled: boolean; onChange: (on: boolean) => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  return (
    <label className="text-body-large flex min-h-12 items-start gap-3">
      <input type="checkbox" className="accent-primary mt-1 size-5 shrink-0" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
      <span>
        {t('collect.recollectLine', {
          reference: item.mandate_reference,
          amount: formatCents(item.amount_cents, lang),
          day: formatDay(item.returned_on, lang),
          ...returnReasonText(t, item.reason),
        })}
      </span>
    </label>
  );
}

/**
 * "Vorabankündigung": the list of the debits of the preview to print or
 * as CSV for a serial letter, in the language chosen. The server writes
 * a pre-notification per mandate, so the preview is loaded again after.
 * Neither file is kept: the page goes to its window, the CSV to the
 * download, and each object URL is revoked.
 */
function PrenoticeList({
  day,
  loading,
  recollect,
  onDone,
  onRecollectInvalid,
}: {
  day: string;
  /** The preview of the ticks is still loading. */
  loading: boolean;
  recollect: readonly string[];
  onDone: () => void;
  onRecollectInvalid: () => void;
}) {
  const { t, i18n } = useTranslation();
  const online = useOnline();
  const id = useId();
  const [lang, setLang] = useState<PrintLang>(i18n.language === 'en' ? 'en' : 'de');
  const [busy, setBusy] = useState(false);
  const sending = useRef(false);
  const [message, setMessage] = useState<{ error?: unknown; text?: string } | null>(null);

  const send = async (format: 'html' | 'csv') => {
    if (sending.current || !online || loading) return;
    sending.current = true;
    setBusy(true);
    setMessage(null);
    const body = { collection_date: day, format, lang, ...(recollect.length > 0 ? { recollect_item_ids: [...recollect] } : {}) };
    try {
      if (format === 'html') {
        await openPrintout(() => api.prenoticeList(body));
      } else {
        const file = await api.prenoticeList(body);
        saveFile(file.blob, file.name ?? `${lang === 'de' ? 'vorabankuendigung' : 'prenotice'}-${day}.csv`);
      }
      setMessage({ text: t('collect.prenoticeListDone') });
      onDone();
    } catch (e) {
      setMessage({ error: e });
      if (e instanceof ApiError && e.code === 'recollect_invalid') onRecollectInvalid();
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };

  const blockedId = `${id}-blocked`;
  const blocked = !online ? t('collect.offline') : loading ? t('collect.prenoticeListWait') : null;
  const describedBy = blocked ? blockedId : undefined;
  return (
    <section aria-labelledby={`${id}-title`} className="border-outline-variant flex flex-col gap-3 rounded-medium border p-3">
      <h3 id={`${id}-title`} className="text-title-medium">
        {t('collect.prenoticeListTitle')}
      </h3>
      <p className="text-body-medium text-on-surface-variant">
        {recollect.length > 0 ? t('collect.prenoticeListTextRecollect', { count: recollect.length }) : t('collect.prenoticeListText')}
      </p>
      <Field label={t('collect.prenoticeListLang')} className="sm:max-w-xs">
        <Select value={lang} onChange={(e) => setLang(e.target.value as PrintLang)}>
          {PRINT_LANGS.map((l) => (
            <option key={l} value={l}>
              {t(`mandate.lang.${l}`)}
            </option>
          ))}
        </Select>
      </Field>
      <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap">
        <Button variant="outline" className="w-full sm:w-auto" disabled={busy || blocked !== null} aria-describedby={describedBy} onClick={() => void send('html')}>
          {t('collect.prenoticeListPrint')}
        </Button>
        <Button variant="outline" className="w-full sm:w-auto" disabled={busy || blocked !== null} aria-describedby={describedBy} onClick={() => void send('csv')}>
          {t('collect.prenoticeListCSV')}
        </Button>
      </div>
      {blocked && (
        <p id={blockedId} className="text-body-small text-on-surface-variant">
          {blocked}
        </p>
      )}
      <PageMessage error={message?.error} text={message?.text} />
    </section>
  );
}
