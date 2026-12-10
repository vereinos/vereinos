import { useCallback, useEffect, useState } from 'react';
import { Link, useLocation } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ChevronRight, FilePlus2, Printer } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { Forbidden } from '@/components/forbidden';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import {
  BOARD_SOURCE,
  DELIVER_PATH,
  draftPath,
  getPrintList,
  listDocuments,
  PRINT_LIST_PATH,
  protocolPath,
  readDraft,
  type AdminDelivery,
  type DocumentSummary,
} from '@/lib/inbox-admin';
import { inLang } from '@/lib/notifications';
import { useApiError } from '@/lib/use-api-error';
import type { LeaveState } from './admin-inbox-deliver';
import { Description } from '@/components/description';

export type Load<T> = { state: 'loading' } | { state: 'error' } | { state: 'forbidden' } | { state: 'ready'; value: T };

/** Who delivered: the board, the club (another core sender) or a module by its ID. */
export function useSourceLabel(): (source: string) => string {
  const { t } = useTranslation();
  return useCallback(
    (source: string) =>
      source === BOARD_SOURCE ? t('inboxAdmin.source.board') : source.startsWith('core.') ? t('inboxAdmin.source.core') : source,
    [t],
  );
}

/** "Family, Given", or "Erased member" once the member was erased. */
export function useMemberName(): (d: Pick<AdminDelivery, 'givenName' | 'familyName'>) => string {
  const { t } = useTranslation();
  return useCallback(
    (d) => (d.givenName || d.familyName ? [d.familyName, d.givenName].filter(Boolean).join(', ') : t('inboxAdmin.erased')),
    [t],
  );
}

/** Loads with fn, mapping a 403 to Forbidden and a 401 to the sign-in page. */
export function useLoad<T>(fn: (signal: AbortSignal) => Promise<T>, deps: readonly unknown[]): [Load<T>, () => void, (v: T) => void] {
  const handleError = useApiError();
  const [load, setLoad] = useState<Load<T>>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setLoad({ state: 'loading' });
    fn(controller.signal).then(
      (value) => !controller.signal.aborted && setLoad({ state: 'ready', value }),
      (err: unknown) => {
        if (controller.signal.aborted) return;
        const problem = handleError(err);
        if (problem === 'forbidden') setLoad({ state: 'forbidden' });
        else if (problem !== 'unauthenticated') setLoad({ state: 'error' });
      },
    );
    return () => controller.abort();
    // fn may change with every render; deps say when to load again.
  }, [...deps, attempt, handleError]);
  return [load, () => setAttempt((n) => n + 1), (value: T) => setLoad({ state: 'ready', value })];
}

export function LoadError({ text, onRetry }: { text: string; onRetry: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col items-start gap-2">
      <p role="alert" className="text-body-large text-error">
        {text}
      </p>
      <Button variant="outline" className={wrapButtonClass} onClick={onRetry}>
        {t('inboxAdmin.retry')}
      </Button>
    </div>
  );
}

/**
 * The inbox of the board (/verwaltung/postfach): "Deliver document" at the
 * top, then the print list in short and the documents with their protocol.
 */
export function AdminInboxPage() {
  const { t } = useTranslation();
  const [printList, retryPrintList] = useLoad(getPrintList, []);
  const [docs, retryDocs] = useLoad(listDocuments, []);
  const left = (useLocation().state as Partial<LeaveState> | null)?.draft;
  const [draft] = useState(readDraft);

  if (printList.state === 'forbidden' || docs.state === 'forbidden') return <Forbidden />;

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('inboxAdmin.title')}</PageHeading>
        <Description className="text-body-large text-on-surface-variant">{t('inboxAdmin.intro')}</Description>
      </header>

      <div role="status" aria-live="polite" className="text-body-large empty:hidden">
        {left === 'saved' && draft ? t('inboxAdmin.draft.saved') : left === 'discarded' ? t('inboxAdmin.draft.discarded') : ''}
      </div>

      {draft && (
        <section aria-labelledby="inbox-admin-draft" className="flex flex-col items-start gap-3 rounded-large bg-secondary-container p-4 text-on-secondary-container" data-draft="">
          <h2 id="inbox-admin-draft" className="text-title-large">
            {t('inboxAdmin.draft.title')}
          </h2>
          <p className="text-body-large wrap-anywhere">
            {draft.title.trim() ? t('inboxAdmin.draft.textNamed', { title: draft.title.trim() }) : t('inboxAdmin.draft.text')}
          </p>
          <Button asChild className={wrapButtonClass}>
            <Link to={draftPath(draft)}>{t('inboxAdmin.draft.resume')}</Link>
          </Button>
        </section>
      )}

      <Button asChild variant={draft ? 'outline' : 'default'} className={`self-start ${wrapButtonClass}`}>
        <Link to={DELIVER_PATH}>
          <FilePlus2 aria-hidden="true" />
          {t('inboxAdmin.deliver')}
        </Link>
      </Button>

      <section aria-labelledby="inbox-admin-print" className="flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4">
        <h2 id="inbox-admin-print" className="text-title-large">
          {t('inboxAdmin.printList.title')}
        </h2>
        {printList.state === 'loading' && (
          <p role="status" className="text-body-large">
            {t('inboxAdmin.printList.loading')}
          </p>
        )}
        {printList.state === 'error' && <LoadError text={t('inboxAdmin.printList.loadError')} onRetry={retryPrintList} />}
        {printList.state === 'ready' && (
          <p className="text-body-large">
            {printList.value.length > 0
              ? t('inboxAdmin.printList.open', { count: printList.value.length })
              : t('inboxAdmin.printList.empty')}
          </p>
        )}
        <Button asChild variant="outline" className={wrapButtonClass}>
          <Link to={PRINT_LIST_PATH}>
            <Printer aria-hidden="true" />
            {t('inboxAdmin.printList.toList')}
          </Link>
        </Button>
      </section>

      <section aria-labelledby="inbox-admin-docs" className="flex flex-col gap-3">
        <h2 id="inbox-admin-docs" className="text-title-large">
          {t('inboxAdmin.documents.title')}
        </h2>
        {docs.state === 'loading' && (
          <p role="status" className="text-body-large">
            {t('inboxAdmin.documents.loading')}
          </p>
        )}
        {docs.state === 'error' && <LoadError text={t('inboxAdmin.documents.loadError')} onRetry={retryDocs} />}
        {docs.state === 'ready' && docs.value.length === 0 && (
          <p className="text-body-large text-on-surface-variant">{t('inboxAdmin.documents.empty')}</p>
        )}
        {docs.state === 'ready' && docs.value.length > 0 && (
          <ul className="flex flex-col gap-2">
            {docs.value.map((d) => (
              <li key={d.id}>
                <DocumentRow doc={d} />
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

function DocumentRow({ doc }: { doc: DocumentSummary }) {
  const { t, i18n } = useTranslation();
  const source = useSourceLabel();
  const day = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' });
  return (
    <Link
      to={protocolPath(doc.id)}
      className="flex min-h-12 items-center gap-3 rounded-medium bg-surface-container p-4 text-on-surface hover:bg-surface-container-high focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      <span className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="text-title-medium wrap-anywhere">{inLang(doc.title, i18n.language)}</span>
        <span className="text-body-medium text-on-surface-variant">
          {t('inboxAdmin.documents.meta', { date: day.format(doc.createdAt), source: source(doc.source) })}
        </span>
        <span className="text-body-medium">
          {t('inboxAdmin.documents.counts', {
            count: doc.recipients,
            digital: doc.digital,
            print: doc.print,
            opened: doc.opened,
          })}
          {doc.postalOpen > 0 && ` ${t('inboxAdmin.documents.postalOpen', { count: doc.postalOpen })}`}
        </span>
        <span className="text-label-large text-primary">{t('inboxAdmin.documents.protocol')}</span>
      </span>
      <ChevronRight aria-hidden="true" className="size-6 shrink-0 text-on-surface-variant" />
    </Link>
  );
}

/** The text of an error code of the board API. */
export function useAdminErrorText(): (err: unknown) => string {
  const { t } = useTranslation();
  return useCallback(
    (err: unknown) => {
      if (err instanceof ApiError) {
        switch (err.code) {
          case 'forbidden':
            return t('inboxAdmin.error.forbidden');
          case 'not_listed':
            return t('inboxAdmin.error.notListed');
          case 'not_found':
            return t('inboxAdmin.error.notFound');
          case 'not_pdf':
            return t('inboxAdmin.error.notPdf');
          case 'too_large':
            return t('inboxAdmin.error.tooLarge');
          case 'quota_exceeded':
            return t('inboxAdmin.error.quota');
          case 'key_conflict':
            return t('inboxAdmin.error.keyConflict');
          case 'no_recipients':
            return t('inboxAdmin.error.noRecipients');
          case 'network':
            return t('inboxAdmin.error.network');
        }
      }
      return t('inboxAdmin.error.generic');
    },
    [t],
  );
}
