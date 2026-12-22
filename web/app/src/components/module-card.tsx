import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import {
  CircleArrowUp,
  CircleCheck,
  CircleHelp,
  CirclePause,
  ExternalLink,
  Hourglass,
  Info,
  KeyRound,
  ListChecks,
  Settings,
  ShieldAlert,
  TriangleAlert,
  Undo2,
  type LucideIcon,
} from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { DOMAIN_PATH } from '@/lib/domain';
import { helpHref } from '@/lib/help';
import { moduleDetailPath, moduleName, PUBLISHER_VEREINOS, type ModuleInfo, type ModuleJob, type ModuleState } from '@/lib/modules';
import { ADDRESS_FRESH_MS, freshUntil, useModuleAddress } from '@/lib/use-module-address';
import { ActionMenu, type MenuAction } from './action-menu';
import { Checking } from './checking';
import { HelpLink } from './help-link';
import { BlockedHint, Hint } from './hint';
import { AddressConsentBox, AddressConsentWaiting } from './module-address-consent';
import { useManageErrorText } from './module-dialogs';
import { TooNewHint } from './module-capabilities';
import { CardJobLine } from './module-job-bar';
import { wrapButtonClass } from './wrap-button';
import { Description } from './description';

const STATE_ICONS: Record<ModuleState, LucideIcon> = {
  running: CircleCheck,
  starting: Hourglass,
  stopped: CirclePause,
  failing: TriangleAlert,
  unknown: CircleHelp,
};

const STATE_CLASSES: Record<ModuleState, string> = {
  running: 'bg-secondary-container text-on-secondary-container',
  starting: 'bg-surface-container-highest text-on-surface',
  stopped: 'bg-surface-container-highest text-on-surface',
  failing: 'bg-error-container text-on-error-container',
  unknown: 'bg-surface-container-highest text-on-surface-variant',
};

/**
 * The short description of one of VereinOS' own modules, from the texts
 * of the UI by module ID; '' for any other module.
 */
export function useModuleSummary(): (id: string) => string {
  const { t, i18n } = useTranslation();
  return (id) => {
    const key = `modules.summary.${id}`;
    return /^[a-z0-9-]+$/.test(id) && i18n.exists(key) ? t(key) : '';
  };
}

/** A surface that keeps failing is "disturbed", whatever its container says. */
export function shownState(m: ModuleInfo): ModuleState {
  return m.disturbed ? 'failing' : m.state;
}

export function StateChip({ module: m }: { module: ModuleInfo }) {
  const { t } = useTranslation();
  const state = shownState(m);
  const Icon = STATE_ICONS[state];
  return (
    <span
      className={cn('inline-flex shrink-0 items-center gap-1 rounded-small px-2 py-1 text-label-large', STATE_CLASSES[state])}
      data-state={state}
    >
      <Icon aria-hidden="true" className="size-4" />
      {t(`modules.states.${state}`)}
    </span>
  );
}

/** The mark of a module not from VereinOS; nothing for VereinOS or an unknown publisher. */
export function ThirdPartyChip({ publisher }: { publisher?: string | null }) {
  const { t } = useTranslation();
  if (!publisher || publisher === PUBLISHER_VEREINOS) return null;
  return (
    <span
      className="inline-flex items-center gap-1 self-start rounded-small bg-tertiary-container px-2 py-0.5 text-label-large text-on-tertiary-container"
      data-third-party=""
    >
      <ShieldAlert aria-hidden="true" className="size-4 shrink-0" />
      {t('modules.publisher.third')}
    </span>
  );
}

/** What the single hint line of a card is about, by precedence. */
export type CardHint = 'failing' | 'unknown' | 'signIn' | 'update' | 'setup' | 'unfinished' | 'nextSteps';

/**
 * The one hint a card shows, the most pressing first: disturbed or state
 * unknown, sign-in missing, an update on offer, settings open, an
 * unfinished update, the next steps after adding it ("Later"). null when
 * nobody needs to act.
 */
export function cardHint(m: ModuleInfo, offer: boolean, nextSteps = false): CardHint | null {
  const state = shownState(m);
  if (state === 'failing') return 'failing';
  if (state === 'unknown') return 'unknown';
  if (!m.signIn) return 'signIn';
  if (offer) return 'update';
  if (m.setup && (m.setup.state === 'open' || m.setup.state === 'later')) return 'setup';
  if (m.update !== '') return 'unfinished';
  if (nextSteps) return 'nextSteps';
  return null;
}

/** Why start, back up and update wait: a job runs, or an update is unfinished. */
export type LockReason = 'job' | 'updating' | 'restorePending';

export function lockOf(m: ModuleInfo, jobRunning: boolean): LockReason | null {
  if (jobRunning) return 'job';
  return m.update === '' ? null : m.update === 'restore_pending' ? 'restorePending' : 'updating';
}

export interface HintProps {
  /** The version on offer as an update, unless put aside; null without. */
  offer: string | null;
  /** Opens the update dialog; set when the account may update now. */
  onUpdate?: () => void;
  /** Why "To the update" waits; null when it does not. */
  updateLock: LockReason | null;
  /** The catalog says the module has no surface of its own: "Set up" would do nothing. */
  noSurface: boolean;
  /** Set when the account may set up the sign-in of the module now; with the tick for addresses. */
  onSetUp?: (addressConsent: boolean) => Promise<void>;
  /** "Set up" installs a version that wants postal addresses without consent: it needs the tick. */
  askAddress: boolean;
  /** Said in place of a button the phone leaves out. */
  phoneNote?: string;
  /** Opens the page of the module at "Previous version" for an unfinished update; cards only. */
  onTakeBack?: () => void;
  /** The next steps put off with "Later", k of m done; the button opens them. Cards only. */
  nextSteps?: { done: number; total: number; onOpen: () => void };
}

/** The hint line of a card or of the detail page; nothing without a hint. */
export function HintLine({ module: m, titleId, ...p }: HintProps & { module: ModuleInfo; titleId: string }) {
  const { t } = useTranslation();
  const reasonId = useId();
  const hint = cardHint(m, p.offer !== null, p.nextSteps !== undefined && p.nextSteps.done < p.nextSteps.total);
  if (hint === null) return null;
  const line = 'flex items-start gap-2 text-body-medium';
  switch (hint) {
    case 'failing':
      return (
        <div className="flex flex-col items-start gap-1" data-hint={hint}>
          <p className={line}>
            <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-error" />
            <span>{t(m.disturbed ? 'modules.hint.disturbed' : 'modules.hint.failing')}</span>
          </p>
          <HelpLink href={helpHref('module', 'zustaende')}>{t('modules.statesHelp')}</HelpLink>
        </div>
      );
    case 'unknown':
      return (
        <div className="flex flex-col items-start gap-1" data-hint={hint}>
          <p className={line}>
            <CircleHelp aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-on-surface-variant" />
            <span>{t(m.managed ? 'modules.hint.unknown' : 'modules.hint.unmanaged')}</span>
          </p>
          <HelpLink href={helpHref('module', 'zustaende')}>{t('modules.statesHelp')}</HelpLink>
        </div>
      );
    case 'signIn':
      return <SignInMissing titleId={titleId} noSurface={p.noSurface} onSetUp={p.onSetUp} askAddress={p.askAddress} phoneNote={p.phoneNote} />;
    case 'update':
      return (
        <div className="flex flex-col items-start gap-2" data-hint={hint} data-update-offer={p.offer}>
          <p className={line}>
            <CircleArrowUp aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary" />
            <span>{t('modules.hint.update', { version: p.offer })}</span>
          </p>
          {p.onUpdate ? (
            <>
              <Hint name="modules.update" blocked={p.updateLock && t(`modules.locked.${p.updateLock}`)}>
                <Button
                  variant="secondary"
                  className={cn(wrapButtonClass, p.updateLock && 'opacity-38')}
                  aria-disabled={p.updateLock !== null || undefined}
                  aria-describedby={[titleId, p.updateLock && reasonId].filter(Boolean).join(' ')}
                  onClick={() => p.updateLock === null && p.onUpdate?.()}
                  data-update=""
                >
                  {t('modules.update.toUpdate')}
                </Button>
              </Hint>
              {p.updateLock && (
                <p id={reasonId} className="text-body-medium text-on-surface-variant" data-locked={p.updateLock}>
                  {t(`modules.locked.${p.updateLock}`)}
                </p>
              )}
            </>
          ) : (
            p.phoneNote && <p className="text-body-medium text-on-surface-variant" data-phone-note="">{p.phoneNote}</p>
          )}
        </div>
      );
    case 'setup':
      return (
        <p className={line} data-hint={hint}>
          <Settings aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-on-surface-variant" />
          <span>{t(m.setup?.state === 'later' ? 'modules.hint.setupLater' : 'modules.hint.setupOpen')}</span>
        </p>
      );
    case 'unfinished':
      return (
        <div className="flex flex-col items-start gap-1" data-hint={hint}>
          <p className={line}>
            <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-on-surface-variant" />
            <span>{t(m.update === 'restore_pending' ? 'modules.locked.restorePending' : 'modules.locked.updating')}</span>
          </p>
          {m.update === 'restore_pending' ? (
            <HelpLink href={helpHref('module', 'starten-anhalten')}>{t('modules.actions.help')}</HelpLink>
          ) : (
            <>
              {p.onTakeBack && (
                <Button variant="outline" className={wrapButtonClass} aria-describedby={titleId} onClick={p.onTakeBack} data-take-back="">
                  <Undo2 aria-hidden="true" />
                  {t('modules.rollback.takeBack')}
                </Button>
              )}
              <HelpLink href={helpHref('module', 'vorige-version')}>{t('modules.rollback.help')}</HelpLink>
            </>
          )}
        </div>
      );
    case 'nextSteps':
      return (
        <div className="flex flex-col items-start gap-1" data-hint={hint}>
          <Button
            variant="outline"
            className={wrapButtonClass}
            aria-describedby={titleId}
            onClick={p.nextSteps?.onOpen}
            data-next-steps-open=""
          >
            <ListChecks aria-hidden="true" />
            {t('modules.finish.cardHint', { done: p.nextSteps?.done ?? 0, total: p.nextSteps?.total ?? 0 })}
          </Button>
        </div>
      );
  }
}

function sameOrigin(a: string, b: string): boolean {
  try {
    return new URL(a).origin === new URL(b).origin;
  } catch {
    return false;
  }
}

const blockedClass = cn(wrapButtonClass, 'cursor-not-allowed opacity-38');

const linkClass =
  'inline-flex min-h-12 items-center rounded-small text-primary underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';

/** After this long since adding, "takes up to 5 minutes" would be a broken promise. */
export const ADDRESS_USUAL_MS = 5 * 60 * 1000;

/** How long the live region keeps "can be reached now" before it empties. */
export const ADDRESS_ANNOUNCE_MS = 10 * 1000;

/** How a blocked "Open" came free: the core said ready, or the fresh window ended (after "paused"). */
type Released = 'ready' | 'expired' | 'expiredPaused';

// The live region that announces "can be reached now" at the moment, if any.
let announcing: HTMLElement | null = null;

/** True from time at (ms since the epoch) on; false for null. */
function usePassed(at: number | null): boolean {
  const [passed, setPassed] = useState(() => at !== null && at <= Date.now());
  useEffect(() => {
    setPassed(at !== null && at <= Date.now());
    if (at === null) return;
    const timer = setTimeout(() => setPassed(true), Math.min(Math.max(at - Date.now(), 0), 2 ** 31 - 1));
    return () => clearTimeout(timer);
  }, [at]);
  return passed;
}

/**
 * "Open" and "Settings": the two everyday buttons of a module. While the
 * page of a module added a few minutes ago waits for its certificate
 * (addressWait from the catalog, see freshUntil), both are blocked with
 * the reason below them until the core says the page is ready or the
 * fresh window ends. Only a real "ready" is announced as reachable; the
 * end of the window frees them with a careful sentence instead.
 */
export function ModuleButtons({
  module: m,
  titleId,
  addressWait = false,
  domainAllowed = true,
}: {
  module: ModuleInfo;
  titleId: string;
  addressWait?: boolean;
  /** The account may read "Domain and certificates" (core.system.read); else it is told to ask. */
  domainAllowed?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const noteId = useId();
  const setup = m.setup && m.setup.state !== 'unknown' && m.setup.url ? m.setup : null;
  const until = freshUntil(m, addressWait, Date.now());
  const address = useModuleAddress(m.id, until !== null, until ?? undefined);
  const blocked = until !== null && address.state !== 'ready' && !address.expired;
  const slow = usePassed(blocked && until !== null ? until - ADDRESS_FRESH_MS + ADDRESS_USUAL_MS : null);
  // Only a change from blocked to free says something, not a page that was free all along.
  const wasBlocked = useRef(false);
  const pausedLast = useRef(false);
  const statusRef = useRef<HTMLDivElement>(null);
  const [released, setReleased] = useState<Released | null>(null);
  const confirmed = until !== null && address.state === 'ready';
  useEffect(() => {
    if (blocked) {
      wasBlocked.current = true;
      pausedLast.current = address.state === 'paused';
      setReleased(null);
      return;
    }
    if (!wasBlocked.current) return;
    wasBlocked.current = false;
    if (!confirmed) {
      setReleased(pausedLast.current ? 'expiredPaused' : 'expired');
      return;
    }
    // Several fresh cards may turn ready at once: one announcement is enough.
    if (announcing?.isConnected && announcing !== statusRef.current) return;
    announcing = statusRef.current;
    setReleased('ready');
  }, [blocked, confirmed, address.state]);
  useEffect(() => {
    if (released !== 'ready') return;
    const el = statusRef.current;
    const timer = setTimeout(() => setReleased(null), ADDRESS_ANNOUNCE_MS);
    return () => {
      clearTimeout(timer);
      if (announcing === el) announcing = null;
    };
  }, [released]);
  if (!m.url && !setup) return null;
  const paused = address.state === 'paused';
  const note = blocked
    ? t(paused ? 'modules.finish.address.paused' : slow ? 'modules.finish.address.lockedStuck' : 'modules.finish.address.locked')
    : '';
  const describedBy = blocked ? `${titleId} ${noteId}` : titleId;
  const setupBlocked = blocked && setup !== null && !!m.url && sameOrigin(setup.url!, m.url);
  const domain = domainAllowed ? (
    <Link to={DOMAIN_PATH} className={linkClass} data-address-domain="">
      {t('modules.finish.address.domain')}
    </Link>
  ) : (
    <p className="text-body-medium text-on-surface-variant" data-address-ask-admin="">
      {t('modules.finish.address.askAdmin')}
    </p>
  );
  const help = <HelpLink href={helpHref('domain', 'modulseite')}>{t('modules.wizard.addressWait.help')}</HelpLink>;
  return (
    <div className="flex flex-col items-start gap-1" data-address={until === null ? undefined : address.state}>
      <div className="flex flex-wrap gap-2">
        {m.url &&
          (blocked ? (
            <BlockedHint reason={note}>
              <Button variant="outline" className={blockedClass} aria-disabled="true" aria-describedby={describedBy} data-open="" data-blocked="">
                <ExternalLink aria-hidden="true" />
                {t('modules.open')}
              </Button>
            </BlockedHint>
          ) : (
            <Button asChild variant="outline" className={wrapButtonClass}>
              <a href={m.url} target="_blank" rel="noopener noreferrer" aria-describedby={titleId} data-open="">
                <ExternalLink aria-hidden="true" />
                {t('modules.open')}
                <span className="sr-only">{` (${t('help.newTab')})`}</span>
              </a>
            </Button>
          ))}
        {setup &&
          (setupBlocked ? (
            <BlockedHint reason={note}>
              <Button
                variant={setup.state === 'open' ? 'default' : 'outline'}
                className={blockedClass}
                aria-disabled="true"
                aria-describedby={describedBy}
                data-setup={setup.state}
                data-blocked=""
              >
                <Settings aria-hidden="true" />
                {t('modules.setup.button')}
              </Button>
            </BlockedHint>
          ) : (
            <Button asChild variant={setup.state === 'open' ? 'default' : 'outline'} className={wrapButtonClass}>
              <a href={setup.url!} aria-describedby={titleId} data-setup={setup.state}>
                <Settings aria-hidden="true" />
                {t('modules.setup.button')}
              </a>
            </Button>
          ))}
      </div>
      {blocked && (
        <>
          <p id={noteId} className="text-body-medium text-on-surface-variant" data-address-locked={slow && !paused ? 'slow' : ''}>
            {note}
          </p>
          {paused ? domain : help}
        </>
      )}
      <div
        ref={statusRef}
        aria-live="polite"
        aria-atomic="true"
        className="text-body-medium empty:hidden"
        data-address-status={released === null ? '' : released === 'ready' ? 'ready' : 'expired'}
      >
        {released === 'ready'
          ? t('modules.finish.address.ready', { name: moduleName(m, i18n.language) })
          : released !== null
            ? t('modules.finish.address.released')
            : ''}
      </div>
      {released === 'expired' && help}
      {released === 'expiredPaused' && domain}
    </div>
  );
}

/**
 * A module on the tab "Installed": name, state, short description, the
 * installed version, the mark of a module not from VereinOS, at most one hint, "Open" and
 * "Settings". Details and the care of the module are in the menu.
 */
export function ModuleCard({
  module: m,
  publisher,
  job,
  menu,
  error,
  fresh = false,
  addressWait = false,
  domainAllowed = true,
  ...hint
}: HintProps & {
  /** Just added: highlighted until the page is loaded again. */
  fresh?: boolean;
  /** The catalog says the page of a new module waits for its certificate (address_wait). */
  addressWait?: boolean;
  /** The account may read "Domain and certificates" (core.system.read). */
  domainAllowed?: boolean;
  module: ModuleInfo;
  /** Who publishes the module, from its catalog entry; null or undefined when unknown. */
  publisher?: string | null;
  /** The running job on this module; it gets a line of its own. */
  job: ModuleJob | null;
  menu: MenuAction[];
  /** The error of the last action of this module from its menu. */
  error: string;
}) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const lang = i18n.language;
  const name = moduleName(m, lang);
  const summary = useModuleSummary()(m.id);
  return (
    <article
      aria-labelledby={titleId}
      className={cn(
        'flex grow flex-col gap-3 rounded-medium bg-surface-container p-4 text-on-surface',
        fresh && 'outline-2 outline-offset-2 outline-primary outline-solid motion-safe:transition-[outline-color] motion-safe:duration-1000 motion-safe:starting:outline-transparent',
      )}
      data-module={m.id}
      data-fresh={fresh || undefined}
    >
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <h2 id={titleId} className="text-title-medium wrap-anywhere">
            <Link
              to={moduleDetailPath(m.id)}
              // A 48 px target that keeps the line height of the title.
              className="-my-3 inline-flex min-h-12 min-w-12 items-center rounded-extra-small hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
              data-detail-link=""
            >
              {name}
            </Link>
          </h2>
          <StateChip module={m} />
          {/* The outline says it to the eye only. */}
          {fresh && (
            <span className="sr-only" data-fresh-label="">
              {t('modules.finish.fresh')}
            </span>
          )}
        </div>
        {/* Pulled into the edges, so the 48 px target does not make the head row taller. */}
        <ActionMenu label={t('modules.menu', { name })} actions={menu} data="card" className="-my-2 -me-2" />
      </div>
      {summary && (
        <Description className="text-body-medium text-on-surface-variant wrap-anywhere" data-summary="">
          {summary}
        </Description>
      )}
      {m.version && (
        <p className="text-body-small text-on-surface-variant" data-version="">
          {t('modules.version', { version: m.version })}
        </p>
      )}
      <ThirdPartyChip publisher={publisher} />
      {job && <CardJobLine job={job} />}
      {m.tooNew && <TooNewHint />}
      <HintLine module={m} titleId={titleId} {...hint} />
      <ModuleButtons module={m} titleId={titleId} addressWait={addressWait} domainAllowed={domainAllowed} />
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-action-error="">
        {error}
      </div>
    </article>
  );
}

/**
 * A module the core has not set up for sign-in (installed elsewhere, or
 * storing it failed): with the right "Set up", which installs it again.
 * A module that wants postal addresses without consent (a move, the CLI)
 * shows the box with the tick, and "Set up" waits for it. A module
 * without a surface gets the help on setting up its sign-in.
 */
function SignInMissing({
  titleId,
  noSurface,
  onSetUp,
  askAddress,
  phoneNote,
}: {
  titleId: string;
  noSurface: boolean;
  onSetUp?: (addressConsent: boolean) => Promise<void>;
  askAddress: boolean;
  phoneNote?: string;
}) {
  const { t } = useTranslation();
  const errorText = useManageErrorText();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const errorId = useId();
  const errorRef = useRef<HTMLDivElement>(null);
  const canSetUp = onSetUp !== undefined;
  const [addressConsent, setAddressConsent] = useState(false);
  const waitingId = useId();
  const waiting = askAddress && !addressConsent;

  // Reading the catalog again can take "Set up" away (the entry left it or
  // lost its surface) before the error arrives; the error then takes the focus.
  useEffect(() => {
    if (error && !canSetUp) errorRef.current?.focus();
  }, [error, canSetUp]);

  async function setUp() {
    if (!onSetUp || pending || waiting) return;
    setPending(true);
    setError('');
    try {
      await onSetUp(askAddress && addressConsent);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="flex flex-col items-start gap-2" data-hint="signIn" data-sign-in-missing="">
      <p className="flex items-start gap-2 text-body-medium">
        <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-on-surface-variant" />
        <span>{t('modules.signInMissing')}</span>
      </p>
      {onSetUp ? (
        <>
          <p className="text-body-medium text-on-surface-variant">{t('modules.setUpHint')}</p>
          {askAddress && <AddressConsentBox checked={addressConsent} onChange={setAddressConsent} />}
          <BlockedHint reason={waiting && t('modules.addDialog.addressConsentNeeded')}>
            <Button
              variant="outline"
              className={cn(wrapButtonClass, waiting && 'opacity-38')}
              onClick={setUp}
              aria-disabled={pending || waiting || undefined}
              aria-describedby={[titleId, waiting && waitingId, error && errorId].filter(Boolean).join(' ')}
              data-set-up=""
            >
              {pending ? (
                <Checking />
              ) : (
                <>
                  <KeyRound aria-hidden="true" />
                  {t('modules.setUp')}
                </>
              )}
            </Button>
          </BlockedHint>
          {waiting && <AddressConsentWaiting id={waitingId} />}
        </>
      ) : phoneNote ? (
        <p className="text-body-medium text-on-surface-variant" data-phone-note="">
          {phoneNote}
        </p>
      ) : noSurface ? (
        <HelpLink href={helpHref('module', 'anmeldung')}>{t('modules.signInHelp')}</HelpLink>
      ) : (
        <HelpLink href={helpHref('module', 'nach-dem-installieren')}>{t('modules.setUpHelp')}</HelpLink>
      )}
      <div
        ref={errorRef}
        id={errorId}
        tabIndex={-1}
        aria-live="assertive"
        aria-atomic="true"
        className="text-body-medium text-error empty:hidden"
        data-set-up-error=""
      >
        {error}
      </div>
    </div>
  );
}
