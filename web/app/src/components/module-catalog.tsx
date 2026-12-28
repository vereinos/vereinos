import { useId, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { CircleCheck, Globe, Plus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { helpHref } from '@/lib/help';
import {
  hintName,
  moduleName,
  openRoleHints,
  permissionLabelKey,
  PUBLISHER_VEREINOS,
  type CatalogModule,
  type ModuleInfo,
  type TooNewModule,
} from '@/lib/modules';
import { HelpLink } from './help-link';
import { BlockedHint } from './hint';
import { IdDetails, IdList } from './id-details';
import { useModuleSummary } from './module-card';
import { GuestRightsSection } from './module-guest-rights';
import { LedgerSection } from './module-ledger';
import { activeOrigin, ModuleOriginFilter, originsOf } from './module-origin-filter';
import { PublisherInfo } from './module-publisher';
import { wrapButtonClass } from './wrap-button';
import { Description } from './description';

/** The catalog as the page knows it; "none" when the account or the server cannot read it. */
export type CatalogView =
  | { state: 'none'; reason: 'right' | 'supervisor' }
  | { state: 'loading' }
  | { state: 'error' }
  | { state: 'ready'; modules: CatalogModule[]; tooNew?: TooNewModule[] };

/** The modules of the catalog not installed yet, by name. */
export function availableModules(modules: readonly CatalogModule[], lang: string): CatalogModule[] {
  return modules.filter((m) => !m.installed).sort((a, b) => moduleName(a, lang).localeCompare(moduleName(b, lang), lang));
}

/**
 * The tab "Add": the modules of the catalog that are not installed, each
 * as a card with name, short description, who publishes it, "Add" and the
 * details to fold out. "Add" opens the assistant for this one module; it is
 * locked with a sentence while a job runs and on a phone.
 */
export function ModuleCatalog({
  catalog,
  installed = [],
  canAct,
  phone,
  jobRunning,
  onAdd,
  onReload,
  origin = null,
  onOrigin,
}: {
  catalog: CatalogView;
  /** The installed modules, for the names of their newer versions. */
  installed?: readonly ModuleInfo[];
  /** The account may add modules here and now (right, supervisor, computer). */
  canAct: boolean;
  /** On a phone: "Add" waits for a computer. */
  phone: boolean;
  jobRunning: boolean;
  /** Opens the assistant for adding module id. */
  onAdd: (id: string) => void;
  /** Reads the catalog again; null when that failed. */
  onReload: () => Promise<CatalogModule[] | null>;
  /** The origin asked for (?from=); it applies only if the catalog offers modules from more than one. */
  origin?: string | null;
  /** Chooses an origin; without it there is no filter. */
  onOrigin?: (origin: string | null) => void;
}) {
  const { t, i18n } = useTranslation();
  const lockId = useId();
  const lang = i18n.language;

  if (catalog.state === 'none') {
    return (
      <p className="text-body-large text-on-surface-variant" data-catalog-none={catalog.reason}>
        {t(catalog.reason === 'right' ? 'modules.catalog.noRight' : 'modules.catalog.unavailable')}
      </p>
    );
  }
  if (catalog.state === 'loading') {
    return (
      <p role="status" className="text-body-large">
        {t('modules.catalog.loading')}
      </p>
    );
  }
  if (catalog.state === 'error') {
    return (
      <div className="flex flex-col items-start gap-3">
        <p role="alert" className="text-body-large">
          {t('modules.catalog.error')}
        </p>
        <Button variant="outline" className={wrapButtonClass} onClick={() => void onReload()}>
          {t('modules.retry')}
        </Button>
      </div>
    );
  }

  const available = availableModules(catalog.modules, lang);
  const origins = onOrigin ? originsOf(available.map((m) => m.publisher)) : [];
  const chosen = activeOrigin(origin, origins);
  const shown = chosen === null ? available : available.filter((m) => m.publisher === chosen);
  const tooNew = (catalog.tooNew ?? []).filter((m) => chosen === null || m.publisher === chosen);
  return (
    <>
      <Description className="text-body-large text-on-surface-variant">{t('modules.catalog.intro')}</Description>
      {onOrigin && (
        <ModuleOriginFilter origins={origins} selected={chosen} onSelect={onOrigin} shown={shown.length} total={available.length} />
      )}
      {available.length === 0 ? (
        <p className="text-body-large" data-catalog-empty="">
          {t(tooNew.length > 0 ? 'modules.catalog.emptyTooNew' : 'modules.catalog.empty')}
        </p>
      ) : (
        <ul className="grid grid-cols-1 items-start gap-3 medium:grid-cols-2">
          {shown.map((m) => (
            <li key={m.id} className="flex flex-col">
              <CatalogCard
                module={m}
                action={
                  canAct ? (
                    <BlockedHint reason={jobRunning && t('modules.catalog.locked')}>
                      <Button
                        className={cn('self-start', wrapButtonClass, jobRunning && 'opacity-38')}
                        aria-disabled={jobRunning || undefined}
                        aria-describedby={jobRunning ? lockId : undefined}
                        onClick={() => !jobRunning && onAdd(m.id)}
                        data-add={m.id}
                      >
                        <Plus aria-hidden="true" />
                        {t('modules.catalog.add')}
                      </Button>
                    </BlockedHint>
                  ) : phone ? (
                    <p className="text-body-medium text-on-surface-variant" data-phone-note="">
                      {t('modules.phone.add')}
                    </p>
                  ) : null
                }
              />
            </li>
          ))}
        </ul>
      )}
      <TooNewList modules={tooNew} installed={installed} />
      {canAct && jobRunning && available.length > 0 && (
        <p id={lockId} className="text-body-medium text-on-surface-variant" data-locked="job">
          {t('modules.catalog.locked')}
        </p>
      )}
      <HelpLink href={helpHref('module', 'installieren')}>{t('modules.catalog.help')}</HelpLink>
    </>
  );
}

/**
 * One line per entry of the catalog that needs a newer version of VereinOS,
 * naming the publisher unless it is VereinOS, and once what to do about it.
 * The catalog sends only the ID; an installed module of the same publisher
 * gives its name.
 */
function TooNewList({ modules, installed }: { modules: readonly TooNewModule[]; installed: readonly ModuleInfo[] }) {
  const { t, i18n } = useTranslation();
  const nameOf = (m: TooNewModule) => {
    const own = installed.find((i) => i.id === m.id && i.publisher === m.publisher);
    return own ? moduleName(own, i18n.language) : m.id;
  };
  if (modules.length === 0) return null;
  return (
    <div className="flex flex-col gap-1 text-body-medium text-on-surface-variant" data-too-new-list="">
      <ul className="flex flex-col gap-1">
        {modules.map((m) => (
          <li key={`${m.publisher} ${m.id} ${m.version}`} className="wrap-anywhere" data-too-new={m.id}>
            {m.publisher === PUBLISHER_VEREINOS
              ? t('modules.catalog.tooNew', { name: nameOf(m), version: m.version })
              : t('modules.catalog.tooNewFrom', { name: nameOf(m), version: m.version, publisher: m.publisher })}
          </li>
        ))}
      </ul>
      <p data-too-new-hint="">{t('modules.catalog.tooNewHint')}</p>
      <HelpLink href={helpHref('kern-update', 'einzelner-server')}>{t('modules.tooNew.link')}</HelpLink>
    </div>
  );
}

function CatalogCard({ module: m, action }: { module: CatalogModule; action: ReactNode }) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const lang = i18n.language;
  const summary = useModuleSummary()(m.id);
  const cores = new Intl.NumberFormat(lang, { maximumFractionDigits: 2 }).format(m.cpu);
  const memory = new Intl.NumberFormat(lang, { maximumFractionDigits: 0 }).format(m.memoryMB);
  const roles = openRoleHints(m.roleHints);
  return (
    <article
      aria-labelledby={titleId}
      className="flex grow flex-col gap-3 rounded-medium bg-surface-container p-4 text-on-surface"
      data-catalog={m.id}
    >
      <h2 id={titleId} className="text-title-medium wrap-anywhere">
        {moduleName(m, lang)}
      </h2>
      {summary && (
        <p className="text-body-medium text-on-surface-variant wrap-anywhere" data-summary="">
          {summary}
        </p>
      )}
      {m.publisher === PUBLISHER_VEREINOS ? (
        <span
          className="inline-flex items-center gap-1 self-start rounded-small bg-secondary-container px-2 py-0.5 text-label-large text-on-secondary-container"
          data-publisher={m.publisher}
        >
          <CircleCheck aria-hidden="true" className="size-4 shrink-0" />
          {t('modules.catalog.fromVereinos')}
        </span>
      ) : (
        <PublisherInfo publisher={m.publisher} />
      )}
      {action}
      <details className="flex flex-col gap-2" data-catalog-details="">
        <summary className="min-h-12 cursor-pointer content-center text-label-large text-primary">
          {t('modules.catalog.details')}
        </summary>
        <div className="flex flex-col gap-3 pt-1">
          <ul className="flex flex-col gap-1 text-body-medium text-on-surface-variant">
            <li>{t('modules.version', { version: m.version })}</li>
            <li data-limits="">
              {t('modules.catalog.memory', { limit: memory })} · {t('modules.catalog.cpu', { count: m.cpu, cores })}
            </li>
            <li>{t(`modules.database.${m.database || 'none'}`)}</li>
            {m.egress && (
              <li className="flex items-center gap-1 text-on-surface" data-egress="">
                <Globe aria-hidden="true" className="size-4 shrink-0" />
                {t('modules.catalog.egress')}
              </li>
            )}
          </ul>
          <PermissionList permissions={m.permissions} />
          <GuestRightsSection rights={m.guestRights} names={m.guestRightNames} />
          <LedgerSection kinds={m.ledger} module={moduleName(m, lang)} />
          {roles.length > 0 && (
            <div className="flex flex-col gap-1" data-catalog-roles="">
              <p className="text-label-large text-on-surface-variant">{t('modules.roleHints.title')}</p>
              <ul className="list-disc ps-5 text-body-medium">
                {roles.map((h) => (
                  <li key={h.role}>{hintName(h.name, h.role, lang)}</li>
                ))}
              </ul>
            </div>
          )}
        </div>
      </details>
    </article>
  );
}

/**
 * What a module may do in VereinOS, in everyday words; a permission this
 * UI does not know as "Another right". The IDs stand under "Details".
 */
export function PermissionList({
  permissions,
  without,
  label = true,
  ids = true,
}: {
  permissions: readonly string[];
  without?: string;
  /** false below a heading that already says it (the page of a module). */
  label?: boolean;
  /** false: no "Details" with the IDs here, they stand under "Details" elsewhere. */
  ids?: boolean;
}) {
  const { t } = useTranslation();
  if (permissions.length === 0) {
    return <p className="text-body-medium text-on-surface-variant">{t('modules.catalog.noPermissions')}</p>;
  }
  const shown = without ? permissions.filter((p) => p !== without) : permissions;
  return (
    <div className="flex flex-col gap-1">
      {label && <p className="text-label-large text-on-surface-variant">{t('modules.catalog.permissions')}</p>}
      <ul className="list-disc ps-5 text-body-medium empty:hidden" data-permissions="">
        {shown.map((p) => {
          const key = permissionLabelKey(p);
          return (
            <li key={p} className="wrap-anywhere">
              {key ? t(key) : t('modules.wizard.otherRight')}
            </li>
          );
        })}
      </ul>
      {ids && shown.length > 0 && (
        <IdDetails data-permission-ids="">
          <IdList ids={shown} />
        </IdDetails>
      )}
    </div>
  );
}
