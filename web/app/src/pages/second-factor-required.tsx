import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { KeyRound, Smartphone } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { AuthLayout } from '@/components/auth-layout';
import { useFactorSetup } from '@/components/factor-setup';
import { SignOutButton } from '@/components/sign-out-button';
import { wrapButtonClass } from '@/components/wrap-button';

/**
 * Shown instead of the app while the core restricts the session to setting
 * up a second factor: no navigation, no "later", only the two factors and
 * signing out.
 */
export function SecondFactorRequiredPage() {
  const { t } = useTranslation();
  const setup = useFactorSetup();
  const [signOutError, setSignOutError] = useState('');

  return (
    <AuthLayout title={t('auth.secondFactor.required.title')}>
      <p className="text-body-large">{t('auth.secondFactor.required.intro')}</p>
      <p className="text-body-medium">{t('auth.secondFactor.explain')}</p>
      <p className="text-body-medium text-on-surface-variant">{t('auth.secondFactor.required.why')}</p>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {setup.error || signOutError}
      </div>
      <p className="text-body-medium">{t('auth.secondFactor.recommended')}</p>
      <div className="flex flex-col items-start gap-2">
        <Button className={wrapButtonClass} onClick={setup.startPasskey}>
          <KeyRound aria-hidden="true" />
          {t('auth.secondFactor.passkey')}
        </Button>
        <Button
          variant="outline"
          className={wrapButtonClass}
          aria-disabled={setup.busy || undefined}
          onClick={() => void setup.startTotp()}
        >
          <Smartphone aria-hidden="true" />
          {t('auth.secondFactor.totp')}
        </Button>
        <SignOutButton onError={setSignOutError} />
      </div>
      {setup.dialogs}
    </AuthLayout>
  );
}
