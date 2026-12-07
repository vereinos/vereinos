import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { ArrowLeft, ArrowRight, KeyRound, Plus, RefreshCw, ShieldAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { ApiError } from '@/lib/auth';
import { helpHref } from '@/lib/help';
import { moduleName } from '@/lib/modules';
import {
  addPublisher,
  catalogUrlProblem,
  fingerprintGroups,
  fingerprintOf,
  getPublishers,
  keyBlob,
  publisherNameProblem,
  removePublisher,
  type FirstFetch,
  type Publisher,
} from '@/lib/publishers';
import { useApiError } from '@/lib/use-api-error';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { ReauthCancelled } from './reauth-dialog';
import { TextAreaField, TextField } from './text-field';
import { wrapButtonClass } from './wrap-button';

type WithReauth = <T>(action: () => Promise<T>) => Promise<T>;

/** Error codes of adding and ending with a text under modules.publishers.errors. */
const PUBLISHER_ERRORS = [
  'invalid_publisher',
  'invalid_url',
  'invalid_key',
  'publisher_exists',
  'too_many_publishers',
  'server_managed',
  'not_found',
  'not_in_terminal',
  'supervisor_off',
  'supervisor_unavailable',
] as const;

/** The text for an error of adding or ending a subscription; "" when the passkey was cancelled. */
export function usePublisherErrorText(): (err: unknown) => string {
  const { t } = useTranslation();
  const onError = useApiError();
  return useCallback(
    (err: unknown) => {
      if (err instanceof ReauthCancelled) return '';
      if (err instanceof ApiError && (PUBLISHER_ERRORS as readonly string[]).includes(err.code)) {
        return t(`modules.publishers.errors.${err.code}`);
      }
      return onError(err) === 'forbidden' ? t('modules.errors.forbidden') : t('modules.publishers.errors.generic');
    },
    [t, onError],
  );
}

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; list: Publisher[] };

/**
 * The tab "Publishers": the publishers whose modules the club can add,
 * with address, fingerprint, last fetch and their installed modules. One
 * entered on the server says so and cannot be ended here. With canAct
 * there are "Add publisher" (the assistant) and "End subscription".
 */
export function ModulePublishers({
  canAct,
  withReauth,
  onShowAdd,
  onRemoveModule,
}: {
  canAct: boolean;
  withReauth: WithReauth;
  /** Opens the tab "Add". */
  onShowAdd: () => void;
  /** Opens "Remove" of an installed module. */
  onRemoveModule: (id: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [wizardOpen, setWizardOpen] = useState(false);
  // Bumped by "Not now": a new assistant starts empty.
  const [wizardKey, setWizardKey] = useState(0);
  const [ending, setEnding] = useState<Publisher | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    getPublishers(controller.signal).then(
      (list) => setLoad({ state: 'ready', list }),
      () => {
        if (!controller.signal.aborted) setLoad({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [attempt]);

  const reload = () => setAttempt((n) => n + 1);
  const date = (iso: string | null) =>
    iso ? new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso)) : '';

  let body;
  if (load.state === 'loading') {
    body = (
      <p role="status" className="text-body-medium text-on-surface-variant">
        {t('modules.publishers.loading')}
      </p>
    );
  } else if (load.state === 'error') {
    body = (
      <div className="flex flex-col items-start gap-2" data-publishers-error="">
        <p role="alert" className="text-body-medium text-error">
          {t('modules.publishers.loadError')}
        </p>
        <Button variant="outline" className={wrapButtonClass} onClick={reload}>
          <RefreshCw aria-hidden="true" />
          {t('modules.retry')}
        </Button>
      </div>
    );
  } else if (load.list.length === 0) {
    body = (
      <p className="rounded-large bg-surface-container-low p-4 text-body-large" data-publishers-empty="">
        {t('modules.publishers.empty')}
      </p>
    );
  } else {
    body = (
      <ul className="flex flex-col gap-3">
        {load.list.map((p) => (
          <li key={p.publisher}>
            <article
              aria-labelledby={`publisher-${p.publisher}`}
              className="flex flex-col gap-2 rounded-large bg-surface-container-low p-4"
              data-publisher-entry={p.publisher}
            >
              <h3 id={`publisher-${p.publisher}`} className="text-title-medium wrap-anywhere">
                {p.publisher}
              </h3>
              <dl className="grid grid-cols-1 gap-x-4 gap-y-1 text-body-medium medium:grid-cols-[max-content_1fr]">
                {p.url && (
                  <>
                    <dt className="text-on-surface-variant">{t('modules.publishers.url')}</dt>
                    <dd className="break-all">{p.url}</dd>
                  </>
                )}
                <dt className="text-on-surface-variant">{t('modules.publishers.fingerprint')}</dt>
                <dd className="font-mono break-all" data-fingerprint="">
                  {fingerprintGroups(p.fingerprint)}
                </dd>
                {p.source === 'browser' && (
                  <>
                    <dt className="text-on-surface-variant">{t('modules.publishers.lastFetch')}</dt>
                    <dd data-last-fetch={p.lastFetchResult || 'never'}>
                      {p.lastFetchAt
                        ? t('modules.publishers.lastFetchAt', {
                            date: date(p.lastFetchAt),
                            result: t(`modules.publishers.result.${p.lastFetchResult || 'unreachable'}`),
                          })
                        : t('modules.publishers.neverFetched')}
                    </dd>
                  </>
                )}
                <dt className="text-on-surface-variant">{t('modules.publishers.modules')}</dt>
                <dd>{t('modules.publishers.moduleCount', { count: p.modules.length })}</dd>
              </dl>
              {p.source === 'server' ? (
                <p className="text-body-medium text-on-surface-variant" data-server-managed="">
                  {t('modules.publishers.serverManaged')}
                </p>
              ) : (
                canAct && (
                  <div className="flex flex-wrap justify-end gap-2">
                    <Button variant="outline" className={wrapButtonClass} onClick={() => setEnding(p)} data-end-subscription={p.publisher}>
                      {t('modules.publishers.end.button')}
                    </Button>
                  </div>
                )
              )}
            </article>
          </li>
        ))}
      </ul>
    );
  }

  return (
    <div className="flex flex-col gap-4" data-publishers={load.state}>
      <p className="text-body-medium">{t('modules.publishers.intro')}</p>
      {canAct && (
        <div>
          <Button className={wrapButtonClass} onClick={() => setWizardOpen(true)} data-add-publisher="">
            <Plus aria-hidden="true" />
            {t('modules.publishers.addButton')}
          </Button>
        </div>
      )}
      {body}
      <HelpLink href={helpHref('module-anbieter', 'abonnieren')}>{t('modules.publishers.help')}</HelpLink>
      <AddPublisherWizard
        key={wizardKey}
        open={wizardOpen}
        withReauth={withReauth}
        onLater={() => setWizardOpen(false)}
        onNotNow={() => {
          setWizardOpen(false);
          setWizardKey((n) => n + 1);
        }}
        onAdded={reload}
        onDone={() => {
          setWizardOpen(false);
          setWizardKey((n) => n + 1);
        }}
        onShowAdd={() => {
          setWizardOpen(false);
          setWizardKey((n) => n + 1);
          onShowAdd();
        }}
      />
      <EndSubscriptionDialog
        publisher={ending}
        withReauth={withReauth}
        onClose={() => setEnding(null)}
        onEnded={() => {
          setEnding(null);
          reload();
        }}
        onRemoveModule={(id) => {
          setEnding(null);
          onRemoveModule(id);
        }}
      />
    </div>
  );
}

type Step = 'explain' | 'details' | 'confirm' | 'done';

/**
 * The assistant "Add publisher": what it means in plain words → short
 * name, address and key, with the fingerprint in groups of four → "Add"
 * with the passkey, then the result of the first fetch and the way to
 * "Add". "Later" closes it and keeps what was typed; "Not now" closes it
 * and forgets it. Both are on every step before the end.
 */
export function AddPublisherWizard({
  open,
  withReauth,
  onLater,
  onNotNow,
  onAdded,
  onDone,
  onShowAdd,
}: {
  open: boolean;
  withReauth: WithReauth;
  onLater: () => void;
  onNotNow: () => void;
  /** The publisher was added: the list is loaded again. */
  onAdded: () => void;
  /** "Done" after adding. */
  onDone: () => void;
  /** "To Add" after adding. */
  onShowAdd: () => void;
}) {
  const { t } = useTranslation();
  const errorText = usePublisherErrorText();
  const [step, setStep] = useState<Step>('explain');
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [key, setKey] = useState('');
  const [fingerprint, setFingerprint] = useState('');
  const [problems, setProblems] = useState<{ name?: string; url?: string; key?: string }>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [first, setFirst] = useState<FirstFetch | null>(null);
  const inFlight = useRef(false);

  // The fingerprint follows the key as it is typed or pasted.
  useEffect(() => {
    const blob = keyBlob(key);
    if (!blob) {
      setFingerprint('');
      return;
    }
    let live = true;
    fingerprintOf(blob).then(
      (fp) => {
        if (live) setFingerprint(fp);
      },
      () => {
        if (live) setFingerprint('');
      },
    );
    return () => {
      live = false;
    };
  }, [key]);

  function check(e: FormEvent) {
    e.preventDefault();
    const n = publisherNameProblem(name.trim());
    const u = catalogUrlProblem(url.trim());
    const next = {
      name: n ? t(`modules.publishers.wizard.problem.name.${n}`) : undefined,
      url: u ? t(`modules.publishers.wizard.problem.url.${u}`) : undefined,
      key: keyBlob(key) ? undefined : t('modules.publishers.wizard.problem.key'),
    };
    setProblems(next);
    if (!next.name && !next.url && !next.key) {
      setError('');
      setStep('confirm');
    }
  }

  async function add() {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setError('');
    try {
      const res = await withReauth(() => addPublisher(name.trim(), url.trim(), key.trim()));
      setFirst(res.firstFetch);
      setStep('done');
      onAdded();
    } catch (err) {
      setError(errorText(err));
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  const later = (
    <Button type="button" variant="ghost" className={wrapButtonClass} onClick={busy ? undefined : onLater} aria-disabled={busy || undefined} data-wizard-later="">
      {t('modules.publishers.wizard.later')}
    </Button>
  );
  const notNow = (
    <Button type="button" variant="ghost" className={wrapButtonClass} onClick={busy ? undefined : onNotNow} aria-disabled={busy || undefined} data-wizard-not-now="">
      {t('modules.publishers.wizard.notNow')}
    </Button>
  );
  const fingerprintLine = fingerprint && (
    <div className="flex flex-col gap-1 rounded-medium bg-surface-container-highest p-3" data-wizard-fingerprint="">
      <p className="text-label-large text-on-surface-variant">{t('modules.publishers.fingerprint')}</p>
      <p className="font-mono text-body-large break-all">{fingerprintGroups(fingerprint)}</p>
      <p className="text-body-medium">{t('modules.publishers.wizard.compare')}</p>
    </div>
  );

  return (
    <Dialog open={open} title={t(`modules.publishers.wizard.title.${step}`)} onClose={step === 'done' ? onDone : busy ? () => {} : onLater} step={step}>
      {step === 'explain' && (
        <>
          <ul className="flex list-disc flex-col gap-2 ps-5 text-body-medium" data-wizard-step="explain">
            <li>{t('modules.publishers.wizard.explain.foreign')}</li>
            <li>{t('modules.publishers.wizard.explain.unchecked')}</li>
            <li>{t('modules.publishers.wizard.explain.rights')}</li>
            <li>{t('modules.publishers.wizard.explain.address')}</li>
          </ul>
          <HelpLink href={helpHref('module-anbieter', 'abonnieren')}>{t('modules.publishers.help')}</HelpLink>
          <div className="flex flex-wrap justify-end gap-2">
            {notNow}
            {later}
            <Button className={wrapButtonClass} onClick={() => setStep('details')}>
              {t('modules.publishers.wizard.next')}
              <ArrowRight aria-hidden="true" />
            </Button>
          </div>
        </>
      )}

      {step === 'details' && (
        <form noValidate onSubmit={check} className="flex flex-col gap-4" data-wizard-step="details">
          <TextField
            label={t('modules.publishers.wizard.name')}
            hint={t('modules.publishers.wizard.nameHint')}
            error={problems.name}
            name="publisher"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            maxLength={32}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <TextField
            label={t('modules.publishers.url')}
            hint={t('modules.publishers.wizard.urlHint')}
            error={problems.url}
            name="url"
            type="url"
            inputMode="url"
            autoComplete="off"
            spellCheck={false}
            maxLength={512}
            value={url}
            onChange={(e) => setUrl(e.target.value)}
          />
          <TextAreaField
            label={t('modules.publishers.wizard.key')}
            hint={t('modules.publishers.wizard.keyHint')}
            error={problems.key}
            name="key"
            autoComplete="off"
            spellCheck={false}
            rows={3}
            className="[&_textarea]:font-mono [&_textarea]:break-all"
            value={key}
            onChange={(e) => setKey(e.target.value)}
          />
          {fingerprintLine}
          <div className="flex flex-wrap justify-end gap-2">
            {notNow}
            {later}
            <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => setStep('explain')}>
              <ArrowLeft aria-hidden="true" />
              {t('modules.publishers.wizard.back')}
            </Button>
            <Button type="submit" className={wrapButtonClass}>
              {t('modules.publishers.wizard.next')}
              <ArrowRight aria-hidden="true" />
            </Button>
          </div>
        </form>
      )}

      {step === 'confirm' && (
        <>
          <dl className="grid grid-cols-1 gap-x-4 gap-y-1 text-body-medium medium:grid-cols-[max-content_1fr]" data-wizard-step="confirm">
            <dt className="text-on-surface-variant">{t('modules.publishers.wizard.name')}</dt>
            <dd className="wrap-anywhere">{name.trim()}</dd>
            <dt className="text-on-surface-variant">{t('modules.publishers.url')}</dt>
            <dd className="break-all">{url.trim()}</dd>
          </dl>
          {fingerprintLine}
          <p className="flex items-start gap-2 text-body-medium">
            <ShieldAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
            {t('modules.publishers.wizard.confirm')}
          </p>
          <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-wizard-error="">
            {error}
          </div>
          <div className="flex flex-wrap justify-end gap-2">
            {notNow}
            {later}
            <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => !busy && setStep('details')} aria-disabled={busy || undefined}>
              <ArrowLeft aria-hidden="true" />
              {t('modules.publishers.wizard.back')}
            </Button>
            <Button className={wrapButtonClass} onClick={() => void add()} aria-disabled={busy || undefined} data-wizard-add="">
              <KeyRound aria-hidden="true" />
              {t('modules.publishers.wizard.add')}
            </Button>
          </div>
        </>
      )}

      {step === 'done' && first && (
        <>
          <p role="status" className="text-body-medium" data-first-fetch={first}>
            {t(`modules.publishers.wizard.first.${first}`, { publisher: name.trim() })}
          </p>
          <div className="flex flex-wrap justify-end gap-2">
            <Button variant="ghost" className={wrapButtonClass} onClick={onDone} data-wizard-done="">
              {t('modules.publishers.wizard.done')}
            </Button>
            <Button className={wrapButtonClass} onClick={onShowAdd} data-wizard-to-add="">
              {t('modules.publishers.wizard.toAdd')}
              <ArrowRight aria-hidden="true" />
            </Button>
          </div>
        </>
      )}
    </Dialog>
  );
}

/**
 * "End subscription": asks first and names the installed modules of the
 * publisher, which keep running without updates, each with "Remove".
 */
export function EndSubscriptionDialog({
  publisher: p,
  withReauth,
  onClose,
  onEnded,
  onRemoveModule,
}: {
  publisher: Publisher | null;
  withReauth: WithReauth;
  onClose: () => void;
  onEnded: () => void;
  onRemoveModule: (id: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const errorText = usePublisherErrorText();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const inFlight = useRef(false);
  const name = p?.publisher ?? '';

  useEffect(() => {
    setError('');
  }, [name]);

  async function end() {
    if (!p || inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setError('');
    try {
      await withReauth(() => removePublisher(p.publisher));
      onEnded();
    } catch (err) {
      setError(errorText(err));
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  return (
    <Dialog open={p !== null} role="alertdialog" title={t('modules.publishers.end.title', { publisher: name })} onClose={busy ? () => {} : onClose}>
      <p className="text-body-medium">{t('modules.publishers.end.text', { publisher: name })}</p>
      {p && p.modules.length > 0 && (
        <>
          <p className="text-body-medium">{t('modules.publishers.end.modules', { count: p.modules.length, publisher: name })}</p>
          <ul className="flex flex-col gap-2" data-end-modules="">
            {p.modules.map((m) => (
              <li key={m.id} className="flex flex-wrap items-center justify-between gap-2 rounded-medium bg-surface-container-highest px-3 py-2">
                <span className="text-body-large wrap-anywhere">{moduleName(m, i18n.language)}</span>
                <Button variant="ghost" className={wrapButtonClass} onClick={() => onRemoveModule(m.id)} data-end-remove={m.id}>
                  {t('modules.publishers.end.remove')}
                </Button>
              </li>
            ))}
          </ul>
        </>
      )}
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-end-error="">
        {error}
      </div>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" className={wrapButtonClass} onClick={busy ? undefined : onClose} aria-disabled={busy || undefined}>
          {t('modules.publishers.end.cancel')}
        </Button>
        <Button variant="destructive" className={wrapButtonClass} onClick={() => void end()} aria-disabled={busy || undefined} data-end-confirm="">
          <KeyRound aria-hidden="true" />
          {t('modules.publishers.end.confirm')}
        </Button>
      </div>
    </Dialog>
  );
}
