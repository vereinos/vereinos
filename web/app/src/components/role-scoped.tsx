import { useEffect, useId, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ChevronDown } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { HelpLink } from '@/components/help-link';
import { wrapButtonClass } from '@/components/wrap-button';
import { MEMBERS_PATH } from '@/lib/members';
import { listAccounts, type AdminAccount } from '@/lib/accounts';
import { ApiError } from '@/lib/auth';
import { listDepartments, type Department } from '@/lib/departments';
import { helpHref } from '@/lib/help';
import { scopeRuleText, scopedOfRole, type Role, type ScopedAssignment } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { departmentLabel, useDepartmentNodes } from './account-roles';
import { Description } from './description';

type Data =
  | { state: 'loading' }
  | { state: 'error' }
  | { state: 'ready'; scoped: ScopedAssignment[]; accounts: AdminAccount[] | null; departments: Department[] | null };

const headerClass =
  'flex min-h-12 w-full cursor-pointer items-center justify-between gap-3 rounded-medium px-4 py-2 text-left hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';
const linkClass =
  'inline-flex min-h-12 items-center rounded-small text-primary underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';

/** What the account may not read is null rather than an error. */
async function readable<T>(load: Promise<T>): Promise<T | null> {
  try {
    return await load;
  } catch (err) {
    if (err instanceof ApiError && err.status === 403) return null;
    throw err;
  }
}

/**
 * "Given for departments" of the role editor, read only: who holds the
 * role for which department, with a link to the accounts, where it is
 * given and taken. For a role that cannot be given for one department it
 * says why. Folded like the groups of rights.
 */
export function RoleScopedSection({ role, open, onToggleOpen }: { role: Role; open: boolean; onToggleOpen: () => void }) {
  const { t } = useTranslation();
  const handleError = useApiError();
  const panel = useId();
  const [data, setData] = useState<Data>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const scopable = role.scopable === true;

  useEffect(() => {
    if (!scopable) return;
    const controller = new AbortController();
    const { signal } = controller;
    setData({ state: 'loading' });
    (async (): Promise<Data> => {
      const scoped = await scopedOfRole(role.id, signal);
      if (scoped.length === 0) return { state: 'ready', scoped, accounts: null, departments: null };
      const [accounts, departments] = await Promise.all([readable(listAccounts(signal)), readable(listDepartments(signal))]);
      return { state: 'ready', scoped, accounts, departments };
    })().then(
      (d) => !signal.aborted && setData(d),
      (err: unknown) => {
        if (signal.aborted) return;
        handleError(err);
        setData({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [role.id, scopable, attempt, handleError]);

  const nodes = useDepartmentNodes(data.state === 'ready' ? data.departments : null);
  const accountName = (id: string) =>
    (data.state === 'ready' && data.accounts?.find((a) => a.id === id)?.displayName) || t('roles.scoped.accountHidden');

  const countText = !scopable
    ? t('roles.scoped.clubOnlyShort')
    : data.state === 'ready'
      ? data.scoped.length === 0
        ? t('roles.scoped.countNone')
        : t('roles.scoped.count', { count: data.scoped.length })
      : data.state === 'loading'
        ? t('roles.scoped.loading')
        : t('roles.scoped.loadErrorShort');

  return (
    <section className="rounded-medium bg-surface-container-low" data-role-scoped="">
      <h3 className="text-title-small">
        <button type="button" aria-expanded={open} aria-controls={panel} onClick={onToggleOpen} className={headerClass}>
          <span className="flex min-w-0 flex-col">
            <span>{t('roles.scoped.title')}</span>
            <span className="text-body-small text-on-surface-variant" data-role-scoped-count="">
              {countText}
            </span>
          </span>
          <ChevronDown aria-hidden="true" className={cn('size-5 shrink-0 transition-transform', open && 'rotate-180')} />
        </button>
      </h3>
      <div id={panel} hidden={!open} className="flex flex-col gap-3 px-4 pb-4">
        {!scopable ? (
          <p className="text-body-medium" data-role-scoped-club-only="">
            {t('roles.scoped.clubOnly')} {scopeRuleText(t)}
          </p>
        ) : (
          <>
            <Description className="text-body-medium text-on-surface-variant">{t('roles.scoped.intro')}</Description>
            {data.state === 'loading' && (
              <p role="status" className="text-body-medium">
                {t('roles.scoped.loading')}
              </p>
            )}
            {data.state === 'error' && (
              <div className="flex flex-col items-start gap-2">
                <p role="alert" className="text-body-medium">
                  {t('roles.scoped.loadError')}
                </p>
                <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
                  {t('roles.scoped.retry')}
                </Button>
              </div>
            )}
            {data.state === 'ready' &&
              (data.scoped.length === 0 ? (
                <p className="text-body-medium">{t('roles.scoped.empty')}</p>
              ) : (
                <ul className="flex flex-col">
                  {data.scoped.map((a) => (
                    <li
                      key={`${a.principal}/${a.department}`}
                      className="flex flex-wrap items-baseline gap-x-2 border-b border-outline-variant py-3 last:border-b-0"
                      data-role-scoped-entry=""
                    >
                      <span className="text-body-large wrap-anywhere">{accountName(a.principal)}</span>
                      <span className="text-body-medium text-on-surface-variant wrap-anywhere">
                        {departmentLabel(nodes, a.department, t('roles.account.departmentHidden'))}
                      </span>
                    </li>
                  ))}
                </ul>
              ))}
            <Link to={MEMBERS_PATH} className={cn(linkClass, 'self-start')}>
              {t('roles.scoped.toAccounts')}
            </Link>
          </>
        )}
        <HelpLink href={helpHref('rollen', 'abteilung')}>{t('roles.scoped.help')}</HelpLink>
      </div>
    </section>
  );
}
