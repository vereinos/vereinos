import { useEffect, useId, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { PageHeading } from '@/components/page-heading';
import { ACCOUNTS_PATH } from '@/lib/accounts';
import { isAdminRole, listRoles, rightLabelKey, type Role } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';

type PageState = { state: 'loading' } | { state: 'ready'; roles: Role[] } | { state: 'forbidden' } | { state: 'error' };

/** Which role bundles which rights; read only. Roles are given on /konten. */
export function RolesPage() {
  const { t } = useTranslation();
  const handleError = useApiError();
  const [page, setPage] = useState<PageState>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    setPage({ state: 'loading' });
    listRoles(signal).then(
      (roles) => !signal.aborted && setPage({ state: 'ready', roles }),
      (err: unknown) => {
        if (signal.aborted) return;
        const problem = handleError(err);
        if (problem === 'forbidden') setPage({ state: 'forbidden' });
        else if (problem !== 'unauthenticated') setPage({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [attempt, handleError]);

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('roles.list.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('roles.list.intro')}</p>
      </header>

      {page.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('roles.list.loading')}
        </p>
      )}

      {page.state === 'forbidden' && (
        <p role="alert" className="rounded-large bg-surface-container-high p-4 text-body-large text-on-surface">
          {t('roles.list.forbidden')}
        </p>
      )}

      {page.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('roles.list.error')}
          </p>
          <Button onClick={() => setAttempt((n) => n + 1)}>{t('roles.list.retry')}</Button>
        </div>
      )}

      {page.state === 'ready' && (
        <>
          <ul className="flex flex-col gap-4">
            {page.roles.map((role) => (
              <li key={role.id}>
                <RoleCard role={role} />
              </li>
            ))}
          </ul>
          <p className="flex flex-wrap items-center gap-x-2 text-body-medium text-on-surface-variant">
            {t('roles.list.assignHint')}{' '}
            <Link
              to={ACCOUNTS_PATH}
              className="rounded-small text-primary underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
            >
              {t('roles.list.toAccounts')}
            </Link>
          </p>
        </>
      )}
    </div>
  );
}

function RoleCard({ role }: { role: Role }) {
  const { t } = useTranslation();
  const titleId = useId();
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
            {role.rights.map((right) => {
              const key = rightLabelKey(right);
              return (
                <li key={right}>
                  {key ? (
                    t(key)
                  ) : (
                    <code translate="no" className="font-mono wrap-anywhere">
                      {right}
                    </code>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </section>
  );
}
