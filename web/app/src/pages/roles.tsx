import { useCallback, useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { Link, useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Pencil, PencilLine, Plus, Trash2 } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { useDesktopOnly } from '@/components/desktop-only';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { IdDetails, IdList } from '@/components/id-details';
import { PageHeading } from '@/components/page-heading';
import { useReauth } from '@/components/reauth-dialog';
import { DeleteRoleDialog, RenameRoleDialog } from '@/components/role-dialogs';
import { RightSentenceList } from '@/components/right-sentence-list';
import { RoleHolders } from '@/components/role-holders';
import { RoleTemplateCard } from '@/components/role-template-card';
import { ReauthCancelled } from '@/components/reauth-dialog';
import { ReachCancelled, useReachConfirm } from '@/components/reach-confirm-dialog';
import { textLinkClass } from '@/components/text-link';
import { wrapButtonClass } from '@/components/wrap-button';
import { BlockedHint, Hint } from '@/components/hint';
import { MEMBERS_PATH } from '@/lib/members';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { grantsHave, useGrants, useReloadGrants } from '@/lib/grants-context';
import { RIGHT_GROUPS_READ } from '@/lib/groups';
import { helpHref } from '@/lib/help';
import { makeRightSentences } from '@/lib/right-sentences';
import { applyRoleTemplate, listRoleTemplates, type RoleTemplate } from '@/lib/role-templates';
import {
  catalogGrants,
  hasRight,
  isAdminRole,
  listRightGroups,
  listRoles,
  mayManage,
  RIGHT_ACCOUNTS_READ,
  RIGHT_ROLES_READ,
  RIGHT_ROLES_WRITE,
  ROLE_NEW_PATH,
  roleEditPath,
  rolesOf,
  type RightGroup,
  type Role,
} from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { WHO_MAY_WHAT_PATH } from '@/lib/who-may-what';
import { Description } from '@/components/description';

type PageState =
  | { state: 'loading' }
  | { state: 'ready'; roles: Role[]; groups: RightGroup[]; own: Role[] }
  | { state: 'forbidden' }
  | { state: 'error' };

/** The ready-made roles load on their own: without them the roles of the club stay usable. */
type TemplatesState = { state: 'loading' } | { state: 'ready'; templates: RoleTemplate[] } | { state: 'error' };

type Open = { kind: 'none' } | { kind: 'rename'; role: Role } | { kind: 'delete'; role: Role };

/** Router state of the roles page after the editor saved: what to say. */
export interface RolesNotice {
  notice: 'created' | 'saved';
  role: string;
}

function noticeOf(state: unknown): RolesNotice | null {
  const s = (state ?? {}) as Partial<RolesNotice>;
  return (s.notice === 'created' || s.notice === 'saved') && typeof s.role === 'string' ? { notice: s.notice, role: s.role } : null;
}

/** What the page says after a template was taken over, with a link to the accounts. */
interface TemplateNotice {
  text: string;
  created: boolean;
}

/**
 * The roles ("Funktionen") of the club: ready-made ones to create with one
 * click, then those of the club, each with what it can do in plain words
 * and who has it. With core.roles.write roles can be renamed and deleted
 * here and created and edited on the editor page (pages/role-edit.tsx);
 * admin stays read only. Roles are given on the person page.
 */
export function RolesPage() {
  const { t, i18n } = useTranslation();
  const { auth } = useAuth();
  const handleError = useApiError();
  const reloadGrants = useReloadGrants();
  const location = useLocation();
  const navigate = useNavigate();
  const me = auth.state === 'ready' ? auth.status.account?.id : undefined;
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog: reauthDialog } = useReauth(totp);
  const { withReach, dialog: reachDialog } = useReachConfirm();
  const [page, setPage] = useState<PageState>({ state: 'loading' });
  const [templates, setTemplates] = useState<TemplatesState>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [open, setOpen] = useState<Open>({ kind: 'none' });
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const [templateNotice, setTemplateNotice] = useState<TemplateNotice | null>(null);
  const [applying, setApplying] = useState(false);
  const list = useRef<HTMLUListElement>(null);
  const desktop = useDesktopOnly('roles');
  const appGrants = useGrants();
  const overviewLink = grantsHave(appGrants, RIGHT_ROLES_READ) && grantsHave(appGrants, RIGHT_ACCOUNTS_READ);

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
    setTemplates((p) => (p.state === 'ready' ? p : { state: 'loading' }));
    listRoleTemplates(signal).then(
      (list) => !signal.aborted && setTemplates({ state: 'ready', templates: list }),
      (err: unknown) => {
        if (signal.aborted) return;
        // The roles above say what is wrong with the session or the rights.
        if (!(err instanceof ApiError && (err.status === 401 || err.status === 403))) setTemplates({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [me, attempt, handleError]);

  const reload = useCallback(() => setAttempt((n) => n + 1), []);

  // Says what the editor saved once, after the live region exists, and
  // drops it from the history entry so a reload does not repeat it.
  const incoming = noticeOf(location.state);
  const incomingText = incoming && t(incoming.notice === 'created' ? 'roles.notice.created' : 'roles.notice.saved', { role: incoming.role });
  useEffect(() => {
    if (!incomingText) return;
    setStatus(incomingText);
    navigate({ pathname: location.pathname, search: location.search }, { replace: true, state: null });
  }, [incomingText, location.pathname, location.search, navigate]);

  if (page.state === 'forbidden') return <Forbidden />;

  const ready = page.state === 'ready' ? page : null;
  const grants = ready ? catalogGrants(ready.own, ready.groups) : null;
  const mayWrite = grants !== null && hasRight(grants, RIGHT_ROLES_WRITE);
  const canWrite = mayWrite && !desktop.blocked;
  const isOwn = (role: Role) => ready?.own.some((r) => r.id === role.id) === true;
  const close = () => setOpen({ kind: 'none' });
  const sentences = makeRightSentences(ready?.groups ?? [], t, i18n.language);
  const mayReadAccounts = grants !== null && hasRight(grants, RIGHT_ACCOUNTS_READ);
  const mayReadGroups = grants !== null && hasRight(grants, RIGHT_GROUPS_READ);

  function start(next: Open) {
    setStatus('');
    setError('');
    setTemplateNotice(null);
    setOpen(next);
  }

  /** Creates or completes the role of a template; the core checks it all again. */
  async function apply(tpl: RoleTemplate) {
    setStatus('');
    setError('');
    setTemplateNotice(null);
    setApplying(true);
    const name = t(`roles.templates.${tpl.id}.name`);
    try {
      await withReauth(() => withReach((n) => applyRoleTemplate(tpl, name, n)));
      const created = tpl.state === 'create';
      setTemplateNotice({ created, text: created ? t('roles.templates.created', { role: name }) : t('roles.templates.extended', { role: tpl.roleName }) });
      reload();
      if (ready?.own.some((r) => r.id === tpl.id)) reloadGrants();
    } catch (err) {
      if (err instanceof ReauthCancelled || err instanceof ReachCancelled || handleError(err) === 'unauthenticated') return;
      const code = err instanceof ApiError ? `${err.status} ${err.code}` : '';
      if (code === '409 changed' || code === '409 empty' || code === '404 not_found') reload();
      setError(
        t(
          code === '409 changed' ? 'roles.templates.error.changed'
          : code === '409 empty' ? 'roles.templates.error.empty'
          : code.startsWith('403') ? 'roles.templates.error.forbidden'
          : 'roles.templates.error.other',
        ),
      );
    } finally {
      setApplying(false);
    }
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
        <Description className="text-body-large text-on-surface-variant">{t('roles.functions.intro')}</Description>
        {overviewLink && (
          <Link to={WHO_MAY_WHAT_PATH} className={cn(textLinkClass, 'self-start')} data-who-may-what="">
            {t('whoMayWhat.link')}
          </Link>
        )}
        <HelpLink href={helpHref('rollen')}>{t('roles.list.help')}</HelpLink>
      </header>

      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
        {templateNotice?.text}
      </div>
      {templateNotice?.created && (
        <Link to={MEMBERS_PATH} data-template-notice="" className={cn(textLinkClass, 'self-start')}>
          {t('roles.templates.toAccounts')}
        </Link>
      )}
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
          {mayWrite && desktop.notice}
          {templates.state === 'error' && (
            <div data-templates-unavailable="" className="flex flex-col items-start gap-2">
              <p role="alert" className="text-body-medium">
                {t('roles.templates.unavailable')}
              </p>
              <Button variant="outline" className={wrapButtonClass} onClick={reload}>
                {t('roles.templates.retry')}
              </Button>
            </div>
          )}
          {templates.state === 'ready' && templates.templates.length > 0 && (
            <section aria-labelledby="role-templates" className="flex flex-col gap-3">
              <h2 id="role-templates" className="text-headline-small">
                {t('roles.templates.title')}
              </h2>
              <Description className="text-body-medium text-on-surface-variant">{t('roles.templates.intro')}</Description>
              <ul className="grid gap-4 medium:grid-cols-2">
                {templates.templates.map((tpl) => (
                  <li key={tpl.id} className="flex flex-col">
                    <RoleTemplateCard template={tpl} sentences={sentences} canWrite={canWrite} busy={applying} onApply={(x) => void apply(x)} />
                  </li>
                ))}
              </ul>
            </section>
          )}
          <h2 id="role-list" className="text-headline-small">
            {t('roles.functions.clubTitle')}
          </h2>
          {canWrite && (
            <Button asChild className={cn('self-start', wrapButtonClass)}>
              <Link to={ROLE_NEW_PATH}>
                <Plus aria-hidden="true" />
                {t('roles.functions.create')}
              </Link>
            </Button>
          )}
          <ul ref={list} tabIndex={-1} aria-labelledby="role-list" className="flex flex-col gap-4 focus:outline-hidden">
            {ready.roles.map((role) => (
              <li key={role.id}>
                <RoleCard
                  role={role}
                  sentences={sentences}
                  holders={<RoleHolders role={role} mayReadAccounts={mayReadAccounts} mayReadGroups={mayReadGroups} />}
                  manage={canWrite && !isAdminRole(role) ? mayManage(grants, role) : null}
                  onEdit={() => navigate(roleEditPath(role.id))}
                  onRename={() => start({ kind: 'rename', role })}
                  onDelete={() => start({ kind: 'delete', role })}
                />
              </li>
            ))}
          </ul>
          <p className="flex flex-wrap items-center gap-x-2 text-body-medium text-on-surface-variant">
            {t('roles.list.assignHint')}{' '}
            <Link to={MEMBERS_PATH} className={textLinkClass}>
              {t('roles.list.toAccounts')}
            </Link>
          </p>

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
      {reachDialog}
    </div>
  );
}


/**
 * One role: what it can do, derived from its rights on every render, and
 * who has it; its ID and rights IDs only under "Details". manage is null
 * without buttons (no core.roles.write, or admin), otherwise whether the
 * core would let the account change the role.
 */
function RoleCard({
  role,
  sentences,
  holders,
  manage,
  onEdit,
  onRename,
  onDelete,
}: {
  role: Role;
  sentences: ReturnType<typeof makeRightSentences>;
  holders: ReactNode;
  manage: boolean | null;
  onEdit: () => void;
  onRename: () => void;
  onDelete: () => void;
}) {
  const { t } = useTranslation();
  const titleId = useId();
  const reasonId = useId();
  const blocked = manage === false;
  const reason = blocked && t('roles.reason.manage');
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
        <h3 id={titleId} className="text-title-large wrap-anywhere">
          {role.name}
        </h3>
        {role.builtin && (
          <span className="rounded-small bg-secondary-container px-2 py-0.5 text-label-medium text-on-secondary-container">
            {t('roles.list.builtin')}
          </span>
        )}
      </div>
      <div className="flex flex-col gap-1" data-role-can="">
        <p className="text-label-large text-on-surface-variant">{t('roles.functions.can')}</p>
        {isAdminRole(role) ? (
          <p className="text-body-medium">{t('roles.functions.allRights')}</p>
        ) : role.rights.length === 0 ? (
          <p className="text-body-medium">{t('roles.functions.canNothing')}</p>
        ) : (
          <RightSentenceList collapsible groups={sentences.groupedSentences(role.rights)} />
        )}
      </div>
      {manage !== null && (
        <div className="flex flex-col gap-2">
          <div className="flex flex-wrap gap-2">
            <BlockedHint reason={reason}>
              <Button variant="outline" {...action(t('roles.functions.editLabel', { role: role.name }), onEdit)}>
                <Pencil aria-hidden="true" />
                {t('roles.functions.edit')}
              </Button>
            </BlockedHint>
            <BlockedHint reason={reason}>
              <Button variant="outline" {...action(t('roles.list.renameLabel', { role: role.name }), onRename)}>
                <PencilLine aria-hidden="true" />
                {t('roles.list.rename')}
              </Button>
            </BlockedHint>
            <Hint name="roles.delete" blocked={reason}>
              <Button variant="outline" {...action(t('roles.list.deleteLabel', { role: role.name }), onDelete)}>
                <Trash2 aria-hidden="true" />
                {t('roles.list.delete')}
              </Button>
            </Hint>
          </div>
          {blocked && (
            <p id={reasonId} className="text-body-small text-on-surface-variant">
              {reason}
            </p>
          )}
        </div>
      )}
      {holders}
      <IdDetails data-role-details="">
        <p>
          {t('roles.functions.id')}{' '}
          <code translate="no" className="font-mono wrap-anywhere">
            {role.id}
          </code>
        </p>
        {role.rights.length > 0 && (
          <>
            <p>{t('roles.functions.rights')}</p>
            <IdList ids={role.rights} />
          </>
        )}
      </IdDetails>
    </section>
  );
}
