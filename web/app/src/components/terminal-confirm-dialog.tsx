import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ApiError } from '@/lib/auth';
import { confirmRequest, rejectRequest, type ConfirmRequest, type TransportRoleStep, type TransportStep } from '@/lib/terminal';
import { isSensitiveRight } from '@/lib/transport';
import { Checking } from './checking';
import { Dialog } from './dialog';
import { ReauthCancelled, useReauth } from './reauth-dialog';
import { TransportRoles } from './transport-roles';
import { allConfirmed, TransportStructure, type StructureChange } from './transport-structure';

/** Why the dialog closed, as the page announces it. */
export type ConfirmOutcome = 'confirmed' | 'rejected' | 'expired' | 'cancelled' | 'failed';

/**
 * How long "Bestätigen" stays locked after the dialog opens or its content
 * changes: the shell can swap its request for another one, and a click
 * meant for the first must not confirm the second.
 */
export const CONFIRM_HOLD_MS = 1000;

const keyOf = (req: ConfirmRequest | null) => (req ? JSON.stringify([req.id, req.action, req.module, req.all, req.planId ?? '']) : null);

type Problem = 'closed' | 'busy' | 'planChanged' | 'confirmationRequired' | 'structure' | 'unavailable' | 'rolesForbidden' | 'rolesAppliedOnly' | 'failed';

function problemOf(e: unknown): Problem | 'expired' {
  if (!(e instanceof ApiError)) return 'failed';
  if (e.status === 410) return 'expired';
  // The roles were applied, the module updates did not start.
  if (e.code === 'roles_applied_only') return 'rolesAppliedOnly';
  if (e.status === 403 && e.code === 'roles_forbidden') return 'rolesForbidden';
  if (e.status === 409) {
    if (e.code === 'busy') return 'busy';
    if (e.code === 'plan_changed') return 'planChanged';
    if (e.code === 'confirmation_required') return 'confirmationRequired';
    if (e.code === 'structure_conflict' || e.code === 'structure_invalid') return 'structure';
    return e.code === 'confirmation_closed' ? 'closed' : 'failed';
  }
  if (e.status === 503) return 'unavailable';
  return 'failed';
}

/** The action in words, e.g. "Modul imkerei anhalten". */
export function useActionText() {
  const { t } = useTranslation();
  return (req: ConfirmRequest) =>
    req.all ? t('admin.terminal.confirm.action.backupAll') : t(`admin.terminal.confirm.action.${req.action}`, { module: req.module });
}

/** The structure steps of a request with the role steps that have a reach, as the transport page lists them. */
export function structureOf(req: ConfirmRequest): StructureChange[] {
  const roles: StructureChange[] = (req.roles ?? [])
    .filter((r) => r.reach !== null)
    .map((r) => ({
      kind: 'role_update',
      department: '',
      feeType: '',
      group: '',
      parent: '',
      groupKind: '',
      role: r.role,
      name: '',
      rule: null,
      reach: r.reach,
      confirm: r.confirm,
      sensitive: r.add.filter(isSensitiveRight),
    }));
  return [...roles, ...(req.structure ?? [])];
}

/** The role steps of a transport, then its module updates and the backup before them. */
function TransportSteps({
  steps,
  roles,
  labelledBy,
}: {
  steps: readonly TransportStep[];
  roles: readonly TransportRoleStep[];
  labelledBy: string;
}) {
  const { t } = useTranslation();
  return (
    <>
      {roles.length > 0 && <TransportRoles steps={roles} labelledBy={labelledBy} />}
      {steps.length > 0 && (
        <>
          <ul className="list-disc ps-6 text-body-medium" aria-labelledby={labelledBy} data-confirm-steps="">
            {steps.map((s) => (
              <li key={s.module}>{t('admin.terminal.confirm.transport.step', { module: s.module, from: s.from, to: s.to })}</li>
            ))}
          </ul>
          <p className="text-body-medium">{t('admin.terminal.confirm.transport.backup')}</p>
        </>
      )}
    </>
  );
}

/**
 * The confirmation of an action the shell of the web terminal asked for
 * (start, stop, backup, transport with its list of module updates). It
 * is no assistant but a question: "Bestätigen" and "Ablehnen", the focus first on "Ablehnen", Escape rejects.
 * "Bestätigen" asks for a fresh second factor if the core wants one and
 * then tries once more. onClosed tells the page why it closed; the core's
 * confirm_closed closes it too (request null). While it is open, only the
 * dialog speaks: problems assertive, "working" polite.
 */
export function TerminalConfirmDialog({
  request,
  totp,
  onClosed,
  returnFocus,
}: {
  request: ConfirmRequest | null;
  totp: boolean;
  onClosed: (outcome: ConfirmOutcome) => void;
  returnFocus: () => void;
}) {
  const { t, i18n } = useTranslation();
  const actionText = useActionText();
  const { withReauth, dialog: reauthDialog } = useReauth(totp, t('admin.terminal.confirm.reauth'));
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<{ id: string; kind: Problem } | null>(null);
  const reject = useRef<HTMLButtonElement>(null);
  // The state above reaches the handlers only after a render; a quick
  // double click must not send a second request in between.
  const inFlight = useRef(false);
  // The content "Bestätigen" was released for; any other content is held.
  const [released, setReleased] = useState<string | null>(null);
  const key = keyOf(request);
  const held = key !== null && key !== released;
  // The confirm keys ticked for this request; another request starts empty.
  const [checked, setChecked] = useState<{ key: string | null; set: ReadonlySet<string> }>({ key: null, set: new Set() });
  const ticked = checked.key === key ? checked.set : new Set<string>();
  const structure = request ? structureOf(request) : [];
  const confirmed = allConfirmed(structure, ticked);
  const structureId = useId();
  function check(confirm: string, on: boolean) {
    const next = new Set(ticked);
    if (on) next.add(confirm);
    else next.delete(confirm);
    setChecked({ key, set: next });
  }
  useEffect(() => {
    if (key === null) {
      setReleased(null);
      return;
    }
    const timer = setTimeout(() => setReleased(key), CONFIRM_HOLD_MS);
    return () => clearTimeout(timer);
  }, [key]);

  async function run(confirm: boolean) {
    if (!request || inFlight.current || (confirm && (held || !confirmed))) return;
    const req = request;
    inFlight.current = true;
    setBusy(true);
    setProblem(null);
    try {
      if (confirm) await withReauth(() => confirmRequest(req));
      else await rejectRequest(req.id);
      onClosed(confirm ? 'confirmed' : 'rejected');
    } catch (e) {
      if (!(e instanceof ReauthCancelled)) {
        const kind = problemOf(e);
        // It closes on expired: the page says so, the dialog does not.
        if (kind === 'expired') onClosed('expired');
        else setProblem({ id: req.id, kind });
      }
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  const actionId = useId();
  const open = request !== null;
  const until = request ? new Intl.DateTimeFormat(i18n.language, { timeStyle: 'short' }).format(request.expiresAt) : '';
  const shown = problem && request && problem.id === request.id ? problem.kind : null;

  return (
    <>
      <Dialog
        open={open}
        role="alertdialog"
        title={t('admin.terminal.confirm.title')}
        onClose={() => void run(false)}
        initialFocus={reject}
        returnFocus={returnFocus}
      >
        {request && (
          <>
            <p id={actionId} className="text-title-medium" data-confirm-action="">
              {actionText(request)}
            </p>
            {request.steps && <TransportSteps steps={request.steps} roles={request.roles ?? []} labelledBy={actionId} />}
            {structure.length > 0 && (
              <section aria-labelledby={structureId} className="flex flex-col gap-2" data-confirm-structure="">
                <h3 id={structureId} className="text-title-small">
                  {t('admin.terminal.confirm.transport.structureTitle')}
                </h3>
                {request.withDepartments && <p className="text-body-medium text-on-surface-variant">{t('admin.terminal.confirm.transport.withDepartments')}</p>}
                <TransportStructure steps={structure} checked={ticked} onCheck={check} labelledBy={structureId} disabled={busy} />
                {!confirmed && <p className="text-body-medium text-on-surface-variant">{t('admin.terminal.confirm.transport.confirmFirst')}</p>}
              </section>
            )}
            <p className="text-body-medium">{t('admin.terminal.confirm.intro')}</p>
            <p className="text-body-medium text-on-surface-variant">{t('admin.terminal.confirm.until', { time: until })}</p>
          </>
        )}
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-confirm-problem="">
          {shown && t(`admin.terminal.confirm.problem.${shown}`)}
        </div>
        <div aria-live="polite" className="sr-only">
          {busy && t('admin.terminal.confirm.working')}
        </div>
        <div className="flex flex-wrap justify-end gap-2">
          <Button ref={reject} variant="ghost" onClick={() => void run(false)}>
            {t('admin.terminal.confirm.reject')}
          </Button>
          {/* aria-disabled instead of disabled: the button keeps the focus while it waits. */}
          <Button
            className={cn((busy || held || !confirmed) && 'opacity-38')}
            aria-disabled={busy || held || !confirmed || undefined}
            data-confirm-held={held || undefined}
            onClick={() => void run(true)}
          >
            {busy ? <Checking /> : t('admin.terminal.confirm.confirm')}
          </Button>
        </div>
      </Dialog>
      {reauthDialog}
    </>
  );
}
