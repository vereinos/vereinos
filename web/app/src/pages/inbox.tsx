import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useParams, useSearchParams } from 'react-router';
import { Download, MailCheck } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Hint } from '@/components/hint';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import {
  CONSENT_PARAM,
  fileUrl,
  getConsent,
  listInbox,
  setConsent,
  setPrompt,
  type Consent,
  type InboxDocument,
} from '@/lib/inbox';
import { BOARD_SOURCE } from '@/lib/inbox-admin';
import { inLang } from '@/lib/notifications';
import { Description } from '@/components/description';

type Load<T> = { state: 'loading' } | { state: 'error' } | { state: 'ready'; value: T };

/**
 * The inbox of the member (docs/postfach.md): the documents of the club
 * with download and a short protocol each, the consent to digital delivery
 * and, while there is none, its wizard. /postfach/<id> opens one document.
 */
export function InboxPage() {
  const { t } = useTranslation();
  const { id } = useParams();
  const [params, setParams] = useSearchParams();
  const [docs, setDocs] = useState<Load<InboxDocument[]>>({ state: 'loading' });
  const [consent, setConsentState] = useState<Load<Consent>>({ state: 'loading' });
  // Started again from the menu (?einwilligung) or the button below.
  const [started, setStarted] = useState(params.has(CONSENT_PARAM));
  const [status, setStatus] = useState('');

  const reload = useCallback(async (signal?: AbortSignal) => {
    try {
      const value = await listInbox(signal);
      if (!signal?.aborted) setDocs({ state: 'ready', value });
    } catch {
      if (!signal?.aborted) setDocs({ state: 'error' });
    }
  }, []);

  const reloadConsent = useCallback(async (signal?: AbortSignal) => {
    try {
      const value = await getConsent(signal);
      if (!signal?.aborted) setConsentState({ state: 'ready', value });
    } catch {
      if (!signal?.aborted) setConsentState({ state: 'error' });
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void reload(controller.signal);
    void reloadConsent(controller.signal);
    return () => controller.abort();
  }, [reload, reloadConsent]);

  // A download finishes outside the page (slow on a phone): coming back
  // to the page reads "opened" again.
  useEffect(() => {
    const onFocus = () => void reload();
    window.addEventListener('focus', onFocus);
    return () => window.removeEventListener('focus', onFocus);
  }, [reload]);

  useEffect(() => {
    if (!params.has(CONSENT_PARAM)) return;
    setStarted(true);
    // The parameter only starts it; "Back" should not start it again.
    const next = new URLSearchParams(params);
    next.delete(CONSENT_PARAM);
    setParams(next, { replace: true });
  }, [params, setParams]);

  const c = consent.state === 'ready' ? consent.value : undefined;
  const showWizard = !!c && c.member && !c.given && (c.prompt === 'open' || started);

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('inbox.title')}</PageHeading>
        <Description className="text-body-large text-on-surface-variant">{t('inbox.intro')}</Description>
      </header>

      <div role="status" aria-atomic="true" className="text-body-large empty:hidden">
        {status}
      </div>

      {showWizard && (
        <ConsentWizard
          onDone={(next, message) => {
            setConsentState({ state: 'ready', value: next });
            setStarted(false);
            setStatus(message);
          }}
        />
      )}
      {c?.member && !showWizard && (
        <ConsentState
          consent={c}
          onChanged={(next, message) => {
            setConsentState({ state: 'ready', value: next });
            setStatus(message);
          }}
          onStart={() => {
            setStatus('');
            setStarted(true);
          }}
        />
      )}
      {c && !c.member && (
        <section aria-labelledby="inbox-consent" className="flex flex-col items-start gap-2 rounded-large bg-surface-container-low p-4">
          <h2 id="inbox-consent" className="text-title-medium">
            {t('inbox.consent.stateTitle')}
          </h2>
          <p className="text-body-large">{t('inbox.consent.noMember')}</p>
        </section>
      )}
      {consent.state === 'error' && (
        <section aria-labelledby="inbox-consent" className="flex flex-col items-start gap-2 rounded-large bg-surface-container-low p-4">
          <h2 id="inbox-consent" className="text-title-medium">
            {t('inbox.consent.stateTitle')}
          </h2>
          <p role="alert" className="text-body-large text-error">
            {t('inbox.consent.loadError')}
          </p>
          <Button
            variant="outline"
            className={wrapButtonClass}
            onClick={() => {
              setConsentState({ state: 'loading' });
              void reloadConsent();
            }}
          >
            {t('inbox.retry')}
          </Button>
        </section>
      )}

      <section aria-labelledby="inbox-documents" className="flex flex-col gap-3">
        <h2 id="inbox-documents" className="text-title-large">
          {t('inbox.documents')}
        </h2>
        {docs.state === 'loading' && (
          <p role="status" className="text-body-large">
            {t('inbox.loading')}
          </p>
        )}
        {docs.state === 'error' && (
          <div className="flex flex-col items-start gap-2">
            <p role="alert" className="text-body-large text-error">
              {t('inbox.loadError')}
            </p>
            <Button variant="outline" onClick={() => void reload()}>
              {t('inbox.retry')}
            </Button>
          </div>
        )}
        {docs.state === 'ready' && docs.value.length === 0 && (
          <p className="text-body-large text-on-surface-variant">{t('inbox.empty')}</p>
        )}
        {docs.state === 'ready' && docs.value.length > 0 && (
          <ul className="flex flex-col gap-3">
            {docs.value.map((d) => (
              <li key={d.id}>
                <DocumentCard doc={d} selected={d.id === id} onDownloaded={() => void reload()} />
              </li>
            ))}
          </ul>
        )}
        {docs.state === 'ready' && id && !docs.value.some((d) => d.id === id) && (
          <p className="text-body-large text-on-surface-variant">{t('inbox.notFound')}</p>
        )}
      </section>
    </div>
  );
}

/**
 * The wizard of the consent: what digital delivery means, with "Agree",
 * "Later" (a reminder on the desk) and "Not now" (no more hints; the menu
 * starts it again).
 */
function ConsentWizard({ onDone }: { onDone: (c: Consent, message: string) => void }) {
  const { t } = useTranslation();
  const titleId = useId();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  async function run(action: () => Promise<Consent>, message: string) {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      onDone(await action(), message);
    } catch {
      setError(t('inbox.consent.error'));
      setBusy(false);
    }
  }

  return (
    <section
      aria-labelledby={titleId}
      data-consent-wizard
      className="flex flex-col items-start gap-3 rounded-large bg-secondary-container p-4 text-on-secondary-container"
    >
      <h2 id={titleId} className="text-title-large">
        {t('inbox.consent.title')}
      </h2>
      <p className="text-body-large">{t('inbox.consent.what')}</p>
      <p className="text-body-large">{t('inbox.consent.rule')}</p>
      <p className="text-body-large">{t('inbox.consent.post')}</p>
      <p className="text-body-medium">{t('inbox.consent.withdraw')}</p>
      <div className="flex max-w-full flex-wrap gap-2">
        <Button className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void run(() => setConsent(true), t('inbox.consent.given'))}>
          <MailCheck aria-hidden="true" />
          {t('inbox.consent.agree')}
        </Button>
        <Button
          variant="outline"
          className={wrapButtonClass}
          aria-disabled={busy || undefined}
          onClick={() => void run(() => setPrompt('later'), t('inbox.consent.laterDone'))}
        >
          {t('inbox.consent.later')}
        </Button>
        <Button
          variant="ghost"
          className={wrapButtonClass}
          aria-disabled={busy || undefined}
          onClick={() => void run(() => setPrompt('dismissed'), t('inbox.consent.dismissedDone'))}
        >
          {t('inbox.consent.notNow')}
        </Button>
      </div>
      <div aria-live="polite" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
    </section>
  );
}

/** The state of digital delivery, with withdrawal (asked once more) or a new start. */
function ConsentState({
  consent,
  onChanged,
  onStart,
}: {
  consent: Consent;
  onChanged: (c: Consent, message: string) => void;
  onStart: () => void;
}) {
  const { t, i18n } = useTranslation();
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const day = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'long' });

  async function withdraw() {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      onChanged(await setConsent(false), t('inbox.consent.withdrawn'));
      setConfirming(false);
    } catch {
      setError(t('inbox.consent.error'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section aria-labelledby="inbox-consent" className="flex flex-col items-start gap-2 rounded-large bg-surface-container-low p-4">
      <h2 id="inbox-consent" className="text-title-medium">
        {t('inbox.consent.stateTitle')}
      </h2>
      {consent.given ? (
        <>
          <p className="text-body-large">
            {consent.since
              ? t(consent.by === 'admin' ? 'inbox.consent.activeAdmin' : 'inbox.consent.active', { date: day.format(consent.since) })
              : t('inbox.consent.activeNoDate')}
          </p>
          {!confirming ? (
            <Hint name="inbox.withdrawOwn">
              <Button variant="outline" className={wrapButtonClass} onClick={() => setConfirming(true)}>
                {t('inbox.consent.withdrawButton')}
              </Button>
            </Hint>
          ) : (
            <div className="flex flex-col items-start gap-2">
              <p className="text-body-large">{t('inbox.consent.withdrawConfirm')}</p>
              <div className="flex max-w-full flex-wrap gap-2">
                <Button variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void withdraw()}>
                  {t('inbox.consent.withdrawYes')}
                </Button>
                <Button variant="ghost" className={wrapButtonClass} onClick={() => setConfirming(false)}>
                  {t('inbox.consent.cancel')}
                </Button>
              </div>
            </div>
          )}
        </>
      ) : (
        <>
          <p className="text-body-large">{t(consent.prompt === 'later' ? 'inbox.consent.inactiveLater' : 'inbox.consent.inactive')}</p>
          <Button variant="outline" className={wrapButtonClass} onClick={onStart}>
            {t('inbox.consent.start')}
          </Button>
        </>
      )}
      <div aria-live="polite" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
    </section>
  );
}

function formatSize(bytes: number, lang: string): string {
  const kb = bytes / 1024;
  const n = new Intl.NumberFormat(lang, { maximumFractionDigits: 1 });
  return kb < 1024 ? `${n.format(Math.max(kb, 0.1))} KB` : `${n.format(kb / 1024)} MB`;
}

/**
 * One document: title, date, download and the protocol (delivered, hint,
 * opened). Unopened ones carry a labelled dot, so not only colour tells
 * them apart. The selected one (/postfach/<id>) opens its protocol and
 * takes the focus.
 */
function DocumentCard({ doc, selected, onDownloaded }: { doc: InboxDocument; selected: boolean; onDownloaded: () => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const ref = useRef<HTMLElement>(null);
  const titleId = useId();
  const time = new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeStyle: 'short' });

  useEffect(() => {
    if (!selected) return;
    ref.current?.scrollIntoView?.({ block: 'center' });
    ref.current?.focus();
  }, [selected]);

  const step = (label: string, at?: Date) => (
    <li className="flex flex-wrap gap-x-2">
      <span>{label}</span>
      {at ? <time dateTime={at.toISOString()}>{time.format(at)}</time> : <span className="text-on-surface-variant">{t('inbox.protocol.notYet')}</span>}
    </li>
  );

  return (
    <article
      ref={ref}
      tabIndex={-1}
      aria-labelledby={titleId}
      data-document={doc.id}
      className={cn(
        'flex flex-col gap-2 rounded-large bg-surface-container-low p-4 focus:outline-3 focus:outline-solid focus:outline-ring',
        selected && 'ring-2 ring-primary',
      )}
    >
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-label-large text-on-surface-variant">
        {!doc.openedAt && (
          <span className="inline-flex items-center gap-1 text-primary">
            <span aria-hidden="true" className="inline-block size-2.5 shrink-0 rounded-full bg-primary" />
            {t('inbox.unopened')}
          </span>
        )}
        <time dateTime={doc.deliveredAt.toISOString()}>{time.format(doc.deliveredAt)}</time>
        <span>{formatSize(doc.size, lang)}</span>
      </div>
      <h3 id={titleId} className={cn('text-title-medium wrap-anywhere', !doc.openedAt && 'font-bold')}>
        {inLang(doc.title, lang)}
      </h3>
      {doc.source === BOARD_SOURCE && <p className="text-body-medium text-on-surface-variant">{t('inbox.fromBoard')}</p>}
      {doc.way === 'print' && <p className="text-body-medium text-on-surface-variant">{t('inbox.byPost')}</p>}
      <a
        href={fileUrl(doc.id)}
        download={doc.filename}
        aria-describedby={titleId}
        className={cn(buttonVariants(), 'self-start', wrapButtonClass)}
        // The core records "opened" once all bytes went out; read it back then.
        onClick={() => window.setTimeout(onDownloaded, 1500)}
      >
        <Download aria-hidden="true" className="size-5" />
        {t('inbox.download')}
      </a>
      <details open={selected} className="text-body-medium">
        <summary className="min-h-12 cursor-pointer content-center rounded-small text-label-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring">
          {t('inbox.protocol.title')}
        </summary>
        <ol className="mt-1 flex flex-col gap-1">
          {step(t('inbox.protocol.delivered'), doc.deliveredAt)}
          {doc.way === 'digital' && step(t('inbox.protocol.hint'), doc.hintAt)}
          {step(t('inbox.protocol.opened'), doc.openedAt)}
        </ol>
      </details>
    </article>
  );
}
