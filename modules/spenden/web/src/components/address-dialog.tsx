import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { api } from '@/lib/api';
import { useOnline } from '@/lib/online';
import type { DonorAddress } from '@/types';
import { Modal } from './modal';
import { ChangeError } from './states';

/**
 * "Anschrift anzeigen": first the notice that the server logs the view
 * (ADDRESS_SHOWN), then the full address, in this dialog only. It is
 * fetched without the query cache and kept only in the state of the
 * dialog, which closing empties.
 */
export function AddressDialog({ donorId, open, onClose }: { donorId: string; open: boolean; onClose: () => void }) {
  const { t } = useTranslation();
  const online = useOnline();
  const id = useId();
  const [shown, setShown] = useState<DonorAddress | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const close = () => {
    setShown(null);
    setError(null);
    setBusy(false);
    onClose();
  };
  const show = async () => {
    setBusy(true);
    setError(null);
    try {
      setShown(await api.donorAddress(donorId));
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };
  const a = shown?.address;
  return (
    <Modal open={open} labelledBy={`${id}-title`} describedBy={`${id}-text`} onClose={close}>
      <div className="flex flex-col gap-4">
        <h2 id={`${id}-title`} className="text-headline-small">
          {t('donor.addressTitle')}
        </h2>
        {shown ? (
          <div id={`${id}-text`} className="flex flex-col gap-1" data-address="">
            <p className="text-body-large">{shown.name}</p>
            {a ? (
              <>
                <p className="text-body-large">{a.street}</p>
                <p className="text-body-large">{`${a.postcode} ${a.city}`}</p>
                <p className="text-body-large">{a.country ?? 'DE'}</p>
              </>
            ) : (
              <p className="text-body-medium text-on-surface-variant">{t('donor.noAddress')}</p>
            )}
          </div>
        ) : (
          <p id={`${id}-text`} className="text-body-medium text-on-surface-variant">
            {t('donor.addressLogged')}
          </p>
        )}
        <ChangeError error={error} context="donor" />
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant={shown ? 'default' : 'ghost'} onClick={close} data-autofocus={shown ? '' : undefined}>
            {t(shown ? 'action.close' : 'action.cancel')}
          </Button>
          {!shown && (
            <Button type="button" onClick={() => void show()} disabled={busy || !online}>
              {t('donor.addressConfirm')}
            </Button>
          )}
        </div>
      </div>
    </Modal>
  );
}
