import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { wrapButtonClass } from '@/components/wrap-button';
import { RightsBody, useReasonText } from '@/components/person-rights';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { RIGHT_MODULES_MANAGE } from '@/lib/modules';
import { RIGHT_SYSTEM_READ } from '@/lib/domain';
import type { RightReason } from '@/lib/person-rights';
import type { makeRightSentences } from '@/lib/right-sentences';
import type { RightGroup } from '@/lib/roles';
import { noteClass } from './card';

/** One line of the summary: what and the answer. */
export interface CheckRow {
  key: string;
  label: string;
  value: string;
}

/**
 * Step 5 "Prüfen": what will be set up, then "<name> may then: …" from the
 * chosen roles and those of the groups, with the notices about money and
 * roles without access.
 */
export function StepCheck({
  name,
  rows,
  rights,
  catalog,
  sentences,
  money,
  rolesDropped,
  noAccess,
  onChooseAccess,
}: {
  name: string;
  rows: CheckRow[];
  /** What the person may do; null while the catalogue is missing. */
  rights: ReadonlyMap<string, RightReason[]> | null;
  catalog: readonly RightGroup[] | null;
  sentences: ReturnType<typeof makeRightSentences> | null;
  /** A chosen role works with the club's money. */
  money: boolean;
  /** The roles chosen that are not given without access; '' if none. */
  rolesDropped: string;
  /** No access: the person may do nothing in VereinOS. */
  noAccess: boolean;
  /** Back to step 4; null when that step is left out. */
  onChooseAccess: (() => void) | null;
}) {
  const { t } = useTranslation();
  const grants = useGrants();
  const reasonText = useReasonText();
  const titleId = useId();
  const mayOpenModules = grantsHave(grants, RIGHT_SYSTEM_READ) || grantsHave(grants, RIGHT_MODULES_MANAGE);

  return (
    <div className="flex flex-col gap-6">
      <dl className="flex flex-col gap-3" data-wizard-summary="">
        {rows.map((r) => (
          <div key={r.key} className="flex flex-col" data-summary-row={r.key}>
            <dt className="text-label-large text-on-surface-variant">{r.label}</dt>
            <dd className="text-body-large wrap-anywhere">{r.value}</dd>
          </div>
        ))}
      </dl>
      {rolesDropped && (
        <div role="note" className="flex flex-col items-start gap-2 rounded-medium bg-error-container p-3 text-body-medium text-on-error-container" data-roles-dropped="">
          <p>{t('personWizard.rolesWithoutAccess', { roles: rolesDropped })}</p>
          {onChooseAccess && (
            <Button type="button" variant="outline" className={wrapButtonClass} onClick={onChooseAccess} data-choose-access="">
              {t('personWizard.check.chooseAccess')}
            </Button>
          )}
        </div>
      )}
      {money && (
        <p role="note" className={noteClass} data-wizard-money="">
          {t('personWizard.check.money')}
        </p>
      )}
      <section aria-labelledby={titleId} className="flex flex-col gap-4 rounded-large bg-surface-container-low p-4" data-person-rights="">
        <h2 id={titleId} className="text-title-large wrap-anywhere">
          {t('personWizard.check.mayThen', { name })}
        </h2>
        {noAccess ? (
          <p className="text-body-large">{t('personWizard.check.noAccess', { name })}</p>
        ) : rights && catalog && sentences ? (
          <RightsBody rights={rights} sentences={sentences} groups={catalog} reasonText={reasonText} mayOpenModules={mayOpenModules} name={name} />
        ) : (
          <p className="text-body-medium">{t('personWizard.check.rightsUnknown')}</p>
        )}
      </section>
    </div>
  );
}
