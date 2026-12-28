import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { CircleCheck } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { helpHref } from '@/lib/help';
import { moduleName, type ModuleInfo } from '@/lib/modules';
import { HelpLink } from './help-link';
import { BlockedHint } from './hint';
import { lockOf } from './module-card';
import { wrapButtonClass } from './wrap-button';

export interface UpdateOffer {
  module: ModuleInfo;
  /** The version the catalog offers. */
  version: string;
  /** Put aside with "Not now" in this browser. */
  putAside: boolean;
}

/**
 * The tab "Updates": each module with an update on offer and "View", which
 * opens the update dialog; a sentence per newer version that needs a newer
 * VereinOS and once how to update it; the updates put aside with "Not now" folded away below. On a
 * phone the list stays and a sentence says where to update.
 */
export function ModuleUpdates({
  offers,
  waiting,
  canAct,
  phone,
  jobRunning,
  onOpen,
}: {
  offers: readonly UpdateOffer[];
  /** Newer versions of installed modules that need a newer VereinOS first. */
  waiting: readonly { module: ModuleInfo; version: string }[];
  canAct: boolean;
  phone: boolean;
  jobRunning: boolean;
  onOpen: (m: ModuleInfo) => void;
}) {
  const { t, i18n } = useTranslation();
  const due = offers.filter((o) => !o.putAside);
  const aside = offers.filter((o) => o.putAside);
  const list = (items: readonly UpdateOffer[]) => (
    <ul className="flex flex-col gap-2">
      {items.map((o) => (
        <li key={o.module.id}>
          <UpdateRow offer={o} canAct={canAct} jobRunning={jobRunning} onOpen={() => onOpen(o.module)} />
        </li>
      ))}
    </ul>
  );
  return (
    <>
      {due.length > 0 && list(due)}
      {waiting.length > 0 && (
        <>
          <ul className="flex flex-col gap-2">
            {waiting.map((w) => (
              <li
                key={w.module.id}
                className="rounded-medium bg-surface-container p-4 text-body-medium text-on-surface wrap-anywhere"
                data-update-too-new={w.module.id}
              >
                {t('modules.updates.tooNew', { name: moduleName(w.module, i18n.language), version: w.version })}
              </li>
            ))}
          </ul>
          <HelpLink href={helpHref('kern-update', 'einzelner-server')}>{t('modules.tooNew.link')}</HelpLink>
        </>
      )}
      {due.length === 0 && waiting.length === 0 && (
        <p className="flex items-center gap-2 text-body-large" data-updates-none="">
          <CircleCheck aria-hidden="true" className="size-5 shrink-0 text-primary" />
          {t('modules.updates.none')}
        </p>
      )}
      {phone && offers.length > 0 && (
        <p className="text-body-medium text-on-surface-variant" data-phone-note="">
          {t('modules.phone.update')}
        </p>
      )}
      {aside.length > 0 && (
        <details className="flex flex-col gap-2" data-put-aside="">
          <summary className="min-h-12 cursor-pointer content-center text-label-large text-primary">
            {t('modules.updates.putAside', { count: aside.length })}
          </summary>
          <div className="flex flex-col gap-2 pt-1">
            <p className="text-body-medium text-on-surface-variant">{t('modules.updates.putAsideIntro')}</p>
            {list(aside)}
          </div>
        </details>
      )}
      <HelpLink href={helpHref('module', 'aktualisieren')}>{t('modules.update.help')}</HelpLink>
    </>
  );
}

function UpdateRow({ offer: o, canAct, jobRunning, onOpen }: { offer: UpdateOffer; canAct: boolean; jobRunning: boolean; onOpen: () => void }) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const reasonId = useId();
  const m = o.module;
  const lock = lockOf(m, jobRunning);
  return (
    <article
      aria-labelledby={titleId}
      className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-medium bg-surface-container p-4 text-on-surface"
      data-update-item={m.id}
    >
      <div className="flex min-w-0 flex-col gap-1">
        <h2 id={titleId} className="text-title-medium wrap-anywhere">
          {moduleName(m, i18n.language)}
        </h2>
        <p className="text-body-medium text-on-surface-variant">
          {m.version ? t('modules.update.versions', { from: m.version, to: o.version }) : t('modules.update.available', { version: o.version })}
        </p>
        {canAct && lock && (
          <p id={reasonId} className="text-body-medium text-on-surface-variant" data-locked={lock}>
            {t(`modules.locked.${lock}`)}
          </p>
        )}
      </div>
      {canAct && (
        <BlockedHint reason={lock && t(`modules.locked.${lock}`)}>
          <Button
            variant="outline"
            className={cn(wrapButtonClass, lock && 'opacity-38')}
            aria-disabled={lock !== null || undefined}
            aria-describedby={[titleId, lock && reasonId].filter(Boolean).join(' ')}
            onClick={() => lock === null && onOpen()}
            data-update-view=""
          >
            {t('modules.updates.view')}
          </Button>
        </BlockedHint>
      )}
    </article>
  );
}
