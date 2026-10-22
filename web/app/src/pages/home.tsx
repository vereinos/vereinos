import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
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
