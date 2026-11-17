import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { KeyRound } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { addPasskey, errorKind, listPasskeys, listSessions, needsReauth, passkeysSupported, type PasskeyInfo } from '@/lib/auth';
import { loadChoice, PASSKEY_WIZARD_KEY, saveChoice, type WizardChoice } from '@/lib/guests';
import { AddPasskeyDialog } from './add-passkey-dialog';
import { wrapButtonClass } from './wrap-button';

/** How long after redeeming a link a guest without passkey may add one (ReauthWindow of the core). */
export const PASSKEY_WINDOW_MS = 10 * 60_000;

export type GuestPasskeys =
  | { state: 'loading' }
  | { state: 'error' }
  | {
      state: 'ready';
      passkeys: PasskeyInfo[];
      /**
       * A passkey can be added now: within 10 minutes of redeeming the link
       * on this device, or with a passkey to confirm.
       */
      canAdd: boolean;
    };

/**
 * The passkeys of the signed-in guest and whether one can be added. A
 * guest without passkey can add one only right after a link (the session
 * of this device is that young); the core decides, this only hides the
 * button outside that window.
 */
export function useGuestPasskeys(): { passkeys: GuestPasskeys; reload: () => Promise<void> } {
  const [passkeys, setPasskeys] = useState<GuestPasskeys>({ state: 'loading' });
  const reload = useCallback(async () => {
    try {
      const [list, sessions] = await Promise.all([listPasskeys(), listSessions()]);
      const current = sessions.find((s) => s.current);
      const young = current !== undefined && Date.now() - new Date(current.createdAt).getTime() < PASSKEY_WINDOW_MS;
      setPasskeys({ state: 'ready', passkeys: list, canAdd: passkeysSupported() && (list.length > 0 || young) });
    } catch {
      setPasskeys({ state: 'error' });
    }
  }, []);
  useEffect(() => {
    void reload();
  }, [reload]);
  return { passkeys, reload };
}

/**
 * The assistant "Set up a passkey?" for a guest, on the existing dialog:
 * "Later" reminds on the next visit, "Not now" never again. Without
 * WebAuthn the caller does not open it. It is meant for the minutes after
 * a link: a guest without passkey has nothing to confirm with later.
 */
export function GuestPasskeyWizard({
  open,
  account,
  onDone,
}: {
  open: boolean;
  account: string;
  onDone: (added: boolean) => void;
}) {
  const { t } = useTranslation();
  const choose = (choice: WizardChoice) => {
    saveChoice(PASSKEY_WIZARD_KEY, account, choice);
    onDone(false);
  };
  return (
    <AddPasskeyDialog
      open={open}
      title={t('guests.passkey.title')}
      intro={t('guests.passkey.intro')}
      onClose={() => choose('later')}
      choices={{ onLater: () => choose('later'), onNotNow: () => choose('notNow') }}
      onAdd={async (name, signal, report) => {
        try {
          await addPasskey(name, signal);
          saveChoice(PASSKEY_WIZARD_KEY, account, null);
          onDone(true);
          return true;
        } catch (err) {
          report(needsReauth(err) ? t('guests.passkey.window') : t(`auth.error.${errorKind(err)}`));
          return false;
        }
      }}
    />
  );
}

/**
 * The reminder after "Later" in the passkey assistant, on the waiting page
 * and on "My guest access": shown while the guest has no passkey and can
 * still add one. "Set up passkey" opens the assistant again, "Not now"
 * hides it for good. hidden keeps the assistant mounted but the card out.
 */
export function GuestPasskeyReminder({
  account,
  passkeys,
  reload,
  hidden = false,
}: {
  account: string;
  passkeys: GuestPasskeys;
  reload: () => Promise<void>;
  hidden?: boolean;
}) {
  const { t } = useTranslation();
  const [choice, setChoice] = useState(() => (account ? loadChoice(PASSKEY_WIZARD_KEY, account) : null));
  const [wizard, setWizard] = useState(false);
  const remind = choice === 'later' && passkeys.state === 'ready' && passkeys.passkeys.length === 0 && passkeys.canAdd;

  return (
    <>
      {remind && !hidden && (
        <section
          aria-labelledby="guest-passkey-reminder"
          className="flex flex-col items-start gap-3 rounded-large bg-secondary-container p-4 text-on-secondary-container"
          data-passkey-reminder=""
        >
          <h2 id="guest-passkey-reminder" className="text-title-medium">
            {t('guests.passkey.title')}
          </h2>
          <p className="text-body-medium">{t('guests.passkey.reminder')}</p>
          <div className="flex flex-wrap gap-2">
            <Button className={wrapButtonClass} onClick={() => setWizard(true)}>
              <KeyRound aria-hidden="true" />
              {t('guests.passkey.continue')}
            </Button>
            <Button
              variant="ghost"
              className={wrapButtonClass}
              onClick={() => {
                saveChoice(PASSKEY_WIZARD_KEY, account, 'notNow');
                setChoice('notNow');
              }}
            >
              {t('guests.passkey.notNow')}
            </Button>
          </div>
        </section>
      )}
      <GuestPasskeyWizard
        open={wizard}
        account={account}
        onDone={() => {
          setWizard(false);
          setChoice(loadChoice(PASSKEY_WIZARD_KEY, account));
          void reload();
        }}
      />
    </>
  );
}
