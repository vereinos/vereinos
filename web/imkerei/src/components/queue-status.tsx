import { CloudUpload } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation } from 'react-router';
import { useQueue } from '@/lib/queue';

/**
 * The chip under the top bar while the offline queue holds something:
 * "n warten auf Übertragung", "Wird gesendet …" or "n Konflikte", with a
 * link to the page /queue, not on that page itself. The live region
 * stays, so changes are read out.
 */
export function QueueStatus() {
  const { t } = useTranslation();
  const { entries, sending } = useQueue();
  const here = useLocation().pathname === '/queue';
  const conflicts = entries.filter((e) => e.state === 'conflict').length;
  const waiting = entries.length - conflicts;
  const parts = sending
    ? [t('queue.chip.sending')]
    : [waiting > 0 && t('queue.chip.waiting', { count: waiting }), conflicts > 0 && t('queue.chip.conflicts', { count: conflicts })].filter(
        (x): x is string => !!x,
      );
  return (
    <div aria-live="polite" className="empty:hidden">
      {parts.length > 0 && !here && (
        <Link
          to="/queue"
          className={
            conflicts > 0 && !sending
              ? 'bg-error-container text-on-error-container text-label-large inline-flex min-h-12 items-center gap-2 rounded-small px-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring'
              : 'bg-secondary-container text-on-secondary-container text-label-large inline-flex min-h-12 items-center gap-2 rounded-small px-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring'
          }
        >
          <CloudUpload aria-hidden="true" className="size-5" />
          {parts.join(' · ')}
        </Link>
      )}
    </div>
  );
}
