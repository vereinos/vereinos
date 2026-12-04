import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { ApiError } from '@/lib/api';
import { DISCONNECT_HELP, inboxApi, inboxKeys, openOf } from '@/lib/inbox';
import type { InboxSource } from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { HelpLink } from './page';

/**
 * "Quelle trennen" of a source nothing of which is booked or linked: a
 * question naming how many open proposals are ignored (also none) and the
 * open conflicts, then the call with that number. When the number changed
 * meanwhile the server refuses (source_changed) and the question shows the
 * new number; nothing was disconnected. onDone gets the text for the page,
 * onError any other refusal (the sources load anew).
 */
export function DisconnectButton({
  src,
  name,
  disabled = false,
  onDone,
  onError,
}: {
  src: InboxSource;
  name: string;
  /** While a fetch runs. */
  disabled?: boolean;
  onDone: (text: string) => void;
  onError: (e: unknown) => void;
}) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [asking, setAsking] = useState(false);
  const [open, setOpen] = useState(openOf(src));
  const [changed, setChanged] = useState(false);
  const [busy, setBusy] = useState(false);

  const disconnect = async () => {
    setBusy(true);
    try {
      const done = await inboxApi.disconnect(src.module, open);
      setAsking(false);
      onDone([t('inbox.disconnect.done', { name }), done.ignored > 0 ? t('inbox.disconnect.doneIgnored', { count: done.ignored }) : t('inbox.disconnect.doneNone')].join(' '));
      await qc.invalidateQueries({ queryKey: inboxKeys.all });
    } catch (e) {
      if (e instanceof ApiError && e.code === 'source_changed' && e.open !== undefined) {
        setOpen(e.open);
        setChanged(true);
      } else {
        setAsking(false);
        // source_booked of the cutoff speaks of the cutoff; here it is the disconnecting.
        onError(e instanceof ApiError && e.code === 'source_booked' ? new ApiError(409, 'disconnect_booked') : e);
      }
      await qc.invalidateQueries({ queryKey: inboxKeys.all });
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <Button
        variant="outline"
        disabled={disabled}
        aria-label={t('inbox.disconnect.openLabel', { name })}
        onClick={() => {
          setOpen(openOf(src));
          setChanged(false);
          setAsking(true);
        }}
      >
        {t('inbox.disconnect.open')}
      </Button>
      <ConfirmDialog
        open={asking}
        title={t('inbox.disconnect.askTitle', { name })}
        text={open === 0 ? t('inbox.disconnect.askNone') : t('inbox.disconnect.ask', { count: open })}
        confirm={t('inbox.disconnect.confirm')}
        tone="default"
        busy={busy}
        hold
        onConfirm={() => void disconnect()}
        onCancel={() => setAsking(false)}
        lead={
          changed ? (
            <p role="alert" className="text-body-medium text-error" data-inbox-disconnect-changed="">
              {t('inbox.disconnect.changed', { count: open })}
            </p>
          ) : undefined
        }
        extra={<HelpLink href={`${DISCONNECT_HELP}#trennen`} label={t('inbox.disconnect.help')} className="-ms-3" />}
      >
        <div className="text-body-medium mb-6 flex flex-col gap-2" data-inbox-disconnect-ask={open}>
          {src.conflicts > 0 && <p>{t('inbox.disconnect.conflicts', { count: src.conflicts })}</p>}
          <p>{t('inbox.disconnect.after')}</p>
        </div>
      </ConfirmDialog>
    </>
  );
}

/**
 * Why a source cannot be disconnected (something of it is booked or
 * linked) and what to do: with a booking nothing, linked only take the
 * links back first.
 */
export function DisconnectBlocked({ src }: { src: InboxSource }) {
  const { t } = useTranslation();
  const booked = (src.counts?.BOOKED ?? 0) > 0;
  return (
    <div className="text-body-small text-on-surface-variant flex flex-col items-start gap-1" data-inbox-disconnect-blocked={booked ? 'booked' : 'linked'}>
      <p>{t('inbox.disconnect.blocked')}</p>
      <p>{t(booked ? 'inbox.disconnect.blockedBooked' : 'inbox.disconnect.blockedLinked')}</p>
      <div className="flex flex-wrap items-center gap-x-1">
        {!booked && (
          <Button asChild variant="ghost" className="-ms-3">
            <Link to={`/inbox?source=${encodeURIComponent(src.module)}&state=MATCHED`}>{t('inbox.disconnect.toLinked')}</Link>
          </Button>
        )}
        <HelpLink href={`${DISCONNECT_HELP}#nicht-moeglich`} label={t('inbox.disconnect.whyNot')} className={booked ? '-ms-3' : undefined} />
      </div>
    </div>
  );
}
