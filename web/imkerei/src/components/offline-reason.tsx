import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { useOnline } from '@/lib/online';
import { useQueue } from '@/lib/queue';

/**
 * Without network, saving and deleting are off. The buttons say why: they
 * point with aria-describedby at a short visible text. With queue (the
 * round and its quick check) saving stays on while the offline queue works;
 * online then means "can act".
 */
export function useOfflineReason({ queue = false }: { queue?: boolean } = {}) {
  const { t } = useTranslation();
  const network = useOnline();
  const { available } = useQueue();
  const online = network || (queue && available === true);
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
