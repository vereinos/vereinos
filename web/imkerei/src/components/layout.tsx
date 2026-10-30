import { WifiOff } from 'lucide-react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { useOnline } from '@/lib/online';
import { TopBar } from './top-bar';

/**
 * Every page: the top bar of the core, a hint without network, the content
 * in one column (mobile first, no side bar).
 */
export function Layout({ coreURL, children }: { coreURL: string | null; children: ReactNode }) {
  const { t } = useTranslation();
  const online = useOnline();
  return (
    <div className="bg-background text-on-surface flex min-h-dvh flex-col">
      <a
        href="#main"
        className="bg-primary text-on-primary text-label-large sr-only z-10 rounded-full px-4 py-3 focus:not-sr-only focus:fixed focus:start-2 focus:top-2"
      >
        {t('nav.skip')}
      </a>
      <TopBar coreURL={coreURL} />
      <main id="main" tabIndex={-1} className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-4 p-4">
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
