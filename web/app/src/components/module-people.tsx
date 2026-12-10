import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { listAccounts, type AdminAccount } from '@/lib/accounts';
import { ApiError } from '@/lib/auth';
import { listDepartments, RIGHT_DEPARTMENTS_WRITE, type Department } from '@/lib/departments';
import { grantsHave, grantsHaveSomewhere, useGrants } from '@/lib/grants-context';
import { listGroups, RIGHT_GROUPS_READ, type Group } from '@/lib/groups';
import { makeRightSentences } from '@/lib/right-sentences';
import {
  listHolders,
  listRightGroups,
  RIGHT_ACCOUNTS_READ,
  RIGHT_MEMBERS_READ,
  RIGHT_ROLES_READ,
  ROLES_PATH,
  type RightGroup,
  type RoleHolders,
} from '@/lib/roles';
import { modulePeople, originText, type ModuleFunction } from '@/lib/who-may-what';
import { textLinkClass } from './text-link';
import { wrapButtonClass } from './wrap-button';
import { Description } from './description';

interface Data {
  holders: RoleHolders;
  catalog: RightGroup[];
  /** null without core.accounts.read: only the number of people. */
  accounts: AdminAccount[] | null;
  departments: Department[] | null;
  groups: Group[] | null;
}

type Load = { state: 'loading' } | { state: 'ready'; data: Data } | { state: 'error' } | { state: 'gone' };

const optional = <T,>(p: Promise<T>): Promise<T | null> => p.catch(() => null);

/** How many sentences of a function stand in full; the rest is "and N more rights". */
const SHOWN_RIGHTS = 3;

/**
 * "Who works with it?" on the page of an installed module: the functions
 * with a right of the module, each with what it allows there and who holds
 * it (names only with core.accounts.read, otherwise "N people"),
 * Administration as its own line. Without core.roles.read it is not there
 * and asks for nothing; when the core refuses (403) or does not know the
 * request (404, older core) it stays away too. Read only. hintsAnchor: the
 * id of the section of the suggested functions on the same page, if the
 * module has any; section wraps the content in the section of the page.
 */
export function ModulePeople({
  moduleId,
  hintsAnchor,
  section,
}: {
  moduleId: string;
  hintsAnchor?: string;
  section: (children: ReactNode) => ReactNode;
}) {
  const { t, i18n } = useTranslation();
  const grants = useGrants();
  // While the rights load, nothing is asked: without core.roles.read the section stays away.
  const rolesRead = grantsHave(grants, RIGHT_ROLES_READ);
  const accountsRead = grantsHave(grants, RIGHT_ACCOUNTS_READ);
  const groupsRead = grantsHave(grants, RIGHT_GROUPS_READ);
  const departmentsRead = grantsHaveSomewhere(grants, RIGHT_MEMBERS_READ) || grantsHaveSomewhere(grants, RIGHT_DEPARTMENTS_WRITE);
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!rolesRead) return;
    const controller = new AbortController();
    const { signal } = controller;
    setLoad({ state: 'loading' });
    Promise.all([
      listHolders(signal),
      listRightGroups(signal),
      accountsRead ? optional(listAccounts(signal)) : null,
      departmentsRead ? optional(listDepartments(signal)) : null,
      groupsRead ? optional(listGroups(signal)) : null,
    ]).then(
      ([holders, catalog, accounts, departments, groups]) =>
        !signal.aborted && setLoad({ state: 'ready', data: { holders, catalog, accounts, departments, groups } }),
      (err: unknown) => {
        if (signal.aborted) return;
        const refused = err instanceof ApiError && (err.status === 403 || err.status === 404);
        setLoad({ state: refused ? 'gone' : 'error' });
      },
    );
    return () => controller.abort();
  }, [rolesRead, accountsRead, groupsRead, departmentsRead, attempt]);

  const data = load.state === 'ready' ? load.data : null;
  const functions = useMemo(
    () =>
      data
        ? modulePeople(moduleId, data.catalog, data.holders.roles, data.holders, {
            departments: data.departments,
            groups: data.groups,
            language: i18n.language,
          })
        : [],
    [data, moduleId, i18n.language],
  );

  if (!rolesRead || load.state === 'gone') return null;
  if (load.state === 'loading') {
    return section(
      <p role="status" className="text-body-medium">
        {t('modulePeople.loading')}
      </p>,
    );
  }
  if (load.state === 'error' || !data) {
    return section(
      <div className="flex flex-col items-start gap-2">
        <p role="alert" className="text-body-medium">
          {t('modulePeople.error')}
        </p>
        <Button variant="outline" className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
          {t('modulePeople.retry')}
        </Button>
      </div>,
    );
  }

  if (!functions.some((f) => !f.admin)) {
    return section(
      <div className="flex flex-col items-start gap-1" data-module-people-empty="">
        <p className="text-body-medium">{t('modulePeople.empty')}</p>
        {hintsAnchor ? (
          <a href={`#${hintsAnchor}`} className={textLinkClass} data-module-people-hints="">
            {t('modulePeople.toHints')}
          </a>
        ) : (
          <Link to={ROLES_PATH} className={textLinkClass} data-module-people-hints="">
            {t('modulePeople.toRoles')}
          </Link>
        )}
      </div>,
    );
  }

  const sentences = makeRightSentences(data.catalog, t, i18n.language);
  const rightsText = (texts: string[]) => {
    const list = texts.slice(0, SHOWN_RIGHTS).join(', ');
    const more = texts.length - SHOWN_RIGHTS;
    return more > 0 ? t('modulePeople.rightsMore', { list, count: more }) : list;
  };
  return section(
    <div className="flex flex-col gap-3">
      <Description className="text-body-medium text-on-surface-variant">{t('modulePeople.intro')}</Description>
      <ul className="flex flex-col gap-3">
        {functions.map((f) => (
          <li key={f.role.id} className="flex flex-col gap-1 rounded-medium bg-surface-container-low p-3" data-module-function={f.role.id}>
            <span className="text-title-small wrap-anywhere">{f.admin ? t('modulePeople.admin') : f.role.name}</span>
            <span className="text-body-medium text-on-surface-variant wrap-anywhere" data-module-function-rights="">
              {f.admin ? t('modulePeople.adminCan') : rightsText(f.rights.map((r) => sentences.rightSentence(r).text))}
            </span>
            <Holders fn={f} accounts={data.accounts} />
          </li>
        ))}
      </ul>
    </div>,
  );
}

/** Who holds a function: names with their origins, or only how many without core.accounts.read. */
function Holders({ fn, accounts }: { fn: ModuleFunction; accounts: AdminAccount[] | null }) {
  const { t, i18n } = useTranslation();
  if (!accounts) {
    return (
      <span className="text-body-medium" data-module-function-count="">
        {t('modulePeople.count', { count: fn.holders.length })}
      </span>
    );
  }
  const byId = new Map(accounts.map((a) => [a.id, a]));
  const collator = new Intl.Collator(i18n.language, { sensitivity: 'base' });
  // Like the overview: only active accounts of people, never guests.
  const shown = fn.holders
    .map((h) => ({ h, a: byId.get(h.principal) }))
    .filter((x): x is { h: (typeof fn.holders)[number]; a: AdminAccount } => !!x.a && x.a.kind !== 'guest' && x.a.status === 'active')
    .sort((x, y) => collator.compare(x.a.displayName, y.a.displayName));
  if (shown.length === 0) return <span className="text-body-medium">{t('modulePeople.nobody')}</span>;
  return (
    <ul aria-label={t('modulePeople.holders')} className="flex flex-col text-body-medium" data-module-function-holders="">
      {shown.map(({ h, a }) => (
        <li key={h.principal} className="wrap-anywhere">
          {t('modulePeople.holder', { name: a.displayName, origins: h.origins.map((o) => originText(t, o)).join(', ') })}
        </li>
      ))}
    </ul>
  );
}
