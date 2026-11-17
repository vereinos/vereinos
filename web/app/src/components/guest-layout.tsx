import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { ChevronDown, LogOut, UserRound } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { errorKind } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { GUEST_ACCESS_PATH } from '@/lib/guests';
import { useSettings } from '@/lib/settings-context';

/**
 * Frame of the pages of a guest: the club's name and the menu "Sign out"
 * (with "My guest access") on top, one column below, 360 px first. The
 * heading takes the focus when the page opens and whenever step changes.
 * docTitle names the browser tab and never holds a name: it ends up in the
 * history. menu: false leaves the menu out (the page /gast before the link
 * is redeemed).
 */
export function GuestLayout({
  title,
  docTitle,
  step,
  club,
  menu = true,
  children,
}: {
  title: string;
  docTitle: string;
  step?: string;
  /** The club's name, when known better than from GET /club (peek). */
  club?: string;
  menu?: boolean;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const settings = useSettings();
  const heading = useRef<HTMLHeadingElement>(null);
  const name = club || settings.club?.name || t('app.name');

  useEffect(() => {
    heading.current?.focus();
  }, [step]);

  useEffect(() => {
    document.title = `${docTitle} – ${t('app.name')}`;
  }, [docTitle, t]);

  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <header className="flex min-h-16 items-center justify-between gap-2 bg-surface-container px-4 py-2">
        <p className="min-w-0 text-title-medium wrap-anywhere text-on-surface">{name}</p>
        {menu && <GuestMenu />}
      </header>
      <main id="main" className="mx-auto flex w-full max-w-xl flex-col gap-6 px-4 py-6">
        <h1 ref={heading} tabIndex={-1} className="text-headline-small wrap-anywhere focus:outline-hidden medium:text-headline-medium">
          {title}
        </h1>
        {children}
      </main>
    </div>
  );
}

/**
 * The button "Sign out" of a guest opens a small menu with "My guest
 * access" and "Sign out" (docs/konzept-gastkonten.md, section 5).
 */
function GuestMenu() {
  const { t } = useTranslation();
  const { signOut } = useAuth();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const panelId = useId();
  const wrapper = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!open) return;
    wrapper.current?.querySelector<HTMLElement>('[data-guest-menu] a, [data-guest-menu] button')?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setOpen(false);
        button.current?.focus();
      }
    };
    const onPointer = (e: PointerEvent) => {
      if (!wrapper.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('keydown', onKey);
    document.addEventListener('pointerdown', onPointer);
    return () => {
      document.removeEventListener('keydown', onKey);
      document.removeEventListener('pointerdown', onPointer);
    };
  }, [open]);

  async function leave() {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      await signOut();
    } catch (err) {
      setError(t(`auth.error.${errorKind(err)}`));
      setBusy(false);
    }
  }

  return (
    <div ref={wrapper} className="relative">
      <Button
        ref={button}
        variant="outline"
        aria-expanded={open}
        aria-controls={panelId}
        aria-label={t('guestAccess.menu.label')}
        onClick={() => setOpen((o) => !o)}
      >
        <LogOut aria-hidden="true" />
        {t('guestAccess.menu.button')}
        <ChevronDown aria-hidden="true" />
      </Button>
      <div
        id={panelId}
        data-guest-menu=""
        hidden={!open}
        className="absolute right-0 top-14 z-50 flex w-64 max-w-[calc(100vw-2rem)] flex-col gap-2 rounded-large bg-surface-container-high p-3 text-on-surface shadow-lg shadow-shadow/30"
      >
        <Link to={GUEST_ACCESS_PATH} onClick={() => setOpen(false)} className={cn(buttonVariants({ variant: 'ghost' }), 'justify-start')}>
          <UserRound aria-hidden="true" />
          {t('guestAccess.menu.access')}
        </Link>
        <Button variant="ghost" className="justify-start" aria-disabled={busy || undefined} onClick={() => void leave()}>
          <LogOut aria-hidden="true" />
          {t('guestAccess.signOut')}
        </Button>
        <div aria-live="assertive" className="text-body-medium text-error empty:hidden">
          {error}
        </div>
      </div>
    </div>
  );
}
