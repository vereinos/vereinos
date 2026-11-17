import { useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { UserPlus } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { useAuth } from '@/lib/auth-context';
import { HELPERS_PATH, INVITE_WIZARD_KEY, loadChoice, saveChoice } from '@/lib/guests';
import type { HelpersState } from '@/pages/my-helpers';
import { wrapButtonClass } from './wrap-button';

/**
 * "Later" in the assistant "Invite a helper" leaves this card on the desk
 * until the person goes on or chooses "Not now".
 */
export function HelperInviteReminder() {
  const { t } = useTranslation();
  const { auth } = useAuth();
  const account = auth.state === 'ready' ? auth.status.account?.id : undefined;
  const [choice, setChoice] = useState(() => (account ? loadChoice(INVITE_WIZARD_KEY, account) : null));
  if (!account || choice !== 'later') return null;
  return (
    <section
      aria-labelledby="helper-invite-reminder"
      className="flex flex-col items-start gap-3 rounded-large bg-secondary-container p-4 text-on-secondary-container"
    >
      <h2 id="helper-invite-reminder" className="text-title-medium">
        {t('helpers.reminder.title')}
      </h2>
      <p className="text-body-large">{t('helpers.reminder.text')}</p>
      <div className="flex flex-wrap gap-2">
        <Link
          to={HELPERS_PATH}
          state={{ invite: true } satisfies HelpersState}
          className={cn(buttonVariants(), wrapButtonClass)}
        >
          <UserPlus aria-hidden="true" />
          {t('helpers.reminder.continue')}
        </Link>
        <Button
          variant="ghost"
          className={wrapButtonClass}
          onClick={() => {
            saveChoice(INVITE_WIZARD_KEY, account, 'notNow');
            setChoice('notNow');
          }}
        >
          {t('helpers.invite.notNow')}
        </Button>
      </div>
    </section>
  );
}
