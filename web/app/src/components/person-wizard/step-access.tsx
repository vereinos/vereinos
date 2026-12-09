import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import { ACCESS_CHOICES, type AccessChoice } from '@/lib/person-wizard';
import { cardClass, choiceInputClass, noteClass } from './card';

/** Why mail is not offered: the core's reason, or the new person has no address yet. */
export type MailBlock = 'not_configured' | 'password_missing' | 'no_address' | 'new_person' | null;

/**
 * Step 4 "Zugang?": an invitation by mail, a link, or not now. Nothing is
 * chosen at first; "Weiter" waits for a choice (the page checks).
 */
export function StepAccess({ choice, mailBlock, onChange }: { choice: AccessChoice | null; mailBlock: MailBlock; onChange: (c: AccessChoice) => void }) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <div className="flex flex-col gap-4">
      <p role="note" className={noteClass}>
        {t('people.access.rolesNeedAccess')} {t('people.access.meaning')}
      </p>
      <fieldset className="flex flex-col gap-3" data-wizard-access="">
        <legend className="sr-only">{t('personWizard.access.title')}</legend>
        {ACCESS_CHOICES.map((c) => {
          const blocked = c === 'mail' && mailBlock !== null;
          return (
            <label key={c} className={cardClass(choice === c, blocked)} data-access-card={c}>
              <input
                type="radio"
                name="access"
                value={c}
                checked={choice === c}
                disabled={blocked}
                aria-describedby={`${id}-${c}`}
                onChange={() => onChange(c)}
                className={choiceInputClass}
              />
              <span className="flex min-w-0 flex-col gap-1">
                <span className={cn('text-title-medium', blocked && 'opacity-38')}>{t(`personWizard.access.${c}`)}</span>
                <span id={`${id}-${c}`} className="text-body-medium" data-access-reason={blocked ? mailBlock : undefined}>
                  {blocked ? t(`personWizard.access.mailBlocked.${mailBlock}`) : t(`personWizard.access.${c}Text`)}
                </span>
              </span>
            </label>
          );
        })}
      </fieldset>
    </div>
  );
}
