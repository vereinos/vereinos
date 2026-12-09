import { useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { wrapButtonClass } from '@/components/wrap-button';
import { MEMBERS_PATH } from '@/lib/members';
import { clearDraft, readDraft } from '@/lib/person-wizard';

/** Router state of the link that continues a draft of the assistant "Person einrichten". */
export const RESUME_STATE = { resume: true } as const;

/** "Continue setting up <given name>" with "Discard", while this tab holds a draft. */
export function ResumeNotice() {
  const { t } = useTranslation();
  const [draft, setDraft] = useState(readDraft);
  if (!draft) return null;
  const name = draft.givenName.trim();
  return (
    <div role="note" className="flex flex-wrap items-center gap-2 rounded-large bg-secondary-container p-4 text-on-secondary-container" data-person-draft="">
      <Button asChild className={wrapButtonClass}>
        <Link to={`${MEMBERS_PATH}/neu`} state={RESUME_STATE}>
          {name ? t('personWizard.resume.text', { name }) : t('personWizard.resume.textNoName')}
        </Link>
      </Button>
      <Button
        variant="ghost"
        className={wrapButtonClass}
        onClick={() => {
          clearDraft();
          setDraft(null);
        }}
      >
        {t('personWizard.resume.discard')}
      </Button>
    </div>
  );
}
