import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { summaryClass, textLinkClass } from '@/components/text-link';
import { listAccounts, type AdminAccount } from '@/lib/accounts';
import { ApiError } from '@/lib/auth';
import { listDepartments, type Department } from '@/lib/departments';
import { GROUPS_PATH, listGroups, type Group } from '@/lib/groups';
import { MEMBERS_PATH } from '@/lib/members';
import { principalsOf, roleGroups, scopedOfRole, type Role, type RoleGroupBinding, type ScopedAssignment } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';

interface Holders {
  direct: string[];
  scoped: ScopedAssignment[];
  groups: RoleGroupBinding[];
  /** null without the right to read them. */
  accounts: AdminAccount[] | null;
  departments: Department[] | null;
  groupList: Group[] | null;
}

type State = { state: 'closed' } | { state: 'loading' } | { state: 'error' } | { state: 'ready'; holders: Holders };

/** The list, or null when the account may not read it (403). */
async function readable<T>(load: () => Promise<T>): Promise<T | null> {
  try {
    return await load();
  } catch (err) {
    if (err instanceof ApiError && err.status === 403) return null;
    throw err;
  }
}

/**
 * Reads who holds the role from the APIs there are: the accounts given it
 * directly and for a department, and the groups it is bound to; names of
 * accounts, departments and groups only where the account may read them.
 */
async function loadHolders(role: Role, names: { accounts: boolean; groups: boolean }, signal: AbortSignal): Promise<Holders> {
  const [direct, scoped, groups] = await Promise.all([principalsOf(role.id, signal), scopedOfRole(role.id, signal), roleGroups(role.id, signal)]);
  const [accounts, departments, groupList] = await Promise.all([
    names.accounts ? readable(() => listAccounts(signal)) : Promise.resolve(null),
    scoped.length > 0 ? readable(() => listDepartments(signal)) : Promise.resolve(null),
    names.groups && groups.length > 0 ? readable(() => listGroups(signal)) : Promise.resolve(null),
  ]);
  return { direct, scoped, groups, accounts, departments, groupList };
}

const linkClass = `${textLinkClass} wrap-anywhere`;

/**
 * "Who has this role?": a disclosure that loads on first opening. With
 * core.accounts.read it names the people (with a link to the member),
 * otherwise only how many there are.
 */
export function RoleHolders({
  role,
  mayReadAccounts,
  mayReadGroups,
  exclude,
  summary,
  none,
}: {
  role: Role;
  mayReadAccounts: boolean;
  mayReadGroups: boolean;
  /** An account left out of the list, e.g. the person whose page this is. */
  exclude?: string;
  /** Replaces "Who has this role?". */
  summary?: string;
  /** Replaces "Nobody has this role." */
  none?: string;
}) {
  const { t } = useTranslation();
  const handleError = useApiError();
  const [state, setState] = useState<State>({ state: 'closed' });
  const controller = useRef<AbortController | null>(null);

  useEffect(() => () => controller.current?.abort(), []);

  const load = useCallback(() => {
    controller.current?.abort();
    const c = new AbortController();
    controller.current = c;
    setState({ state: 'loading' });
    loadHolders(role, { accounts: mayReadAccounts, groups: mayReadGroups }, c.signal).then(
      (holders) =>
        !c.signal.aborted &&
        setState({
          state: 'ready',
          holders: exclude === undefined ? holders : { ...holders, direct: holders.direct.filter((p) => p !== exclude), scoped: holders.scoped.filter((a) => a.principal !== exclude) },
        }),
      (err: unknown) => {
        if (c.signal.aborted) return;
        if (handleError(err) !== 'unauthenticated') setState({ state: 'error' });
      },
    );
  }, [role, mayReadAccounts, mayReadGroups, exclude, handleError]);

  return (
    <details
      data-role-holders={role.id}
      className="text-body-medium"
      onToggle={(e) => {
        if ((e.currentTarget as HTMLDetailsElement).open && state.state === 'closed') load();
      }}
    >
      <summary className={summaryClass}>{summary ?? t('roles.functions.holders.title')}</summary>
      <div className="flex flex-col gap-2 pt-1">
        {/* Always there, so screen readers announce the text when it comes. */}
        <p role="status" className="empty:hidden">
          {state.state === 'loading' ? t('roles.functions.holders.loading') : ''}
        </p>
        {state.state === 'error' && (
          <div className="flex flex-col items-start gap-2">
            <p role="alert">{t('roles.functions.holders.error')}</p>
            <Button variant="outline" onClick={load}>
              {t('roles.functions.holders.retry')}
            </Button>
          </div>
        )}
        {state.state === 'ready' && <HolderList holders={state.holders} none={none} />}
      </div>
    </details>
  );
}

function HolderList({ holders, none }: { holders: Holders; none?: string }) {
  const { t } = useTranslation();
  const { direct, scoped, groups, accounts, departments, groupList } = holders;
  if (direct.length === 0 && scoped.length === 0 && groups.length === 0) return <p>{none ?? t('roles.functions.holders.none')}</p>;

  const departmentName = (id: string) => departments?.find((d) => d.id === id)?.name;
  const groupLine = (b: RoleGroupBinding) => {
    const name = groupList?.find((g) => g.id === b.groupId)?.name;
    return (
      <li key={`group:${b.groupId}`} data-holder-group={b.groupId}>
        {name ? (
          <Link to={`${GROUPS_PATH}/${encodeURIComponent(b.groupId)}`} className={linkClass}>
            {t('roles.functions.holders.group', { group: name })}
          </Link>
        ) : (
          t('roles.functions.holders.someGroup')
        )}
      </li>
    );
  };

  if (accounts === null) {
    const count = new Set([...direct, ...scoped.map((a) => a.principal)]).size;
    return (
      <div className="flex flex-col gap-1">
        {count > 0 && <p data-holder-count={count}>{t('roles.functions.holders.count', { count })}</p>}
        {groups.length > 0 &&
          (groupList ? (
            <ul className="flex flex-col">{groups.map(groupLine)}</ul>
          ) : (
            <p>{t('roles.functions.holders.groupsHidden', { count: groups.length })}</p>
          ))}
        <p className="text-body-small text-on-surface-variant">{t('roles.functions.holders.namesHidden')}</p>
      </div>
    );
  }

  const person = (principal: string, how: string, key: string) => {
    const account = accounts.find((a) => a.id === principal);
    const name = account?.displayName || t('roles.functions.holders.unnamed');
    return (
      <li key={key} data-holder={principal} className="flex flex-wrap items-center gap-x-2">
        {account?.memberId ? (
          <Link to={`${MEMBERS_PATH}/${encodeURIComponent(account.memberId)}`} className={linkClass}>
            {name}
          </Link>
        ) : (
          <span className="wrap-anywhere">{name}</span>
        )}
        <span className="text-on-surface-variant">{how}</span>
      </li>
    );
  };
  return (
    <ul className="flex flex-col">
      {direct.map((p) => person(p, t('roles.functions.holders.direct'), `direct:${p}`))}
      {scoped.map((a) => {
        const name = departmentName(a.department);
        const how = name ? t('roles.functions.holders.scoped', { department: name }) : t('roles.functions.holders.someDepartment');
        return person(a.principal, how, `scoped:${a.principal}:${a.department}`);
      })}
      {groups.map(groupLine)}
    </ul>
  );
}
