import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { TextField } from '@/components/text-field';
import { textLinkClass } from '@/components/text-link';
import { MEMBERS_PATH } from '@/lib/members';
import type { PersonDraft } from '@/lib/person-wizard';

export type WhoField = 'givenName' | 'familyName' | 'joinedOn' | 'number';
export type WhoErrors = Partial<Record<WhoField, string>>;

const nameProps = {
  // The browser must neither suggest the admin's own name nor store members' names.
  autoComplete: 'off',
  // Enhanced spell checkers send the text to a cloud service.
  spellCheck: false,
  required: true,
} as const;

/** Step 1 "Wer?": names, joining date and, if the club keeps one, the number. */
export function StepWho({
  draft,
  numberField,
  errors,
  onChange,
  onSearch,
}: {
  draft: PersonDraft;
  numberField: boolean;
  /** Field → text of its error. */
  errors: WhoErrors;
  onChange: (patch: Partial<PersonDraft>, field: WhoField) => void;
  /** Before the list opens: keeps the input as with "Später". */
  onSearch: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-4">
      <TextField
        label={t('members.form.givenName')}
        name="given_name"
        value={draft.givenName}
        error={errors.givenName}
        maxLength={100}
        onChange={(e) => onChange({ givenName: e.target.value }, 'givenName')}
        {...nameProps}
      />
      <TextField
        label={t('members.form.familyName')}
        name="family_name"
        value={draft.familyName}
        error={errors.familyName}
        maxLength={100}
        onChange={(e) => onChange({ familyName: e.target.value }, 'familyName')}
        {...nameProps}
      />
      <TextField
        label={t('members.form.joinedOn')}
        name="joined_on"
        type="date"
        required
        value={draft.joinedOn}
        error={errors.joinedOn}
        onChange={(e) => onChange({ joinedOn: e.target.value }, 'joinedOn')}
      />
      {numberField && (
        <TextField
          label={t('memberFields.label.member_number')}
          name="member_number"
          autoComplete="off"
          spellCheck={false}
          value={draft.number}
          error={errors.number}
          onChange={(e) => onChange({ number: e.target.value }, 'number')}
        />
      )}
      <Link to={MEMBERS_PATH} onClick={onSearch} className={`self-start ${textLinkClass}`} data-person-exists="">
        {t('personWizard.who.exists')}
      </Link>
    </div>
  );
}
