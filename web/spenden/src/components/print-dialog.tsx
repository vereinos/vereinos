import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { openPrintout, PopupBlockedError } from '@vereinos/ui/lib/printout';
import { keys } from '@/api/hooks';
import { api } from '@/lib/api';
import type { Receipt } from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { HelpLink } from './page';
import { ChangeError } from './states';

/** The error of a page to print: a blocked window in words of its own, else as ChangeError; extra adds a sentence. */
export function PrintError({ error, context, extra }: { error: unknown; context?: string; extra?: string }) {
  const { t } = useTranslation();
  if (!error) return null;
  if (error instanceof PopupBlockedError) {
    return (
      <Alert role="alert" variant="destructive">
        <AlertDescription>{t('error.popupBlocked')}</AlertDescription>
      </Alert>
    );
  }
  return (
    <div className="flex flex-col gap-2">
      <ChangeError error={error} context={context} />
      {extra && <p className="text-body-medium text-on-surface-variant">{extra}</p>}
    </div>
  );
}

/**
 * Prints valid receipts (POST /api/receipts/print) after a question that
 * says which ones and that those printed before come as "Zweitschrift".
 * The window opens in the click on "Drucken", before the call.
 */
export function PrintDialog({ receipts, onClose, onDone }: { receipts: readonly Receipt[] | null; onClose: () => void; onDone: (message: string) => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const close = () => {
    setBusy(false);
    setError(null);
    onClose();
  };
  const print = async () => {
    if (!receipts || busy) return;
    setBusy(true);
    setError(null);
    try {
      await openPrintout(() => api.printReceipts(receipts.map((r) => r.id)));
      await qc.invalidateQueries({ queryKey: keys.receipts });
      setBusy(false);
      onDone(t('print.done', { count: receipts.length }));
    } catch (e) {
      setError(e);
      setBusy(false);
    }
  };
  const numbers = (receipts ?? []).map((r) => r.number).join(', ');
  return (
    <ConfirmDialog
      open={receipts !== null}
      title={t('print.title', { count: receipts?.length ?? 0 })}
      text={t('print.text', { numbers })}
      confirm={t('print.confirm')}
      tone="default"
      busy={busy}
      onCancel={close}
      onConfirm={() => void print()}
    >
      {error !== null && (
        <div className="mb-4">
          <PrintError error={error} context="receipt" />
        </div>
      )}
      <HelpLink href="/hilfe/spenden-bestaetigungen#zweitschrift" className="-ms-3 mb-4" />
    </ConfirmDialog>
  );
}
