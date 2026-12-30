import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Bell, CircleHelp, FileArchive, HandHelping, LogOut, MailCheck, ShieldCheck, Wrench, X } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { Tooltip } from '@vereinos/ui/components/tooltip';
import { cn } from '@vereinos/ui/lib/utils';
import { OFFERED, type Language } from '@/i18n';
import { saveAccountLanguage } from '@/lib/account-language';
import { ADMIN_PATH, mayAdminister } from '@/lib/admin';
import { errorKind } from '@/lib/auth';
import { MY_DATA_PATH } from '@/lib/data-export';
import { useAuth } from '@/lib/auth-context';
import { useGrants } from '@/lib/grants-context';
import { HELPERS_PATH } from '@/lib/guests';
import { HELP_PATH } from '@/lib/help';
import { CONSENT_PARAM, INBOX_PATH } from '@/lib/inbox';
import { NOTIFICATION_SETTINGS_PATH } from '@/lib/notifications';
import { COLOR_SCHEMES, RAILS } from '@/lib/settings';
import { useSettings } from '@/lib/settings-context';
import { SECURITY_PATH } from '@/pages/security';
import { useExportAccess } from './export-access';
import { useImportAccess } from './import-access';

const optionClass =
  'flex min-h-12 cursor-pointer items-center gap-3 rounded-small px-3 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring';

/**
 * Colour scheme, rail, language and account, opened from the profile button of the
 * top bar and anchored below it on the right. The shell owns the open state:
 * onClose(true) asks it to give the focus back to that button; isTrigger
 * tells a pointer on the button (which toggles the menu itself) from one
 * outside. Both should be stable (useCallback): a new one re-runs the
 * opening effect, which focuses the selected option again.
 */
export function SettingsMenu({
  open,
  onClose,
  isTrigger,
}: {
  open: boolean;
  onClose: (returnFocus: boolean) => void;
  isTrigger: (e: Event) => boolean;
}) {
  const { t } = useTranslation();
  const { settings, update } = useSettings();
  const { auth, signOut } = useAuth();
  const [signingOut, setSigningOut] = useState(false);
  const [signOutError, setSignOutError] = useState('');
  const account = auth.state === 'ready' ? auth.status.account : undefined;
  const signedIn = auth.state === 'ready' && auth.status.authenticated;
  // Kept as a flag: the hint shows in the language just switched to.
  const [languageFailed, setLanguageFailed] = useState(false);
  const languageAttempt = useRef(0);
  const languageHintId = useId();
  const accountTitleId = useId();
  // Setup wizard and domain live in the administration now (Verwaltung → Verein).
  const grants = useGrants();
  const exportAccess = useExportAccess();
  const importAccess = useImportAccess();
  const canAdminister = (grants.state === 'ready' && mayAdminister(grants.grants)) || exportAccess === true || importAccess === true;

  async function leave(everywhere: boolean) {
    if (signingOut) return;
    setSigningOut(true);
    setSignOutError('');
    try {
      await signOut(everywhere);
    } catch (err) {
      setSignOutError(t(`auth.error.${errorKind(err)}`));
      setSigningOut(false);
    }
  }
  /** Applies at once and locally; for a signed-in account also at the core, so the modules follow. */
  function chooseLanguage(language: Language) {
    update({ language });
    setLanguageFailed(false);
    if (!signedIn) return;
    const attempt = ++languageAttempt.current;
    saveAccountLanguage(language).catch(() => {
      // Only the latest choice counts.
      if (attempt === languageAttempt.current) setLanguageFailed(true);
    });
  }

  const titleId = useId();
  const panelRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    panelRef.current?.querySelector<HTMLInputElement>('input:checked')?.focus();

    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose(true);
    };
    const onPointer = (e: PointerEvent) => {
      if (!panelRef.current?.contains(e.target as Node) && !isTrigger(e)) onClose(false);
    };
    document.addEventListener('keydown', onKey);
    document.addEventListener('pointerdown', onPointer);
    return () => {
      document.removeEventListener('keydown', onKey);
      document.removeEventListener('pointerdown', onPointer);
    };
  }, [open, onClose, isTrigger]);

  return (
    <div
      ref={panelRef}
      role="dialog"
      aria-labelledby={titleId}
      hidden={!open}
      className="fixed inset-x-2 top-18 z-50 max-h-[calc(100dvh-5rem)] overflow-y-auto rounded-extra-large bg-surface-container-high p-4 text-on-surface shadow-lg shadow-shadow/30 medium:left-auto medium:right-2 medium:w-80"
    >
      <div className="mb-2 flex items-center justify-between gap-2">
        <h2 id={titleId} className="text-title-large">
          {t('settings.title')}
        </h2>
        <Tooltip mode="label">
          <Button variant="ghost" size="icon" aria-label={t('settings.close')} onClick={() => onClose(true)}>
            <X aria-hidden="true" />
          </Button>
        </Tooltip>
      </div>

      <fieldset className="mb-3">
        <legend className="mb-1 text-title-small text-on-surface-variant">
          {t('settings.scheme.label')}
        </legend>
        {COLOR_SCHEMES.map((scheme) => (
          <label key={scheme} className={optionClass}>
            <input
              type="radio"
              name="vos-scheme"
              value={scheme}
              checked={settings.scheme === scheme}
              onChange={() => update({ scheme })}
              className="size-5 accent-primary"
            />
            {t(`settings.scheme.${scheme}`)}
          </label>
        ))}
      </fieldset>

      {/* The rail exists from 600px only; below there is nothing to choose. */}
      <fieldset className="mb-3 max-medium:hidden">
        <legend className="mb-1 text-title-small text-on-surface-variant">
          {t('settings.rail.label')}
        </legend>
        {RAILS.map((rail) => (
          <label key={rail} className={optionClass}>
            <input
              type="radio"
              name="vos-rail"
              value={rail}
              checked={settings.rail === rail}
              onChange={() => update({ rail })}
              className="size-5 accent-primary"
            />
            {t(`settings.rail.${rail}`)}
          </label>
        ))}
      </fieldset>

      <fieldset aria-describedby={signedIn ? languageHintId : undefined}>
        <legend className="mb-1 text-title-small text-on-surface-variant">
          {t('settings.language.label')}
        </legend>
        {signedIn && (
          <p id={languageHintId} className="mb-1 px-3 text-body-small text-on-surface-variant">
            {t('settings.language.hint')}
          </p>
        )}
        {OFFERED.map((language) => (
          <label key={language} lang={language} className={optionClass}>
            <input
              type="radio"
              name="vos-language"
              value={language}
              checked={settings.language === language}
              onChange={() => chooseLanguage(language)}
              className="size-5 accent-primary"
            />
            {t(`language.${language}`)}
          </label>
        ))}
        {/* Only while open: the closed menu stays in the page and must not add a status region. */}
        {open && (
          <div role="status" className="px-3 text-body-small text-on-surface-variant empty:hidden">
            {languageFailed && t('settings.language.saveFailed')}
          </div>
        )}
      </fieldset>

      <div className="mt-3 flex flex-col gap-2 border-t border-outline-variant pt-3">
        {canAdminister && (
          <Link
            to={ADMIN_PATH}
            onClick={() => onClose(false)}
            className={cn(buttonVariants({ variant: 'outline' }), 'justify-start')}
          >
            <Wrench aria-hidden="true" />
            {t('nav.admin')}
          </Link>
        )}
        {/* For everyone: the help pages are public. */}
        <Link
          to={HELP_PATH}
          onClick={() => onClose(false)}
          className={cn(buttonVariants({ variant: 'outline' }), 'justify-start')}
        >
          <CircleHelp aria-hidden="true" />
          {t('nav.help')}
        </Link>
      </div>

      <section aria-labelledby={accountTitleId} className="mt-3 flex flex-col gap-2 border-t border-outline-variant pt-3">
        <h3 id={accountTitleId} className="text-title-small text-on-surface-variant">
          {t('auth.account.title')}
        </h3>
        {account && (
          <p className="text-body-medium">{t('auth.account.signedInAs', { name: account.displayName })}</p>
        )}
        <Link
          to={SECURITY_PATH}
          onClick={() => onClose(false)}
          className={cn(buttonVariants({ variant: 'outline' }), 'justify-start')}
        >
          <ShieldCheck aria-hidden="true" />
          {t('auth.account.security')}
        </Link>
        <Link
          to={MY_DATA_PATH}
          onClick={() => onClose(false)}
          className={cn(buttonVariants({ variant: 'outline' }), 'justify-start')}
        >
          <FileArchive aria-hidden="true" />
          {t('dataExport.menu')}
        </Link>
        {account?.member && (
          <Link
            to={HELPERS_PATH}
            onClick={() => onClose(false)}
            className={cn(buttonVariants({ variant: 'outline' }), 'justify-start')}
          >
            <HandHelping aria-hidden="true" />
            {t('helpers.menu')}
          </Link>
        )}
        <Link
          to={NOTIFICATION_SETTINGS_PATH}
          onClick={() => onClose(false)}
          className={cn(buttonVariants({ variant: 'outline' }), 'justify-start')}
        >
          <Bell aria-hidden="true" />
          {t('notifications.settings.menu')}
        </Link>
        <Link
          to={{ pathname: INBOX_PATH, search: `?${CONSENT_PARAM}` }}
          onClick={() => onClose(false)}
          className={cn(buttonVariants({ variant: 'outline' }), 'justify-start')}
        >
          <MailCheck aria-hidden="true" />
          {t('inbox.consent.menu')}
        </Link>
        <Button variant="outline" className="justify-start" aria-disabled={signingOut || undefined} onClick={() => void leave(false)}>
          <LogOut aria-hidden="true" />
          {t('auth.account.signOut')}
        </Button>
        <Button variant="ghost" className="justify-start" aria-disabled={signingOut || undefined} onClick={() => void leave(true)}>
          {t('auth.account.signOutEverywhere')}
        </Button>
        <p className="text-body-small text-on-surface-variant">{t('auth.account.signOutEverywhereHint')}</p>
        <div aria-live="assertive" className="text-body-medium text-error empty:hidden">
          {signOutError}
        </div>
      </section>
    </div>
  );
}

