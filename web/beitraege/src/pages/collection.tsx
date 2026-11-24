import { useQueryClient } from '@tanstack/react-query';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useSearchParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { keys, useCollection, useMe, useSettings } from '@/api/hooks';
import { CollectionStateBadge, PageMessage, RestoreBanner } from '@/components/collect';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Modal } from '@/components/modal';
import { HelpLink, PageHeader } from '@/components/page';
import { ReturnDialog, returnReasonText } from '@/components/return-dialog';
import { Empty, ErrorView, Loading, NotFoundPage, statusOf } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { saveFile } from '@/lib/files';
import { formatDay, formatTime } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/rights';
import type { Collection, CollectionItem } from '@/types';

type Step = 'file' | 'SUBMITTED' | 'DISCARDED' | 'BOOKED' | 'REJECTED';

/** The name of the file for the bank: no personal data, only the day. */
export function fileName(c: Collection): string {
  return `lastschrift-${c.collection_date}.xml`;
}

/**
 * /collection?id=: one collection with its debits. With beitraege.einziehen,
 * while CREATED the file and "submitted" or "discarded"; while SUBMITTED
 * "booked" (from the collection day on) or "rejected by the bank"; once
 * BOOKED a return per item.
 */
export function CollectionPage() {
  const [params] = useSearchParams();
  const id = params.get('id') ?? '';
  if (!id) return <NotFoundPage />;
  return <CollectionView key={id} id={id} />;
}

const DONE: Record<'SUBMITTED' | 'DISCARDED' | 'BOOKED' | 'REJECTED', string> = {
  SUBMITTED: 'collection.submittedDone',
  DISCARDED: 'collection.discardedDone',
  BOOKED: 'collection.bookDone',
  REJECTED: 'collection.rejectDone',
};

function CollectionView({ id }: { id: string }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const qc = useQueryClient();
  const location = useLocation();
  const collection = useCollection(id);
  const me = useMe();
  const settings = useSettings();
  const [step, setStep] = useState<Step | null>(null);
  const [returning, setReturning] = useState<CollectionItem | null>(null);
  const [busy, setBusy] = useState(false);
  const sending = useRef(false);
  const [message, setMessage] = useState<{ text?: string; error?: unknown; context?: string } | null>(
    (location.state as { created?: boolean } | null)?.created ? { text: t('collections.created') } : null,
  );

  const header = (
    <PageHeader
      title={collection.data ? t('collection.titleDay', { day: formatDay(collection.data.collection_date, lang) }) : t('collection.title')}
      crumbs={[{ label: t('collections.title'), to: '/collections' }, { label: t('collection.title') }]}
      help="/hilfe/beitraege-einzug#einzug"
    />
  );
  if (collection.isError && statusOf(collection.error) === 404) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <Empty title={t('collection.notFound')} />
      </div>
    );
  }
  if (collection.isError) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <ErrorView error={collection.error} retry={() => void collection.refetch()} />
      </div>
    );
  }
  if (!collection.data) {
    return (
      <div className="flex flex-col gap-4">
        {header}
        <Loading />
      </div>
    );
  }

  const c = collection.data;
  const day = formatDay(c.collection_date, lang);
  const total = formatCents(c.ctrl_sum_cents, lang);
  const reload = () => Promise.all([qc.invalidateQueries({ queryKey: keys.collection(id) }), qc.invalidateQueries({ queryKey: keys.collections })]);
  const failed = (e: unknown, context?: string) => {
    setMessage({ error: e, context });
    if (e instanceof ApiError && (e.code === 'invalid_transition' || e.code === 'invalid_state')) void reload();
    if (e instanceof ApiError && e.code === 'restore_unconfirmed') void qc.invalidateQueries({ queryKey: keys.settings });
  };

  const run = async (s: Step) => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setMessage(null);
    try {
      if (s === 'file') {
        const file = await api.collectionFile(id);
        saveFile(file, fileName(c));
        setMessage({ text: t('collection.downloaded', { name: fileName(c), hash: c.file_sha256_prefix, compare: t('collections.compareHash') }) });
      } else {
        if (s === 'REJECTED') await api.rejectCollection(id);
        else await api.collectionState(id, s);
        setMessage({ text: t(DONE[s]) });
        await reload();
      }
    } catch (e) {
      failed(e, s === 'REJECTED' ? 'statement_checked' : undefined);
    } finally {
      sending.current = false;
      setBusy(false);
      setStep(null);
    }
  };

  const questions: Record<Exclude<Step, 'REJECTED'>, { title: string; text: string; confirm: string; tone: 'default' | 'destructive' }> = {
    file: {
      title: t('collection.fileTitle'),
      text: t('collection.fileText', { day, count: c.nb_of_txs, total }),
      confirm: t('collection.fileConfirm'),
      tone: 'default',
    },
    SUBMITTED: {
      title: t('collection.submitTitle'),
      text: t('collection.submitText', { day, count: c.nb_of_txs, total }),
      confirm: t('collection.submitConfirm'),
      tone: 'default',
    },
    DISCARDED: {
      title: t('collection.discardTitle'),
      text: t('collection.discardText', { day, count: c.nb_of_txs, total }),
      confirm: t('collection.discardConfirm'),
      tone: 'destructive',
    },
    BOOKED: {
      title: t('collection.bookTitle'),
      text: t('collection.bookText', { day, count: c.nb_of_txs, total }),
      confirm: t('collection.bookConfirm'),
      tone: 'default',
    },
  };
  const q = step && step !== 'REJECTED' ? questions[step] : null;
  const actionable = may.collect && c.state === 'CREATED';
  const closable = may.collect && c.state === 'SUBMITTED';
  const today = me.data?.today ?? '';
  const due = today !== '' && c.collection_date <= today;
  const returnable = may.collect && c.state === 'BOOKED' && today !== '';
  const lockedId = 'collection-close-locked';
  const closeDescribedBy = (own?: string) => [own, locked ? lockedId : undefined].filter(Boolean).join(' ') || undefined;
  const locked = settings.data?.restore?.locked ?? false;
  const booked = c.state === 'BOOKED' ? (c.booked_cents ?? 0) : null;

  return (
    <div className="flex flex-col gap-4">
      {header}
      <RestoreBanner />
      {message && <PageMessage error={message.error} text={message.text} context={message.context} />}
      <section aria-label={t('collection.details')} className="bg-surface-container-low border-outline-variant rounded-medium border p-4">
        <dl className="text-body-medium grid grid-cols-2 gap-x-4 gap-y-1 sm:max-w-xl">
          <dt className="text-on-surface-variant">{t('collections.col.state')}</dt>
          <dd className="text-end">
            <CollectionStateBadge state={c.state} />
          </dd>
        </dl>
        {c.state === 'REJECTED' && <p className="text-body-medium my-2">{t('collection.rejectedHint')}</p>}
        {booked !== null && booked !== c.ctrl_sum_cents && <p className="text-body-medium text-error my-2">{t('collection.bookedDiffers')}</p>}
        {returnable && (
          <p className="text-body-medium my-2">
            {t('collection.bookedHint')} <HelpLink href="/hilfe/beitraege-einzug#ruecklastschrift" label={t('returns.help')} className="-ms-3" />
          </p>
        )}
        <dl className="text-body-medium grid grid-cols-2 gap-x-4 gap-y-1 sm:max-w-xl">
          <dt className="text-on-surface-variant">{t('collections.col.date')}</dt>
          <dd className="text-end">{day}</dd>
          <dt className="text-on-surface-variant">{t('collections.col.count')}</dt>
          <dd className="text-end tabular-nums">{c.nb_of_txs}</dd>
          <dt className="text-on-surface-variant">{t('collections.col.total')}</dt>
          <dd className="text-title-medium text-end tabular-nums">{total}</dd>
          {booked !== null && (
            <>
              <dt className="text-on-surface-variant">{t('collection.booked')}</dt>
              <dd className="text-title-medium text-end tabular-nums">{formatCents(booked, lang)}</dd>
            </>
          )}
          <dt className="text-on-surface-variant">{t('collections.col.account')}</dt>
          <dd className="text-end font-mono">{c.creditor_iban}</dd>
          <dt className="text-on-surface-variant">{t('collection.createdAt')}</dt>
          <dd className="text-end">{formatTime(c.created_at, lang)}</dd>
          <dt className="text-on-surface-variant">{t('collection.hash')}</dt>
          <dd className="text-end font-mono break-all">{c.file_sha256_prefix}</dd>
        </dl>
        <p className="text-body-small text-on-surface-variant mt-2">{t('collections.compareHash')}</p>
      </section>

      {actionable && (
        <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap">
          <Button className="w-full sm:w-auto" disabled={busy} onClick={() => setStep('file')}>
            {t('collection.download')}
          </Button>
          <Button variant="outline" className="w-full sm:w-auto" disabled={busy} onClick={() => setStep('SUBMITTED')}>
            {t('collection.submit')}
          </Button>
          <Button variant="outline" className="text-error border-error hover:bg-error/8 w-full sm:w-auto" disabled={busy} onClick={() => setStep('DISCARDED')}>
            {t('collection.discard')}
          </Button>
        </div>
      )}

      {closable && (
        <div className="flex flex-col gap-2">
          {locked && (
            <p id={lockedId} className="text-body-medium text-on-surface-variant">
              {t('collection.closeLocked')}
            </p>
          )}
          <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-start">
            <div className="flex flex-col gap-1">
              <Button className="w-full sm:w-auto" disabled={busy || locked || !due} aria-describedby={closeDescribedBy(today !== '' && !due ? 'collection-book-from' : undefined)} onClick={() => setStep('BOOKED')}>
                {t('collection.book')}
              </Button>
              {today !== '' && !due && (
                <p id="collection-book-from" className="text-body-small text-on-surface-variant">
                  {t('collection.bookFrom', { day })}
                </p>
              )}
            </div>
            <Button
              variant="outline"
              className="text-error border-error hover:bg-error/8 w-full sm:w-auto"
              disabled={busy || locked}
              aria-describedby={closeDescribedBy()}
              onClick={() => setStep('REJECTED')}
            >
              {t('collection.reject')}
            </Button>
          </div>
        </div>
      )}

      <section aria-labelledby="collection-items" className="flex flex-col gap-2">
        <h2 id="collection-items" className="text-title-large">
          {t('collection.items')}
        </h2>
        {(c.items ?? []).length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('collection.noItems')}</p>
        ) : (
          <ul className="flex flex-col gap-1">
            {(c.items ?? []).map((it) => (
              <li key={it.id} className="text-body-medium flex flex-col gap-1 sm:max-w-xl">
                <span className="flex flex-wrap justify-between gap-2">
                  <span>{t('collection.itemLine', { reference: it.mandate_reference, iban: it.iban })}</span>
                  <span className="tabular-nums">{formatCents(it.amount_cents, lang)}</span>
                </span>
                {it.returned && (
                  <span className="text-on-surface-variant">
                    {t('returns.returnedLine', { day: formatDay(it.returned.returned_on, lang), ...returnReasonText(t, it.returned.reason) })}
                  </span>
                )}
                {returnable && !it.returned && (
                  <Button
                    variant="outline"
                    className="w-full sm:w-auto sm:self-start"
                    aria-label={t('returns.openLabel', { reference: it.mandate_reference })}
                    onClick={() => {
                      setMessage(null);
                      setReturning(it);
                    }}
                  >
                    {t('returns.open')}
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>

      {q && step && (
        <ConfirmDialog
          open
          title={q.title}
          text={q.text}
          confirm={q.confirm}
          tone={q.tone}
          busy={busy}
          onConfirm={() => void run(step)}
          onCancel={() => setStep(null)}
        >
          {step === 'BOOKED' && (
            <p className="mb-4">
              <HelpLink href="/hilfe/beitraege-einzug#buchen" className="-ms-3" />
            </p>
          )}
        </ConfirmDialog>
      )}
      {returning && (
        <ReturnDialog
          item={returning}
          collectionDate={c.collection_date}
          today={today}
          onDone={(withFee) => {
            setReturning(null);
            setMessage({ text: t(withFee ? 'returns.doneFee' : 'returns.done') });
          }}
          onConflict={() => void reload()}
          onClose={() => setReturning(null)}
        />
      )}
      {step === 'REJECTED' && (
        <RejectDialog text={t('collection.rejectText', { day, count: c.nb_of_txs, total })} busy={busy} onConfirm={() => void run('REJECTED')} onCancel={() => setStep(null)} />
      )}
    </div>
  );
}

/** "Von der Bank zurückgewiesen": only with the box that the bank statement shows nothing debited. */
function RejectDialog({ text, busy, onConfirm, onCancel }: { text: string; busy: boolean; onConfirm: () => void; onCancel: () => void }) {
  const { t } = useTranslation();
  const online = useOnline();
  const id = useId();
  const [checked, setChecked] = useState(false);
  return (
    <Modal open labelledBy={`${id}-title`} describedBy={`${id}-text`} onClose={onCancel}>
      <div className="flex flex-col gap-4">
        <h2 id={`${id}-title`} className="text-headline-small">
          {t('collection.rejectTitle')}
        </h2>
        <p id={`${id}-text`} className="text-body-medium text-on-surface-variant">
          {text}
        </p>
        <label className="text-body-large flex min-h-12 items-start gap-3">
          <input type="checkbox" className="accent-primary mt-1 size-5 shrink-0" checked={checked} onChange={(e) => setChecked(e.target.checked)} data-autofocus />
          <span>{t('collection.rejectChecked')}</span>
        </label>
        <p>
          <HelpLink href="/hilfe/beitraege-einzug#zurueckweisen" className="-ms-3" />
        </p>
        {!online && (
          <p id={`${id}-offline`} className="text-body-medium text-on-surface-variant">
            {t('collect.offline')}
          </p>
        )}
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="ghost" onClick={onCancel}>
            {t('action.cancel')}
          </Button>
          <Button type="button" variant="destructive" onClick={onConfirm} disabled={!checked || busy || !online} aria-describedby={online ? undefined : `${id}-offline`}>
            {t('collection.rejectConfirm')}
          </Button>
        </div>
      </div>
    </Modal>
  );
}
