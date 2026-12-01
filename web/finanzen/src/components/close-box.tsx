import { ChevronDown } from 'lucide-react';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { useCountPreview, useCounts, useYears } from '@/api/hooks';
import { ApiError } from '@/lib/api';
import { formatDay } from '@/lib/format';
import { useOnline } from '@/lib/online';
import type { Account, Count } from '@/types';
import { CloseBoxDialog, type Recount, RecountAction } from './close-box-dialog';

/**
 * Whether a cash box may close: on count (its last one, balance unchanged
 * since), not before a count ("count"), or not on a count in a closed year
 * ("year_closed" with its day): both are counted again first.
 */
export type CloseState = { kind: 'ready'; count: Count } | { kind: 'count' } | { kind: 'year_closed'; day: string };

/**
 * "Kasse schließen" as a section of a page, neutral: what closing needs,
 * then with a count to close on the button and its dialog, else a sentence
 * and the way to count first (no button that can only fail). Offline the
 * button is disabled and says why. collapsed folds it away under its
 * question (the cash book, where it is rarely wanted). onDone gets the
 * message and the account the balance went to (null: requested, waiting
 * for a second person).
 */
export function CloseBoxSection({
  account,
  state,
  hint,
  recount,
  collapsed = false,
  onDone,
}: {
  account: Account;
  state: CloseState;
  /** What the count means for closing, under the general sentence. */
  hint: string;
  recount: Recount;
  collapsed?: boolean;
  onDone: (message: string, targetId: string | null) => void;
}) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const online = useOnline();
  const [closing, setClosing] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const body = (
    <div className="flex flex-col items-start gap-2">
      <p className="text-body-medium text-on-surface-variant">{t('closeBox.intro')}</p>
      {state.kind === 'ready' ? (
        <>
          {hint && <p className="text-body-medium text-on-surface-variant">{hint}</p>}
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
          <p className="text-body-medium text-on-surface-variant">
            {state.kind === 'year_closed' ? t('closeBox.yearClosed', { day: formatDay(state.day, i18n.language) }) : t('closeBox.needCount')}
          </p>
          <RecountAction account={account} recount={recount} />
        </>
      )}
      {closing && state.kind === 'ready' && (
        <CloseBoxDialog
          account={account}
          count={state.count}
          recount={recount}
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
    </div>
  );
  if (collapsed) {
    return (
      <details className="bg-surface-container-low border-outline-variant group max-w-xl rounded-medium border">
        <summary className="flex min-h-12 cursor-pointer list-none items-center gap-3 rounded-medium p-4 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring [&::-webkit-details-marker]:hidden">
          <h2 className="text-title-medium min-w-0 flex-1 break-words">{t('closeBox.section')}</h2>
          <ChevronDown aria-hidden="true" className="text-on-surface-variant size-6 shrink-0 transition-transform group-open:rotate-180 motion-reduce:transition-none" />
        </summary>
        <div className="border-outline-variant mx-4 border-t pt-3 pb-4">{body}</div>
      </details>
    );
  }
  return (
    <section aria-labelledby={`${id}-title`} className="flex max-w-xl flex-col items-start gap-2">
      <h2 id={`${id}-title`} className="text-title-medium">
        {t('closeBox.section')}
      </h2>
      {body}
    </section>
  );
}

/**
 * Whether the cash box may close, from its last count: the newest count,
 * the balance today is still the counted one, and the year of the count is
 * not closed. Without a fiscal year of today the balance is the one at the
 * end of the year before (nothing can be booked after it). The server
 * decides (an entry after the count that changes nothing, a target counted
 * later or an opening in a later year are found only there); undefined
 * while loading or when the count cannot be asked.
 */
export function useCloseState(account: Account, today: string): CloseState | undefined {
  const years = useYears();
  const current = useCountPreview(account.id, today || null);
  const noYear = current.error instanceof ApiError && current.error.code === 'year_not_found';
  const before = useCountPreview(noYear ? account.id : null, noYear ? `${Number(today.slice(0, 4)) - 1}-12-31` : null);
  const preview = noYear ? before.data : current.data;
  const last = preview?.last_counted_on ?? null;
  const counts = useCounts(last ? account.id : null, last ? Number(last.slice(0, 4)) : null);
  if (!preview || !years.data) return undefined;
  if (!last) return { kind: 'count' };
  if (years.data.find((y) => y.year === Number(last.slice(0, 4)))?.state === 'CLOSED') return { kind: 'year_closed', day: last };
  if (!counts.data) return undefined;
  const newest = counts.data[0];
  return newest && newest.counted_on === last && newest.counted_cents === preview.book_cents ? { kind: 'ready', count: newest } : { kind: 'count' };
}

/** "Kasse schließen" in the cash book of a cash box, folded away, from its last count. */
export function LedgerCloseBox({ account, today, onDone }: { account: Account; today: string; onDone: (message: string, targetId: string | null) => void }) {
  const { t, i18n } = useTranslation();
  const state = useCloseState(account, today);
  if (state === undefined) return null;
  return (
    <CloseBoxSection
      account={account}
      state={state}
      hint={state.kind === 'ready' ? t('closeBox.hintLedger', { day: formatDay(state.count.counted_on, i18n.language) }) : ''}
      recount="link"
      collapsed
      onDone={onDone}
    />
  );
}
