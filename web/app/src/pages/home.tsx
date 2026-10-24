import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { SecondFactorReminder } from '@/components/second-factor-notice';
import { ACCOUNTS_PATH, listNotices, type Notice } from '@/lib/accounts';
import { CLUB_WIZARD_PATH, saveWizard, WIZARD_STEPS, wizardPending } from '@/lib/club';
import { useClubWizard } from '@/lib/club-wizard-context';
import { fetchHealth, type Health } from '@/lib/health';
import { useSettings } from '@/lib/settings-context';
import { wrapButtonClass } from '@/components/wrap-button';

export function HomePage() {
  const { t } = useTranslation();
  const { club } = useSettings();
  const [health, setHealth] = useState<Health>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    setHealth({ state: 'loading' });
    void fetchHealth(controller.signal).then((result) => {
      if (!controller.signal.aborted) setHealth(result);
    });
    return () => controller.abort();
  }, [attempt]);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <h1 className="text-headline-medium wrap-anywhere medium:text-headline-large">
          {club?.name ? t('home.titleClub', { name: club.name }) : t('home.title')}
        </h1>
        <p className="text-body-large text-on-surface-variant">{t('home.intro')}</p>
      </header>

      <Notices />

      <SecondFactorReminder />

      <ResumeWizard />

      <section
        aria-labelledby="core-status-title"
        className="flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4"
      >
        <h2 id="core-status-title" className="text-title-medium">
          {t('home.status.title')}
        </h2>
        <p role="status" className="text-body-large" data-state={health.state}>
          {health.state === 'loading' && t('home.status.loading')}
          {health.state === 'ok' && t('home.status.ok', { version: health.version })}
          {health.state === 'error' && t('home.status.error')}
        </p>
        {health.state === 'error' && <Button onClick={retry}>{t('home.status.retry')}</Button>}
      </section>
    </div>
  );
}

/**
 * Notices of the core for the administration. They stay until the cause is
 * gone and cannot be dismissed. Without the right to read accounts (403),
 * signed out or offline the section is simply not there.
 */
function Notices() {
  const { t } = useTranslation();
  const [notices, setNotices] = useState<Notice[]>([]);

  useEffect(() => {
    const controller = new AbortController();
    listNotices(controller.signal).then(
      (list) => {
        if (!controller.signal.aborted) setNotices(list);
      },
      () => {
        if (!controller.signal.aborted) setNotices([]);
      },
    );
    return () => controller.abort();
  }, []);

  if (notices.length === 0) return null;
  return (
    <section
      role="alert"
      aria-labelledby="home-notice-title"
      className="flex flex-col items-start gap-3 rounded-large bg-error-container p-4 text-on-error-container"
    >
      <h2 id="home-notice-title" className="text-title-medium">
        {t('home.notice.title')}
      </h2>
      {notices.map((n) => (
        <p key={`${n.id}-${n.accountId}`} className="text-body-large">
          {n.reason === 'member_erased' ? t('home.notice.memberErased') : t('home.notice.memberLeft')}
        </p>
      ))}
      <Button asChild>
        <Link to={ACCOUNTS_PATH}>{t('home.notice.toAccounts')}</Link>
      </Button>
    </section>
  );
}

/**
 * Reminder to finish the setup wizard while it is open or postponed with
 * "Later". "Not now" hides it for good and says where the wizard is found
 * again (settings menu). Without core.club.write (403), signed out or
 * offline there is no card.
 */
function ResumeWizard() {
  const { t } = useTranslation();
  const { wizard, setWizard } = useClubWizard();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [dismissed, setDismissed] = useState(false);
  const noteRef = useRef<HTMLParagraphElement>(null);

  // The "Not now" button is gone: the focus goes to the note that replaces the card.
  useEffect(() => {
    if (dismissed) noteRef.current?.focus();
  }, [dismissed]);

  async function dismiss() {
    if (!wizard || busy) return;
    setBusy(true);
    setError('');
    try {
      setWizard(await saveWizard({ state: 'dismissed', step: wizard.step }));
      setDismissed(true);
    } catch {
      setError(t('clubWizard.error'));
    } finally {
      setBusy(false);
    }
  }

  if (dismissed) {
    return (
      <p ref={noteRef} role="status" tabIndex={-1} className="text-body-large focus:outline-hidden">
        {t('clubWizard.resume.dismissed', { settings: t('nav.settings'), entry: t('clubWizard.menu') })}
      </p>
    );
  }
  if (!wizard || !wizardPending(wizard)) return null;
  return (
    <section
      aria-labelledby="home-wizard-title"
      className="flex flex-col items-start gap-3 rounded-large bg-secondary-container p-4 text-on-secondary-container"
    >
      <h2 id="home-wizard-title" className="text-title-medium">
        {t('clubWizard.resume.title')}
      </h2>
      <p className="text-body-large">
        {t(
          wizard.step === WIZARD_STEPS - 1
            ? 'clubWizard.resume.textSecurity'
            : wizard.step === WIZARD_STEPS - 2
              ? 'clubWizard.resume.textDomain'
              : 'clubWizard.resume.text',
        )}
      </p>
      <div className="flex max-w-full flex-wrap gap-2">
        <Button asChild className={wrapButtonClass}>
          <Link to={CLUB_WIZARD_PATH}>{t('clubWizard.resume.continue')}</Link>
        </Button>
        <Button
          variant="ghost"
          className={wrapButtonClass}
          aria-disabled={busy || undefined}
          onClick={() => void dismiss()}
        >
          {t('clubWizard.resume.notNow')}
        </Button>
      </div>
      <div aria-live="assertive" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
    </section>
  );
}
