import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Outlet, useLocation } from 'react-router';
import { useTranslation } from 'react-i18next';
import type { VosTopbar } from '@vereinos/topbar';
import { cn } from '@vereinos/ui/lib/utils';
import { isAdminPath } from '@/lib/admin';
import { useAuth } from '@/lib/auth-context';
import { useSettings } from '@/lib/settings-context';
import { ClubWizardProvider } from '@/lib/club-wizard-context';
import { reloadPage } from '@/lib/reload';
import { ExportAccessProvider } from './export-access';
import { ImportAccessProvider } from './import-access';
import { Navigation } from './navigation';
import { PushRenew } from './push';
import { SecondFactorNoticeProvider } from './second-factor-notice';
import { SettingsMenu } from './settings-menu';
import { skipLinkClass } from './skip-link';
import { TopBar } from './top-bar';

export function AppShell() {
  const { t } = useTranslation();
  const { auth } = useAuth();
  const displayName = auth.state === 'ready' ? auth.status.account?.displayName : undefined;
  const admin = isAdminPath(useLocation().pathname);
  const { settings } = useSettings();
  const bar = useRef<VosTopbar>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const toggleSettings = useCallback(() => setSettingsOpen((o) => !o), []);
  const closeSettings = useCallback((returnFocus: boolean) => {
    setSettingsOpen(false);
    if (returnFocus) bar.current?.focusProfile();
  }, []);
  const isTrigger = useCallback((e: Event) => !!bar.current?.isProfileTarget(e), []);

  // Layout effect: runs before the page's own effects, which may set a more precise title.
  useLayoutEffect(() => {
    document.title = t('app.name');
  }, [t]);

  // Back/forward cache: "Back" after signing out in a later document would show this
  // frozen page with all loaded member data, without asking the server. Reloading lets
  // the guard check the session again.
  useEffect(() => {
    const onPageShow = (e: PageTransitionEvent) => {
      if (e.persisted) reloadPage();
    };
    window.addEventListener('pageshow', onPageShow);
    return () => window.removeEventListener('pageshow', onPageShow);
  }, []);

  return (
    <ExportAccessProvider>
      <ImportAccessProvider>
        <ClubWizardProvider>
          <SecondFactorNoticeProvider>
            <div className="min-h-dvh bg-background text-foreground">
              <a
                href="#main"
                className={cn(skipLinkClass, 'focus:fixed focus:top-2 focus:left-2')}
              >
                {t('shell.skipToContent')}
              </a>
              <TopBar barRef={bar} admin={admin} displayName={displayName} profileExpanded={settingsOpen} onProfile={toggleSettings} />
              <SettingsMenu open={settingsOpen} onClose={closeSettings} isTrigger={isTrigger} />
              <Navigation />
              <main
                id="main"
                tabIndex={-1}
                className={cn(
                  'mx-auto w-full max-w-5xl px-4 pt-6 pb-28 focus:outline-hidden medium:pb-8 medium:pr-6 motion-safe:transition-[padding]',
                  // The rail is 96px with labels, 80px without (Navigation); 24px to spare either way.
                  settings.rail === 'icons' ? 'medium:pl-26' : 'medium:pl-30',
                )}
              >
                <Outlet />
              </main>
              <PushRenew />
            </div>
          </SecondFactorNoticeProvider>
        </ClubWizardProvider>
      </ImportAccessProvider>
    </ExportAccessProvider>
  );
}
