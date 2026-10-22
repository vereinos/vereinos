import { useLayoutEffect } from 'react';
import { Outlet } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Navigation } from './navigation';

export function AppShell() {
  const { t } = useTranslation();

  // Layout effect: runs before the page's own effects, which may set a more precise title.
  useLayoutEffect(() => {
    document.title = t('app.name');
  }, [t]);

  return (
    <div className="min-h-dvh bg-background text-foreground">
      <a
        href="#main"
        className="sr-only z-50 rounded-full bg-primary px-6 py-3 text-label-large text-primary-foreground focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:outline-3 focus:outline-solid focus:outline-offset-2 focus:outline-ring"
      >
        {t('shell.skipToContent')}
      </a>
      <Navigation />
      <main
        id="main"
        tabIndex={-1}
        className="mx-auto w-full max-w-5xl px-4 pt-6 pb-28 focus:outline-hidden medium:pb-8 medium:pl-30 medium:pr-6"
      >
        <Outlet />
      </main>
    </div>
  );
}
