import { useEffect, useId, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { wrapButtonClass } from '@/components/wrap-button';
import { RIGHT_CLUB_WRITE } from '@/lib/club';
import { grantsHave, useGrants } from '@/lib/grants-context';
import {
  getFieldsWizard,
  MEMBER_FIELDS_PATH,
  postponedThisSession,
  postponeThisSession,
  saveFieldsWizard,
  type FieldsWizardState,
} from '@/lib/member-fields';

/**
 * "Which details does your club need?" above the member list, for those who
 * may set the fields (core.club.write), while nobody set them up or chose
 * "Not now". "Later" hides it until the next sign-in.
 */
export function MemberFieldsHint() {
  const { t } = useTranslation();
  const grants = useGrants();
  const allowed = grantsHave(grants, RIGHT_CLUB_WRITE);
  const [state, setState] = useState<FieldsWizardState | null>(null);
  const [failed, setFailed] = useState(false);
  const titleId = useId();

  useEffect(() => {
    if (!allowed) return;
    const controller = new AbortController();
    getFieldsWizard(controller.signal).then(
      (s) => !controller.signal.aborted && setState(s),
      // Quietly without the hint: it is an offer, not a task.
      () => undefined,
    );
    return () => controller.abort();
  }, [allowed]);

  const show = allowed && (state === 'open' || (state === 'later' && !postponedThisSession()));
  if (!show) return null;

  function leave(next: 'later' | 'dismissed') {
    setFailed(false);
    if (next === 'later') postponeThisSession();
    saveFieldsWizard(next).then(
      (s) => setState(s),
      () => (next === 'later' ? setState('later') : setFailed(true)),
    );
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-3 rounded-large bg-secondary-container p-4 text-on-secondary-container">
      <h2 id={titleId} className="text-title-medium">
        {t('memberFields.hint.title')}
      </h2>
      <p className="text-body-medium">{t('memberFields.hint.text')}</p>
      {failed && (
        <p role="alert" className="text-body-medium">
          {t('memberFields.hint.failed')}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button asChild>
          <Link to={MEMBER_FIELDS_PATH} aria-describedby={titleId}>
            {t('memberFields.hint.setUp')}
          </Link>
        </Button>
        <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => leave('later')}>
          {t('memberFields.hint.later')}
        </Button>
        <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => leave('dismissed')}>
          {t('memberFields.hint.notNow')}
        </Button>
      </div>
    </section>
  );
}
