import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { useOnline } from '@/lib/online';

/**
 * Without network, saving and deleting are off. The buttons say why: they
 * point with aria-describedby at a short visible text.
 */
export function useOfflineReason() {
  const { t } = useTranslation();
  const online = useOnline();
  const id = useId();
  return {
    online,
    describedBy: online ? undefined : id,
    reason: online ? null : (
      <p id={id} className="text-body-small text-on-surface-variant">
        {t('offline.reason')}
      </p>
    ),
  };
}
