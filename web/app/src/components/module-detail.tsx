import { TooNewHint } from './module-capabilities';
import { useId, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { ArrowLeft, DatabaseBackup, Play, Square, Trash2 } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { helpHref } from '@/lib/help';
import {
  hintName,
  moduleName,
  MODULES_PATH,
  PUBLISHER_VEREINOS,
  type CatalogModule,
  type ModuleInfo,
  type ModuleJob,
  type ModuleState,
} from '@/lib/modules';
import { ROLES_PATH } from '@/lib/roles';
import { Checking } from './checking';
import { HelpLink } from './help-link';
import { BlockedHint, Hint } from './hint';
import { PermissionList } from './module-catalog';
import { HintLine, lockOf, ModuleButtons, StateChip, ThirdPartyChip, useModuleSummary, type HintProps } from './module-card';
import { GuestRightsSection } from './module-guest-rights';
import { CardJobLine } from './module-job-bar';
import { LedgerSection } from './module-ledger';
import { ModulePeople } from './module-people';
import { usePublisherName } from './module-publisher';
import { wrapButtonClass } from './wrap-button';

const MIB = 1024 * 1024;

/** The section of the suggested functions, the target of "See suggested functions" in "Who works with it?". */
const ROLE_HINTS_ANCHOR = 'funktionsvorschlaege';

/** States in which a module offers "Start"; in the others it offers "Stop". */
export const STARTABLE: readonly ModuleState[] = ['stopped', 'failing', 'unknown'];

/** "← Modules": back to the module page. */
export function BackToModules() {
  const { t } = useTranslation();
  return (
    <Link
      to={MODULES_PATH}
      className="inline-flex min-h-12 items-center gap-2 self-start text-label-large text-primary underline-offset-4 hover:underline"
      data-back=""
    >
      <ArrowLeft aria-hidden="true" className="size-5" />
      {t('modules.detail.back')}
    </Link>
  );
}

/**
 * The page of one installed module: its head as on the card, what it may
 * do, who works with it, the roles it suggests, the way back to the version before its last
 * update, its care (back up, stop or start, remove) and the technical
 * details, folded away.
 */
export function ModuleDetail({
  module: m,
  entry,
  publisher,
  job,
  care,
  previous,
  capabilities,
  importConsents,
  heading,
  aside,
  stepsList,
  addressWait = false,
  domainAllowed = true,
  ...hint
}: HintProps & {
  module: ModuleInfo;
  /** Its catalog entry; undefined without the catalog or without an entry. */
  entry: CatalogModule | undefined;
  /** Who publishes it; null when the catalog has no entry or it was installed by hand, undefined without the catalog. */
  publisher: string | null | undefined;
  job: ModuleJob | null;
  /** The section "Care"; null when the account may not change modules. */
  care: ReactNode;
  /** The section "Previous version"; null without a way back or without the right. */
  previous?: ReactNode;
  /** The section "What the module may do in addition". */
  capabilities?: ReactNode;
  /** The section about lists with members it imports. */
  importConsents?: ReactNode;
  /** The h1 of the page, with the id that names the page. */
  heading: (name: string, id: string) => ReactNode;
  /** Beside the name, at the end of the head row (the refresh button). */
  aside?: ReactNode;
  /** The next steps after adding it, until all are done (also after "Not now"). */
  stepsList?: ReactNode;
  /** The catalog says the page of a new module waits for its certificate (address_wait). */
  addressWait?: boolean;
  /** The account may read "Domain and certificates" (core.system.read). */
  domainAllowed?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const lang = i18n.language;
  const name = moduleName(m, lang);
  const summary = useModuleSummary()(m.id);
  const roles = entry?.roleHints ?? [];
  return (
    <article aria-labelledby={titleId} className="flex flex-col gap-6" data-module-detail={m.id}>
      <header className="flex flex-col gap-3">
        <div className="flex items-start justify-between gap-2">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            {heading(name, titleId)}
            <StateChip module={m} />
          </div>
          {aside && <div className="flex shrink-0 items-center">{aside}</div>}
        </div>
        {summary && (
          <p className="text-body-large text-on-surface-variant wrap-anywhere" data-summary="">
            {summary}
          </p>
        )}
        <ThirdPartyChip publisher={publisher} />
        {job && <CardJobLine job={job} />}
        {m.tooNew && <TooNewHint />}
        <HintLine module={m} titleId={titleId} {...hint} />
        <ModuleButtons module={m} titleId={titleId} addressWait={addressWait} domainAllowed={domainAllowed} />
      </header>

      {stepsList && (
        <Section title={t('modules.finish.title')} data="next-steps">
          {stepsList}
        </Section>
      )}

      {entry && (
        <Section title={t('modules.detail.may')} data="may">
          <PermissionList permissions={entry.previous?.permissions ?? entry.permissions} label={false} />
          <GuestRightsSection rights={entry.guestRights} names={entry.guestRightNames} />
          <LedgerSection kinds={entry.ledger} module={name} />
        </Section>
      )}

      <ModulePeople
        moduleId={m.id}
        hintsAnchor={roles.length > 0 ? ROLE_HINTS_ANCHOR : undefined}
        section={(children) => (
          <Section title={t('modulePeople.title')} data="people">
            {children}
          </Section>
        )}
      />

      {roles.length > 0 && (
        <Section title={t('modules.detail.roles')} data="roles" id={ROLE_HINTS_ANCHOR}>
          <p className="text-body-medium text-on-surface-variant">{t('modules.detail.rolesIntro')}</p>
          <ul className="list-disc ps-5 text-body-medium">
            {roles.map((h) => (
              <li key={h.role}>{hintName(h.name, h.role, lang)}</li>
            ))}
          </ul>
          <Link to={ROLES_PATH} className="inline-flex min-h-12 items-center self-start text-primary underline" data-to-roles="">
            {t('modules.roleHints.toRoles')}
          </Link>
        </Section>
      )}

      {capabilities && (
        <Section title={t('modules.capabilities.title')} data="capabilities">
          {capabilities}
        </Section>
      )}

      {importConsents && (
        <Section title={t('listImport.consent.section')} data="import-consents">
          {importConsents}
        </Section>
      )}

      {previous && (
        <Section title={t('modules.rollback.title')} data="previous">
          {previous}
        </Section>
      )}

      {care && (
        <Section title={t('modules.detail.care')} data="care">
          {care}
        </Section>
      )}

      <Technical module={m} entry={entry} publisher={publisher} />
    </article>
  );
}

/** anchor: an id to jump to; the heading carries it and takes the focus, with a visible ring. */
function Section({ title, data, id: anchor, children }: { title: string; data: string; id?: string; children: ReactNode }) {
  const generated = useId();
  const id = anchor ?? generated;
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3" data-section={data}>
      <h2
        id={id}
        tabIndex={anchor ? -1 : undefined}
        className="rounded-small text-title-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
      >
        {title}
      </h2>
      {children}
    </section>
  );
}

/** "Technical details", closed when the page opens. */
function Technical({
  module: m,
  entry,
  publisher,
}: {
  module: ModuleInfo;
  entry: CatalogModule | undefined;
  publisher: string | null | undefined;
}) {
  const { t, i18n } = useTranslation();
  const publisherName = usePublisherName();
  const lang = i18n.language;
  const rows: [string, ReactNode, string][] = [];
  if (m.version) rows.push([t('modules.detail.version'), m.version, 'version']);
  if (m.installedAt) {
    rows.push([
      t('modules.detail.installedAt'),
      new Intl.DateTimeFormat(lang, { dateStyle: 'long' }).format(new Date(m.installedAt)),
      'installed',
    ]);
  }
  if (publisher !== undefined) {
    let name = publisher === null ? t('modules.publisher.unknown') : publisherName(publisher);
    if (m.origin === 'manual') name = t('modules.publisher.manual');
    else if (entry?.publisher === PUBLISHER_VEREINOS && m.origin === 'unknown') name = t('modules.publisher.unchecked');
    rows.push([t('modules.detail.publisher'), name, 'publisher']);
  }
  if (entry) {
    rows.push([t('modules.detail.database'), t(`modules.database.${entry.database || 'none'}`), 'database']);
    rows.push([t('modules.detail.internet'), t(entry.egress ? 'modules.detail.yes' : 'modules.detail.no'), 'egress']);
    // What the installed version loads in the browser; unknown when the
    // supervisor could not read its manifest, then the row is left out.
    const origins = entry.previous ? (entry.previous.image !== '' ? entry.previous.browserOrigins : null) : entry.browserOrigins;
    if (origins) {
      rows.push([
        t('modules.detail.browserOrigins'),
        origins.length === 0 ? (
          t('modules.detail.browserOriginsNone')
        ) : (
          <ul className="flex flex-col gap-0.5">
            {origins.map((o) => (
              <li key={o}>
                <code translate="no" className="font-mono">
                  {o}
                </code>
              </li>
            ))}
          </ul>
        ),
        'browser-origins',
      ]);
    }
  }
  return (
    <details className="flex flex-col gap-3 rounded-medium bg-surface-container-low p-4" data-technical="">
      <summary className="min-h-12 cursor-pointer content-center text-title-medium">{t('modules.detail.technical')}</summary>
      <dl className="flex flex-col gap-2 pt-2">
        {rows.map(([label, value, key]) => (
          <div key={key} className="flex flex-col gap-0.5" data-tech={key}>
            <dt className="text-label-large text-on-surface-variant">{label}</dt>
            <dd className="text-body-medium wrap-anywhere">{value}</dd>
          </div>
        ))}
        {m.resources && <Usage resources={m.resources} />}
      </dl>
      {!m.managed && (
        <p className="text-body-medium text-on-surface-variant" data-unmanaged="">
          {t('modules.detail.unmanaged')}
        </p>
      )}
    </details>
  );
}

function Usage({ resources: r }: { resources: NonNullable<ModuleInfo['resources']> }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const whole = new Intl.NumberFormat(lang, { maximumFractionDigits: 0 });
  const cores = new Intl.NumberFormat(lang, { maximumFractionDigits: 2 }).format(r.cpuLimit);

  const usedMB = r.memoryUsedBytes === null ? null : r.memoryUsedBytes / MIB;
  const memoryText =
    usedMB === null
      ? t('modules.memoryUnknown', { limit: whole.format(r.memoryLimitMB) })
      : t('modules.memory', { used: whole.format(usedMB), limit: whole.format(r.memoryLimitMB) });
  const share = usedMB !== null && r.memoryLimitMB > 0 ? Math.min(100, (usedMB / r.memoryLimitMB) * 100) : null;

  // The usage counts per core; shown as a share of what the module may use.
  const cpuShare = r.cpuPercent !== null && r.cpuLimit > 0 ? r.cpuPercent / r.cpuLimit / 100 : null;
  const cpuText =
    cpuShare === null
      ? t('modules.cpuUnknown', { count: r.cpuLimit, cores })
      : t('modules.cpu', {
          count: r.cpuLimit,
          cores,
          percent: new Intl.NumberFormat(lang, { style: 'percent', maximumFractionDigits: 0 }).format(cpuShare),
        });

  return (
    <>
      <div className="flex flex-col gap-1">
        <dt className="text-label-large text-on-surface-variant">{t('modules.memoryLabel')}</dt>
        <dd className="flex flex-col gap-1">
          <span className="text-body-medium" data-memory="">
            {memoryText}
          </span>
          <div
            role="progressbar"
            aria-label={t('modules.memoryLabel')}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={share === null ? undefined : Math.round(share)}
            aria-valuetext={memoryText}
            className="h-1 w-full overflow-hidden rounded-full bg-surface-container-highest"
          >
            {share !== null && (
              <div className={cn('h-full rounded-full', share >= 90 ? 'bg-error' : 'bg-primary')} style={{ width: `${share}%` }} />
            )}
          </div>
        </dd>
      </div>
      <div className="flex flex-col gap-1">
        <dt className="text-label-large text-on-surface-variant">{t('modules.cpuLabel')}</dt>
        <dd className="text-body-medium" data-cpu="">
          {cpuText}
        </dd>
      </div>
    </>
  );
}

type Action = 'start' | 'stop' | 'backup';

/**
 * "Care" on the page of a module: start or stop by its state, back up and
 * remove. While a job runs every button is locked; amid an update start
 * and back up are, but the module can still be stopped. Locked buttons
 * stay focusable and say why. Between a click and the answer the clicked
 * button shows that it checks and every button waits.
 */
export function ModuleCare({
  module: m,
  jobRunning,
  canBackUp,
  error,
  onClick,
  onFail,
  onStart,
  onStop,
  onBackUp,
  onRemove,
}: {
  module: ModuleInfo;
  jobRunning: boolean;
  /** false when the module has no data of its own (catalog). */
  canBackUp: boolean;
  /** The error of the last action of this module, below the buttons. */
  error: string;
  /** Any click of a button that is not locked. */
  onClick: () => void;
  onFail: (err: unknown) => void;
  onStart: () => Promise<void>;
  onStop: () => void;
  /** Starts the backup, or asks first. */
  onBackUp: () => Promise<void> | void;
  onRemove: () => void;
}) {
  const { t, i18n } = useTranslation();
  const reasonId = useId();
  const [pending, setPending] = useState<Action | null>(null);
  const reason = lockOf(m, jobRunning);
  // Start and back up wait for the update; stop and remove wait only for a job.
  const startLocked = reason !== null;
  const lockText = reason ? t(`modules.locked.${reason}`) : null;
  const name = moduleName(m, i18n.language);

  async function run(kind: Action, action: () => Promise<void> | void, locked: boolean) {
    if (locked || pending) return;
    onClick();
    setPending(kind);
    try {
      await action();
    } catch (err) {
      onFail(err);
    } finally {
      setPending(null);
    }
  }

  const props = (kind: Action, locked: boolean, action: () => Promise<void> | void) => ({
    variant: 'outline' as const,
    className: cn(wrapButtonClass, locked && 'opacity-38'),
    'aria-disabled': locked || pending !== null || undefined,
    'aria-describedby': locked && reason ? reasonId : undefined,
    onClick: () => void run(kind, action, locked),
    'data-action': kind,
  });
  const startable = STARTABLE.includes(m.state);

  return (
    <div className="flex flex-col items-start gap-2" data-actions="">
      <div role="group" aria-label={t('modules.actions.label', { name })} className="flex flex-wrap gap-2">
        {canBackUp && (
          <BlockedHint reason={startLocked && lockText}>
            <Button {...props('backup', startLocked, onBackUp)}>
              {pending === 'backup' ? (
                <Checking />
              ) : (
                <>
                  <DatabaseBackup aria-hidden="true" />
                  {t('modules.actions.backup')}
                </>
              )}
            </Button>
          </BlockedHint>
        )}
        {startable ? (
          <BlockedHint reason={startLocked && lockText}>
            <Button {...props('start', startLocked, onStart)}>
              {pending === 'start' ? (
                <Checking />
              ) : (
                <>
                  <Play aria-hidden="true" />
                  {t('modules.actions.start')}
                </>
              )}
            </Button>
          </BlockedHint>
        ) : (
          <BlockedHint reason={jobRunning && lockText}>
            <Button {...props('stop', jobRunning, onStop)}>
              {pending === 'stop' ? (
                <Checking />
              ) : (
                <>
                  <Square aria-hidden="true" />
                  {t('modules.actions.stop')}
                </>
              )}
            </Button>
          </BlockedHint>
        )}
        <Hint name="modules.remove" blocked={jobRunning && lockText}>
          <Button
            variant="outline"
            className={cn(wrapButtonClass, jobRunning && 'opacity-38')}
            aria-disabled={jobRunning || pending !== null || undefined}
            aria-describedby={jobRunning ? reasonId : undefined}
            onClick={() => {
              if (jobRunning || pending) return;
              onClick();
              onRemove();
            }}
            data-action="remove"
          >
            <Trash2 aria-hidden="true" />
            {t('modules.remove.action')}
          </Button>
        </Hint>
      </div>
      {reason && (
        <div className="flex flex-col items-start gap-1" data-locked={reason}>
          <p id={reasonId} className="text-body-medium text-on-surface-variant">
            {t(`modules.locked.${reason}`)}
          </p>
          {reason !== 'job' && <HelpLink href={helpHref('module', 'starten-anhalten')}>{t('modules.actions.help')}</HelpLink>}
        </div>
      )}
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-action-error="">
        {error}
      </div>
    </div>
  );
}
