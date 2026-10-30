import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Skeleton } from '@vereinos/ui/components/skeleton';
import { ApiError } from '@/lib/api';
import { useTitle } from '@/lib/title';

/** Loading placeholder with a polite announcement. */
export function Loading() {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-3">
      <p role="status" className="sr-only">
        {t('state.loading')}
      </p>
      <Skeleton className="h-9 w-2/3" />
      <Skeleton className="h-24 w-full" />
      <Skeleton className="h-24 w-full" />
    </div>
  );
}

function Page({ title, text, children }: { title: string; text: string; children?: ReactNode }) {
  useTitle(title);
  return (
    <section className="flex flex-col items-start gap-4">
      <h1 className="text-headline-small">{title}</h1>
      <p className="text-body-large text-on-surface-variant">{text}</p>
      {children}
    </section>
  );
}

export function NotFoundPage() {
  const { t } = useTranslation();
  return (
    <Page title={t('notFound.title')} text={t('notFound.text')}>
      <Button asChild variant="outline">
        <Link to="/apiaries">{t('nav.toApiaries')}</Link>
      </Button>
    </Page>
  );
}

export function ForbiddenPage() {
  const { t } = useTranslation();
  return (
    <Page title={t('forbidden.title')} text={t('forbidden.text')}>
      <Button asChild variant="outline">
        <Link to="/apiaries">{t('nav.toApiaries')}</Link>
      </Button>
    </Page>
  );
}

/** The status of a failed call; anything that is no ApiError counts as 500. */
export function statusOf(error: unknown): number {
  return error instanceof ApiError ? error.status : 500;
}

/** A failed load: the page for 403 and 404, otherwise a message with retry. */
export function ErrorView({ error, retry }: { error: unknown; retry?: () => void }) {
  const { t } = useTranslation();
  const status = statusOf(error);
  if (status === 403) return <ForbiddenPage />;
  if (status === 404) return <NotFoundPage />;
  if (status === 401) {
    return (
      <p role="status" className="text-body-large text-on-surface-variant">
        {t('session.redirecting')}
      </p>
    );
  }
  return (
    <Alert role="alert" variant="destructive" className="flex-col">
      <AlertTitle>{t(status === 0 ? 'error.offlineTitle' : 'error.title')}</AlertTitle>
      <AlertDescription>{t(status === 0 ? 'error.offline' : 'error.load')}</AlertDescription>
      {retry && (
        <Button variant="outline" onClick={retry}>
          {t('action.retry')}
        </Button>
      )}
    </Alert>
  );
}

/** Why a change failed, in the words of the UI (never the server's text). */
export function MutationError({ error }: { error: unknown }) {
  const { t } = useTranslation();
  if (!error) return null;
  const status = statusOf(error);
  const key =
    status === 0
      ? 'error.offline'
      : status === 400
        ? 'error.invalid'
        : status === 403
          ? 'error.forbidden'
          : status === 404
            ? 'error.gone'
            : status === 409
              ? 'error.conflict'
              : 'error.save';
  return (
    <Alert role="alert" variant="destructive">
      <AlertDescription>{t(key)}</AlertDescription>
    </Alert>
  );
}
