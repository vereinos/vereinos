import { useTranslation } from 'react-i18next';
import { LoaderCircle } from 'lucide-react';

/**
 * Button content while a code or passkey is being checked. It tells people
 * that their click arrived, so they do not click again.
 */
export function Checking() {
  const { t } = useTranslation();
  return (
    <>
      <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />
      {t('auth.security.checking')}
    </>
  );
}
