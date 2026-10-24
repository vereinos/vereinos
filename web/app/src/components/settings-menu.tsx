import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { CircleHelp, Flag, Globe, LogOut, Settings as SettingsIcon, ShieldCheck, X } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { LANGUAGES } from '@/i18n';
import { ApiError, errorKind } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { CLUB_WIZARD_PATH } from '@/lib/club';
import { useClubWizard } from '@/lib/club-wizard-context';
import { DOMAIN_PATH, getDomain } from '@/lib/domain';
import { HELP_PATH } from '@/lib/help';
import { COLOR_SCHEMES } from '@/lib/settings';
import { useSettings } from '@/lib/settings-context';
import type { ClubWizardState } from '@/pages/club-wizard';
import { SECURITY_PATH } from '@/pages/security';
import { navIndicatorClass, navItemClass } from './nav-styles';

const optionClass =
  'flex min-h-12 cursor-pointer items-center gap-3 rounded-small px-3 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring';

/** Colour scheme and language, opened from the navigation bar or rail. */
export function SettingsMenu() {
  const { t } = useTranslation();
  const { settings, update } = useSettings();
  const { auth, signOut } = useAuth();
  const [open, setOpen] = useState(false);
  const [signingOut, setSigningOut] = useState(false);
  const [signOutError, setSignOutError] = useState('');
  const account = auth.state === 'ready' ? auth.status.account : undefined;
  const accountTitleId = useId();
  // Reading the wizard state needs core.club.write: a 403 (or any failure)
  // hides the entry. The own roles are no help, reading them needs
  // core.roles.read. The answer is shared with the home page.
  const canSetUpClub = !!useClubWizard().wizard;
  // "Domain and certificates" needs core.system.read: asked when the menu
  // opens until the answer is known. A 403 hides the entry for good; after
  // any other failure (offline, time-out) it stays hidden and the next
  // opening asks again.
  const [canSeeDomain, setCanSeeDomain] = useState<boolean | undefined>(undefined);

  useEffect(() => {
    if (!open || canSeeDomain !== undefined) return;
    const controller = new AbortController();
    getDomain(controller.signal).then(
      () => setCanSeeDomain(true),
      (err: unknown) => {
        if (!controller.signal.aborted && err instanceof ApiError && err.status === 403) setCanSeeDomain(false);
      },
    );
    return () => controller.abort();
  }, [open, canSeeDomain]);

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
  const panelId = useId();
  const titleId = useId();
  const triggerRef = useRef<HTMLButtonElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    panelRef.current?.querySelector<HTMLInputElement>('input:checked')?.focus();

    const close = (returnFocus: boolean) => {
      setOpen(false);
      if (returnFocus) triggerRef.current?.focus();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') close(true);
    };
    const onPointer = (e: PointerEvent) => {
      const target = e.target as Node;
      if (!panelRef.current?.contains(target) && !triggerRef.current?.contains(target)) {
        close(false);
      }
    };
    document.addEventListener('keydown', onKey);
    document.addEventListener('pointerdown', onPointer);
    return () => {
      document.removeEventListener('keydown', onKey);
      document.removeEventListener('pointerdown', onPointer);
    };
  }, [open]);

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen((o) => !o)}
        className={cn(navItemClass, open ? 'text-on-surface' : 'text-on-surface-variant')}
      >
        <span
          className={cn(
            navIndicatorClass,
            open ? 'bg-secondary-container text-on-secondary-container' : 'group-hover:bg-on-surface/8',
          )}
        >
          <SettingsIcon aria-hidden="true" className="size-6" />
        </span>
        <span className="text-label-medium">{t('nav.settings')}</span>
      </button>

      <div
        ref={panelRef}
        id={panelId}
        role="dialog"
        aria-labelledby={titleId}
        hidden={!open}
        className="fixed inset-x-2 bottom-22 z-30 max-h-[calc(100dvh-6rem)] overflow-y-auto rounded-extra-large bg-surface-container-high p-4 text-on-surface shadow-lg shadow-shadow/30 medium:inset-x-auto medium:bottom-4 medium:left-26 medium:w-80"
      >
        <div className="mb-2 flex items-center justify-between gap-2">
          <h2 id={titleId} className="text-title-large">
            {t('settings.title')}
          </h2>
          <Button
            variant="ghost"
            size="icon"
            aria-label={t('settings.close')}
            onClick={() => {
              setOpen(false);
              triggerRef.current?.focus();
            }}
          >
            <X aria-hidden="true" />
          </Button>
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

        <fieldset>
          <legend className="mb-1 text-title-small text-on-surface-variant">
            {t('settings.language.label')}
          </legend>
          {LANGUAGES.map((language) => (
            <label key={language} lang={language} className={optionClass}>
              <input
                type="radio"
                name="vos-language"
                value={language}
                checked={settings.language === language}
                onChange={() => update({ language })}
                className="size-5 accent-primary"
              />
              {t(`language.${language}`)}
            </label>
          ))}
        </fieldset>

        <div className="mt-3 flex flex-col gap-2 border-t border-outline-variant pt-3">
          {canSetUpClub && (
            <Link
              to={CLUB_WIZARD_PATH}
              state={{ restart: true } satisfies ClubWizardState}
              onClick={() => setOpen(false)}
              className={cn(buttonVariants({ variant: 'outline' }), 'justify-start')}
            >
              <Flag aria-hidden="true" />
              {t('clubWizard.menu')}
            </Link>
          )}
          {canSeeDomain && (
            <Link
              to={DOMAIN_PATH}
              onClick={() => setOpen(false)}
              className={cn(buttonVariants({ variant: 'outline' }), 'justify-start')}
            >
              <Globe aria-hidden="true" />
              {t('domain.menu')}
            </Link>
          )}
          {/* For everyone: the help pages are public. */}
          <Link
            to={HELP_PATH}
            onClick={() => setOpen(false)}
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
            onClick={() => setOpen(false)}
            className={cn(buttonVariants({ variant: 'outline' }), 'justify-start')}
          >
            <ShieldCheck aria-hidden="true" />
            {t('auth.account.security')}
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
    </>
  );
}

