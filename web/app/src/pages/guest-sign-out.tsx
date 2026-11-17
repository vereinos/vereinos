import { useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { UserRound } from 'lucide-react';
import { buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { GuestLayout } from '@/components/guest-layout';
import { SignOutButton } from '@/components/sign-out-button';
import { wrapButtonClass } from '@/components/wrap-button';
import { GUEST_ACCESS_PATH } from '@/lib/guests';

/**
 * "Sign out" for a guest, where the menu of the top bar in a module leads.
 * Signing out needs the click on this page, on the core's own origin: a
 * link or a GET alone never signs out.
 */
export function GuestSignOutPage() {
  const { t } = useTranslation();
  const [error, setError] = useState('');
  return (
    <GuestLayout title={t('guestSignOut.title')} docTitle={t('guestSignOut.title')}>
      <p className="text-body-large">{t('guestSignOut.text')}</p>
      <p className="text-body-medium text-on-surface-variant">{t('guestSignOut.pending')}</p>
      <div className="flex flex-col items-start gap-2 medium:flex-row">
        <SignOutButton variant="default" onError={setError} />
        <Link to={GUEST_ACCESS_PATH} className={cn(buttonVariants({ variant: 'ghost' }), wrapButtonClass)}>
          <UserRound aria-hidden="true" />
          {t('guestSignOut.back')}
        </Link>
      </div>
      <div aria-live="assertive" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
    </GuestLayout>
  );
}
