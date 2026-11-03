// Entries of another account wait on this device (2g-ii-e). Until the
// person decides, the app shows only their number: no routes, no queue,
// no snapshots, and nothing is sent.
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { useDiscardForeign } from '@/api/hooks';
import { api } from '@/lib/api';
import { goTo } from '@/lib/navigate';
import { useTitle } from '@/lib/title';
import type { Me } from '@/types';
import { ConfirmDialog } from './confirm-dialog';

export function ForeignEntries({ me }: { me: Me }) {
  const { t } = useTranslation();
  const count = me.foreignEntries ?? 0;
  const discard = useDiscardForeign();
  const [asking, setAsking] = useState(false);
  const [leaving, setLeaving] = useState(false);
  const [logoutFailed, setLogoutFailed] = useState(false);
  useTitle(t('foreignEntries.title'));

  // Only the module's session ends here; signing out happens in the core.
  // Without it the core would sign this account in again at once.
  const previous = async () => {
    setLeaving(true);
    setLogoutFailed(false);
    try {
      await api.logout();
    } catch {
      setLogoutFailed(true);
      setLeaving(false);
      return;
    }
    goTo(me.coreUrl);
  };

  return (
    <section className="flex flex-col items-start gap-4">
      <div role="alert" className="flex flex-col gap-2">
        <h1 className="text-headline-small">{t('foreignEntries.title')}</h1>
        <p className="text-body-large text-on-surface-variant">{t('foreignEntries.text', { count })}</p>
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('foreignEntries.previousHint')}</p>
      {logoutFailed && (
        <Alert role="alert" variant="destructive">
          <AlertDescription>{t('foreignEntries.logoutFailed')}</AlertDescription>
        </Alert>
      )}
      {discard.isError && (
        <Alert role="alert" variant="destructive">
          <AlertDescription>{t('foreignEntries.discardFailed')}</AlertDescription>
        </Alert>
      )}
      <div className="flex flex-wrap gap-2">
        <Button type="button" className="whitespace-normal" autoFocus disabled={leaving} onClick={() => void previous()}>
          {t('foreignEntries.previous')}
        </Button>
        <Button
          type="button"
          variant="destructive"
          className="whitespace-normal"
          disabled={leaving || discard.isPending}
          onClick={() => setAsking(true)}
        >
          {t('foreignEntries.discard')}
        </Button>
      </div>
      <ConfirmDialog
        open={asking}
        title={t('foreignEntries.confirmTitle', { count })}
        text={t('foreignEntries.confirmText')}
        confirm={t('foreignEntries.confirm')}
        busy={discard.isPending}
        offlineOk
        onCancel={() => setAsking(false)}
        onConfirm={() => {
          setAsking(false);
          discard.mutate(me);
        }}
      />
    </section>
  );
}
