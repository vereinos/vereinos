import { useCallback, useId, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Info, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { helpHref } from '@/lib/help';
import { moduleName, type Capability, type CapabilityGrace, type ModuleInfo, type ModuleOrigin } from '@/lib/modules';
import { Checking } from './checking';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { BlockedHint } from './hint';
import { useManageErrorText } from './module-dialogs';
import { wrapButtonClass } from './wrap-button';

/** The section of the help about capabilities. */
export const CAPABILITIES_HELP = helpHref('module-faehigkeiten');

/** The text of the dialog by origin, under modules.capabilities.<capability>. */
const ORIGIN_TEXT = { project: 'projectText', publisher: 'foreignText', manual: 'manualText', unknown: 'unknownText' } as const;

/** The hint "not_from_catalog" by origin, under modules.capabilities. */
const OFFLINE_OFF_TEXT = { project: 'notFromCatalog', publisher: 'notFromCatalog', manual: 'installedByHand', unknown: 'originUnknown' } as const;

/** One question: may module (by its name) from publisher use capability? */
export interface CapabilityQuestion {
  module: string;
  publisher: string;
  /** Only a module of the project needs no tick. */
  origin: ModuleOrigin;
  capability: Capability;
}

/**
 * The dialog that asks whether a module may use a capability: title and
 * text by capability and origin; a module not from the project needs the
 * tick before "Allow" goes. "Do not allow" goes on without it; Escape
 * cancels what asked.
 */
export function CapabilityConsentDialog({
  question: q,
  onAllow,
  onDeny,
  onCancel,
  busy = false,
  error = '',
}: {
  question: CapabilityQuestion | null;
  onAllow: () => void;
  onDeny: () => void;
  onCancel: () => void;
  busy?: boolean;
  error?: string;
}) {
  const { t } = useTranslation();
  const reasonId = useId();
  const errorId = useId();
  // A tick counts only for the text it was set under. Reset while
  // rendering, not in an effect: the next question never shows the old tick.
  const key = q ? `${q.module}/${q.capability}/${q.origin}/${q.publisher}` : '';
  const [tick, setTick] = useState({ key, checked: false });
  if (tick.key !== key) setTick({ key, checked: false });
  const checked = tick.key === key && tick.checked;

  const origin = q?.origin ?? 'project';
  const foreign = origin !== 'project';
  // Installed by hand or of unknown origin: "vereinos" is then only a name
  // nobody checked, so the texts do not ask to trust it.
  const unproven = origin === 'manual' || origin === 'unknown';
  const checkNeeded = t(`modules.capabilities.${unproven ? 'checkNeededOrigin' : 'checkNeeded'}`);
  const values = { module: q?.module ?? '', publisher: q?.publisher ?? '' };
  const base = `modules.capabilities.${q?.capability ?? 'offline'}`;
  const waiting = foreign && !checked;
  return (
    <Dialog open={q !== null} title={t(`${base}.${foreign ? 'foreignTitle' : 'projectTitle'}`, values)} onClose={onCancel} role="alertdialog">
      <div
        className={cn('flex flex-col gap-3', foreign && 'rounded-medium bg-error-container p-4 text-on-error-container')}
        data-capability-consent={q?.capability}
        data-capability-origin={origin}
      >
        <div className="flex items-start gap-2 text-body-medium wrap-anywhere">
          {foreign && <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />}
          <div className="flex min-w-0 flex-col gap-2" data-capability-text="">
            {t(`${base}.${ORIGIN_TEXT[origin]}`, values)
              .split('\n\n')
              .map((paragraph, i) => (
                <p key={i}>{paragraph}</p>
              ))}
          </div>
        </div>
        {foreign && (
          <label
            className={cn(
              'flex min-h-12 cursor-pointer items-start gap-3 rounded-small px-1 py-1 text-body-large',
              'has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring',
            )}
          >
            <input
              type="checkbox"
              checked={checked}
              onChange={(e) => setTick({ key, checked: e.target.checked })}
              className="mt-1 size-5 shrink-0 accent-primary"
              data-capability-check=""
            />
            <span className="min-w-0 wrap-anywhere">{t(`${base}.${unproven ? 'originCheck' : 'foreignCheck'}`, values)}</span>
          </label>
        )}
      </div>
      <HelpLink href={CAPABILITIES_HELP}>{t('modules.capabilities.help')}</HelpLink>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" className={wrapButtonClass} onClick={onDeny} aria-disabled={busy || undefined} data-capability-deny="">
          {t('modules.capabilities.deny')}
        </Button>
        <BlockedHint reason={waiting && checkNeeded}>
          <Button
            variant={foreign ? 'destructive' : 'default'}
            className={cn(wrapButtonClass, waiting && 'opacity-38')}
            aria-disabled={waiting || busy || undefined}
            aria-describedby={[waiting && reasonId, error && errorId].filter(Boolean).join(' ') || undefined}
            onClick={() => {
              if (!waiting && !busy) onAllow();
            }}
            data-capability-allow=""
          >
            {busy ? <Checking /> : t('modules.capabilities.allow')}
          </Button>
        </BlockedHint>
      </div>
      {waiting && (
        <p id={reasonId} className="text-body-medium text-on-surface-variant" data-capability-waiting="">
          {checkNeeded}
        </p>
      )}
      <div id={errorId} aria-live="assertive" className="text-body-medium text-error empty:hidden" data-capability-error="">
        {error}
      </div>
    </Dialog>
  );
}

/**
 * Asks one capability after the other before an install or update. ask
 * resolves with the capabilities the person allowed, in their order, and
 * with null when the person cancelled (Escape): then nothing starts.
 */
export function useCapabilityConsent(): [
  ask: (module: string, publisher: string, origin: ModuleOrigin, capabilities: readonly Capability[]) => Promise<Capability[] | null>,
  dialog: ReactNode,
] {
  const [state, setState] = useState<{ questions: CapabilityQuestion[]; allowed: Capability[] } | null>(null);
  const resolve = useRef<((v: Capability[] | null) => void) | null>(null);

  const ask = useCallback((module: string, publisher: string, origin: ModuleOrigin, capabilities: readonly Capability[]) => {
    if (capabilities.length === 0) return Promise.resolve<Capability[] | null>([]);
    return new Promise<Capability[] | null>((res) => {
      resolve.current = res;
      setState({ questions: capabilities.map((capability) => ({ module, publisher, origin, capability })), allowed: [] });
    });
  }, []);

  function answer(allow: boolean | null) {
    if (!state) return;
    const [current, ...rest] = state.questions;
    const allowed = allow && current ? [...state.allowed, current.capability] : state.allowed;
    if (allow === null || rest.length === 0) {
      setState(null);
      resolve.current?.(allow === null ? null : allowed);
      resolve.current = null;
      return;
    }
    setState({ questions: rest, allowed });
  }

  const dialog = (
    <CapabilityConsentDialog
      question={state?.questions[0] ?? null}
      onAllow={() => answer(true)}
      onDeny={() => answer(false)}
      onCancel={() => answer(null)}
    />
  );
  return [ask, dialog];
}

/** Date and time in the language of the page. */
function useDateTime(): (iso: string) => string {
  const { i18n } = useTranslation();
  return (iso) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'long', timeStyle: 'short' }).format(new Date(iso));
}

/** The names of modules in the language of the page, as a list. */
function useNameList(): (names: string[]) => string {
  const { i18n } = useTranslation();
  return (names) => new Intl.ListFormat(i18n.language, { style: 'long', type: 'conjunction' }).format(names);
}

/**
 * The hint of the takeover of the offline mode at the head of the module
 * list: while it checks, until when offline keeps running; afterwards,
 * per module, that offline is off.
 */
export function CapabilityGraceHint({ grace, modules }: { grace: CapabilityGrace | null; modules: ModuleInfo[] }) {
  const { t, i18n } = useTranslation();
  const dateTime = useDateTime();
  const list = useNameList();
  if (!grace || grace.modules.length === 0) return null;
  const names = grace.modules.map((id) => {
    const m = modules.find((x) => x.id === id);
    return m ? moduleName(m, i18n.language) : id;
  });
  return (
    <div
      className={cn(
        'flex flex-col gap-2 rounded-medium p-4',
        grace.expired ? 'bg-error-container text-on-error-container' : 'bg-secondary-container text-on-secondary-container',
      )}
      role="status"
      data-capability-grace={grace.expired ? 'expired' : 'running'}
    >
      {grace.expired ? (
        names.map((name) => (
          <p key={name} className="flex items-start gap-2 text-body-medium">
            <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
            {t('modules.capabilities.lapsed', { module: name })}
          </p>
        ))
      ) : (
        <p className="flex items-start gap-2 text-body-medium">
          <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          {t('modules.capabilities.grace', { modules: list(names), date: dateTime(grace.until) })}
        </p>
      )}
    </div>
  );
}

/**
 * "What the module may do in addition" on the page of a module: each
 * capability it asks for, whether it is allowed, and "Allow" (asking
 * first, by origin) or "Switch off" (asking first); the hints of the
 * takeover. onAllow and onSwitchOff run the call (with the confirmation
 * of the session) and reload; an error stays in the dialog.
 */
export function ModuleCapabilities({
  module: m,
  grace,
  canAct,
  onAllow,
  onSwitchOff,
}: {
  module: ModuleInfo;
  grace: CapabilityGrace | null;
  canAct: boolean;
  onAllow: (c: Capability) => Promise<void>;
  onSwitchOff: (c: Capability) => Promise<void>;
}) {
  const { t, i18n } = useTranslation();
  const errorText = useManageErrorText();
  const dateTime = useDateTime();
  const name = moduleName(m, i18n.language);
  const [allowing, setAllowing] = useState<Capability | null>(null);
  const [switching, setSwitching] = useState<Capability | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const caps = m.capabilities;

  async function run(fn: () => Promise<void>, done: () => void) {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      await fn();
      done();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex flex-col gap-3" data-capabilities={m.id}>
      <p className="text-body-medium text-on-surface-variant">{t('modules.capabilities.intro')}</p>
      {m.offlineHint === 'grace' && grace && (
        <p className="text-body-medium" data-offline-hint="grace">
          {t('modules.capabilities.grace', { modules: name, date: dateTime(grace.until) })}
        </p>
      )}
      {m.offlineHint === 'lapsed' && (
        <p className="flex items-start gap-2 rounded-medium bg-error-container p-3 text-body-medium text-on-error-container" data-offline-hint="lapsed">
          <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          {t('modules.capabilities.lapsed', { module: name })}
        </p>
      )}
      {m.offlineHint === 'not_from_catalog' && (
        <p className="text-body-medium" data-offline-hint="not_from_catalog">
          {t(`modules.capabilities.${OFFLINE_OFF_TEXT[m.origin]}`)}
        </p>
      )}
      {caps.requested.length === 0 ? (
        <p className="text-body-medium">{t('modules.capabilities.none')}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {caps.requested.map((c) => {
            const on = caps.effective.includes(c);
            return (
              <li key={c} className="flex flex-wrap items-center justify-between gap-2" data-capability={c} data-capability-state={on ? 'on' : 'off'}>
                <span className="text-body-large">
                  {t(`modules.capabilities.names.${c}`)}: {t(on ? 'modules.capabilities.on' : 'modules.capabilities.off')}
                </span>
                {canAct && (
                  <Button
                    variant="outline"
                    className={wrapButtonClass}
                    onClick={() => {
                      setError('');
                      if (on) setSwitching(c);
                      else setAllowing(c);
                    }}
                    data-capability-action={on ? 'switch-off' : 'allow'}
                  >
                    {t(on ? 'modules.capabilities.switchOff' : 'modules.capabilities.allow')}
                  </Button>
                )}
              </li>
            );
          })}
        </ul>
      )}
      <HelpLink href={CAPABILITIES_HELP}>{t('modules.capabilities.help')}</HelpLink>

      <CapabilityConsentDialog
        question={allowing ? { module: name, publisher: m.publisher, origin: m.origin, capability: allowing } : null}
        busy={busy}
        error={error}
        onAllow={() => allowing && void run(() => onAllow(allowing), () => setAllowing(null))}
        onDeny={() => setAllowing(null)}
        onCancel={() => setAllowing(null)}
      />
      <Dialog
        open={switching !== null}
        title={t(`modules.capabilities.${switching ?? 'offline'}.offTitle`, { module: name })}
        onClose={() => setSwitching(null)}
      >
        <p className="text-body-medium" data-capability-off-text="">
          {t(`modules.capabilities.${switching ?? 'offline'}.offText`, { module: name })}
        </p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" className={wrapButtonClass} onClick={() => setSwitching(null)} data-capability-off-cancel="">
            {t('modules.capabilities.cancel')}
          </Button>
          <Button
            className={wrapButtonClass}
            aria-disabled={busy || undefined}
            onClick={() => switching && void run(() => onSwitchOff(switching), () => setSwitching(null))}
            data-capability-off-confirm=""
          >
            {busy ? <Checking /> : t('modules.capabilities.switchOff')}
          </Button>
        </div>
        <div aria-live="assertive" className="text-body-medium text-error empty:hidden" data-capability-error="">
          {error}
        </div>
      </Dialog>
    </div>
  );
}

/** An installed module whose stored manifest needs a newer VereinOS. */
export function TooNewHint() {
  const { t } = useTranslation();
  return (
    <p className="flex flex-wrap items-center gap-x-2 text-body-medium" data-too-new="">
      <span>{t('modules.tooNew.text')}</span>
      <HelpLink href={helpHref('kern-update', 'einzelner-server')}>{t('modules.tooNew.link')}</HelpLink>
    </p>
  );
}
