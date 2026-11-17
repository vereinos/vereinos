import { useEffect, useState } from 'react';
import { safeUrl } from '@vereinos/topbar/data';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { KeyRound, UserRound } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { GuestAppList, useGuestApps } from '@/components/guest-apps';
import { GuestLayout } from '@/components/guest-layout';
import { GuestPasskeyWizard, useGuestPasskeys } from '@/components/guest-passkey';
import { SignOutButton } from '@/components/sign-out-button';
import { wrapButtonClass } from '@/components/wrap-button';
import { useAuth } from '@/lib/auth-context';
import { GUEST_ACCESS_PATH, listHosts, loadChoice, loadLastApp, PASSKEY_WIZARD_KEY, pickGuestApp, saveChoice, type Host } from '@/lib/guests';
import { replacePage } from '@/lib/reload';

type Hosts = { state: 'loading' } | { state: 'error' } | { state: 'ready'; hosts: Host[] };

/**
 * Where a guest lands. With one module it goes straight there, with several
 * to the one chosen last in this browser, else it lists "Your apps".
 * Without a module, or when they do not load, it waits: it names who
 * shares something and links "My guest access". Addresses come only from
 * GET /api/v1/topbar and only as http(s).
 */
export function GuestStartPage() {
  const { t } = useTranslation();
  const { auth } = useAuth();
  const apps = useGuestApps();
  const [hosts, setHosts] = useState<Hosts>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const { passkeys, reload } = useGuestPasskeys();
  const account = auth.state === 'guest' ? auth.me.id : '';
  const [choice, setChoice] = useState(() => (account ? loadChoice(PASSKEY_WIZARD_KEY, account) : null));
  const [wizard, setWizard] = useState(false);
  const [signOutError, setSignOutError] = useState('');

  useEffect(() => {
    const controller = new AbortController();
    setHosts({ state: 'loading' });
    listHosts(controller.signal).then(
      (list) => !controller.signal.aborted && setHosts({ state: 'ready', hosts: list }),
      () => !controller.signal.aborted && setHosts({ state: 'error' }),
    );
    return () => controller.abort();
  }, [attempt]);

  const target = apps.state === 'ready' ? safeUrl(pickGuestApp(apps.apps, account ? loadLastApp(account) : null)?.url) : undefined;
  useEffect(() => {
    if (target) replacePage(target);
  }, [target]);
  const view = apps.state === 'loading' || target ? 'opening' : apps.state === 'ready' && apps.apps.length > 0 ? 'choose' : 'waiting';

  // "Later" in the passkey assistant: a reminder while a passkey can still be added.
  const remind = choice === 'later' && passkeys.state === 'ready' && passkeys.passkeys.length === 0 && passkeys.canAdd;

  let text = '';
  if (hosts.state === 'ready') {
    // The oldest host first (listHosts sorts).
    text = hosts.hosts.length === 1 ? t('guestStart.oneHost', { name: hosts.hosts[0]!.name }) : t('guestStart.manyHosts');
  }

  const title = view === 'waiting' ? t('guestStart.title') : t('guestStart.appsTitle');
  return (
    <GuestLayout title={title} docTitle={title} step={view}>
      {view === 'opening' && (
        <p role="status" className="text-body-large">
          {t('guestStart.opening')}
        </p>
      )}
      {view === 'choose' && apps.state === 'ready' && (
        <>
          <p id="guest-apps-intro" className="text-body-large">
            {t('guestStart.appsIntro')}
          </p>
          <GuestAppList apps={apps.apps} account={account} labelledBy="guest-apps-intro" />
        </>
      )}
      {view === 'waiting' && hosts.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('guestStart.loading')}
        </p>
      )}
      {view === 'waiting' && hosts.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('guestStart.error')}
          </p>
          <Button variant="outline" onClick={() => setAttempt((n) => n + 1)}>
            {t('guests.accept.retry')}
          </Button>
        </div>
      )}
      {view === 'waiting' && hosts.state === 'ready' && (
        <>
          <p className="text-body-large wrap-anywhere">{text}</p>
          <p className="text-body-medium text-on-surface-variant">{t('guestStart.later')}</p>
        </>
      )}

      {remind && view !== 'opening' && (
        <section
          aria-labelledby="guest-passkey-reminder"
          className="flex flex-col items-start gap-3 rounded-large bg-secondary-container p-4 text-on-secondary-container"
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

      <div className="flex flex-col gap-2 medium:flex-row">
        <Link to={GUEST_ACCESS_PATH} className={cn(buttonVariants({ variant: 'outline' }), wrapButtonClass)}>
          <UserRound aria-hidden="true" />
          {t('guestAccess.menu.access')}
        </Link>
        <SignOutButton variant="ghost" onError={setSignOutError} />
      </div>
      <div aria-live="assertive" className="text-body-medium text-error empty:hidden">
        {signOutError}
      </div>

      <GuestPasskeyWizard
        open={wizard}
        account={account}
        onDone={() => {
          setWizard(false);
          setChoice(loadChoice(PASSKEY_WIZARD_KEY, account));
          void reload();
        }}
      />
    </GuestLayout>
  );
}
