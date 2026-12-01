import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Skeleton } from '@vereinos/ui/components/skeleton';
import { ApiError } from '@/lib/api';
import { errorKey, type ErrorNames, errorValues } from '@/lib/errors';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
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
        <Link to="/">{t('nav.toLedger')}</Link>
      </Button>
    </Page>
  );
}

/** Without the right to read: the module has nothing to show. text names another missing right; children follow it (a help link). */
export function NoAccessPage({ text, children }: { text?: string; children?: ReactNode } = {}) {
  const { t } = useTranslation();
  return (
    <Page title={t('noAccess.title')} text={text ?? t('noAccess.text')}>
      {children}
    </Page>
  );
}

/** The status of a failed call; anything that is no ApiError counts as 500. */
export function statusOf(error: unknown): number {
  return error instanceof ApiError ? error.status : 500;
}

/** A failed load: a message in the words of the UI, with retry. */
export function ErrorView({ error, retry }: { error: unknown; retry?: () => void }) {
  const { t } = useTranslation();
  const status = statusOf(error);
  if (status === 401) {
    return (
      <p role="status" className="text-body-large text-on-surface-variant">
        {t('session.redirecting')}
      </p>
    );
  }
  if (status === 403) return <NoAccessPage />;
  const text = status === 0 ? 'error.offline' : status === 503 ? 'error.coreUnavailable' : 'error.load';
  return (
    <Alert role="alert" variant="destructive" className="flex-col">
      <AlertTitle>{t('error.title')}</AlertTitle>
      <AlertDescription>{t(text)}</AlertDescription>
      {retry && (
        <Button variant="outline" onClick={retry}>
          {t('action.retry')}
        </Button>
      )}
    </Alert>
  );
}

/**
 * Why a change failed, in the words of the UI (never the server's text),
 * with the day of cash_negative; names words the points and accounts a
 * refused closing names. children follow the text, as a hint what to do.
 */
export function ChangeError({ error, context, names, children }: { error: unknown; context?: string; names?: ErrorNames; children?: ReactNode }) {
  const { t, i18n } = useTranslation();
  if (!error) return null;
  return (
    <Alert role="alert" variant="destructive">
      <AlertDescription>
        {t(
          errorKey(error, context),
          errorValues(
            error,
            (d) => formatDay(d, i18n.language),
            (c) => formatCents(c, i18n.language),
            names,
            i18n.language,
          ),
        )}
        {children}
      </AlertDescription>
    </Alert>
  );
}

/** An empty list that says what to do next. */
export function Empty({ title, text, children }: { title: string; text?: string; children?: ReactNode }) {
  return (
    <div className="bg-surface-container-low border-outline-variant flex flex-col items-start gap-2 rounded-medium border p-4">
      <p className="text-title-medium">{title}</p>
      {text && <p className="text-body-medium text-on-surface-variant">{text}</p>}
      {children}
    </div>
  );
}
