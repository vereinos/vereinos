import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Pencil, Plus, Trash2, Type } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { useReauth } from '@/components/reauth-dialog';
import { DeleteRoleDialog, RenameRoleDialog } from '@/components/role-dialogs';
import { RightLabel, RoleEditor, type EditorTarget } from '@/components/role-editor';
import { wrapButtonClass } from '@/components/wrap-button';
import { ACCOUNTS_PATH } from '@/lib/accounts';
import { useAuth } from '@/lib/auth-context';
import { useReloadGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import {
  effectiveGrants,
  hasRight,
  isAdminRole,
  listRightGroups,
  listRoles,
  mayManage,
  RIGHT_ROLES_WRITE,
  rolesOf,
  type Grants,
  type RightGroup,
  type Role,
} from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';

type PageState =
  | { state: 'loading' }
  | { state: 'ready'; roles: Role[]; groups: RightGroup[]; own: Role[] }
  | { state: 'forbidden' }
  | { state: 'error' };

type Open = { kind: 'none' } | { kind: 'editor'; target: EditorTarget } | { kind: 'rename'; role: Role } | { kind: 'delete'; role: Role };

/**
 * The own grants as the core counts them: admin, or the rights of the own
 * roles that are in the catalogue (a stored right of a removed module
 * gives nothing).
 */
function grantsOf(own: readonly Role[], groups: readonly RightGroup[]): Grants {
  const catalog = new Set(groups.flatMap((g) => g.rights.map((r) => r.id)));
  const g = effectiveGrants(own);
  return { admin: g.admin, rights: new Set([...g.rights].filter((r) => catalog.has(r))) };
}

/**
 * Which role bundles which rights. With core.roles.write roles can be
 * created, their rights set, renamed and deleted here; admin stays read
 * only. Roles are given on the accounts page.
 */
export function RolesPage() {
  const { t } = useTranslation();
  const { auth } = useAuth();
  const handleError = useApiError();
  const reloadGrants = useReloadGrants();
  const me = auth.state === 'ready' ? auth.status.account?.id : undefined;
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog: reauthDialog } = useReauth(totp);
  const [page, setPage] = useState<PageState>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [open, setOpen] = useState<Open>({ kind: 'none' });
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const list = useRef<HTMLUListElement>(null);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    // A reload keeps the roles on screen until the answer is there.
    setPage((p) => (p.state === 'ready' ? p : { state: 'loading' }));
    Promise.all([listRoles(signal), listRightGroups(signal), me ? rolesOf(me, signal) : Promise.resolve([])]).then(
      ([roles, groups, own]) => !signal.aborted && setPage({ state: 'ready', roles, groups, own }),
      (err: unknown) => {
        if (signal.aborted) return;
        const problem = handleError(err);
        if (problem === 'forbidden') setPage({ state: 'forbidden' });
        else if (problem !== 'unauthenticated') setPage({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [me, attempt, handleError]);

  const reload = useCallback(() => setAttempt((n) => n + 1), []);

  if (page.state === 'forbidden') return <Forbidden />;

  const ready = page.state === 'ready' ? page : null;
  const grants = ready ? grantsOf(ready.own, ready.groups) : null;
  const canWrite = grants !== null && hasRight(grants, RIGHT_ROLES_WRITE);
  const isOwn = (role: Role) => ready?.own.some((r) => r.id === role.id) === true;
  const close = () => setOpen({ kind: 'none' });

  function start(next: Open) {
    setStatus('');
    setError('');
    setOpen(next);
  }

  /** A change to one of the own roles changes the own rights: load them again. */
  function afterChange(role: Role, text: string) {
    close();
    setStatus(text);
    setPage((p) => {
      if (p.state !== 'ready') return p;
      const roles = p.roles.some((r) => r.id === role.id) ? p.roles.map((r) => (r.id === role.id ? role : r)) : [...p.roles, role].sort((a, b) => a.id.localeCompare(b.id));
      return { ...p, roles, own: p.own.map((r) => (r.id === role.id ? role : r)) };
    });
    if (isOwn(role)) {
      reload();
      reloadGrants();
    }
  }

  function gone() {
    close();
    setError(t('roles.error.roleGone'));
    reload();
  }

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('roles.list.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('roles.list.intro')}</p>
        <HelpLink href={helpHref('rollen')}>{t('roles.list.help')}</HelpLink>
      </header>

      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>

      {page.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('roles.list.loading')}
        </p>
      )}

      {page.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('roles.list.error')}
          </p>
          <Button
            onClick={() => {
              setPage({ state: 'loading' });
              reload();
            }}
          >
            {t('roles.list.retry')}
          </Button>
        </div>
      )}

      {ready && grants && (
        <>
          {canWrite && (
            <Button className={cn('self-start', wrapButtonClass)} onClick={() => start({ kind: 'editor', target: { kind: 'create' } })}>
              <Plus aria-hidden="true" />
              {t('roles.list.create')}
            </Button>
          )}
          <ul ref={list} tabIndex={-1} aria-label={t('roles.list.title')} className="flex flex-col gap-4 focus:outline-hidden">
            {ready.roles.map((role) => (
              <li key={role.id}>
                <RoleCard
                  role={role}
                  groups={ready.groups}
                  manage={canWrite && !isAdminRole(role) ? mayManage(grants, role) : null}
                  onEdit={() => start({ kind: 'editor', target: { kind: 'edit', role } })}
                  onRename={() => start({ kind: 'rename', role })}
                  onDelete={() => start({ kind: 'delete', role })}
                />
              </li>
            ))}
          </ul>
          <p className="flex flex-wrap items-center gap-x-2 text-body-medium text-on-surface-variant">
            {t('roles.list.assignHint')}{' '}
            <Link
              to={ACCOUNTS_PATH}
              className="inline-flex min-h-12 items-center rounded-small text-primary underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
            >
              {t('roles.list.toAccounts')}
            </Link>
          </p>

          <RoleEditor
            target={open.kind === 'editor' ? open.target : null}
            groups={ready.groups}
            grants={grants}
            withReauth={withReauth}
            onClose={close}
            onSaved={(role) =>
              afterChange(
                role,
                open.kind === 'editor' && open.target.kind === 'create'
                  ? t('roles.notice.created', { role: role.name })
                  : t('roles.notice.rightsSaved', { role: role.name }),
              )
            }
            onStale={(what) => (what === 'roles' ? gone() : reload())}
          />
          <RenameRoleDialog
            role={open.kind === 'rename' ? open.role : null}
            withReauth={withReauth}
            onClose={close}
            onSaved={(role) => afterChange(role, t('roles.notice.renamed', { role: role.name }))}
            onStale={gone}
          />
          <DeleteRoleDialog
            role={open.kind === 'delete' ? open.role : null}
            own={open.kind === 'delete' && isOwn(open.role)}
            withReauth={withReauth}
            onClose={close}
            onStale={gone}
            returnFocus={() => list.current?.focus()}
            onDeleted={(role) => {
              close();
              setStatus(t('roles.notice.deleted', { role: role.name }));
              setPage((p) => (p.state === 'ready' ? { ...p, roles: p.roles.filter((r) => r.id !== role.id) } : p));
              if (isOwn(role)) {
                reload();
                reloadGrants();
              }
            }}
          />
        </>
      )}
      {reauthDialog}
    </div>
  );
}

/**
 * One role. manage is null without buttons (no core.roles.write, or admin),
 * otherwise whether the core would let the account change the role.
 */
function RoleCard({
  role,
  groups,
  manage,
  onEdit,
  onRename,
  onDelete,
}: {
  role: Role;
  groups: readonly RightGroup[];
  manage: boolean | null;
  onEdit: () => void;
  onRename: () => void;
  onDelete: () => void;
}) {
  const { t } = useTranslation();
  const titleId = useId();
  const reasonId = useId();
  const blocked = manage === false;
  const action = (label: string, onClick: () => void) => ({
    'aria-label': label,
    'aria-disabled': blocked || undefined,
    'aria-describedby': blocked ? reasonId : undefined,
    className: cn(wrapButtonClass, blocked && 'opacity-38'),
    onClick: () => {
      if (!blocked) onClick();
    },
  });
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4 medium:p-6">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <h2 id={titleId} className="text-title-large wrap-anywhere">
          {role.name}
        </h2>
        {role.builtin && (
          <span className="rounded-small bg-secondary-container px-2 py-0.5 text-label-medium text-on-secondary-container">
            {t('roles.list.builtin')}
          </span>
        )}
      </div>
      <p className="text-body-small text-on-surface-variant">
        {t('roles.list.id')}{' '}
        <code translate="no" className="font-mono">
          {role.id}
        </code>
      </p>
      <div className="flex flex-col gap-1">
        <h3 className="text-label-large text-on-surface-variant">{t('roles.list.rights')}</h3>
        {isAdminRole(role) ? (
          <p className="text-body-medium">{t('roles.list.allRights')}</p>
        ) : role.rights.length === 0 ? (
          <p className="text-body-medium">{t('roles.list.noRights')}</p>
        ) : (
          <ul className="flex list-disc flex-col gap-1 pl-5 text-body-medium">
            {role.rights.map((right) => (
              <li key={right}>
                <RightLabel right={right} groups={groups} />
              </li>
            ))}
          </ul>
        )}
      </div>
      {manage !== null && (
        <div className="flex flex-col gap-2">
          <div className="flex flex-wrap gap-2">
            <Button variant="outline" {...action(t('roles.list.editLabel', { role: role.name }), onEdit)}>
              <Pencil aria-hidden="true" />
              {t('roles.list.edit')}
            </Button>
            <Button variant="outline" {...action(t('roles.list.renameLabel', { role: role.name }), onRename)}>
              <Type aria-hidden="true" />
              {t('roles.list.rename')}
            </Button>
            <Button variant="outline" {...action(t('roles.list.deleteLabel', { role: role.name }), onDelete)}>
              <Trash2 aria-hidden="true" />
              {t('roles.list.delete')}
            </Button>
          </div>
          {blocked && (
            <p id={reasonId} className="text-body-small text-on-surface-variant">
              {t('roles.reason.manage')}
            </p>
          )}
        </div>
      )}
    </section>
  );
}
