import { WifiOff } from 'lucide-react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { useOnline } from '@/lib/online';
import { AppNav } from './app-nav';
import { TopBar } from './top-bar';

/**
 * Every page: the top bar of the core, the module menu (bar or rail, only
 * with a session that may read), a hint without network and the content.
 * Without network nothing can be loaded or saved: the module keeps no data
 * on the device.
 */
export function Layout({ coreURL, nav, children }: { coreURL: string | null; nav: boolean; children: ReactNode }) {
  const { t } = useTranslation();
  const online = useOnline();
  return (
    <div className="bg-background text-on-surface flex min-h-[calc(100dvh-var(--vos-nav-inset-bottom,0px))] flex-col">
      <a
        href="#main"
        className="bg-primary text-on-primary text-label-large sr-only z-10 rounded-full focus:not-sr-only focus:fixed focus:start-2 focus:top-2 focus:inline-flex focus:min-h-12 focus:items-center focus:px-4 print:hidden"
      >
        {t('nav.skip')}
      </a>
      <TopBar coreURL={coreURL} />
      {nav && coreURL && <AppNav coreURL={coreURL} />}
      <main id="main" tabIndex={-1} className="mx-auto flex w-full max-w-6xl min-w-0 flex-1 flex-col gap-4 p-4">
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
