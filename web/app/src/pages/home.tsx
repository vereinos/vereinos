import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { ACCOUNTS_PATH, listNotices, type Notice } from '@/lib/accounts';
import { fetchHealth, type Health } from '@/lib/health';

export function HomePage() {
  const { t } = useTranslation();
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
        <h1 className="text-headline-medium medium:text-headline-large">{t('home.title')}</h1>
        <p className="text-body-large text-on-surface-variant">{t('home.intro')}</p>
      </header>

      <Notices />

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
      <Link
        to={ACCOUNTS_PATH}
        className="rounded-small text-label-large underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
      >
        {t('home.notice.toAccounts')}
      </Link>
    </section>
  );
}
