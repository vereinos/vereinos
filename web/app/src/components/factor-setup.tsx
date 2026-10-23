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
  /** Runs when a setup dialog closes without a new factor (cancelled). */
  onCancel: () => void = () => {},
): {
  startPasskey: () => void;
  startTotp: () => Promise<void>;
  busy: boolean;
  /** Error outside the dialogs, for a live region of the caller. */
  error: string;
  /** The confirmation of the sign-in ran out: offer to sign out (error says why). */
  needsSignOut: boolean;
  dialogs: ReactNode;
} {
  const { t } = useTranslation();
  const { refresh } = useAuth();
  const [addOpen, setAddOpen] = useState(false);
  const [totpSetup, setTotpSetup] = useState<TOTPSetup | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [needsSignOut, setNeedsSignOut] = useState(false);

  const explain = (err: unknown) =>
    needsReauth(err) ? t('auth.secondFactor.signInAgain') : t(`auth.error.${errorKind(err)}`);

  /**
   * Without a fresh sign-in nothing here can work any more: close the setup
   * dialog and tell the caller, which offers to sign out.
   */
  function reauthNeeded(err: unknown): boolean {
    if (!needsReauth(err)) return false;
    setError(t('auth.secondFactor.signInAgain'));
    setNeedsSignOut(true);
    return true;
  }

  async function startTotp() {
    if (busy) return;
    setBusy(true);
    setError('');
    setNeedsSignOut(false);
    try {
      const totp = await beginTOTP();
      onOpen();
      setTotpSetup(totp);
    } catch (err) {
      if (!reauthNeeded(err)) setError(explain(err));
    } finally {
      setBusy(false);
    }
  }

  const dialogs = (
    <>
      <AddPasskeyDialog
        open={addOpen}
        onClose={() => {
          setAddOpen(false);
          onCancel();
        }}
        onAdd={async (name, signal, report) => {
          report('');
          try {
            await addPasskey(name, signal);
          } catch (err) {
            if (reauthNeeded(err)) {
              setAddOpen(false);
              onCancel();
            } else {
              report(explain(err));
            }
            return false;
          }
          setAddOpen(false);
          await refresh();
          return true;
        }}
      />
      <TOTPDialog
        setup={totpSetup}
        onClose={() => {
          setTotpSetup(null);
          onCancel();
        }}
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
      setNeedsSignOut(false);
      onOpen();
      setAddOpen(true);
    },
    startTotp,
    busy,
    error,
    needsSignOut,
    dialogs,
  };
}
