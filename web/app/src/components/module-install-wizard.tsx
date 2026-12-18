import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { ChevronDown, Circle, CircleCheck, Globe, Info, LoaderCircle } from 'lucide-react';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ApiError } from '@/lib/auth';
import { helpHref } from '@/lib/help';
import {
  ADDRESS_PERMISSION,
  hintName,
  moduleName,
  needsAddressConsent,
  openRoleHints,
  roleHintChoices,
  type CatalogModule,
  type ModuleJob,
  type RoleHintChoice,
} from '@/lib/modules';
import { Checking } from './checking';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { BlockedHint } from './hint';
import { IdDetails } from './id-details';
import { AddressConsentBox, AddressConsentWaiting } from './module-address-consent';
import { OriginList } from './module-browser-origins';
import { PermissionList } from './module-catalog';
import { useManageErrorText } from './module-dialogs';
import { GuestRightsSection } from './module-guest-rights';
import { JobOutcome, JobProgress } from './module-job-bar';
import { LedgerSection } from './module-ledger';
import { PublisherInfo, ThirdPartyWarning } from './module-publisher';
import { RoleHintsSection, useRoleHintSelection } from './module-role-hints';
import { wrapButtonClass } from './wrap-button';
import { Description } from './description';

type Step = 'may' | 'roles' | 'summary';

/** The steps for entry: the roles only when it suggests roles that would change something. */
export function wizardSteps(entry: Pick<CatalogModule, 'roleHints'> | undefined): Step[] {
  return entry && openRoleHints(entry.roleHints).length > 0 ? ['may', 'roles', 'summary'] : ['may', 'summary'];
}

/**
 * The assistant for adding one module, in the dialog of the page: what
 * it may do (with the warning for a module not from VereinOS and the
 * tick for postal addresses), the suggested roles where there are any,
 * and a summary with "Add", which asks for the passkey. Every step is on
 * the path, so neither the warning nor the tick can be skipped. After the
 * start it shows the progress ("Close" leaves it to the bar of the page),
 * then the failure with "Try again" or the finish the page passes in.
 * If the catalog changed meanwhile it is read again and the assistant
 * shows the new entry with the error; an entry gone from the catalog
 * leaves the error with the focus.
 */
export function ModuleInstallWizard({
  id,
  round,
  entry,
  addressWait = false,
  job,
  finish,
  onClose,
  onInstall,
  onReload,
  onRetry,
}: {
  /** The module asked for; null closes the assistant. */
  id: string | null;
  /** Counts "Try again": a new round starts at the first step. */
  round: number;
  /** Its entry as the catalog has it now; undefined when gone. */
  entry: CatalogModule | undefined;
  /** The page of a module added now waits a few minutes for its certificate (catalog address_wait). */
  addressWait?: boolean;
  /** The job the assistant started, as the page follows it; null before the start. */
  job: ModuleJob | null;
  /** What the assistant shows once the job has succeeded. */
  finish: ReactNode;
  /** Cancel, Close, Escape; after success the same as "Later". */
  onClose: () => void;
  /** Starts the job (with the confirmation of the session); throws on failure. */
  onInstall: (m: CatalogModule, roles: RoleHintChoice[], addressConsent: boolean) => Promise<void>;
  onReload: () => Promise<CatalogModule[] | null>;
  /** "Try again" after a failure; without it (the module is no longer offered) there is none. */
  onRetry?: () => void;
}) {
  const { t, i18n } = useTranslation();
  const errorText = useManageErrorText();
  const [error, setError] = useState('');
  const [pending, setPending] = useState(false);
  const inFlight = useRef(false);
  const errorId = useId();
  const addressId = useId();
  const stepId = useId();
  const errorRef = useRef<HTMLDivElement>(null);
  const headingRef = useRef<HTMLHeadingElement>(null);
  // Title and steps stay when the entry leaves the catalog (it is installed now, or gone).
  const last = useRef<CatalogModule | undefined>(undefined);
  if (entry) last.current = entry;
  const shown = entry ?? last.current;
  const [selected, setSelected] = useRoleHintSelection(entry?.roleHints ?? []);
  const [addressConsent, setAddressConsent] = useState(false);
  const [step, setStep] = useState<Step>('may');
  // The roles chosen at the start: the selection resets once the module leaves the catalog.
  const [startedRoles, setStartedRoles] = useState(0);

  useEffect(() => {
    setError('');
    setAddressConsent(false);
    setStep('may');
    setStartedRoles(0);
  }, [id, round]);

  const lang = i18n.language;
  const name = shown ? moduleName(shown, lang) : '';
  const askAddress = entry !== undefined && needsAddressConsent(entry);
  const waiting = askAddress && !addressConsent;
  const steps = wizardSteps(shown);
  // A step the new catalog entry no longer has (no roles any more) is its summary.
  const current = steps.includes(step) ? step : 'summary';
  const index = steps.indexOf(current);
  const view = job ? `job-${job.state}` : current;

  // A new step or the start puts the focus on its heading (the finish focuses its own).
  const firstView = useRef(true);
  useEffect(() => {
    if (firstView.current) {
      firstView.current = false;
      return;
    }
    headingRef.current?.focus();
  }, [view]);

  async function install() {
    if (!entry || waiting || inFlight.current) return;
    inFlight.current = true;
    setPending(true);
    setError('');
    try {
      const roles = roleHintChoices(entry.roleHints, selected);
      // Set before the start, so the first view of the progress already lists the roles.
      setStartedRoles(roles.length);
      await onInstall(entry, roles, askAddress && addressConsent);
    } catch (err) {
      setError(errorText(err));
      // The entry shown is no longer the catalog's: read the current one
      // while the button waits, so nobody adds the old entry twice.
      if (err instanceof ApiError && err.code === 'catalog_differs') {
        const mods = await onReload();
        // Its button goes away with the entry: the focus goes to the error.
        if (!mods?.some((c) => c.id === entry.id && !c.installed)) errorRef.current?.focus();
      }
    } finally {
      inFlight.current = false;
      setPending(false);
    }
  }

  const heading = (text: string, data: string, describedBy?: string) => (
    <h3
      ref={headingRef}
      tabIndex={-1}
      aria-describedby={describedBy}
      className="text-title-large focus:outline-hidden"
      data-wizard-heading={data}
    >
      {text}
    </h3>
  );

  let body: ReactNode;
  if (job?.state === 'succeeded') {
    body = finish;
  } else if (job) {
    body = (
      <>
        {job.state === 'running' ? (
          <>
            {heading(t('modules.wizard.running', { name }), 'running')}
            <RunningSteps roles={startedRoles > 0} />
            <JobProgress job={job} name={name} withText={false} />
            <p className="text-body-medium" data-wizard-then="">
              {t('modules.wizard.then')}
            </p>
          </>
        ) : (
          <>
            {heading(t('modules.wizard.failed', { name }), 'failed')}
            <JobOutcome job={job} name={name} onRetry={onRetry} />
          </>
        )}
        <div ref={keepFocusClear} className={footerClass} data-wizard-footer="">
          <Button variant="ghost" className={wrapButtonClass} onClick={onClose} data-wizard-close="">
            {t('modules.wizard.close')}
          </Button>
        </div>
      </>
    );
  } else {
    const chosen = shown ? roleHintChoices(shown.roleHints, selected) : [];
    const blocked = current === 'may' && waiting;
    body = (
      <>
        <p id={stepId} className="text-label-large text-on-surface-variant" data-wizard-step={current}>
          {t('modules.wizard.step', { n: index + 1, m: steps.length })}
        </p>
        {current === 'may' && heading(t('modules.wizard.may', { name }), 'may', stepId)}
        {current === 'roles' && heading(t('modules.wizard.roles'), 'roles', stepId)}
        {current === 'summary' && heading(t('modules.wizard.summary'), 'summary', stepId)}
        {entry && (
          <div className="flex flex-col gap-3" data-install-consent={entry.id}>
            {current === 'may' && (
              <>
                <PublisherInfo publisher={entry.publisher} />
                <ThirdPartyWarning publisher={entry.publisher} />
                <PermissionList permissions={entry.permissions} without={askAddress ? ADDRESS_PERMISSION : undefined} ids={false} />
                {askAddress && <AddressConsentBox checked={addressConsent} onChange={setAddressConsent} />}
                <GuestRightsSection rights={entry.guestRights} names={entry.guestRightNames} ids={false} fold={false} />
                <LedgerSection kinds={entry.ledger} module={name} fold={false} />
                {entry.egress && (
                  <p className="flex items-start gap-2 text-body-medium" data-wizard-egress="">
                    <Globe aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
                    {t('modules.wizard.egress')}
                  </p>
                )}
                {entry.browserOrigins.length > 0 && (
                  <OriginList label={t('modules.wizard.origins')} list={entry.browserOrigins} data="install" note />
                )}
                {entry.permissions.length + entry.guestRights.length > 0 && (
                  <IdDetails data-wizard-details="">
                    <ul className="flex flex-col gap-1" data-wizard-ids="rights">
                      {[...entry.permissions, ...entry.guestRights].map((p) => (
                        <li key={p}>
                          <code className="text-body-small wrap-anywhere">{p}</code>
                        </li>
                      ))}
                    </ul>
                  </IdDetails>
                )}
              </>
            )}
            {current === 'roles' && (
              <>
                <Description className="text-body-large">{t('modules.wizard.rolesIntro', { name })}</Description>
                <RoleHintsSection hints={entry.roleHints} selected={selected} onChange={setSelected} ids={false} />
                <IdDetails data-wizard-details="">
                  <ul className="flex flex-col gap-2" data-wizard-ids="roles">
                    {openRoleHints(entry.roleHints).map((h) => (
                      <li key={h.role} className="flex flex-col gap-0.5">
                        <span>
                          {h.state === 'extend' ? h.roleName : hintName(h.name, h.role, lang)}:{' '}
                          <code className="text-body-small wrap-anywhere">{h.role}</code>
                        </span>
                        <code className="text-body-small wrap-anywhere">{h.rights.join(', ')}</code>
                      </li>
                    ))}
                  </ul>
                </IdDetails>
              </>
            )}
            {current === 'summary' && <Summary entry={entry} name={name} chosen={chosen} address={askAddress && addressConsent} addressWait={addressWait} />}
          </div>
        )}
        <HelpLink href={helpHref('module', 'installieren')}>{t('modules.catalog.help')}</HelpLink>
        <div ref={keepFocusClear} className={cn(footerClass, 'flex-col items-stretch')} data-wizard-footer="">
          <div className="flex flex-wrap justify-end gap-2">
            <Button variant="ghost" className={wrapButtonClass} onClick={onClose}>
              {t('auth.cancel')}
            </Button>
            {index > 0 && (
              <Button variant="outline" className={wrapButtonClass} onClick={() => setStep(steps[index - 1]!)} data-wizard-back="">
                {t('modules.wizard.back')}
              </Button>
            )}
            {entry && current !== 'summary' && (
              <BlockedHint reason={blocked && t('modules.addDialog.addressConsentNeeded')}>
                <Button
                  className={cn(wrapButtonClass, blocked && 'opacity-38')}
                  aria-disabled={blocked || undefined}
                  aria-describedby={blocked ? addressId : undefined}
                  onClick={() => !blocked && setStep(steps[index + 1]!)}
                  data-wizard-next=""
                >
                  {t('modules.wizard.next')}
                </Button>
              </BlockedHint>
            )}
            {entry && current === 'summary' && (
              <BlockedHint reason={waiting && t('modules.addDialog.addressConsentNeeded')}>
                <Button
                  className={cn(wrapButtonClass, waiting && 'opacity-38')}
                  aria-disabled={pending || waiting || undefined}
                  aria-describedby={[waiting && addressId, error && errorId].filter(Boolean).join(' ') || undefined}
                  onClick={() => void install()}
                  data-install=""
                >
                  {pending ? <Checking /> : t('modules.catalog.add')}
                </Button>
              </BlockedHint>
            )}
          </div>
          {waiting && (current === 'may' || current === 'summary') && <AddressConsentWaiting id={addressId} />}
          {/* Below the buttons; the focus stays on "Add". */}
          <div
            ref={errorRef}
            id={errorId}
            tabIndex={-1}
            aria-live="assertive"
            aria-atomic="true"
            className="text-body-medium text-error empty:hidden"
            data-install-error=""
          >
            {error}
          </div>
        </div>
      </>
    );
  }

  return (
    <Dialog open={id !== null} title={t('modules.catalog.dialogTitle', { name })} onClose={onClose} initialFocus={headingRef}>
      {body}
    </Dialog>
  );
}

/**
 * The buttons stay at the bottom of the scrolling dialog, so a long step
 * (many rights, the warning) never hides them; the background covers what
 * scrolls beneath. The offsets cancel the padding of the dialog body.
 */
const footerClass =
  'sticky -bottom-6 z-10 -mx-6 -mb-6 flex flex-wrap justify-end gap-2 bg-surface-container-high px-6 pt-3 pb-6';

/**
 * Keeps what gets the keyboard focus clear of the fixed buttons (WCAG
 * 2.4.11): the dialog scrolls a focused element no further down than the
 * top of footer, whose height changes with the width and the error.
 */
function keepFocusClear(footer: HTMLDivElement | null) {
  const dialog = footer?.closest('dialog');
  if (!footer || !dialog) return;
  const pad = () => {
    dialog.style.scrollPaddingBottom = `${footer.offsetHeight}px`;
  };
  pad();
  const observer = typeof ResizeObserver === 'function' ? new ResizeObserver(pad) : undefined;
  observer?.observe(footer);
  return () => {
    observer?.disconnect();
    dialog.style.scrollPaddingBottom = '';
  };
}

/** What happens after "Add", as far as the page knows: the current step is the adding itself. */
function RunningSteps({ roles }: { roles: boolean }) {
  const { t } = useTranslation();
  const steps: { key: string; state: 'done' | 'current' | 'todo' }[] = [
    { key: 'confirmed', state: 'done' },
    { key: 'adding', state: 'current' },
    ...(roles ? [{ key: 'roles', state: 'todo' as const }] : []),
    { key: 'done', state: 'todo' },
  ];
  return (
    <ol className="flex flex-col gap-1 text-body-medium" data-wizard-progress="">
      {steps.map((s) => {
        const Icon = s.state === 'done' ? CircleCheck : s.state === 'current' ? LoaderCircle : Circle;
        return (
          <li
            key={s.key}
            className={cn('flex items-center gap-2', s.state === 'todo' && 'text-on-surface-variant')}
            aria-current={s.state === 'current' ? 'step' : undefined}
            data-progress-step={s.key}
            data-state={s.state}
          >
            <Icon
              aria-hidden="true"
              className={cn('size-5 shrink-0', s.state !== 'todo' && 'text-primary', s.state === 'current' && 'motion-safe:animate-spin')}
            />
            <span>{t(`modules.wizard.progress.${s.key}`)}</span>
            {s.state !== 'current' && <span className="sr-only">{t(`modules.finish.${s.state === 'done' ? 'done' : 'todo'}`)}</span>}
          </li>
        );
      })}
    </ol>
  );
}

/** What comes with the module, how long it takes and what to do afterwards. */
function Summary({
  entry,
  name,
  chosen,
  address,
  addressWait,
}: {
  entry: CatalogModule;
  name: string;
  chosen: RoleHintChoice[];
  address: boolean;
  addressWait: boolean;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const roleName = (role: string) => {
    const h = entry.roleHints.find((x) => x.role === role);
    const named = h ? (h.state === 'extend' ? h.roleName : hintName(h.name, '', lang)) : '';
    return named || t('modules.wizard.otherRole');
  };
  return (
    <div className="flex flex-col gap-3" data-wizard-summary="">
      <div className="flex flex-col gap-1">
        <p className="text-label-large text-on-surface-variant">{t('modules.wizard.comes')}</p>
        <ul className="list-disc ps-5 text-body-medium">
          <li className="wrap-anywhere">{name}</li>
          {chosen.map((c) => (
            <li key={c.role} className="wrap-anywhere" data-wizard-role={c.role}>
              {t(c.from_name !== undefined ? 'modules.wizard.roleExtended' : 'modules.wizard.roleNew', { name: roleName(c.role) })}
            </li>
          ))}
          {address && <li data-wizard-address="">{t('modules.wizard.address')}</li>}
        </ul>
      </div>
      <p className="text-body-medium">{t('modules.wizard.duration')}</p>
      <div className="flex flex-col gap-1">
        <p className="text-label-large text-on-surface-variant">{t('modules.wizard.after')}</p>
        <ul className="list-disc ps-5 text-body-medium" data-wizard-after="">
          <li>{t('modules.wizard.afterSetup')}</li>
          {chosen.length > 0 && <li>{t('modules.wizard.afterRoles')}</li>}
          {entry.ingress && <li>{t('modules.wizard.afterOpen', { name })}</li>}
        </ul>
      </div>
      {addressWait && entry.ingress && <AddressWaitNote name={name} />}
    </div>
  );
}

const disclosureClass =
  'inline-flex min-h-12 items-center gap-1 rounded-small text-start underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/**
 * Before "Add" with tls "acme": the page of the module needs up to 5
 * minutes for its certificate, with "Why does this take a while?" to
 * unfold and the section of the help.
 */
function AddressWaitNote({ name }: { name: string }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const panelId = useId();
  return (
    <Alert className="bg-secondary-container text-on-secondary-container" data-wizard-address-wait="">
      <Info aria-hidden="true" />
      <div className="flex min-w-0 flex-col items-start gap-1">
        <AlertTitle className="wrap-anywhere">{t('modules.wizard.addressWait.title', { name })}</AlertTitle>
        <AlertDescription>{t('modules.wizard.addressWait.text', { name })}</AlertDescription>
        <button
          type="button"
          aria-expanded={open}
          aria-controls={panelId}
          onClick={() => setOpen((o) => !o)}
          className={disclosureClass}
          data-address-wait-why=""
        >
          <Info aria-hidden="true" className="size-4 shrink-0" />
          {t('modules.wizard.addressWait.why')}
          <ChevronDown aria-hidden="true" className={cn('size-4 shrink-0 motion-safe:transition-transform', open && 'rotate-180')} />
        </button>
        <p id={panelId} hidden={!open} className="text-body-medium" data-address-wait-why-text="">
          {t('modules.wizard.addressWait.whyText')}
        </p>
        <HelpLink href={helpHref('domain', 'modulseite')} className="text-on-secondary-container">
          {t('modules.wizard.addressWait.help')}
        </HelpLink>
      </div>
    </Alert>
  );
}
