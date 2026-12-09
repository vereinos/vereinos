import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ChevronDown, ChevronsDownUp, ChevronsUpDown } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ConfirmDialog, DialogError } from '@/components/department-dialogs';
import { useDesktopOnly } from '@/components/desktop-only';
import { Dialog } from '@/components/dialog';
import { EditorPage } from '@/components/editor-page';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { IdDetails, IdList } from '@/components/id-details';
import { TextField } from '@/components/text-field';
import { PageHeading } from '@/components/page-heading';
import { useReachConfirm } from '@/components/reach-confirm-dialog';
import { useReauth } from '@/components/reauth-dialog';
import { RoleGroupsSection } from '@/components/role-groups';
import { RoleScopedSection } from '@/components/role-scoped';
import { checkRoleFields, groupTitle, RightIdDetails, rightName, rightText, useRoleWrite, type RoleField } from '@/components/role-editor';
import { wrapButtonClass } from '@/components/wrap-button';
import { useAuth } from '@/lib/auth-context';
import { useReloadGrants } from '@/lib/grants-context';
import { RIGHT_GROUPS_READ } from '@/lib/groups';
import { helpHref } from '@/lib/help';
import {
  catalogGrants,
  createRole,
  dependents,
  EDIT_NEU_QUERY,
  fillGaps,
  getRole,
  hasRight,
  isAdminRole,
  listRightGroups,
  mayManage,
  prerequisites,
  renameRole,
  requirementsOf,
  rightLabelKey,
  rightsGrantable,
  ROLE_ID_MAX,
  ROLE_NAME_MAX,
  ROLES_PATH,
  rolesOf,
  scopeRuleText,
  setRoleRights,
  suggestRoleId,
  type CatalogRight,
  type Grants,
  type RightGroup,
  type Role,
} from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import type { RolesNotice } from './roles';

const STEPS = ['name', 'rights', 'summary'] as const;

type Loaded = { groups: RightGroup[]; grants: Grants; own: Role[]; role: Role | null };
type View = { state: 'loading' } | { state: 'ready'; data: Loaded } | { state: 'forbidden' } | { state: 'gone' } | { state: 'error' };

const linkClass =
  'inline-flex min-h-12 items-center rounded-small text-primary underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';

/** The rights in the order of the catalogue, then those of removed modules. */
function ordered(groups: readonly RightGroup[], chosen: ReadonlySet<string>, removed: readonly string[]): string[] {
  return [...groups.flatMap((g) => g.rights.map((r) => r.id).filter((r) => chosen.has(r))), ...removed];
}

const sameSet = (a: ReadonlySet<string>, b: readonly string[]) => a.size === new Set(b).size && b.every((r) => a.has(r));

/**
 * The role editor (ROLES_PATH/neu and ROLES_PATH/:id): a form in three
 * steps, no assistant, so "Back", "Next" and "Cancel" instead of "Later"
 * and "Not now". 1. name (the id only when creating), 2. rights by group,
 * folded, with their prerequisites, 3. summary and save. A role stored
 * with gaps opens with them filled. The core decides; the page explains.
 */
export function RoleEditPage() {
  const { t } = useTranslation();
  const params = useParams();
  const [search] = useSearchParams();
  const editId = params.id ?? (search.has(EDIT_NEU_QUERY) ? 'neu' : null);
  const { auth } = useAuth();
  const handleError = useApiError();
  const me = auth.state === 'ready' ? auth.status.account?.id : undefined;
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog: reauthDialog } = useReauth(totp);
  const [view, setView] = useState<View>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const desktop = useDesktopOnly('roles');

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    setView({ state: 'loading' });
    Promise.all([listRightGroups(signal), me ? rolesOf(me, signal) : Promise.resolve([]), editId === null ? Promise.resolve(null) : getRole(editId, signal)]).then(
      ([groups, own, role]) => !signal.aborted && setView({ state: 'ready', data: { groups, own, role, grants: catalogGrants(own, groups) } }),
      (err: unknown) => {
        if (signal.aborted) return;
        const problem = handleError(err);
        if (problem === 'forbidden') setView({ state: 'forbidden' });
        else if (problem === 'notFound') setView({ state: 'gone' });
        else if (problem !== 'unauthenticated') setView({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [me, editId, attempt, handleError]);

  const title = view.state === 'ready' && view.data.role ? t('roles.editor.editTitle', { name: view.data.role.name }) : t(editId === null ? 'roles.editor.createTitle' : 'roles.editor.editGeneric');
  const backLink = (
    <Link to={ROLES_PATH} className={cn(linkClass, 'self-start')}>
      {t('roles.editor.backToList')}
    </Link>
  );

  if (view.state === 'forbidden') return <Forbidden />;
  if (view.state !== 'ready') {
    return (
      <EditorPage>
        <PageHeading>{title}</PageHeading>
        {view.state === 'loading' && (
          <p role="status" className="text-body-large">
            {t('roles.editor.loading')}
          </p>
        )}
        {view.state === 'gone' && <p className="text-body-large">{t('roles.error.roleGone')}</p>}
        {view.state === 'error' && (
          <div className="flex flex-col items-start gap-3">
            <p role="alert" className="text-body-large">
              {t('roles.editor.loadError')}
            </p>
            <Button className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
              {t('roles.editor.retry')}
            </Button>
          </div>
        )}
        {view.state !== 'loading' && backLink}
      </EditorPage>
    );
  }

  const { role, grants } = view.data;
  const blocked = role && (isAdminRole(role) || !mayManage(grants, role));
  if (blocked) {
    return (
      <EditorPage>
        <PageHeading>{title}</PageHeading>
        <p className="text-body-large">{t(isAdminRole(role) ? 'roles.editor.builtinText' : 'roles.reason.manage')}</p>
        {backLink}
      </EditorPage>
    );
  }
  return (
    <EditorPage
      blocked={
        desktop.blocked ? (
          <>
            <PageHeading>{title}</PageHeading>
            {desktop.notice}
            {backLink}
          </>
        ) : undefined
      }
    >
      <RoleForm key={role?.id ?? ''} title={title} data={view.data} withReauth={withReauth} onGone={() => setView({ state: 'gone' })} />
      {reauthDialog}
    </EditorPage>
  );
}

function RoleForm({
  title,
  data,
  withReauth,
  onGone,
}: {
  title: string;
  data: Loaded;
  withReauth: <T>(action: () => Promise<T>) => Promise<T>;
  onGone: () => void;
}) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const reloadGrants = useReloadGrants();
  const run = useRoleWrite(withReauth);
  const { withReach, dialog: reachDialog } = useReachConfirm();
  const { role, grants, own } = data;
  const [groups, setGroups] = useState(data.groups);
  const reqs = requirementsOf(groups);
  const catalog = new Set(groups.flatMap((g) => g.rights.map((r) => r.id)));
  const removed = (role?.rights ?? []).filter((r) => !catalog.has(r));

  // A stored role with gaps opens with them filled: saving closes them.
  const [initial] = useState(() => fillGaps(role?.rights ?? [], requirementsOf(data.groups)));
  const [step, setStep] = useState(0);
  const [name, setName] = useState(role?.name ?? '');
  const [id, setId] = useState('');
  const [idEdited, setIdEdited] = useState(false);
  const [chosen, setChosen] = useState<ReadonlySet<string>>(initial.rights);
  // Rights the editor chose as prerequisites, not the person.
  const [auto, setAuto] = useState<ReadonlySet<string>>(new Set(initial.added));
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());
  const [announce, setAnnounce] = useState('');
  const [fields, setFields] = useState<Partial<Record<RoleField, string>>>({});
  const [message, setMessage] = useState('');
  const [retry, setRetry] = useState(false);
  const [busy, setBusy] = useState(false);
  const [ask, setAsk] = useState<{ right: string; deps: string[] } | null>(null);
  const [discard, setDiscard] = useState(false);
  const inFlight = useRef(false);
  const nameInput = useRef<HTMLInputElement>(null);
  const idInput = useRef<HTMLInputElement>(null);
  const idDetails = useRef<HTMLDetailsElement>(null);
  const stepHeading = useRef<HTMLHeadingElement>(null);
  const firstStep = useRef(true);

  useEffect(() => {
    // The page heading takes the focus on opening; a new step puts it on the step.
    if (firstStep.current) {
      firstStep.current = false;
      return;
    }
    stepHeading.current?.focus();
  }, [step]);

  const label = (right: string) => rightText(right, groups, t, i18n.language, removed);
  const unnamed = (right: string) => rightName(right, groups, t, i18n.language) === null;
  // The ID field stands under "Details": open them before it gets the focus.
  const focusId = () => {
    if (idDetails.current) idDetails.current.open = true;
    idInput.current?.focus();
  };
  const list = (rights: Iterable<string>) => [...rights].map(label).join(', ');
  const dirty = role
    ? name.trim() !== role.name || !sameSet(new Set([...chosen, ...removed]), role.rights)
    : name.trim() !== '' || id !== '' || chosen.size > 0;

  function countText(g: RightGroup) {
    return t('roles.editor.count', { count: g.rights.filter((r) => chosen.has(r.id)).length, total: g.rights.length });
  }

  function announceCount(group: RightGroup | undefined, next: ReadonlySet<string>, extra = '') {
    if (!group) return;
    const count = group.rights.filter((r) => next.has(r.id)).length;
    const text = t('roles.editor.countAnnounce', { group: groupTitle(group, t, i18n.language), count, total: group.rights.length });
    setAnnounce(extra ? `${extra} ${text}` : text);
  }

  const groupOf = (right: string) => groups.find((g) => g.rights.some((r) => r.id === right));

  function choose(right: string) {
    const added = [...prerequisites([right], reqs)].filter((r) => !chosen.has(r));
    const next = new Set([...chosen, right, ...added]);
    setChosen(next);
    setAuto((a) => {
      const n = new Set([...a, ...added]);
      n.delete(right);
      return n;
    });
    announceCount(groupOf(right), next, added.length > 0 ? t('roles.editor.addedWith', { rights: list(added) }) : '');
  }

  function drop(rights: readonly string[]) {
    const next = new Set(chosen);
    const auto2 = new Set(auto);
    for (const r of rights) {
      next.delete(r);
      auto2.delete(r);
    }
    setChosen(next);
    setAuto(auto2);
    announceCount(groupOf(rights[0]!), next);
  }

  function toggle(right: string) {
    if (!chosen.has(right)) return choose(right);
    const deps = dependents(right, chosen, reqs);
    if (deps.length > 0) setAsk({ right, deps });
    else drop([right]);
  }

  function toggleGroup(module: string) {
    setOpen((o) => {
      const n = new Set(o);
      if (n.has(module)) n.delete(module);
      else n.add(module);
      return n;
    });
  }

  // An existing role other than admin also has the section of its groups, folded like the rights.
  const withGroups = role !== null && !isAdminRole(role);
  // Many modules make a long list; from FOLD_ALL_FROM groups one button folds or unfolds them all.
  const anyOpen = groups.some((g) => open.has(g.module)) || open.has(GROUPS_SECTION) || open.has(SCOPED_SECTION);
  function toggleAll() {
    setOpen(anyOpen ? new Set() : new Set([...groups.map((g) => g.module), ...(withGroups ? [GROUPS_SECTION, SCOPED_SECTION] : [])]));
  }

  function go(next: number) {
    setMessage('');
    setRetry(false);
    setStep(next);
  }

  function checkName(): boolean {
    const found = checkRoleFields(role ? { name } : { id, name });
    setFields(found);
    if (found.name) nameInput.current?.focus();
    else if (found.id) focusId();
    return Object.keys(found).length === 0;
  }

  async function save() {
    if (inFlight.current) return;
    setMessage('');
    setRetry(false);
    inFlight.current = true;
    setBusy(true);
    const rights = ordered(groups, chosen, removed);
    const trimmed = name.trim();
    const result = await run(async () => {
      if (!role) return createRole(id, trimmed, rights);
      let saved = role;
      if (!sameSet(new Set(rights), role.rights)) saved = await withReach((n) => setRoleRights(role.id, rights, n));
      if (trimmed !== role.name) saved = await renameRole(role.id, trimmed);
      return saved;
    });
    inFlight.current = false;
    setBusy(false);
    if ('ok' in result) {
      if (role && own.some((r) => r.id === role.id)) reloadGrants();
      const state: RolesNotice = { notice: role ? 'saved' : 'created', role: result.ok.name };
      navigate(ROLES_PATH, { state });
      return;
    }
    const p = result.problem;
    if (!p) return;
    if (p.stale === 'roles') return onGone();
    if (p.stale === 'catalog') {
      // Load the catalogue again; the choice stays for the person to check.
      listRightGroups().then(setGroups, () => undefined);
    }
    setMessage(p.message ? (p.scopeRule ? `${t(p.message)} ${scopeRuleText(t)}` : t(p.message)) : '');
    setRetry(p.retry === true);
    if (p.fields.name || p.fields.id) {
      setFields(p.fields);
      setStep(0);
    }
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (step === 0 && !checkName()) return;
    if (step < STEPS.length - 1) return go(step + 1);
    void save();
  }

  // A field error from the core sends back to step 1: focus the field there.
  useEffect(() => {
    if (step !== 0) return;
    if (fields.name) nameInput.current?.focus();
    else if (fields.id) focusId();
  }, [step, fields]);

  const key = STEPS[step]!;

  return (
    <>
      <form noValidate onSubmit={submit} className="flex flex-col gap-6" data-role-editor={key}>
        <header className="flex flex-col gap-2">
          <PageHeading>{title}</PageHeading>
          <p aria-live="polite" aria-atomic="true" className="text-label-large text-on-surface-variant">
            {t('roles.editor.stepOf', { step: step + 1, total: STEPS.length })}
          </p>
          <h2 ref={stepHeading} tabIndex={-1} className="text-title-large focus:outline-hidden">
            {t(`roles.editor.steps.${key}`)}
          </h2>
        </header>

        {initial.added.length > 0 && step > 0 && (
          <section role="note" className="flex flex-col gap-1 rounded-medium bg-secondary-container p-4 text-on-secondary-container" data-role-gaps="">
            <h3 className="text-title-small">{t('roles.editor.gapsTitle')}</h3>
            <p className="text-body-medium">{t('roles.editor.gapsText', { rights: list(initial.added) })}</p>
          </section>
        )}

        {step === 0 && (
          <div className="flex flex-col gap-4">
            <p className="text-body-large text-on-surface-variant">{t('roles.editor.nameIntro')}</p>
            <TextField
              ref={nameInput}
              label={t('roles.editor.name')}
              hint={t('roles.editor.nameHint')}
              error={fields.name ? t(fields.name) : undefined}
              name="name"
              autoComplete="off"
              maxLength={ROLE_NAME_MAX}
              value={name}
              onChange={(e) => {
                setName(e.target.value);
                if (!role && !idEdited) setId(suggestRoleId(e.target.value));
                setFields((f) => ({ ...f, name: undefined }));
              }}
            />
            <IdDetails ref={idDetails} data-role-id-details="">
              {role ? (
                <p className="text-body-medium text-on-surface-variant">
                  {t('roles.editor.idFixed', { id: role.id })}
                </p>
              ) : (
                <TextField
                  ref={idInput}
                  label={t('roles.editor.id')}
                  hint={t('roles.editor.idHint')}
                  error={fields.id ? t(fields.id) : undefined}
                  name="id"
                  translate="no"
                  autoComplete="off"
                  autoCapitalize="none"
                  spellCheck={false}
                  maxLength={ROLE_ID_MAX}
                  value={id}
                  onChange={(e) => {
                    setId(e.target.value);
                    setIdEdited(true);
                    setFields((f) => ({ ...f, id: undefined }));
                  }}
                />
              )}
            </IdDetails>
          </div>
        )}

        {step === 1 && (
          <div className="flex flex-col gap-3">
            <p className="text-body-large text-on-surface-variant">{t('roles.editor.rightsIntro')}</p>
            <div aria-live="polite" aria-atomic="true" className="sr-only">
              {announce}
            </div>
            {groups.length >= FOLD_ALL_FROM && (
              <Button type="button" variant="ghost" className={cn('self-start', wrapButtonClass)} onClick={toggleAll} data-fold-all="">
                {anyOpen ? <ChevronsDownUp aria-hidden="true" /> : <ChevronsUpDown aria-hidden="true" />}
                {t(anyOpen ? 'roles.editor.collapseAll' : 'roles.editor.expandAll')}
              </Button>
            )}
            {groups.map((g) => (
              <GroupBox
                key={g.module}
                group={g}
                title={groupTitle(g, t, i18n.language)}
                count={countText(g)}
                open={open.has(g.module)}
                onToggleOpen={() => toggleGroup(g.module)}
                chosen={chosen}
                grantable={(r) => rightsGrantable(grants, r)}
                label={label}
                unnamed={unnamed}
                onToggle={toggle}
              />
            ))}
            {withGroups && (
              <RoleGroupsSection
                role={role}
                canReadGroups={hasRight(grants, RIGHT_GROUPS_READ)}
                open={open.has(GROUPS_SECTION)}
                onToggleOpen={() => toggleGroup(GROUPS_SECTION)}
                withReauth={withReauth}
                withReach={withReach}
                onChanged={reloadGrants}
              />
            )}
            {withGroups && (
              <RoleScopedSection role={role} open={open.has(SCOPED_SECTION)} onToggleOpen={() => toggleGroup(SCOPED_SECTION)} />
            )}
            {removed.length > 0 && <Removed rights={removed} label={label} />}
            <HelpLink href={helpHref('rollen', 'voraussetzungen')}>{t('roles.editor.helpRequires')}</HelpLink>
            <HelpLink href={helpHref('rollen', 'ausweitung')}>{t('roles.editor.helpEscalation')}</HelpLink>
          </div>
        )}

        {step === 2 && (
          <Summary role={role} name={name.trim()} id={id} groups={groups} chosen={chosen} auto={auto} removed={removed} label={label} unnamed={unnamed} />
        )}

        <DialogError message={message} />
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-outline-variant pt-4">
          <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => (dirty ? setDiscard(true) : navigate(ROLES_PATH))}>
            {t('roles.editor.cancel')}
          </Button>
          <div className="flex flex-wrap gap-2">
            {step > 0 && (
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => go(step - 1)}>
                {t('roles.editor.back')}
              </Button>
            )}
            {retry && (
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => void save()}>
                {t('roles.error.retry')}
              </Button>
            )}
            <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined}>
              {t(step === STEPS.length - 1 ? 'roles.editor.save' : 'roles.editor.next')}
            </Button>
          </div>
        </div>
      </form>

      <ConfirmDialog
        open={ask !== null}
        title={t('roles.editor.dependents.title')}
        text={ask ? t('roles.editor.dependents.text', { right: label(ask.right), rights: list(ask.deps) }) : ''}
        confirmLabel={t('roles.editor.dependents.confirm')}
        onClose={() => setAsk(null)}
        onConfirm={async () => {
          if (ask) drop([ask.right, ...ask.deps]);
          setAsk(null);
          return '';
        }}
      />
      {reachDialog}
      <DiscardDialog open={discard} onKeep={() => setDiscard(false)} onDiscard={() => navigate(ROLES_PATH)} />
    </>
  );
}

const headerClass =
  'flex min-h-12 w-full cursor-pointer items-center justify-between gap-3 rounded-medium px-4 py-2 text-left hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';

/** From this many groups of rights the editor offers "Collapse all" / "Expand all". */
const FOLD_ALL_FROM = 4;
/** The key of the section "Groups" among the open sections; no module id has a colon. */
const GROUPS_SECTION = 'vos:groups';
const SCOPED_SECTION = 'vos:scoped';

/** One group of rights, folded at first; the header says how many are chosen. */
function GroupBox({
  group,
  title,
  count,
  open,
  onToggleOpen,
  chosen,
  grantable,
  label,
  unnamed,
  onToggle,
}: {
  group: RightGroup;
  title: string;
  count: string;
  open: boolean;
  onToggleOpen: () => void;
  chosen: ReadonlySet<string>;
  grantable: (right: string) => boolean;
  label: (right: string) => string;
  unnamed: (right: string) => boolean;
  onToggle: (right: string) => void;
}) {
  const panel = useId();
  return (
    <section className="rounded-medium bg-surface-container-low" data-right-group={group.module}>
      <h3 className="text-title-small">
        <button type="button" aria-expanded={open} aria-controls={panel} onClick={onToggleOpen} className={headerClass}>
          <span className="flex min-w-0 flex-col">
            <span className="wrap-anywhere">{title}</span>
            <span className="text-body-small text-on-surface-variant" data-right-count="">
              {count}
            </span>
          </span>
          <ChevronDown aria-hidden="true" className={cn('size-5 shrink-0 transition-transform', open && 'rotate-180')} />
        </button>
      </h3>
      <fieldset id={panel} hidden={!open} className="flex flex-col gap-1 px-2 pb-2">
        <legend className="sr-only">{title}</legend>
        {group.rights.map((r) => (
          <RightRow key={r.id} right={r} chosen={chosen.has(r.id)} allowed={grantable(r.id)} label={label} withId={unnamed(r.id)} onToggle={onToggle} />
        ))}
        {group.rights.length > 0 && (
          <IdDetails className="px-2" data-right-ids={group.module}>
            <IdList ids={group.rights.map((r) => r.id)} />
          </IdDetails>
        )}
      </fieldset>
    </section>
  );
}

/** A right: title, what it allows (core) or its id (module), what it needs, and why it is off. */
function RightRow({
  right,
  chosen,
  allowed,
  label,
  withId,
  onToggle,
}: {
  right: CatalogRight;
  chosen: boolean;
  allowed: boolean;
  label: (right: string) => string;
  /** A right without a name: its ID under its own "Details". */
  withId: boolean;
  onToggle: (right: string) => void;
}) {
  const { t } = useTranslation();
  const base = useId();
  const explanation = rightLabelKey(right.id);
  const described = [explanation && `${base}-text`, right.requires.length > 0 && `${base}-needs`, !allowed && `${base}-reason`].filter(Boolean).join(' ');
  return (
    <div
      className={cn(
        'flex flex-col rounded-small px-2 pb-2 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring',
        allowed && 'hover:bg-on-surface/8',
      )}
      data-right-row={right.id}
    >
      {/* The whole first line is the target: at least 48 px high. */}
      <label className={cn('flex min-h-12 items-center gap-3 text-body-large', allowed ? 'cursor-pointer' : 'cursor-default')}>
        <input
          type="checkbox"
          name="rights"
          value={right.id}
          checked={chosen}
          disabled={!allowed}
          aria-describedby={described || undefined}
          onChange={() => onToggle(right.id)}
          className="size-6 shrink-0 accent-primary"
        />
        <span className={cn('min-w-0 wrap-anywhere', !allowed && 'opacity-38')}>
          {label(right.id)}
        </span>
      </label>
      <div className="flex min-w-0 flex-col gap-0.5 pl-9">
        {explanation && (
          <p id={`${base}-text`} className="text-body-medium text-on-surface-variant">
            {t(explanation)}
          </p>
        )}
        {right.requires.length > 0 && (
          <p id={`${base}-needs`} className="text-body-small text-on-surface-variant" data-right-needs="">
            {t('roles.editor.needs', { rights: right.requires.map(label).join(', ') })}
          </p>
        )}
        {!allowed && (
          <p id={`${base}-reason`} className="text-body-small text-on-surface-variant">
            {t('roles.editor.missing')}
          </p>
        )}
        {withId && <RightIdDetails right={right.id} />}
      </div>
    </div>
  );
}

function Removed({ rights, label }: { rights: readonly string[]; label: (right: string) => string }) {
  const { t } = useTranslation();
  const heading = useId();
  return (
    <section aria-labelledby={heading} className="flex flex-col gap-1 rounded-medium bg-surface-container p-4">
      <h3 id={heading} className="text-title-small">
        {t('roles.editor.removedTitle')}
      </h3>
      <p className="text-body-small text-on-surface-variant">{t('roles.editor.removedText')}</p>
      <ul className="flex list-disc flex-col gap-1 pl-5 text-body-medium">
        {rights.map((r) => (
          <li key={r} data-removed-right={r}>
            <span className="wrap-anywhere">{label(r)}</span>
            <RightIdDetails right={r} />
          </li>
        ))}
      </ul>
    </section>
  );
}

/** Step 3: name, id and the chosen rights by group, the added ones marked. */
function Summary({
  role,
  name,
  id,
  groups,
  chosen,
  auto,
  removed,
  label,
  unnamed,
}: {
  role: Role | null;
  name: string;
  id: string;
  groups: readonly RightGroup[];
  chosen: ReadonlySet<string>;
  auto: ReadonlySet<string>;
  removed: readonly string[];
  label: (right: string) => string;
  unnamed: (right: string) => boolean;
}) {
  const { t, i18n } = useTranslation();
  const used = groups.filter((g) => g.rights.some((r) => chosen.has(r.id)));
  return (
    <div className="flex flex-col gap-4" data-role-summary="">
      <p className="text-body-large text-on-surface-variant">{t('roles.editor.summaryIntro')}</p>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-body-large">
        <dt className="text-on-surface-variant">{t('roles.editor.name')}</dt>
        <dd className="wrap-anywhere">{name}</dd>
      </dl>
      <IdDetails data-summary-ids="">
        <p>
          {t('roles.editor.idLabel')}{' '}
          <code translate="no" className="font-mono wrap-anywhere">
            {role?.id ?? id}
          </code>
        </p>
        {chosen.size > 0 && <IdList ids={[...chosen]} />}
      </IdDetails>
      {used.length === 0 && removed.length === 0 && <p className="text-body-large">{t('roles.editor.noRights')}</p>}
      {used.map((g) => (
        <section key={g.module} className="flex flex-col gap-1 rounded-medium bg-surface-container-low p-4" data-summary-group={g.module}>
          <h3 className="text-title-small wrap-anywhere">{groupTitle(g, t, i18n.language)}</h3>
          <ul className="flex list-disc flex-col gap-1 pl-5 text-body-medium">
            {g.rights
              .filter((r) => chosen.has(r.id))
              .map((r) => (
                <li key={r.id} data-summary-right={r.id}>
                  <span className="wrap-anywhere">{label(r.id)}</span>
                  {auto.has(r.id) && (
                    <span className="ml-2 inline-block rounded-small bg-secondary-container px-2 py-0.5 text-label-medium text-on-secondary-container" data-auto="">
                      {t('roles.editor.auto')}
                    </span>
                  )}
                  {unnamed(r.id) && <RightIdDetails right={r.id} />}
                </li>
              ))}
          </ul>
        </section>
      ))}
      {removed.length > 0 && <Removed rights={removed} label={label} />}
    </div>
  );
}

/** Asks before unsaved changes are dropped; "Keep editing" has the focus. */
function DiscardDialog({ open, onKeep, onDiscard }: { open: boolean; onKeep: () => void; onDiscard: () => void }) {
  const { t } = useTranslation();
  const keep = useRef<HTMLButtonElement>(null);
  return (
    <Dialog open={open} title={t('roles.editor.discard.title')} onClose={onKeep} role="alertdialog" initialFocus={keep}>
      <p className="text-body-medium">{t('roles.editor.discard.text')}</p>
      <div className="flex flex-wrap justify-end gap-2">
        <Button ref={keep} type="button" variant="ghost" className={wrapButtonClass} onClick={onKeep}>
          {t('roles.editor.discard.keep')}
        </Button>
        <Button type="button" className={wrapButtonClass} onClick={onDiscard}>
          {t('roles.editor.discard.confirm')}
        </Button>
      </div>
    </Dialog>
  );
}
