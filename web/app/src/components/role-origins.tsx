import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ChevronDown } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { wrapButtonClass } from '@/components/wrap-button';
import { GROUPS_PATH, listGroups } from '@/lib/groups';
import { rolesWithOrigins, type HeldRole } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';

/** The roles of an account with their origins, and the names of groups when one may read them. */
export interface Origins {
  roles: HeldRole[];
  /** Group id → name; null without core.groups.read. */
  groups: Map<string, string> | null;
}

type Load = { state: 'idle' } | { state: 'loading' } | { state: 'error' } | { state: 'ready'; origins: Origins };

async function loadOrigins(principal: string, canReadGroups: boolean, signal: AbortSignal): Promise<Origins> {
  const [roles, groups] = await Promise.all([rolesWithOrigins(principal, signal), canReadGroups ? listGroups(signal) : Promise.resolve(null)]);
  return { roles, groups: groups && new Map(groups.map((g) => [g.id, g.name])) };
}

const linkClass =
  'inline-flex min-h-12 items-center rounded-small text-primary underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';
const headerClass =
  'flex min-h-12 w-full cursor-pointer items-center justify-between gap-3 rounded-medium px-2 py-1 text-left text-label-large text-primary hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';

/**
 * "Why does X have this role?": every role an account holds today with
 * "directly", "through group N" (a link with core.groups.read, otherwise
 * only "through a group") or both. Only roles and group names, never who
 * else is in a group. What it loads lives in the state of the page only.
 *
 * As a disclosure it loads when opened first, so a page of accounts does
 * not ask once per account; open it loads at once. A change of refresh
 * loads again what was loaded. onLoaded hands the origins to the page
 * (e.g. for the question before taking a role).
 */
export function RoleOrigins({
  principal,
  name,
  canReadGroups,
  disclosure = false,
  refresh = 0,
  onLoaded,
}: {
  principal: string;
  /** The name of the account, for the heading. */
  name: string;
  canReadGroups: boolean;
  disclosure?: boolean;
  refresh?: number;
  onLoaded?: (origins: Origins) => void;
}) {
  const { t } = useTranslation();
  const handleError = useApiError();
  const panel = useId();
  const titleId = useId();
  const [open, setOpen] = useState(!disclosure);
  const [load, setLoad] = useState<Load>({ state: 'idle' });
  const [attempt, setAttempt] = useState(0);
  const loaded = useRef(onLoaded);
  loaded.current = onLoaded;
  // Load once opened; after that also on a refresh while closed, so the page's copy stays right.
  const wanted = open || load.state !== 'idle';

  const run = useCallback(
    (signal: AbortSignal) => {
      setLoad((l) => (l.state === 'ready' ? l : { state: 'loading' }));
      loadOrigins(principal, canReadGroups, signal).then(
        (origins) => {
          if (signal.aborted) return;
          setLoad({ state: 'ready', origins });
          loaded.current?.(origins);
        },
        (err: unknown) => {
          if (signal.aborted) return;
          handleError(err);
          setLoad({ state: 'error' });
        },
      );
    },
    [principal, canReadGroups, handleError],
  );

  useEffect(() => {
    if (!wanted) return;
    const controller = new AbortController();
    run(controller.signal);
    return () => controller.abort();
  }, [run, refresh, attempt, wanted]);

  const body = (
    <div className="flex flex-col gap-2" data-role-origins-body="">
      {(load.state === 'loading' || load.state === 'idle') && (
        <p role="status" className="text-body-medium">
          {t('roles.origins.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-body-medium">
            {t('roles.origins.loadError')}
          </p>
          <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
            {t('roles.origins.retry')}
          </Button>
        </div>
      )}
      {load.state === 'ready' && <OriginList origins={load.origins} />}
    </div>
  );

  if (!disclosure) {
    return (
      <section aria-labelledby={titleId} className="flex flex-col gap-2" data-role-origins={principal}>
        <h3 id={titleId} className="text-title-small">
          {t('roles.origins.title', { name })}
        </h3>
        {body}
      </section>
    );
  }
  return (
    <div className="flex flex-col" data-role-origins={principal}>
      <button type="button" aria-expanded={open} aria-controls={panel} onClick={() => setOpen((o) => !o)} className={headerClass}>
        <span className="wrap-anywhere">{t('roles.origins.title', { name })}</span>
        <ChevronDown aria-hidden="true" className={cn('size-5 shrink-0 transition-transform', open && 'rotate-180')} />
      </button>
      <div id={panel} hidden={!open} className="px-2 pb-2">
        {body}
      </div>
    </div>
  );
}

function OriginList({ origins }: { origins: Origins }) {
  const { t } = useTranslation();
  if (origins.roles.length === 0) return <p className="text-body-medium">{t('roles.origins.none')}</p>;
  return (
    <ul className="flex flex-col gap-1">
      {origins.roles.map((r) => (
        <li key={r.id} className="flex flex-col text-body-medium" data-origin-role={r.id}>
          <span className="text-body-large wrap-anywhere">{r.name}</span>
          <span className="flex flex-wrap items-center gap-x-2 text-on-surface-variant">
            {r.direct && <span data-origin="direct">{t('roles.origins.direct')}</span>}
            {origins.groups
              ? r.groupIds.map((id) => {
                  const group = origins.groups!.get(id);
                  return (
                    <span key={id} data-origin={`group:${id}`}>
                      {group ? (
                        <>
                          {t('roles.origins.viaGroupPrefix')}{' '}
                          <Link to={`${GROUPS_PATH}/${encodeURIComponent(id)}`} className={linkClass}>
                            {group}
                          </Link>
                        </>
                      ) : (
                        t('roles.origins.viaHidden', { count: 1 })
                      )}
                    </span>
                  );
                })
              : r.groupIds.length > 0 && <span data-origin="groups">{t('roles.origins.viaHidden', { count: r.groupIds.length })}</span>}
          </span>
        </li>
      ))}
    </ul>
  );
}

/**
 * The groups that still give role to the account after the direct role is
 * taken, as one text, or '' when none does (or nothing is known).
 */
export function useStaysThroughGroups(): (origins: Origins | undefined, roleId: string) => string {
  const { t } = useTranslation();
  return useCallback(
    (origins, roleId) => {
      const held = origins?.roles.find((r) => r.id === roleId);
      if (!origins || !held || held.groupIds.length === 0) return '';
      const names = origins.groups ? held.groupIds.map((id) => origins.groups!.get(id)).filter((n): n is string => n !== undefined) : [];
      if (names.length === held.groupIds.length) return t('roles.unassign.staysVia', { count: names.length, groups: names.join(', ') });
      return t('roles.unassign.staysHidden', { count: held.groupIds.length });
    },
    [t],
  );
}
