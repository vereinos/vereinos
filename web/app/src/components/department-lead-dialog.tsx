import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { DialogError } from '@/components/department-dialogs';
import { useDesktopOnly } from '@/components/desktop-only';
import { Dialog } from '@/components/dialog';
import { MemberPicker, useActiveMembers } from '@/components/member-picker';
import { cardReasonKey } from '@/components/person-wizard/step-roles';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { textLinkClass } from '@/components/text-link';
import { wrapButtonClass } from '@/components/wrap-button';
import { Hint } from '@/components/hint';
import type { AdminAccount } from '@/lib/accounts';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import type { Department, TreeNode } from '@/lib/departments';
import { MEMBERS_PATH, type Member } from '@/lib/members';
import { applyRoleTemplate, listRoleTemplates, type RoleTemplate } from '@/lib/role-templates';
import { assignScoped, unassignScoped, type ScopedAssignment } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';

/** The role, and the template that creates it, of "Abteilungsleitung". */
export const LEAD_ROLE = 'abteilungsleitung';

/** The leads of one department: its own, and those of the departments above it. */
export interface DepartmentLeads {
  own: string[];
  inherited: { principal: string; via: Department }[];
}

/**
 * Who leads the department: the scoped assignments of the role for exactly
 * this department, and those for a department above it (they reach down).
 */
export function leadsOf(departmentId: string, assignments: readonly ScopedAssignment[], departments: readonly Department[]): DepartmentLeads {
  const byId = new Map(departments.map((d) => [d.id, d]));
  const own = assignments.filter((a) => a.department === departmentId).map((a) => a.principal);
  const inherited: DepartmentLeads['inherited'] = [];
  const seen = new Set([departmentId]);
  for (let up = byId.get(departmentId)?.parentId ?? null; up && !seen.has(up); up = byId.get(up)?.parentId ?? null) {
    seen.add(up);
    const via = byId.get(up);
    if (!via) break;
    for (const a of assignments) {
      // Someone who leads here and above, or at two levels above, shows once: the nearest.
      if (a.department === up && !own.includes(a.principal) && !inherited.some((x) => x.principal === a.principal)) {
        inherited.push({ principal: a.principal, via });
      }
    }
  }
  return { own, inherited };
}

/** The active regular account of each member that has one. */
export function accountsByMember(accounts: readonly AdminAccount[]): Map<string, AdminAccount> {
  const out = new Map<string, AdminAccount>();
  for (const a of accounts) if (a.memberId && a.kind === 'regular' && a.status === 'active') out.set(a.memberId, a);
  return out;
}

/** Members whose regular accounts are all disabled: they have access, but cannot use it now. */
export function disabledMembers(accounts: readonly AdminAccount[]): Set<string> {
  const active = accountsByMember(accounts);
  const out = new Set<string>();
  for (const a of accounts) if (a.memberId && a.kind === 'regular' && a.status === 'disabled' && !active.has(a.memberId)) out.add(a.memberId);
  return out;
}

/** Buttons with aria-disabled stay focusable; this makes them look it too. */
const ariaDisabledClass = 'aria-disabled:opacity-38';

type Template = { state: 'loading' } | { state: 'error' } | { state: 'ready'; template: RoleTemplate | null };

/** After a 409 of the template the role is still missing: the template changed meanwhile. */
class RoleChanged extends Error {}

/**
 * "Abteilungsleitung ernennen" at a department: the current leads, each
 * with "Entziehen", and the choice among the active members; a member
 * without access cannot be chosen and says why. Without the role the
 * template creates it first. Every change asks once for the confirmation
 * and goes through the scoped endpoints; the core checks it (rolereach,
 * protection against escalation). On a phone only the notice of "only on
 * a computer" instead of the controls.
 */
export function DepartmentLeadDialog({
  node,
  own,
  accounts,
  roleExists,
  onClose,
  onChanged,
}: {
  node: TreeNode | null;
  /** Account ids leading exactly this department. */
  own: readonly string[];
  accounts: readonly AdminAccount[];
  roleExists: boolean;
  onClose: () => void;
  /** Loads the leads again after a change. */
  onChanged: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const handleError = useApiError();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const [detail, setDetail] = useState('');
  const { withReauth, confirm, dialog: reauthDialog } = useReauth(totp, detail);
  const desk = useDesktopOnly('roles');
  const [template, setTemplate] = useState<Template>({ state: 'loading' });
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [templateAttempt, setTemplateAttempt] = useState(0);
  const currentHeading = useRef<HTMLHeadingElement>(null);
  const open = node !== null;
  const departmentId = node?.department.id ?? '';
  const departmentName = node?.department.name ?? '';

  useEffect(() => {
    if (!open) return;
    setError('');
    setNotice('');
  }, [open, departmentId]);

  // The template only matters while the club has no such role yet.
  useEffect(() => {
    if (!open || roleExists) return;
    const controller = new AbortController();
    setTemplate({ state: 'loading' });
    listRoleTemplates(controller.signal).then(
      (list) => !controller.signal.aborted && setTemplate({ state: 'ready', template: list.find((x) => x.id === LEAD_ROLE) ?? null }),
      (err: unknown) => {
        if (controller.signal.aborted) return;
        handleError(err);
        setTemplate({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [open, roleExists, handleError, templateAttempt]);

  // Only a template that creates the role is applied; the role may exist meanwhile (a stale page).
  const creates = !roleExists && template.state === 'ready' && template.template?.state === 'create';
  const byMember = useMemo(() => accountsByMember(accounts), [accounts]);
  const disabled = useMemo(() => disabledMembers(accounts), [accounts]);
  const nameOf = useCallback((principal: string) => accounts.find((a) => a.id === principal)?.displayName || t('departmentLead.unknown'), [accounts, t]);
  const leading = useMemo(() => {
    const out = new Set<string>();
    for (const [memberId, a] of byMember) if (own.includes(a.id)) out.add(memberId);
    return out;
  }, [byMember, own]);

  const errorText = (err: unknown): string => {
    if (err instanceof ReauthCancelled) return '';
    if (err instanceof RoleChanged) return t('departmentLead.error.roleChanged');
    if (handleError(err) === 'unauthenticated') return '';
    if (err instanceof ApiError) {
      if (err.status === 403) return t('departmentLead.error.forbidden');
      if (err.status === 404) return t('departmentLead.error.notFound');
      if (err.status === 409 && err.code === 'member_left') return t('departmentLead.error.memberLeft');
    }
    return t('departmentLead.error.general');
  };

  /**
   * One confirmation, then the writes; on failure the text, and the page
   * stays as it was, unless reloadOnError says the page is stale.
   */
  async function run(confirmText: string, writes: () => Promise<void>, done: string, reloadOnError: () => boolean = () => false) {
    if (busy) return;
    setBusy(true);
    setError('');
    setNotice('');
    setDetail(confirmText);
    try {
      await confirm();
      // A confirmation that runs out meanwhile is asked again by withReauth.
      await withReauth(writes);
    } catch (err) {
      setError(errorText(err));
      if (reloadOnError()) await onChanged();
      setBusy(false);
      return;
    }
    await onChanged();
    setBusy(false);
    setNotice(done);
    // The button just used is gone (a revoked lead, a member now leading): keep the focus in the dialog.
    currentHeading.current?.focus();
  }

  function appoint(m: Member) {
    const account = byMember.get(m.id);
    if (!account || !node) return;
    const name = account.displayName;
    // A template that would extend or keep an existing role must not add rights to it unasked: the page is stale, assign only.
    const tpl = creates ? (template.state === 'ready' ? template.template : null) : null;
    let conflict = false;
    void run(
      t('departmentLead.confirmAppoint', { name, department: departmentName }),
      async () => {
        if (tpl) {
          try {
            await applyRoleTemplate(tpl, t(`roles.templates.${LEAD_ROLE}.name`));
          } catch (err) {
            // Someone created the role meanwhile: the assignment works all the same.
            if (!(err instanceof ApiError && err.status === 409 && err.code === 'changed')) throw err;
            conflict = true;
          }
        }
        try {
          await assignScoped(LEAD_ROLE, account.id, departmentId);
        } catch (err) {
          if (conflict && err instanceof ApiError && err.status === 404) {
            setTemplateAttempt((n) => n + 1);
            throw new RoleChanged();
          }
          throw err;
        }
      },
      t('departmentLead.appointed', { name, department: departmentName }),
      () => conflict,
    );
  }

  function revoke(principal: string) {
    const name = nameOf(principal);
    void run(
      t('departmentLead.confirmRevoke', { name, department: departmentName }),
      () => unassignScoped(LEAD_ROLE, principal, departmentId),
      t('departmentLead.revoked', { name, department: departmentName }),
    );
  }

  // Without the role a template must create it, and the account must be allowed to.
  let blockedText = '';
  if (!roleExists) {
    if (template.state === 'error') blockedText = t('departmentLead.templateError');
    else if (template.state === 'ready' && !template.template) blockedText = t('departmentLead.noTemplate');
    else if (template.state === 'ready' && template.template?.state === 'create' && !template.template.allowed) {
      blockedText = t(cardReasonKey(template.template.reason || 'escalation'));
    }
  }
  const choosing = roleExists || (template.state === 'ready' && !blockedText);

  return (
    <>
      <Dialog open={open} title={t('departmentLead.title', { department: departmentName })} onClose={onClose}>
        {open && (
          <div className="flex flex-col gap-4" data-department-lead={departmentId}>
            <p className="text-body-medium">{t('departmentLead.intro')}</p>
            <section className="flex flex-col gap-2">
              <h3 ref={currentHeading} tabIndex={-1} className="text-title-medium focus:outline-hidden">
                {t('departmentLead.current')}
              </h3>
              {own.length === 0 ? (
                <p className="text-body-medium" data-lead-none="">
                  {t('departmentLead.currentNone')}
                </p>
              ) : (
                <ul className="flex flex-col">
                  {own.map((p) => (
                    <li key={p} className="flex flex-wrap items-center justify-between gap-2 border-b border-outline-variant py-1 last:border-b-0" data-lead={p}>
                      <span id={`lead-${departmentId}-${p}`} className="text-body-large wrap-anywhere">
                        {nameOf(p)}
                      </span>
                      {!desk.blocked && (
                        <Hint name="departments.revokeLead">
                          <Button
                            type="button"
                            variant="ghost"
                            className={`${wrapButtonClass} ${ariaDisabledClass}`}
                            aria-describedby={`lead-${departmentId}-${p}`}
                            aria-disabled={busy || undefined}
                            onClick={() => revoke(p)}
                          >
                            {t('departmentLead.revoke')}
                          </Button>
                        </Hint>
                      )}
                    </li>
                  ))}
                </ul>
              )}
            </section>
            <section className="flex flex-col gap-2">
              <h3 className="text-title-medium">{t('departmentLead.choose')}</h3>
              {desk.blocked ? (
                desk.line
              ) : !roleExists && template.state === 'loading' ? (
                <p role="status" className="text-body-medium">
                  {t('departmentLead.loading')}
                </p>
              ) : blockedText ? (
                <p role="note" className="text-body-medium" data-lead-blocked="">
                  {blockedText}
                </p>
              ) : (
                choosing && (
                  <LeadPicker
                    exclude={leading}
                    access={(m) => (byMember.has(m.id) ? 'active' : disabled.has(m.id) ? 'disabled' : 'none')}
                    onPick={(m) => !busy && appoint(m)}
                  />
                )
              )}
              {creates && choosing && !desk.blocked && <p className="text-body-small text-on-surface-variant">{t('departmentLead.createsRole')}</p>}
            </section>
            <DialogError message={error} />
            <p role="status" aria-live="polite" className="text-body-medium empty:sr-only">
              {notice}
            </p>
            <div className="flex justify-end">
              <Button type="button" variant="ghost" className={wrapButtonClass} onClick={onClose}>
                {t('departmentLead.close')}
              </Button>
            </div>
          </div>
        )}
      </Dialog>
      {reauthDialog}
    </>
  );
}

/** The active members; one without active access cannot be chosen and links to its page instead. */
function LeadPicker({
  exclude,
  access,
  onPick,
}: {
  exclude: ReadonlySet<string>;
  access: (m: Member) => 'active' | 'disabled' | 'none';
  onPick: (m: Member) => void;
}) {
  const { t } = useTranslation();
  const { members, retry } = useActiveMembers();
  return (
    <MemberPicker
      members={members}
      onRetry={retry}
      exclude={exclude}
      onPick={onPick}
      noneLeft={t('departmentLead.noneLeft')}
      blocked={(m) => {
        const state = access(m);
        if (state === 'active') return null;
        return (
          <>
            {t(state === 'disabled' ? 'departmentLead.noAccessDisabled' : 'departmentLead.noAccess')}{' '}
            <Link to={`${MEMBERS_PATH}/${encodeURIComponent(m.id)}`} className={textLinkClass}>
              {t(state === 'disabled' ? 'departmentLead.toPersonDisabled' : 'departmentLead.toPerson')}
            </Link>
          </>
        );
      }}
    />
  );
}
