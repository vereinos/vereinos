import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Checking } from '@/components/checking';
import { Dialog } from '@/components/dialog';
import { HelpLink } from '@/components/help-link';
import { BlockedHint } from '@/components/hint';
import { usePublisherName } from '@/components/module-publisher';
import { ReauthCancelled } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import { helpHref } from '@/lib/help';
import { nameIn } from '@/lib/list-import';
import { allowImport, moduleName, withdrawImport, type ImportConsent, type ModuleInfo } from '@/lib/modules';
import { useApiError } from '@/lib/use-api-error';

const CONSENT_HELP = helpHref('import', 'erlaubnis');

type Run = <T>(action: () => Promise<T>) => Promise<T>;

/** The text of a failed consent or withdrawal; "" when the person cancelled the confirmation. */
function useConsentError(): (err: unknown) => string {
  const { t } = useTranslation();
  const onError = useApiError();
  return (err) => {
    if (err instanceof ReauthCancelled) return '';
    if (err instanceof ApiError && err.status === 409) return t('listImport.consent.error.differs');
    if (err instanceof ApiError && err.status === 503) return t('listImport.consent.error.origin');
    return t(onError(err) === 'forbidden' ? 'listImport.consent.error.forbidden' : 'listImport.consent.error.generic');
  };
}

/** What the module gets, by where it comes from: without a name for a publisher nobody checked. */
export function useConsentText(): (m: ModuleInfo, c: ImportConsent) => string[] {
  const { t, i18n } = useTranslation();
  const publisherName = usePublisherName();
  const lang = i18n.language;
  const join = (names: string[]) => new Intl.ListFormat(lang, { type: 'conjunction' }).format(names);
  return (m, c) => {
    const details = c.fields.filter((f) => !f.member).map((f) => nameIn(f.name, lang));
    const members = c.fields.filter((f) => f.member).map((f) => nameIn(f.name, lang));
    const values = {
      module: moduleName(m, lang),
      publisher: publisherName(m.publisher),
      list: nameIn(c.name, lang, c.kind),
      fields: join(details),
      members: join(members),
      count: members.length,
    };
    const unproven = m.origin === 'manual' || m.origin === 'unknown';
    return [
      `${t(`listImport.consent.start.${m.origin}`, values)}${details.length > 0 ? t('listImport.consent.details', values) : '.'} ${t('listImport.consent.members', values)}`,
      t('listImport.consent.identifier'),
      t('listImport.consent.withdrawable'),
      ...(unproven ? [t('listImport.consent.unproven')] : []),
    ];
  };
}

/**
 * Asks whether the import of a list may give the module an identifier of
 * members. The tick belongs to exactly this text: when the list, the
 * publisher or the origin changed (409), reload brings the new text, the
 * tick is gone and nothing is sent until the person agrees again.
 */
export function ImportConsentDialog({
  module: m,
  consent: c,
  run,
  reload,
  onAllowed,
  onClose,
}: {
  module: ModuleInfo | null;
  consent: ImportConsent | null;
  /** Runs the call with the confirmation of the session. */
  run: Run;
  reload: () => Promise<void> | void;
  onAllowed: () => void;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const errorText = useConsentError();
  const textOf = useConsentText();
  const ids = { waiting: useId(), error: useId() };
  const [busy, setBusy] = useState(false);
  const key = m && c ? [m.id, m.publisher, m.origin, c.kind, c.shownSha256].join(' ') : '';
  const [tick, setTick] = useState({ key, checked: false });
  // The error of an earlier text stays: it says why there is a new one.
  const [error, setError] = useState('');
  if (tick.key !== key) {
    setTick({ key, checked: false });
    if (tick.key === '') setError('');
  }
  const checked = tick.key === key && tick.checked;
  const unproven = m?.origin === 'manual' || m?.origin === 'unknown';

  function close() {
    setError('');
    setTick({ key, checked: false });
    onClose();
  }

  async function allow() {
    if (!m || !c || !checked || busy) return;
    setBusy(true);
    setError('');
    try {
      await run(() => allowImport(m, c));
      setTick({ key, checked: false });
      onAllowed();
    } catch (err) {
      setError(errorText(err));
      if (err instanceof ApiError && err.status === 409) {
        setTick({ key, checked: false });
        try {
          await reload();
        } catch {
          // The message stays; the core refuses an outdated text again.
        }
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog
      open={m !== null && c !== null}
      title={t('listImport.consent.title', { list: c ? nameIn(c.name, i18n.language, c.kind) : '' })}
      onClose={close}
      role="alertdialog"
    >
      {m && c && (
        <div
          className={cn('flex flex-col gap-3', unproven && 'rounded-medium bg-error-container p-4 text-on-error-container')}
          data-import-consent={c.kind}
          data-import-consent-origin={m.origin}
        >
          <div className="flex items-start gap-2 text-body-medium wrap-anywhere">
            {unproven && <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />}
            <div className="flex min-w-0 flex-col gap-2" data-import-consent-text="">
              {textOf(m, c).map((p) => (
                <p key={p}>{p}</p>
              ))}
            </div>
          </div>
          <label className="flex min-h-12 cursor-pointer items-start gap-3 rounded-small px-1 py-1 text-body-large has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring">
            <input
              type="checkbox"
              checked={checked}
              onChange={(e) => setTick({ key, checked: e.target.checked })}
              className="mt-1 size-5 shrink-0 accent-primary"
              data-import-consent-check=""
            />
            {t('listImport.consent.check')}
          </label>
        </div>
      )}
      <HelpLink href={CONSENT_HELP}>{t('clubImport.help')}</HelpLink>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" className={wrapButtonClass} onClick={close}>
          {t('clubImport.notNow')}
        </Button>
        <BlockedHint reason={!checked && t('listImport.consent.checkFirst')}>
          <Button
            className={cn(wrapButtonClass, !checked && 'opacity-38')}
            aria-disabled={!checked || busy || undefined}
            aria-describedby={[!checked && ids.waiting, error && ids.error].filter(Boolean).join(' ') || undefined}
            onClick={() => void allow()}
            data-import-consent-allow=""
          >
            {busy ? <Checking /> : t('listImport.consent.allow')}
          </Button>
        </BlockedHint>
      </div>
      {!checked && (
        <p id={ids.waiting} className="text-body-medium text-on-surface-variant">
          {t('listImport.consent.checkFirst')}
        </p>
      )}
      <div id={ids.error} aria-live="assertive" className="text-body-medium text-error empty:hidden" data-import-consent-error="">
        {error}
      </div>
    </Dialog>
  );
}

/**
 * "Members on an import" on the page of a module: per list with members
 * whether it is allowed, "Allow" while it is not, and "Withdraw" in every
 * state: also a consent VereinOS cannot confirm right now shows as missing.
 * phone says that this works there, unlike the other changes of the page.
 */
export function ImportConsents({
  module: m,
  canAct,
  phone = false,
  run,
  reload,
}: {
  module: ModuleInfo;
  canAct: boolean;
  phone?: boolean;
  run: Run;
  reload: () => void;
}) {
  const { t, i18n } = useTranslation();
  const errorText = useConsentError();
  const [allowing, setAllowing] = useState<string | null>(null);
  const [withdrawing, setWithdrawing] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [done, setDone] = useState('');
  const result = useRef<HTMLParagraphElement>(null);
  const id = useId();
  const lang = i18n.language;
  const listName = (kind: string | null) => {
    const c = m.importConsents.find((x) => x.kind === kind);
    return c ? nameIn(c.name, lang, c.kind) : '';
  };

  // "Read and allow" is gone after the consent and would lose the focus.
  useEffect(() => {
    if (done) result.current?.focus();
  }, [done]);

  async function withdraw() {
    if (busy || withdrawing === null) return;
    setBusy(true);
    setError('');
    try {
      await run(() => withdrawImport(m.id, withdrawing));
      setDone(t('listImport.consent.withdrawn', { list: listName(withdrawing) }));
      setWithdrawing(null);
      reload();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex flex-col gap-3" data-import-consents={m.id}>
      <p className="text-body-medium text-on-surface-variant">{t('listImport.consent.intro')}</p>
      {phone && canAct && (
        <p className="text-body-medium" data-import-consents-phone="">
          {t('listImport.consent.phone')}
        </p>
      )}
      <ul className="flex flex-col gap-4">
        {m.importConsents.map((c) => (
          <li key={c.kind} className="flex flex-col items-start gap-2" data-import-consent-list={c.kind} data-import-consent-state={c.state}>
            <h3 id={`${id}-${c.kind}`} className="text-title-medium wrap-anywhere">{nameIn(c.name, lang, c.kind)}</h3>
            <p className="text-body-medium">{t(`listImport.consent.state.${c.state === 'changed' && !canAct ? 'changedOther' : c.state}`)}</p>
            {canAct && (
              <div className="flex max-w-full flex-wrap gap-2">
                {c.state !== 'given' && (
                  <Button
                    className={wrapButtonClass}
                    aria-describedby={`${id}-${c.kind}`}
                    onClick={() => {
                      setDone('');
                      setAllowing(c.kind);
                    }}
                    data-import-consent-action="allow"
                  >
                    {t('listImport.consent.read')}
                  </Button>
                )}
                <Button
                  variant="outline"
                  className={wrapButtonClass}
                  aria-describedby={`${id}-${c.kind}`}
                  onClick={() => {
                    setDone('');
                    setError('');
                    setWithdrawing(c.kind);
                  }}
                  data-import-consent-action="withdraw"
                >
                  {t('listImport.consent.withdraw')}
                </Button>
              </div>
            )}
          </li>
        ))}
      </ul>
      <p ref={result} role="status" tabIndex={-1} className="text-body-medium focus:outline-hidden empty:hidden" data-import-consent-done="">
        {done}
      </p>
      <ImportConsentDialog
        module={m}
        consent={m.importConsents.find((c) => c.kind === allowing) ?? null}
        run={run}
        reload={reload}
        onAllowed={() => {
          setDone(t('listImport.consent.allowed', { list: listName(allowing) }));
          setAllowing(null);
          reload();
        }}
        onClose={() => setAllowing(null)}
      />
      <Dialog
        open={withdrawing !== null}
        title={t('listImport.consent.withdrawTitle', { list: listName(withdrawing) })}
        onClose={() => setWithdrawing(null)}
      >
        <p className="text-body-medium">{t('listImport.consent.withdrawText')}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" className={wrapButtonClass} onClick={() => setWithdrawing(null)}>
            {t('modules.capabilities.cancel')}
          </Button>
          <Button className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void withdraw()} data-import-consent-withdraw="">
            {busy ? <Checking /> : t('listImport.consent.withdraw')}
          </Button>
        </div>
        <div aria-live="assertive" className="text-body-medium text-error empty:hidden" data-import-consent-error="">
          {error}
        </div>
      </Dialog>
    </div>
  );
}
