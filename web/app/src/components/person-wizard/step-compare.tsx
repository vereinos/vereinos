import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Minus, Plus } from 'lucide-react';
import { cn } from '@vereinos/ui/lib/utils';
import { RightsBody, useReasonText } from '@/components/person-rights';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { RIGHT_MODULES_MANAGE } from '@/lib/modules';
import { RIGHT_SYSTEM_READ } from '@/lib/domain';
import type { CompareEntry } from '@/lib/person-change';
import type { RightReason } from '@/lib/person-rights';
import type { makeRightSentences } from '@/lib/right-sentences';
import type { RightGroup } from '@/lib/roles';
import { choiceInputClass, noteClass } from './card';

/** One part of the comparison (groups, roles, access) with both columns. */
export interface CompareRow {
  key: string;
  label: string;
  before: CompareEntry[];
  after: CompareEntry[];
}

function Column({ title, items }: { title: string; items: CompareEntry[] }) {
  const { t } = useTranslation();
  const titleId = useId();
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <p id={titleId} className="text-label-medium text-on-surface-variant">
        {title}
      </p>
      {items.length === 0 ? (
        <p className="text-body-large">{t('personChange.compare.nothing')}</p>
      ) : (
        <ul aria-labelledby={titleId} className="flex flex-col gap-1">
          {items.map((item) => (
            <li key={item.key} className="flex items-start gap-2 text-body-large" data-compare-item={item.key} data-mark={item.mark}>
              {item.mark === 'new' && <Plus aria-hidden="true" className="mt-1 size-4 shrink-0 text-primary" />}
              {item.mark === 'gone' && <Minus aria-hidden="true" className="mt-1 size-4 shrink-0 text-error" />}
              <span className={cn('min-w-0 wrap-anywhere', !item.mark && 'pl-6')}>
                {item.text}
                {item.mark && (
                  <span className={cn('ml-2 rounded-small px-2 text-label-medium', item.mark === 'new' ? 'bg-secondary-container text-on-secondary-container' : 'bg-error-container text-on-error-container')}>
                    {t(`personChange.compare.${item.mark}`)}
                  </span>
                )}
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

/**
 * Step 5 when changing a person: "Vorher / Nachher" in two columns, with
 * "neu" and "entfällt" as text and symbol, then what the person may do
 * afterwards, and the question when one takes a role from oneself.
 */
export function StepCompare({
  name,
  rows,
  rights,
  catalog,
  sentences,
  money,
  reissue,
  ownLoss,
  ownConfirmed,
  onOwnConfirmed,
  noAccess,
}: {
  name: string;
  rows: CompareRow[];
  /** What the person may do afterwards; null while the catalogue is missing. */
  rights: ReadonlyMap<string, RightReason[]> | null;
  catalog: readonly RightGroup[] | null;
  sentences: ReturnType<typeof makeRightSentences> | null;
  /** A new role works with the club's money. */
  money: boolean;
  /** The invitation is issued again; the old link stops working. */
  reissue: boolean;
  /** The roles one takes from oneself, by name; '' if none. */
  ownLoss: string;
  ownConfirmed: boolean;
  onOwnConfirmed: (on: boolean) => void;
  /** No access afterwards: the person may do nothing. */
  noAccess: boolean;
}) {
  const { t } = useTranslation();
  const grants = useGrants();
  const reasonText = useReasonText();
  const titleId = useId();
  const ownId = useId();
  const mayOpenModules = grantsHave(grants, RIGHT_SYSTEM_READ) || grantsHave(grants, RIGHT_MODULES_MANAGE);

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-4" data-wizard-compare="">
        {rows.map((r) => (
          <section key={r.key} className="flex flex-col gap-2 rounded-large border border-outline-variant p-4" data-compare-row={r.key}>
            <h2 className="text-title-medium wrap-anywhere">{r.label}</h2>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Column title={t('personChange.compare.before')} items={r.before} />
              <Column title={t('personChange.compare.after')} items={r.after} />
            </div>
          </section>
        ))}
      </div>
      {reissue && (
        <p role="note" className={noteClass} data-compare-reissue="">
          {t('personChange.compare.reissue')}
        </p>
      )}
      {money && (
        <p role="note" className={noteClass} data-wizard-money="">
          {t('personWizard.check.money')}
        </p>
      )}
      {ownLoss && (
        <div role="group" aria-labelledby={ownId} className="flex flex-col gap-2 rounded-medium bg-error-container p-3 text-on-error-container" data-own-loss="">
          <p id={ownId} className="text-body-medium wrap-anywhere">
            {t('personChange.own.text', { roles: ownLoss })}
          </p>
          <label className="flex cursor-pointer items-start gap-3 text-body-large">
            <input
              type="checkbox"
              name="own-loss"
              checked={ownConfirmed}
              aria-describedby={ownId}
              onChange={(e) => onOwnConfirmed(e.target.checked)}
              className={choiceInputClass}
            />
            <span>{t('personChange.own.confirm')}</span>
          </label>
        </div>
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
