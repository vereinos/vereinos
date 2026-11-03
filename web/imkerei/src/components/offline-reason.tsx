import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { useOnline } from '@/lib/online';
import { useQueue } from '@/lib/queue';

/**
 * Without network, saving and deleting are off. The buttons say why: they
 * point with aria-describedby at a short visible text. With queue (the
 * round, its quick check, the batch inspection) saving stays on while the
 * offline queue works; online then means "can act", and the text says that
 * what is saved goes later instead of naming a reason. text replaces the
 * reason where a page says it in its own words.
 */
export function useOfflineReason({ queue = false, text }: { queue?: boolean; text?: string } = {}) {
  const { t } = useTranslation();
  const network = useOnline();
  const { available } = useQueue();
  const online = network || (queue && available === true);
  const id = useId();
  return {
    online,
    describedBy: online ? undefined : id,
    reason: network ? null : (
      <p id={id} className="text-body-small text-on-surface-variant">
        {text ?? t(online ? 'offline.later' : 'offline.reason')}
      </p>
    ),
  };
}
