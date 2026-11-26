import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { keys, useChange } from '@/api/hooks';
import { api, ApiError } from '@/lib/api';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import type { Draft } from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { HelpLink } from './page';
import { ChangeError } from './states';

/** The amount a draft holds so far: the transfer, or the sum of its lines; null without one. */
function draftAmount(d: Draft): number | null {
  if (typeof d.payload.amount_cents === 'number') return d.payload.amount_cents;
  const sums = (d.payload.lines ?? []).map((l) => l.amount_cents ?? 0);
  const sum = sums.reduce((a, b) => a + b, 0);
  return sum > 0 ? sum : null;
}

/** Removes a draft from the cached list, after it was booked, discarded or gone. */
export function useForgetDraft() {
  const qc = useQueryClient();
  return (id: string) => qc.setQueryData(keys.drafts, (list: Draft[] | undefined) => list?.filter((d) => d.id !== id));
}

/**
 * The open drafts of an account: with the day they are kept until and the
 * reminder, "Fortsetzen" (/book?draft=<id>) and "Verwerfen" after a
 * question. A draft that is gone (draft_not_found) says so and leaves the
 * list. While lockId names the note of a restore lock, "Fortsetzen" points
 * at it: the draft opens, but booking it waits.
 */
export function DraftList({ drafts, onMessage, lockId }: { drafts: readonly Draft[]; onMessage: (text: string) => void; lockId?: string }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const forget = useForgetDraft();
  const [discard, setDiscard] = useState<Draft | null>(null);
  const remove = useChange((id: string) => api.deleteDraft(id), [keys.drafts]);
  const confirm = () => {
    if (!discard || remove.isPending) return;
    const d = discard;
    remove.mutate(d.id, {
      onSuccess: () => {
        forget(d.id);
        setDiscard(null);
        onMessage(t('drafts.discarded'));
      },
      onError: (err) => {
        if (err instanceof ApiError && err.code === 'draft_not_found') {
          forget(d.id);
          setDiscard(null);
        }
      },
    });
  };
  if (drafts.length === 0 && !remove.error) return null;
  return (
    <section aria-labelledby="drafts-title" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="drafts-title" className="text-title-large">
          {t('drafts.title')}
        </h2>
        <HelpLink href="/hilfe/finanzen#entwuerfe" />
      </div>
      <ChangeError error={remove.error} />
      <ul className="flex flex-col gap-3">
        {drafts.map((d) => {
          const amount = draftAmount(d);
          const text = d.payload.text?.trim() || t('drafts.noText');
          return (
            <li key={d.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <span className="text-title-medium break-words">{text}</span>
                {amount !== null && <span className="text-title-medium tabular-nums">{formatCents(amount, lang)}</span>}
              </div>
              <div className="text-body-medium text-on-surface-variant flex flex-wrap items-center gap-2">
                <span>{t('drafts.expires', { date: formatDay(d.expires_on, lang) })}</span>
                {d.reminder && <Badge variant="tertiary">{t('drafts.reminder')}</Badge>}
              </div>
              <div className="flex flex-wrap gap-2">
                <Button asChild variant="outline">
                  <Link to={`/book?draft=${encodeURIComponent(d.id)}`} aria-label={t('drafts.resumeLabel', { text })} aria-describedby={lockId}>
                    {t('drafts.resume')}
                  </Link>
                </Button>
                <Button variant="ghost" onClick={() => setDiscard(d)} aria-label={t('drafts.discardLabel', { text })}>
                  {t('drafts.discard')}
                </Button>
              </div>
            </li>
          );
        })}
      </ul>
      <ConfirmDialog
        open={discard !== null}
        title={t('drafts.discardTitle')}
        text={t('drafts.discardText')}
        confirm={t('drafts.discard')}
        busy={remove.isPending}
        onConfirm={confirm}
        onCancel={() => {
          setDiscard(null);
          remove.reset();
        }}
      />
    </section>
  );
}
