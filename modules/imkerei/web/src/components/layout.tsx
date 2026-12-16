import { WifiOff } from 'lucide-react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { useOnline } from '@/lib/online';
import { AppNav } from './app-nav';
import { QueueStatus } from './queue-status';
import { TopBar } from './top-bar';

/**
 * Every page: the top bar of the core, the module menu (bar or rail), the
 * chip of the offline queue, a hint without network, the content in one
 * column (mobile first). Without network bar and menu may be missing (their
 * scripts come from the core); the breadcrumbs stay. bare leaves out menu
 * and chip (the page about entries of another account links nowhere).
 */
export function Layout({ coreURL, bare = false, children }: { coreURL: string | null; bare?: boolean; children: ReactNode }) {
  const { t } = useTranslation();
  const online = useOnline();
  return (
    <div className="bg-background text-on-surface flex min-h-[calc(100dvh-var(--vos-nav-inset-bottom,0px))] flex-col">
      <a
        href="#main"
        className="bg-primary text-on-primary text-label-large sr-only z-10 rounded-full focus:not-sr-only focus:fixed focus:start-2 focus:top-2 focus:inline-flex focus:min-h-12 focus:items-center focus:px-4"
      >
        {t('nav.skip')}
      </a>
      <TopBar coreURL={coreURL} />
      {!bare && <AppNav />}
      <main id="main" tabIndex={-1} className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-4 p-4">
        {!bare && <QueueStatus />}
        {!online && (
          <Alert role="status">
            <WifiOff aria-hidden="true" />
            <AlertDescription>{t('offline.banner')}</AlertDescription>
          </Alert>
        )}
        {children}
      </main>
    </div>
  );
}
