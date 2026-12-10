import { useCallback, useEffect, useId, useRef, useState, type RefObject } from 'react';
import { useTranslation } from 'react-i18next';
import { BellRing, Smartphone } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import {
  browserAndSystem,
  declineConsent,
  enablePush,
  hintChoice,
  isBrave,
  listDevices,
  permission,
  pushSupport,
  PushEnableError,
  removeDevice,
  setHintChoice,
  syncPush,
  thisDeviceId,
  type Device,
} from '@/lib/push';
import { helpHref } from '@/lib/help';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { wrapButtonClass } from './wrap-button';
import { Description } from './description';
import { Hint } from './hint';

/** The name of this device for the list, e.g. "Firefox auf Android". */
export function useDeviceLabel(): string {
  const { t } = useTranslation();
  const { browser, system } = browserAndSystem(navigator.userAgent);
  if (browser && system) return t('notifications.push.label', { browser, system });
  return browser || system;
}

/**
 * Confirms the device of this browser when the app starts with permission
 * "granted" (last seen, a renewed subscription, a new key of the core); a
 * device the account does not have any more stays off (syncPush). Failures
 * stay silent: the next start tries again. If the device consented to an
 * older dialog, it returns open: the owner shows PushConsentDialog with
 * variant "renew" until close is called.
 */
export function usePushSync(): { open: boolean; close: () => void } {
  const label = useDeviceLabel();
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (pushSupport() !== 'supported') return;
    let gone = false;
    syncPush(label).then(
      (result) => {
        if (result === 'consent' && !gone) setOpen(true);
      },
      () => undefined,
    );
    return () => {
      gone = true;
    };
    // Once per start of the app, not on every change of the language.
  }, []);
  const close = useCallback(() => setOpen(false), []);
  return { open, close };
}

/**
 * The dialog of usePushSync for the app shell, with a snackbar that says
 * what "Not now" or "Allow" did: the dialog closes, and without it a
 * person could not tell whether the click changed anything.
 */
export function PushRenew() {
  const { t } = useTranslation();
  const { open, close } = usePushSync();
  const [status, setStatus] = useState('');
  return (
    <>
      <PushConsentDialog
        variant="renew"
        open={open}
        onClose={(notNow) => {
          close();
          if (notNow) setStatus(t('notifications.push.declined'));
        }}
        onEnabled={() => {
          close();
          setStatus(t('notifications.push.enabled'));
        }}
      />
      <div
        aria-live="polite"
        aria-atomic="true"
        className="fixed inset-x-4 bottom-24 z-40 mx-auto max-w-xl empty:hidden medium:bottom-6"
      >
        {status && (
          <div className="flex flex-wrap items-center gap-2 rounded-extra-small bg-inverse-surface py-1 ps-4 pe-2 text-inverse-on-surface shadow-lg shadow-shadow/30">
            <p className="min-w-0 flex-1 text-body-medium">{status}</p>
            <Button variant="ghost" className={wrapButtonClass + ' text-inverse-primary hover:bg-inverse-primary/8'} onClick={() => setStatus('')}>
              {t('notifications.push.dialog.close')}
            </Button>
          </div>
        )}
      </div>
    </>
  );
}

/**
 * Moves the focus to the returned ref after the render that follows a
 * call of focus(): when the focused button goes away, the focus does not
 * fall to body. It runs after the effects of the children, so after
 * Dialog gave the focus back to its (maybe vanished) opener.
 */
function useFocusAfter<T extends HTMLElement>(): [RefObject<T | null>, () => void] {
  const ref = useRef<T>(null);
  const [n, setN] = useState(0);
  useEffect(() => {
    if (n > 0) ref.current?.focus();
  }, [n]);
  return [ref, () => setN((x) => x + 1)];
}

type DialogState = 'idle' | 'asking' | 'denied' | 'blocked' | 'unsupported' | 'error';

/** Whether this is Brave, asked once open is true (isBrave). */
function useBrave(open: boolean): boolean {
  const [brave, setBrave] = useState(false);
  useEffect(() => {
    if (!open) return;
    let gone = false;
    void isBrave().then((b) => {
      if (!gone) setBrave(b);
    });
    return () => {
      gone = true;
    };
  }, [open]);
  return brave;
}

/**
 * Explains push before the browser asks: only "Allow" calls
 * Notification.requestPermission, right in its click handler. "Not now"
 * is remembered like in the hint (onClose(true)). After a refusal or an
 * error the dialog offers "Try again" and "Close"; closing remembers
 * nothing. The notice on the push services in third countries describes
 * the main button: the click is the explicit consent of Art. 49(1)(a) GDPR
 * that records.Core names for Apple and Mozilla, stored by the core with
 * PUSH_CONSENT_VERSION. When the push service of the browser refuses the
 * subscription it says so, in Brave with the setting to turn on.
 *
 * Variant "renew" asks a device that consented to an older dialog: it
 * says why first, and "Not now" also signs the device off (declineConsent).
 * Closing changes nothing; the core sends nothing until the person agrees.
 */
export function PushConsentDialog({
  open,
  onClose,
  onEnabled,
  variant = 'new',
}: {
  open: boolean;
  onClose: (notNow?: boolean) => void;
  onEnabled: () => void;
  variant?: 'new' | 'renew';
}) {
  const { t } = useTranslation();
  const label = useDeviceLabel();
  const serviceId = useId();
  const [state, setState] = useState<DialogState>('idle');
  const brave = useBrave(open);

  useEffect(() => {
    if (open) setState('idle');
  }, [open]);

  function allow() {
    if (state === 'asking') return;
    setState('asking');
    enablePush(label).then(
      (result) => {
        if (result === 'granted') onEnabled();
        else if (result === 'denied') setState('denied');
        else onClose();
      },
      (e: unknown) => {
        if (e instanceof PushEnableError) setState(e.kind === 'unsupported' ? 'unsupported' : 'blocked');
        else setState(permission() === 'denied' ? 'denied' : 'error');
      },
    );
  }

  function notNow() {
    setHintChoice('notNow');
    if (variant === 'renew') void declineConsent();
    onClose(true);
  }

  const decided = state !== 'idle' && state !== 'asking';
  const errorText = {
    idle: '',
    asking: '',
    denied: t('notifications.push.denied'),
    blocked: t('notifications.push.blocked'),
    unsupported: t('notifications.push.unsupported'),
    error: t('notifications.push.enableError'),
  }[state];
  const button = decided ? t('notifications.push.dialog.retry') : t('notifications.push.dialog.allow');
  return (
    <Dialog
      open={open}
      title={variant === 'renew' ? t('notifications.push.dialog.renewTitle') : t('notifications.push.dialog.title')}
      onClose={() => onClose()}
    >
      {variant === 'renew' && <p className="text-body-medium">{t('notifications.push.dialog.renewIntro')}</p>}
      <p className="text-body-medium">{t('notifications.push.dialog.titleOnly')}</p>
      <p id={serviceId} className="text-body-medium">
        {t('notifications.push.dialog.service')} {t('notifications.push.dialog.consent', { button })}
      </p>
      <p className="text-body-medium">{t('notifications.push.dialog.revoke')}</p>
      {/* With the permission given already the browser does not ask again. */}
      {permission() !== 'granted' && (
        <p className="text-body-medium text-on-surface-variant">{t('notifications.push.dialog.browser', { button })}</p>
      )}
      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {state === 'asking' ? t('notifications.push.dialog.asking') : ''}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="flex flex-col gap-2 text-body-medium text-error empty:hidden">
        {errorText ? <p>{errorText}</p> : null}
        {state === 'blocked' && brave ? <p>{t('notifications.push.blockedBrave')}</p> : null}
      </div>
      {state === 'blocked' && <HelpLink href={helpHref('mitteilungen', 'blockiert')}>{t('notifications.push.blockedHelp')}</HelpLink>}
      <div className="flex flex-wrap justify-end gap-2">
        {decided ? (
          <Button variant={state === 'unsupported' ? 'default' : 'ghost'} className={wrapButtonClass} onClick={() => onClose()}>
            {t('notifications.push.dialog.close')}
          </Button>
        ) : (
          <Button variant="ghost" className={wrapButtonClass} onClick={notNow}>
            {t('notifications.push.dialog.notNow')}
          </Button>
        )}
        {state !== 'unsupported' && (
          <Button className={wrapButtonClass} aria-describedby={serviceId} aria-disabled={state === 'asking' || undefined} onClick={allow}>
            {button}
          </Button>
        )}
      </div>
    </Dialog>
  );
}

/**
 * The hint on top of the list: only where push works (or would from the
 * home screen on iPhone and iPad), nothing was decided in the browser and
 * this device has no subscription. "Later" hides it until the next
 * sign-in, "Not now" on this device for good.
 */
export function PushHint() {
  const { t } = useTranslation();
  const titleId = useId();
  const [support] = useState(pushSupport);
  const [visible, setVisible] = useState(
    () =>
      ((support === 'supported' && permission() === 'default') || support === 'ios-install') &&
      thisDeviceId() === null &&
      hintChoice() === null,
  );
  const [dialog, setDialog] = useState(false);
  const [status, setStatus] = useState('');
  const [statusRef, focusStatus] = useFocusAfter<HTMLDivElement>();

  function choose(choice: 'later' | 'notNow') {
    setHintChoice(choice);
    setVisible(false);
    setStatus(t('notifications.push.hint.chosen'));
    focusStatus();
  }

  return (
    <>
      <div ref={statusRef} tabIndex={-1} aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden focus:outline-hidden">
        {status}
      </div>
      {visible && (
        <section aria-labelledby={titleId} className="flex flex-col items-start gap-3 rounded-large bg-secondary-container p-4 text-on-secondary-container">
          <h2 id={titleId} className="flex items-center gap-2 text-title-medium">
            <BellRing aria-hidden="true" className="size-5" />
            {t('notifications.push.hint.title')}
          </h2>
          <p className="text-body-large">{t('notifications.push.hint.text')}</p>
          <p className="text-body-medium">{support === 'ios-install' ? t('notifications.push.hint.iosText') : t('notifications.push.hint.where')}</p>
          <div className="flex flex-wrap gap-2">
            {support === 'supported' && (
              <Button className={wrapButtonClass} onClick={() => setDialog(true)}>
                {t('notifications.push.hint.enable')}
              </Button>
            )}
            <Button variant="ghost" className={wrapButtonClass + ' text-on-secondary-container'} onClick={() => choose('later')}>
              {t('notifications.push.hint.later')}
            </Button>
            <Button variant="ghost" className={wrapButtonClass + ' text-on-secondary-container'} onClick={() => choose('notNow')}>
              {t('notifications.push.hint.notNow')}
            </Button>
          </div>
        </section>
      )}
      <PushConsentDialog
        open={dialog}
        onClose={(notNow) => {
          setDialog(false);
          if (notNow) choose('notNow');
        }}
        onEnabled={() => {
          setDialog(false);
          setVisible(false);
          setStatus(t('notifications.push.enabled'));
          focusStatus();
        }}
      />
    </>
  );
}

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; devices: Device[] };

/** Section "Alerts on these devices" (push) of the notification settings. */
export function PushDevices() {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const support = pushSupport();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [mine, setMine] = useState(thisDeviceId);
  const [perm, setPerm] = useState(permission);
  const [busy, setBusy] = useState<string | null>(null);
  const [dialog, setDialog] = useState<'new' | 'renew' | null>(null);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const [headingRef, focusHeading] = useFocusAfter<HTMLHeadingElement>();
  useEffect(() => {
    // Known before the click, so the dialog can name the Brave setting.
    if (support === 'supported') void isBrave();
  }, [support]);
  const day = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' });

  const reload = useCallback(async (signal?: AbortSignal) => {
    try {
      const devices = await listDevices(signal);
      if (!signal?.aborted) setLoad({ state: 'ready', devices });
    } catch {
      if (!signal?.aborted) setLoad({ state: 'error' });
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void reload(controller.signal);
    return () => controller.abort();
  }, [reload]);

  // Allowed in the site settings meanwhile: back in the tab, or when the
  // browser reports the change, the button to turn it on comes back.
  useEffect(() => {
    if (support !== 'supported') return;
    const update = () => setPerm(permission());
    const onVisible = () => {
      if (document.visibilityState === 'visible') update();
    };
    document.addEventListener('visibilitychange', onVisible);
    let watched: PermissionStatus | undefined;
    let gone = false;
    try {
      navigator.permissions
        ?.query({ name: 'notifications' })
        .then((s) => {
          if (gone) return;
          watched = s;
          s.addEventListener('change', update);
        })
        .catch(() => undefined);
    } catch {
      // no Permissions API: coming back to the tab is enough
    }
    return () => {
      gone = true;
      document.removeEventListener('visibilitychange', onVisible);
      watched?.removeEventListener('change', update);
    };
  }, [support]);

  function retryPermission() {
    const p = permission();
    setPerm(p);
    setError('');
    setStatus(p === 'denied' ? t('notifications.push.stillDenied') : '');
  }

  async function signOff(d: Device, name: string) {
    if (busy) return;
    setBusy(d.id);
    setStatus('');
    setError('');
    try {
      await removeDevice(d.id);
      setMine(thisDeviceId());
      setLoad((l) => (l.state === 'ready' ? { state: 'ready', devices: l.devices.filter((o) => o.id !== d.id) } : l));
      setStatus(t('notifications.push.signedOff', { name }));
      focusHeading();
    } catch {
      setError(t('notifications.push.signOffError'));
    } finally {
      setBusy(null);
    }
  }

  const devices = load.state === 'ready' ? load.devices : [];
  const thisOn = mine !== null && devices.some((d) => d.id === mine);

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4">
      <h2 ref={headingRef} id={titleId} tabIndex={-1} className="text-title-large focus:outline-hidden">
        {t('notifications.push.title')}
      </h2>
      <Description className="text-body-large text-on-surface-variant">{t('notifications.push.intro')}</Description>

      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>

      {support === 'unsupported' && <p className="text-body-medium">{t('notifications.push.unsupported')}</p>}
      {support === 'ios-install' && <p className="text-body-medium">{t('notifications.push.iosInstall')}</p>}
      {support === 'supported' && perm === 'denied' && (
        <div className="flex flex-col items-start gap-2">
          <p className="text-body-medium">{t('notifications.push.denied')}</p>
          <Button variant="outline" className={wrapButtonClass} onClick={retryPermission}>
            {t('notifications.push.retry')}
          </Button>
        </div>
      )}
      {support === 'supported' && perm !== 'denied' && load.state === 'ready' && !thisOn && (
        <Button className={wrapButtonClass + ' self-start'} onClick={() => setDialog('new')}>
          <Smartphone aria-hidden="true" />
          {t('notifications.push.enable')}
        </Button>
      )}

      {load.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('notifications.push.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-2">
          <p className="text-body-medium text-error">{t('notifications.push.loadError')}</p>
          <Button variant="outline" onClick={() => void reload()}>
            {t('notifications.retry')}
          </Button>
        </div>
      )}
      {load.state === 'ready' && devices.length === 0 && <p className="text-body-medium text-on-surface-variant">{t('notifications.push.empty')}</p>}
      {devices.length > 0 && (
        <ul className="flex flex-col gap-1">
          {devices.map((d) => {
            const name = d.label || t('notifications.push.unknownDevice');
            return (
              <li key={d.id} className="flex min-h-12 flex-wrap items-center justify-between gap-2 rounded-small px-2 py-1">
                <span className="flex flex-col">
                  <span className="text-body-large wrap-anywhere">
                    {name}
                    {d.id === mine && (
                      <span className="ms-2 rounded-small bg-primary-container px-2 text-label-medium text-on-primary-container">
                        {t('notifications.push.thisDevice')}
                      </span>
                    )}
                  </span>
                  <span className="text-body-small text-on-surface-variant">
                    {d.lastSuccessAt
                      ? t('notifications.push.lastSuccess', { date: day.format(d.lastSuccessAt) })
                      : t('notifications.push.since', { date: day.format(d.createdAt) })}
                  </span>
                  {!d.consentCurrent && (
                    <span className="text-body-small text-error">
                      {t('notifications.push.consentNeeded')}
                      {d.id !== mine && ` – ${t('notifications.push.consentElsewhere')}`}
                    </span>
                  )}
                </span>
                <span className="flex flex-wrap gap-2">
                  {!d.consentCurrent && d.id === mine && support === 'supported' && perm !== 'denied' && (
                    <Button className={wrapButtonClass} onClick={() => setDialog('renew')}>
                      {t('notifications.push.consentAgain')}
                    </Button>
                  )}
                  <Hint name="notifications.signOff">
                    <Button
                      variant="outline"
                      className={wrapButtonClass}
                      aria-label={t('notifications.push.signOffNamed', { name })}
                      aria-disabled={busy !== null || undefined}
                      onClick={() => void signOff(d, name)}
                    >
                      {t('notifications.push.signOff')}
                    </Button>
                  </Hint>
                </span>
              </li>
            );
          })}
        </ul>
      )}

      <PushConsentDialog
        open={dialog !== null}
        variant={dialog ?? 'new'}
        onClose={(notNow) => {
          const renew = dialog === 'renew';
          setDialog(null);
          setPerm(permission());
          if (renew && notNow) {
            // declineConsent signed this device off.
            setLoad((l) => (l.state === 'ready' ? { state: 'ready', devices: l.devices.filter((o) => o.id !== mine) } : l));
            setMine(thisDeviceId());
            const own = load.state === 'ready' ? load.devices.find((o) => o.id === mine) : undefined;
            setStatus(t('notifications.push.signedOff', { name: own?.label || t('notifications.push.unknownDevice') }));
            focusHeading();
          }
        }}
        onEnabled={() => {
          setDialog(null);
          setMine(thisDeviceId());
          setPerm(permission());
          setStatus(t('notifications.push.enabled'));
          focusHeading();
          void reload();
        }}
      />
    </section>
  );
}
