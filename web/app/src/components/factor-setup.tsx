import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { addPasskey, beginTOTP, errorKind, needsReauth, type TOTPSetup } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { AddPasskeyDialog } from './add-passkey-dialog';
import { TOTPDialog } from './totp-dialog';

/**
 * Sets up the first own factor of an account that signed in with an
 * external provider only. Such a session cannot confirm itself again: the
 * sign-in counts as confirmation for 10 minutes, after that only signing
 * in again helps (403 reauth_required).
 */
export function useFactorSetup(
  /**
   * Runs in the same render that opens a setup dialog, e.g. to close the
   * dialog that offered it (so the focus is not handed back after the new
   * one took it).
   */
  onOpen: () => void = () => {},
): {
  startPasskey: () => void;
  startTotp: () => Promise<void>;
  busy: boolean;
  /** Error outside the dialogs, for a live region of the caller. */
  error: string;
  dialogs: ReactNode;
} {
  const { t } = useTranslation();
  const { refresh } = useAuth();
  const [addOpen, setAddOpen] = useState(false);
  const [totpSetup, setTotpSetup] = useState<TOTPSetup | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const explain = (err: unknown) =>
    needsReauth(err) ? t('auth.secondFactor.signInAgain') : t(`auth.error.${errorKind(err)}`);

  async function startTotp() {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      const totp = await beginTOTP();
      onOpen();
      setTotpSetup(totp);
    } catch (err) {
      setError(explain(err));
    } finally {
      setBusy(false);
    }
  }

  const dialogs = (
    <>
      <AddPasskeyDialog
        open={addOpen}
        onClose={() => setAddOpen(false)}
        onAdd={async (name, signal, report) => {
          report('');
          try {
            await addPasskey(name, signal);
          } catch (err) {
            report(explain(err));
            return false;
          }
          setAddOpen(false);
          await refresh();
          return true;
        }}
      />
      <TOTPDialog
        setup={totpSetup}
        onClose={() => setTotpSetup(null)}
        onDone={() => {
          setTotpSetup(null);
          void refresh();
        }}
      />
    </>
  );

  return {
    startPasskey: () => {
      setError('');
      onOpen();
      setAddOpen(true);
    },
    startTotp,
    busy,
    error,
    dialogs,
  };
}
