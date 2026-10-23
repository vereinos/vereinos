import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { KeyRound, LogOut, Smartphone } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { AuthLayout } from '@/components/auth-layout';
import { useFactorSetup } from '@/components/factor-setup';
import { errorKind } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';

/**
 * Shown instead of the app while the core restricts the session to setting
 * up a second factor: no navigation, no "later", only the two factors and
 * signing out.
 */
export function SecondFactorRequiredPage() {
  const { t } = useTranslation();
  const { signOut } = useAuth();
  const setup = useFactorSetup();
  const [signingOut, setSigningOut] = useState(false);
  const [signOutError, setSignOutError] = useState('');

  async function leave() {
    if (signingOut) return;
    setSigningOut(true);
    setSignOutError('');
    try {
      await signOut();
    } catch (err) {
      setSignOutError(t(`auth.error.${errorKind(err)}`));
      setSigningOut(false);
    }
  }

  return (
    <AuthLayout title={t('auth.secondFactor.required.title')}>
      <p className="text-body-large">{t('auth.secondFactor.required.intro')}</p>
      <p className="text-body-medium text-on-surface-variant">{t('auth.secondFactor.required.why')}</p>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {setup.error || signOutError}
      </div>
      <div className="flex flex-col items-start gap-2">
        <Button onClick={setup.startPasskey}>
          <KeyRound aria-hidden="true" />
          {t('auth.secondFactor.passkey')}
        </Button>
        <Button variant="outline" aria-disabled={setup.busy || undefined} onClick={() => void setup.startTotp()}>
          <Smartphone aria-hidden="true" />
          {t('auth.secondFactor.totp')}
        </Button>
        <Button variant="ghost" aria-disabled={signingOut || undefined} onClick={() => void leave()}>
          <LogOut aria-hidden="true" />
          {t('auth.account.signOut')}
        </Button>
      </div>
      {setup.dialogs}
    </AuthLayout>
  );
}
