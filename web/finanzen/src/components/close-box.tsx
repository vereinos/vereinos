import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useCountPreview, useCounts } from '@/api/hooks';
import { formatDay } from '@/lib/format';
import { useOnline } from '@/lib/online';
import type { Account, Count } from '@/types';
import { CloseBoxDialog } from './close-box-dialog';

/**
 * "Kasse schließen" as a section of a page: with a count to close on the
 * button and its dialog, else a sentence and a link to count first (no
 * button that can only fail). Offline the button is disabled and says
 * why. onDone gets the message and the account the balance went to.
 */
export function CloseBoxSection({
  account,
  count,
  hint,
  countLink,
  onDone,
}: {
  account: Account;
  count: Count | null;
  hint: string;
  /** Links to the count page: false on the count page itself. */
  countLink: boolean;
  onDone: (message: string, targetId: string) => void;
}) {
  const { t } = useTranslation();
  const id = useId();
  const online = useOnline();
  const [closing, setClosing] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  return (
    <section aria-labelledby={`${id}-title`} className="flex max-w-xl flex-col items-start gap-2">
      <h2 id={`${id}-title`} className="text-title-medium">
        {t('closeBox.button')}
      </h2>
      {count ? (
        <>
          <p className="text-body-medium text-on-surface-variant">{hint}</p>
          <Button ref={button} variant="outline" disabled={!online} aria-describedby={online ? undefined : `${id}-offline`} onClick={() => setClosing(true)}>
            {t('closeBox.button')}
          </Button>
          {!online && (
            <p id={`${id}-offline`} className="text-body-medium text-on-surface-variant">
              {t('closeBox.offline')}
            </p>
          )}
        </>
      ) : (
        <>
          <p className="text-body-medium text-on-surface-variant">{t('closeBox.needCount')}</p>
          {countLink && (
            <Button asChild variant="outline">
              <Link to={`/count?account=${encodeURIComponent(account.id)}`}>{t('closeBox.toCount')}</Link>
            </Button>
          )}
        </>
      )}
      {closing && count && (
        <CloseBoxDialog
          account={account}
          count={count}
          countLink={countLink}
          onClose={() => {
            setClosing(false);
            button.current?.focus();
          }}
          onDone={(m, target) => {
            setClosing(false);
            onDone(m, target);
          }}
        />
      )}
    </section>
  );
}

/**
 * The last count of a cash box if the box may close on it: the newest
 * count, and the balance today is still the counted one. The server
 * decides (an entry after the count that changes nothing is found only
 * there); undefined while loading or when the count cannot be asked.
 */
export function useCloseCount(account: Account, today: string): Count | null | undefined {
  const preview = useCountPreview(account.id, today || null);
  const last = preview.data?.last_counted_on ?? null;
  const counts = useCounts(last ? account.id : null, last ? Number(last.slice(0, 4)) : null);
  if (!preview.data) return undefined;
  if (!last) return null;
  if (!counts.data) return undefined;
  const newest = counts.data[0];
  return newest && newest.counted_on === last && newest.counted_cents === preview.data.book_cents ? newest : null;
}

/** "Kasse schließen" in the cash book of a cash box, from its last count. */
export function LedgerCloseBox({ account, today, onDone }: { account: Account; today: string; onDone: (message: string, targetId: string) => void }) {
  const { t, i18n } = useTranslation();
  const count = useCloseCount(account, today);
  if (count === undefined) return null;
  return (
    <CloseBoxSection
      account={account}
      count={count}
      hint={count ? t('closeBox.hintLedger', { day: formatDay(count.counted_on, i18n.language) }) : ''}
      countLink
      onDone={onDone}
    />
  );
}
