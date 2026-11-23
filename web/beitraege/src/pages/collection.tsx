import { useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useSearchParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { keys, useCollection } from '@/api/hooks';
import { CollectionStateBadge, PageMessage, RestoreBanner } from '@/components/collect';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading, NotFoundPage, statusOf } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { saveFile } from '@/lib/files';
import { formatDay, formatTime } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { usePermissions } from '@/lib/rights';
import type { Collection } from '@/types';

type Step = 'file' | 'SUBMITTED' | 'DISCARDED';

/** The name of the file for the bank: no personal data, only the day. */
export function fileName(c: Collection): string {
  return `lastschrift-${c.collection_date}.xml`;
}

/** /collection?id=: one collection with its debits; while CREATED and with beitraege.einziehen the file and the next state. */
export function CollectionPage() {
  const [params] = useSearchParams();
  const id = params.get('id') ?? '';
  if (!id) return <NotFoundPage />;
  return <CollectionView key={id} id={id} />;
}

function CollectionView({ id }: { id: string }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const qc = useQueryClient();
  const location = useLocation();
  const collection = useCollection(id);
  const [step, setStep] = useState<Step | null>(null);
  const [busy, setBusy] = useState(false);
  const sending = useRef(false);
  const [message, setMessage] = useState<{ text?: string; error?: unknown } | null>(
    (location.state as { created?: boolean } | null)?.created ? { text: t('collections.created') } : null,
  );

  const header = (
    <PageHeader
      title={collection.data ? t('collection.titleDay', { day: formatDay(collection.data.collection_date, lang) }) : t('collection.title')}
      crumbs={[{ label: t('collections.title'), to: '/collections' }, { label: t('collection.title') }]}
      help="/hilfe/beitraege#einzug"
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
  const failed = (e: unknown) => {
    setMessage({ error: e });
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
        await api.collectionState(id, s);
        setMessage({ text: t(s === 'SUBMITTED' ? 'collection.submittedDone' : 'collection.discardedDone') });
        await reload();
      }
    } catch (e) {
      failed(e);
    } finally {
      sending.current = false;
      setBusy(false);
      setStep(null);
    }
  };

  const questions: Record<Step, { title: string; text: string; confirm: string; tone: 'default' | 'destructive' }> = {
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
  };
  const q = step ? questions[step] : null;
  const actionable = may.collect && c.state === 'CREATED';

  return (
    <div className="flex flex-col gap-4">
      {header}
      <RestoreBanner />
      {message && <PageMessage error={message.error} text={message.text} />}
      <section aria-label={t('collection.details')} className="bg-surface-container-low border-outline-variant rounded-medium border p-4">
        <dl className="text-body-medium grid grid-cols-2 gap-x-4 gap-y-1 sm:max-w-xl">
          <dt className="text-on-surface-variant">{t('collections.col.state')}</dt>
          <dd className="text-end">
            <CollectionStateBadge state={c.state} />
          </dd>
          <dt className="text-on-surface-variant">{t('collections.col.date')}</dt>
          <dd className="text-end">{day}</dd>
          <dt className="text-on-surface-variant">{t('collections.col.count')}</dt>
          <dd className="text-end tabular-nums">{c.nb_of_txs}</dd>
          <dt className="text-on-surface-variant">{t('collections.col.total')}</dt>
          <dd className="text-title-medium text-end tabular-nums">{total}</dd>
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

      <section aria-labelledby="collection-items" className="flex flex-col gap-2">
        <h2 id="collection-items" className="text-title-large">
          {t('collection.items')}
        </h2>
        {(c.items ?? []).length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('collection.noItems')}</p>
        ) : (
          <ul className="flex flex-col gap-1">
            {(c.items ?? []).map((it) => (
              <li key={it.id} className="text-body-medium flex flex-wrap justify-between gap-2 sm:max-w-xl">
                <span>{t('collection.itemLine', { reference: it.mandate_reference, iban: it.iban })}</span>
                <span className="tabular-nums">{formatCents(it.amount_cents, lang)}</span>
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
        />
      )}
    </div>
  );
}
