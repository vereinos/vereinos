import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import { TextField } from '@/components/text-field';
import { ACCESS_CHOICES, type AccessChoice } from '@/lib/person-wizard';
import { cardClass, choiceInputClass, noteClass } from './card';

/**
 * Why mail is not offered: the core's reason, the club keeps no email
 * addresses, or the status is still loading or could not be loaded.
 */
export type MailBlock = 'not_configured' | 'password_missing' | 'no_address' | 'no_email_field' | 'unknown' | 'loading' | null;

/**
 * Step 4 "Zugang?": an invitation by mail, a link, or no access yet.
 * Nothing is chosen at first; "Weiter" waits for a choice (the page
 * checks). For a person not created yet, mail asks for the address here.
 */
export function StepAccess({
  choice,
  mailBlock,
  askEmail,
  email,
  emailError,
  rolesWithout,
  choices = ACCESS_CHOICES,
  onChange,
  onEmail,
}: {
  choice: AccessChoice | null;
  mailBlock: MailBlock;
  /** The person has no address yet: mail asks for one. */
  askEmail: boolean;
  email: string;
  emailError?: string;
  /** With "none": the roles chosen in step 3 that are then not given; '' if none. */
  rolesWithout: string;
  /** The ways offered; a new invitation for an invited person offers no "none". */
  choices?: readonly AccessChoice[];
  onChange: (c: AccessChoice) => void;
  onEmail: (email: string) => void;
}) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <div className="flex flex-col gap-4">
      <p role="note" className={noteClass}>
        {t('people.access.rolesNeedAccess')} {t('people.access.meaning')}
      </p>
      <fieldset className="flex flex-col gap-3" data-wizard-access="">
        <legend className="sr-only">{t('personWizard.access.title')}</legend>
        {choices.map((c) => {
          const blocked = c === 'mail' && mailBlock !== null;
          return (
            <div key={c} className="flex flex-col gap-2">
              <label className={cardClass(choice === c, blocked)} data-access-card={c}>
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
              {c === 'mail' && choice === 'mail' && askEmail && (
                <div className="pl-4" data-access-email="">
                  <TextField
                    label={t('personWizard.access.email')}
                    hint={t('personWizard.access.emailHint')}
                    name="email"
                    type="email"
                    inputMode="email"
                    // The browser must neither suggest the admin's own address nor store members' ones.
                    autoComplete="off"
                    spellCheck={false}
                    required
                    maxLength={254}
                    value={email}
                    error={emailError}
                    onChange={(e) => onEmail(e.target.value)}
                  />
                </div>
              )}
              {c === 'none' && choice === 'none' && rolesWithout && (
                <p role="note" className={noteClass} data-access-roles-dropped="">
                  {t('personWizard.rolesWithoutAccess', { roles: rolesWithout })}
                </p>
              )}
            </div>
          );
        })}
      </fieldset>
    </div>
  );
}
