import { useCallback, useEffect, useId, useState, type FormEvent } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Plus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { DialogButtons, DialogError } from '@/components/department-dialogs';
import { Dialog } from '@/components/dialog';
import { Hint } from '@/components/hint';
import { SelectField } from '@/components/member-departments';
import { wrapButtonClass } from '@/components/wrap-button';
import { grantsHave, useGrants } from '@/lib/grants-context';
import {
  addGroupMember,
  getGroup,
  GROUPS_PATH,
  listGroups,
  listMemberGroups,
  removeGroupMember,
  RIGHT_GROUPS_READ,
  RIGHT_GROUPS_WRITE,
  useGroupErrorText,
  type Group,
  type MemberGroup,
} from '@/lib/groups';
import { type Member } from '@/lib/members';
import { listRoles, RIGHT_ROLES_READ } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';

/**
 * "Groups" of a member, only with core.groups.read (without it, nothing is
 * asked of the core): the groups the member is in today, rule groups
 * marked "by rule" without a remove button. With core.groups.write: add to
 * a manual group, remove from one. Before adding, the dialog says which
 * roles the group brings (by name with core.roles.read, else how many).
 * nested: part of "Membership" on the person page, one heading level lower.
 */
export function MemberGroupsSection({
  member,
  name,
  nested = false,
  withoutAccess = false,
}: {
  member: Member;
  name?: string;
  nested?: boolean;
  /** Known to have no account: the roles a group brings take effect only with one. */
  withoutAccess?: boolean;
}) {
  const grants = useGrants();
  if (!grantsHave(grants, RIGHT_GROUPS_READ)) return null;
  return (
    <Section
      member={member}
      name={name ?? `${member.givenName} ${member.familyName}`}
      nested={nested}
      withoutAccess={withoutAccess}
      write={grantsHave(grants, RIGHT_GROUPS_WRITE)}
      readRoles={grantsHave(grants, RIGHT_ROLES_READ)}
    />
  );
}

type Load = { state: 'loading' } | { state: 'hidden' } | { state: 'error' } | { state: 'ready'; groups: MemberGroup[] };

function Section({
  member,
  name,
  nested,
  withoutAccess,
  write,
  readRoles,
}: {
  member: Member;
  name: string;
  nested: boolean;
  withoutAccess: boolean;
  write: boolean;
  readRoles: boolean;
}) {
  const { t } = useTranslation();
  const handleError = useApiError();
  const errorText = useGroupErrorText();
  const titleId = useId();
  const Title = nested ? 'h3' : 'h2';
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [adding, setAdding] = useState(false);
  const [notice, setNotice] = useState('');
  const [problem, setProblem] = useState('');

  const fetchGroups = useCallback(
    async (signal?: AbortSignal): Promise<Load> => {
      try {
        return { state: 'ready', groups: await listMemberGroups(member.id, signal) };
      } catch (err) {
        const p = handleError(err);
        return p === 'error' || p === 'invalid' ? { state: 'error' } : { state: 'hidden' };
      }
    },
    [member.id, handleError],
  );

  useEffect(() => {
    const controller = new AbortController();
    setLoad({ state: 'loading' });
    void fetchGroups(controller.signal).then((l) => !controller.signal.aborted && setLoad(l));
    return () => controller.abort();
  }, [fetchGroups, attempt]);

  if (load.state === 'hidden') return null;
  const groups = load.state === 'ready' ? load.groups : [];
  const canAdd = write && member.status === 'active';

  async function remove(g: MemberGroup) {
    setNotice('');
    setProblem('');
    try {
      await removeGroupMember(g.id, member.id);
    } catch (err) {
      setProblem(errorText(err));
      return;
    }
    setLoad(await fetchGroups());
    setNotice(t('groups.member.removed', { name: g.name }));
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4 rounded-large bg-surface-container-low p-4" data-groups-section="">
      <Title id={titleId} className={nested ? 'text-title-medium' : 'text-title-large'}>
        {t('groups.member.title')}
      </Title>
      <p role="status" aria-live="polite" className="text-body-medium empty:sr-only">
        {notice}
      </p>
      <DialogError message={problem} />

      {load.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('groups.member.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-medium">
            {t('groups.member.loadError')}
          </p>
          <Button variant="outline" className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
            {t('groups.retry')}
          </Button>
        </div>
      )}

      {load.state === 'ready' && groups.length === 0 && <p className="text-body-large">{t('groups.member.none')}</p>}
      {groups.length > 0 && (
        <ul className="flex flex-col">
          {groups.map((g) => (
            <li key={g.id} className="flex flex-wrap items-center justify-between gap-2 border-b border-outline-variant py-2 last:border-b-0" data-member-group={g.id}>
              <span className="flex min-w-0 flex-wrap items-center gap-2">
                <Link
                  id={`${titleId}-${g.id}`}
                  to={`${GROUPS_PATH}/${g.id}`}
                  className="flex min-h-12 items-center rounded-small text-body-large text-on-surface wrap-anywhere underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring"
                >
                  {g.name}
                </Link>
                {g.kind === 'rule' && (
                  <span className="rounded-small bg-tertiary-container px-2 py-0.5 text-label-large text-on-tertiary-container">
                    {t('groups.member.byRule')}
                  </span>
                )}
              </span>
              {write && g.kind === 'manual' && (
                <Hint name="groups.removeMember">
                  <Button variant="ghost" className={wrapButtonClass} aria-describedby={`${titleId}-${g.id}`} onClick={() => void remove(g)}>
                    {t('groups.remove')}
                  </Button>
                </Hint>
              )}
            </li>
          ))}
        </ul>
      )}

      {canAdd && load.state === 'ready' && (
        <Button variant="outline" className={`self-start ${wrapButtonClass}`} onClick={() => setAdding(true)}>
          <Plus aria-hidden="true" />
          {t('groups.member.add')}
        </Button>
      )}
      <AddToGroupDialog
        open={adding}
        name={name}
        withoutAccess={withoutAccess}
        readRoles={readRoles}
        current={groups}
        onClose={() => setAdding(false)}
        onAdd={async (g) => {
          setNotice('');
          try {
            await addGroupMember(g.id, member.id);
          } catch (err) {
            return errorText(err);
          }
          setAdding(false);
          setLoad(await fetchGroups());
          setNotice(t('groups.member.added', { name: g.name }));
          return '';
        }}
      />
    </section>
  );
}

/** "Add to group": the manual groups the member is not in yet. */
function AddToGroupDialog({
  open,
  name,
  withoutAccess,
  readRoles,
  current,
  onClose,
  onAdd,
}: {
  open: boolean;
  /** The member's name, for what the group brings. */
  name: string;
  withoutAccess: boolean;
  readRoles: boolean;
  current: MemberGroup[];
  onClose: () => void;
  onAdd: (g: Group) => Promise<string>;
}) {
  const { t } = useTranslation();
  const errorText = useGroupErrorText();
  const [groups, setGroups] = useState<Group[] | null>(null);
  const [value, setValue] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    setValue('');
    setError('');
    setGroups(null);
    const controller = new AbortController();
    listGroups(controller.signal).then(
      (list) => !controller.signal.aborted && setGroups(list.filter((g) => g.kind === 'manual')),
      (err: unknown) => !controller.signal.aborted && setError(errorText(err)),
    );
    return () => controller.abort();
  }, [open, errorText]);

  const options = (groups ?? []).filter((g) => !current.some((c) => c.id === g.id));
  const [rolesAttempt, setRolesAttempt] = useState(0);
  const brings = useGroupRoles(open ? value : '', readRoles, rolesAttempt);
  const failed = brings !== null && 'failed' in brings;

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    const g = options.find((o) => o.id === value);
    if (!g) {
      setError(t('groups.member.chooseRequired'));
      return;
    }
    setBusy(true);
    try {
      setError(await onAdd(g));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={t('groups.member.addTitle')} onClose={onClose}>
      <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        {groups === null && !error && (
          <p role="status" className="text-body-medium">
            {t('groups.loading')}
          </p>
        )}
        {groups !== null && options.length === 0 && <p className="text-body-medium">{t('groups.member.noManual')}</p>}
        {options.length > 0 && (
          <SelectField label={t('groups.member.group')} name="group" value={value} onChange={setValue}>
            <option value="">{t('groups.member.choose')}</option>
            {options.map((g) => (
              <option key={g.id} value={g.id}>
                {g.name}
              </option>
            ))}
          </SelectField>
        )}
        <div role="status" className="empty:hidden">
          {failed && (
            <p className="text-body-medium" data-group-brings-error="">
              {t('people.groups.loadError')}
            </p>
          )}
          {brings && 'count' in brings && brings.count > 0 && (
            <p className="rounded-medium bg-secondary-container p-3 text-body-medium text-on-secondary-container" data-group-brings="">
              {brings.names
                ? t('people.groups.brings', { count: brings.names.length, name, roles: brings.names.join(', ') })
                : t('people.groups.bringsCount', { count: brings.count, name })}
              {withoutAccess && ` ${t('people.groups.needsAccess', { count: brings.count, name })}`}
            </p>
          )}
        </div>
        {failed && (
          <Button type="button" variant="outline" className="self-start" onClick={() => setRolesAttempt((n) => n + 1)}>
            {t('members.list.retry')}
          </Button>
        )}
        <p className="text-body-small text-on-surface-variant">{t('groups.member.manualOnly')}</p>
        <DialogError message={error} />
        <DialogButtons submitLabel={t('groups.member.addSubmit')} onCancel={onClose} busy={busy} />
      </form>
    </Dialog>
  );
}

type Brings = { count: number; names: string[] | null } | { failed: true };

/**
 * The roles a group brings (GET /api/v1/groups/{id}): their names with
 * core.roles.read, else only how many; failed when the group could not be
 * read. null while nothing is chosen or loading.
 */
function useGroupRoles(groupId: string, readRoles: boolean, attempt: number): Brings | null {
  const [brings, setBrings] = useState<({ id: string; attempt: number } & Brings) | null>(null);
  useEffect(() => {
    if (!groupId) return;
    const controller = new AbortController();
    const { signal } = controller;
    (async () => {
      const group = await getGroup(groupId, signal);
      let names: string[] | null = null;
      if (readRoles && group.roleIds.length > 0) {
        const roles = await listRoles(signal).catch(() => null);
        names = roles && group.roleIds.map((id) => roles.find((r) => r.id === id)?.name ?? '').filter((n) => n !== '');
        if (names && names.length !== group.roleIds.length) names = null;
      }
      if (!signal.aborted) setBrings({ id: groupId, attempt, count: group.roleIds.length, names });
    })().catch(() => {
      if (!signal.aborted) setBrings({ id: groupId, attempt, failed: true });
    });
    return () => controller.abort();
  }, [groupId, readRoles, attempt]);
  return brings && brings.id === groupId && brings.attempt === attempt ? brings : null;
}
