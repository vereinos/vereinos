import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { LogOut } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { errorKind } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { wrapButtonClass } from './wrap-button';

/**
 * Signs out, for places that ask to sign out and in again. A failure goes
 * to onError, for a live region of the caller.
 */
export function SignOutButton({
  variant = 'ghost',
  onError,
}: {
  variant?: 'ghost' | 'outline' | 'default';
  onError: (message: string) => void;
}) {
  const { t } = useTranslation();
  const { signOut } = useAuth();
  const [signingOut, setSigningOut] = useState(false);

  async function leave() {
    if (signingOut) return;
    setSigningOut(true);
    onError('');
    try {
      await signOut();
    } catch (err) {
      onError(t(`auth.error.${errorKind(err)}`));
      setSigningOut(false);
    }
  }

  return (
    <Button variant={variant} className={wrapButtonClass} aria-disabled={signingOut || undefined} onClick={() => void leave()}>
      <LogOut aria-hidden="true" />
      {t('auth.account.signOut')}
    </Button>
  );
}
