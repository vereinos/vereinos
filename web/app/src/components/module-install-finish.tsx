import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Circle, CircleCheck, Clock, ExternalLink } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ApiError } from '@/lib/auth';
import { DOMAIN_PATH } from '@/lib/domain';
import { MEMBERS_PATH } from '@/lib/members';
import { nextSteps, type NextStepsEntry } from '@/lib/module-next-steps';
import { ADDRESS_POLL_MS, ADDRESS_WAIT_MS, getModuleAddress, type AddressState, type ModuleInfo } from '@/lib/modules';
import { roleEditPath, ROLES_PATH } from '@/lib/roles';
import { Dialog } from './dialog';
import { BlockedHint } from './hint';
import { SetupNowLink } from './module-dialogs';
import { wrapButtonClass } from './wrap-button';

/** How taking over the roles chosen with the module went, as far as the finish says it. */
export type RolesTaken = { kind: 'pending' } | { kind: 'applied'; created: number; extended: number } | { kind: 'failed' };

const linkClass =
  'inline-flex min-h-12 items-center rounded-small text-primary underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';

/** The address of a module as the finish follows it. */
export interface AddressView {
  state: AddressState;
  /** Ten minutes passed without "ready": the finish stopped asking. */
  stuck: boolean;
}

/**
 * Follows the address of module id while the finish is open: with wait
 * (tls "acme") it asks every ADDRESS_POLL_MS until "ready", at most
 * ADDRESS_WAIT_MS; without it the address is ready at once. A failed
 * request changes nothing and the next one follows; 403 and 404 count as
 * ready, there is nothing this account could wait for. retry starts a new
 * round after the time is up.
 */
export function useModuleAddress(id: string, wait: boolean): AddressView & { retry: () => void } {
  const [state, setState] = useState<AddressState>(wait ? 'waiting' : 'ready');
  const [stuck, setStuck] = useState(false);
  const [round, setRound] = useState(0);
  const ready = state === 'ready';
  useEffect(() => {
    if (!wait || ready) return;
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const stop = () => {
      clearTimeout(timer);
      clearTimeout(deadline);
      controller.abort();
    };
    const deadline = setTimeout(() => {
      stop();
      setStuck(true);
    }, ADDRESS_WAIT_MS);
    const ask = () => {
      getModuleAddress(id, controller.signal).then(
        (s) => {
          if (controller.signal.aborted) return;
          setState(s);
          if (s === 'ready') stop();
          else timer = setTimeout(ask, ADDRESS_POLL_MS);
        },
        (err: unknown) => {
          if (controller.signal.aborted) return;
          if (err instanceof ApiError && (err.status === 403 || err.status === 404)) {
            stop();
            setState('ready');
            return;
          }
          timer = setTimeout(ask, ADDRESS_POLL_MS);
        },
      );
    };
    ask();
    return stop;
    // A new round only with "Check again"; "ready" ends it for good.
  }, [id, wait, ready, round]);
  return {
    state,
    stuck: stuck && !ready,
    retry: () => {
      setStuck(false);
      setRound((r) => r + 1);
    },
  };
}

/**
 * The next steps after adding module m, each with a tick once done: its
 * settings (with a setup wizard), giving the roles taken over to people
 * (to the accounts, and each role to look at) and opening it. Without
 * holders (no core.roles.read) the roles get no tick, only the links.
 */
export function NextStepsList({
  module: m,
  name,
  entry,
  holders,
  roleName,
  onOpened,
  address,
  addressWait = false,
}: {
  module: ModuleInfo;
  name: string;
  entry: Pick<NextStepsEntry, 'roles' | 'opened'>;
  holders: Readonly<Record<string, boolean>> | null;
  /** The name of a role taken over, for "Look at role". */
  roleName: (role: string) => string;
  onOpened: () => void;
  /** Until its state is "ready" settings and "Open" are blocked; without it they are free. */
  address?: AddressView;
  /** The page of a new module waits for its certificate (tls "acme"). */
  addressWait?: boolean;
}) {
  const { t } = useTranslation();
  const noteId = useId();
  const steps = nextSteps(m, entry, holders, address?.state);
  if (steps.length === 0) return null;
  const note =
    address && steps.some((s) => s.blocked)
      ? t(address.state === 'waiting' && !address.stuck ? 'modules.finish.address.locked' : 'modules.finish.address.lockedStuck')
      : '';
  return (
    <>
      <ul className="flex flex-col gap-3" data-next-steps="">
        {steps.map((s) => {
          const Icon = s.done ? CircleCheck : Circle;
          return (
            <li key={s.kind} className="flex items-start gap-3" data-next-step={s.kind} data-done={s.done === null ? 'unknown' : String(s.done)}>
              {s.done === null ? (
                <span aria-hidden="true" className="size-6 shrink-0" />
              ) : (
                <Icon aria-hidden="true" className={cn('mt-0.5 size-6 shrink-0', s.done ? 'text-primary' : 'text-on-surface-variant')} />
              )}
              <div className="flex min-w-0 flex-col items-start gap-1">
                <p className="text-body-large">
                  {t(`modules.finish.steps.${s.kind}`)}
                  {s.done !== null && <span className="sr-only">{` (${t(s.done ? 'modules.finish.done' : 'modules.finish.todo')})`}</span>}
                </p>
                {s.kind === 'setup' && !s.done && (
                  <SetupNowLink name={name} setup={m.setup} wait={addressWait} blockedBy={s.blocked ? { id: noteId, reason: note } : undefined} />
                )}
                {s.kind === 'roles' && (
                  <>
                    {!s.done && <p className="text-body-medium text-on-surface-variant">{t('modules.finish.rolesHint')}</p>}
                    <Link to={MEMBERS_PATH} className={linkClass} data-next-accounts="">
                      {t('modules.finish.toAccounts')}
                    </Link>
                    {entry.roles.map((r) => (
                      <Link key={r} to={roleEditPath(r)} className={linkClass} data-next-role={r}>
                        {t('modules.finish.viewRole', { name: roleName(r) })}
                      </Link>
                    ))}
                  </>
                )}
                {s.kind === 'open' && m.url && s.blocked && (
                  <BlockedHint reason={note}>
                    <Button
                      variant="default"
                      className={cn(wrapButtonClass, 'cursor-not-allowed opacity-38')}
                      aria-disabled="true"
                      aria-describedby={noteId}
                      data-next-open=""
                      data-blocked=""
                    >
                      <ExternalLink aria-hidden="true" />
                      {t('modules.finish.open', { name })}
                    </Button>
                  </BlockedHint>
                )}
                {s.kind === 'open' && m.url && !s.blocked && (
                  <Button asChild variant={s.done ? 'outline' : 'default'} className={wrapButtonClass}>
                    <a href={m.url} target="_blank" rel="noopener noreferrer" onClick={onOpened} data-next-open="">
                      <ExternalLink aria-hidden="true" />
                      {t('modules.finish.open', { name })}
                      <span className="sr-only">{` (${t('help.newTab')})`}</span>
                    </a>
                  </Button>
                )}
              </div>
            </li>
          );
        })}
      </ul>
      {note && (
        <p id={noteId} className="text-body-medium text-on-surface-variant" data-address-locked="">
          {note}
        </p>
      )}
    </>
  );
}

/**
 * What the finish says about the address of the module, in a polite live
 * region: waiting, paused, taking too long, or that the page can be
 * reached now. Nothing without tls "acme".
 */
function AddressLine({
  name,
  address,
  wait,
  domainAllowed,
  onRetry,
  onFocusLost,
}: {
  name: string;
  address: AddressView;
  wait: boolean;
  /** core.system.read: the domain page opens; without it the line names the administration. */
  domainAllowed: boolean;
  onRetry: () => void;
  /** The focused link or button went away with its state. */
  onFocusLost: () => void;
}) {
  const { t } = useTranslation();
  // Filled after mounting, so screen readers announce the first state as well.
  const [spoken, setSpoken] = useState<string | null>(null);
  const key =
    address.state === 'ready'
      ? 'ready'
      : address.state === 'paused'
        ? 'paused'
        : address.stuck
          ? 'slow'
          : 'waiting';
  const trouble = key === 'paused' || key === 'slow';
  useEffect(() => setSpoken(key), [key]);
  return (
    <>
      <div aria-live="polite" aria-atomic="true" className="empty:hidden" data-address-status={wait ? (spoken ?? '') : ''}>
        {wait && spoken && <p className="text-body-large">{t(`modules.finish.address.${spoken}`, { name })}</p>}
      </div>
      {wait && trouble && (
        <Trouble onFocusLost={onFocusLost}>
          {domainAllowed ? (
            <Link to={DOMAIN_PATH} className={linkClass} data-address-domain="">
              {t('modules.finish.address.domain')}
            </Link>
          ) : (
            <p className="text-body-medium" data-address-ask-admin="">
              {t('modules.finish.address.askAdmin')}
            </p>
          )}
          {address.stuck && (
            <Button
              variant="outline"
              className={wrapButtonClass}
              onClick={() => {
                onRetry();
                onFocusLost();
              }}
              data-address-retry=""
            >
              {t('modules.finish.address.retry')}
            </Button>
          )}
        </Trouble>
      )}
    </>
  );
}

/** The way out when the address does not come; gone with the focus in it, it hands the focus on. */
function Trouble({ onFocusLost, children }: { onFocusLost: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = ref.current;
    return () => {
      if (el?.contains(document.activeElement)) onFocusLost();
    };
  }, [onFocusLost]);
  return (
    <div ref={ref} className="flex flex-col items-start gap-1">
      {children}
    </div>
  );
}

/** The line on the roles: created and nobody has them yet, extended, being taken over, or failed. */
function RolesLine({ roles }: { roles: RolesTaken }) {
  const { t } = useTranslation();
  if (roles.kind === 'pending') {
    return (
      <p className="text-body-large" data-finish-roles="pending">
        {t('modules.finish.rolesPending')}
      </p>
    );
  }
  if (roles.kind === 'failed') {
    return (
      <div className="flex flex-col items-start gap-1" data-finish-roles="failed">
        <p className="text-body-large">{t('modules.roleHints.failed')}</p>
        <Link to={ROLES_PATH} className={linkClass} data-role-hints-roles="">
          {t('modules.roleHints.toRoles')}
        </Link>
      </div>
    );
  }
  return (
    <p className="text-body-large" data-finish-roles="applied">
      {[
        roles.created > 0 && t('modules.finish.rolesCreated', { count: roles.created }),
        roles.extended > 0 && t('modules.finish.rolesExtended', { count: roles.extended }),
      ]
        .filter(Boolean)
        .join(' ')}
    </p>
  );
}

/**
 * The finish after adding a module: "<Name> is ready." (with the focus),
 * the line on the roles, the next steps, "Later" (the card keeps them)
 * and "Not now" (hidden). In the assistant while it is open, otherwise
 * as a section above the tabs.
 */
export function ModuleInstallFinish({
  id,
  addressWait = false,
  domainAllowed = true,
  name,
  module: m,
  roles,
  entry,
  holders,
  roleName,
  onOpened,
  onLater,
  onNotNow,
  level = 3,
}: {
  id: string;
  /** With tls "acme" the page of the new module waits for its certificate: the finish follows it. */
  addressWait?: boolean;
  /** core.system.read, for the link to "Domain and certificates". */
  domainAllowed?: boolean;
  name: string;
  /** The module as the list read it after the job; undefined until then. */
  module: ModuleInfo | undefined;
  roles: RolesTaken | null;
  entry: Pick<NextStepsEntry, 'roles' | 'opened'>;
  holders: Readonly<Record<string, boolean>> | null;
  roleName: (role: string) => string;
  onOpened: () => void;
  onLater: () => void;
  onNotNow: () => void;
  /** Level of the heading: 3 in the assistant, 2 above the tabs. */
  level?: 2 | 3;
}) {
  const { t } = useTranslation();
  const Heading = level === 2 ? 'h2' : 'h3';
  const Sub = level === 2 ? 'h3' : 'h4';
  const headingRef = useRef<HTMLHeadingElement>(null);
  const titleId = useId();
  useEffect(() => headingRef.current?.focus(), []);
  const { retry, ...address } = useModuleAddress(id, addressWait);
  const focusHeading = useRef(() => headingRef.current?.focus()).current;
  const ready = address.state === 'ready';
  const HeadingIcon = ready ? CircleCheck : Clock;
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4" data-finish="" data-address={address.state}>
      <Heading ref={headingRef} id={titleId} tabIndex={-1} className="flex items-start gap-2 text-title-large focus:outline-hidden">
        <HeadingIcon aria-hidden="true" className="mt-0.5 size-6 shrink-0 text-primary" />
        <span className="wrap-anywhere">{t(ready ? 'modules.finish.ready' : 'modules.finish.running', { name })}</span>
      </Heading>
      <AddressLine
        name={name}
        address={address}
        wait={addressWait}
        domainAllowed={domainAllowed}
        onRetry={retry}
        onFocusLost={focusHeading}
      />
      {roles && <RolesLine roles={roles} />}
      {m && nextSteps(m, entry, holders).length > 0 && (
        <div className="flex flex-col gap-2">
          <Sub className="text-title-medium">{t('modules.finish.title')}</Sub>
          <NextStepsList
            module={m}
            name={name}
            entry={entry}
            holders={holders}
            roleName={roleName}
            onOpened={onOpened}
            address={address}
            addressWait={addressWait}
          />
        </div>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" className={wrapButtonClass} onClick={onNotNow} data-finish-not-now="">
          {t('modules.finish.notNow')}
        </Button>
        <Button variant="outline" className={wrapButtonClass} onClick={onLater} data-finish-later="">
          {t('modules.finish.later')}
        </Button>
      </div>
    </section>
  );
}

/** The next steps once more, from the hint on the card. */
export function NextStepsDialog({
  open,
  name,
  children,
  onLater,
  onNotNow,
}: {
  open: boolean;
  name: string;
  /** The list (NextStepsList). */
  children: ReactNode;
  onLater: () => void;
  onNotNow: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} title={t('modules.finish.dialogTitle', { name })} onClose={onLater}>
      {children}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" className={wrapButtonClass} onClick={onNotNow} data-finish-not-now="">
          {t('modules.finish.notNow')}
        </Button>
        <Button variant="outline" className={wrapButtonClass} onClick={onLater} data-finish-later="">
          {t('modules.finish.later')}
        </Button>
      </div>
    </Dialog>
  );
}
