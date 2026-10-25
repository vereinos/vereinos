import { useCallback, useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { BellRing, Smartphone } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import {
  browserAndSystem,
  enablePush,
  hintChoice,
  listDevices,
  permission,
  pushSupport,
  removeDevice,
  setHintChoice,
  syncPush,
  thisDeviceId,
  type Device,
} from '@/lib/push';
import { Dialog } from './dialog';
import { wrapButtonClass } from './wrap-button';

/** The name of this device for the list, e.g. "Firefox auf Android". */
export function useDeviceLabel(): string {
  const { t } = useTranslation();
  const { browser, system } = browserAndSystem(navigator.userAgent);
  if (browser && system) return t('notifications.push.label', { browser, system });
  return browser || system;
}

/**
 * Reports the subscription of this device again when the app starts with
 * permission "granted" (last seen, a new key of the core). Failures stay
 * silent: the next start tries again.
 */
export function usePushSync() {
  const label = useDeviceLabel();
  useEffect(() => {
    if (pushSupport() !== 'supported') return;
    syncPush(label).catch(() => undefined);
    // Once per start of the app, not on every change of the language.
  }, []);
}

type DialogState = 'idle' | 'asking' | 'denied' | 'error';

/**
 * Explains push before the browser asks: only "Allow" calls
 * Notification.requestPermission, right in its click handler.
 */
export function PushConsentDialog({ open, onClose, onEnabled }: { open: boolean; onClose: () => void; onEnabled: () => void }) {
  const { t } = useTranslation();
  const label = useDeviceLabel();
  const [state, setState] = useState<DialogState>('idle');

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
      () => setState(permission() === 'denied' ? 'denied' : 'error'),
    );
  }

  return (
    <Dialog open={open} title={t('notifications.push.dialog.title')} onClose={onClose}>
      <p className="text-body-medium">{t('notifications.push.dialog.titleOnly')}</p>
      <p className="text-body-medium">{t('notifications.push.dialog.service')}</p>
      <p className="text-body-medium">{t('notifications.push.dialog.revoke')}</p>
      <p className="text-body-medium text-on-surface-variant">{t('notifications.push.dialog.browser')}</p>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {state === 'denied' ? t('notifications.push.denied') : state === 'error' ? t('notifications.push.enableError') : ''}
      </div>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" className={wrapButtonClass} onClick={onClose}>
          {t('notifications.push.dialog.notNow')}
        </Button>
        {state !== 'denied' && (
          <Button className={wrapButtonClass} aria-disabled={state === 'asking' || undefined} onClick={allow}>
            {t('notifications.push.dialog.allow')}
          </Button>
        )}
      </div>
    </Dialog>
  );
}

/**
 * The hint on top of the list: only where push works, nothing was decided
 * in the browser and this device has no subscription. "Later" hides it
 * until the next sign-in, "Not now" on this device for good.
 */
export function PushHint() {
  const { t } = useTranslation();
  const titleId = useId();
  const [visible, setVisible] = useState(
    () => pushSupport() === 'supported' && permission() === 'default' && thisDeviceId() === null && hintChoice() === null,
  );
  const [dialog, setDialog] = useState(false);
  const [status, setStatus] = useState('');

  function choose(choice: 'later' | 'notNow') {
    setHintChoice(choice);
    setVisible(false);
  }

  return (
    <>
      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      {visible && (
        <section aria-labelledby={titleId} className="flex flex-col items-start gap-3 rounded-large bg-secondary-container p-4 text-on-secondary-container">
          <h2 id={titleId} className="flex items-center gap-2 text-title-medium">
            <BellRing aria-hidden="true" className="size-5" />
            {t('notifications.push.hint.title')}
          </h2>
          <p className="text-body-large">{t('notifications.push.hint.text')}</p>
          <p className="text-body-medium">{t('notifications.push.hint.where')}</p>
          <div className="flex flex-wrap gap-2">
            <Button className={wrapButtonClass} onClick={() => setDialog(true)}>
              {t('notifications.push.hint.enable')}
            </Button>
            <Button variant="ghost" className={wrapButtonClass} onClick={() => choose('later')}>
              {t('notifications.push.hint.later')}
            </Button>
            <Button variant="ghost" className={wrapButtonClass} onClick={() => choose('notNow')}>
              {t('notifications.push.hint.notNow')}
            </Button>
          </div>
        </section>
      )}
      <PushConsentDialog
        open={dialog}
        onClose={() => setDialog(false)}
        onEnabled={() => {
          setDialog(false);
          setVisible(false);
          setStatus(t('notifications.push.enabled'));
        }}
      />
    </>
  );
}

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; devices: Device[] };

/** Section "Push on these devices" of the notification settings. */
export function PushDevices() {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const support = pushSupport();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [mine, setMine] = useState(thisDeviceId);
  const [perm, setPerm] = useState(permission);
  const [busy, setBusy] = useState<string | null>(null);
  const [dialog, setDialog] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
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
      <h2 id={titleId} className="text-title-large">
        {t('notifications.push.title')}
      </h2>
      <p className="text-body-large text-on-surface-variant">{t('notifications.push.intro')}</p>

      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>

      {support === 'unsupported' && <p className="text-body-medium">{t('notifications.push.unsupported')}</p>}
      {support === 'ios-install' && <p className="text-body-medium">{t('notifications.push.iosInstall')}</p>}
      {support === 'supported' && perm === 'denied' && <p className="text-body-medium">{t('notifications.push.denied')}</p>}
      {support === 'supported' && perm !== 'denied' && load.state === 'ready' && !thisOn && (
        <Button className={wrapButtonClass + ' self-start'} onClick={() => setDialog(true)}>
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
                </span>
                <Button
                  variant="outline"
                  className={wrapButtonClass}
                  aria-label={t('notifications.push.signOffNamed', { name })}
                  aria-disabled={busy !== null || undefined}
                  onClick={() => void signOff(d, name)}
                >
                  {t('notifications.push.signOff')}
                </Button>
              </li>
            );
          })}
        </ul>
      )}

      <PushConsentDialog
        open={dialog}
        onClose={() => {
          setDialog(false);
          setPerm(permission());
        }}
        onEnabled={() => {
          setDialog(false);
          setMine(thisDeviceId());
          setPerm(permission());
          setStatus(t('notifications.push.enabled'));
          void reload();
        }}
      />
    </section>
  );
}
