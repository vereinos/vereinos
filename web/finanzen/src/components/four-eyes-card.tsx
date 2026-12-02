import { CircleCheck, CircleSlash, Hourglass, TriangleAlert } from 'lucide-react';
import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { keys, useChange, usePendingApprovals } from '@/api/hooks';
import { api } from '@/lib/api';
import { noticeKey, useApprovalNotice } from '@/lib/approval-notice';
import { useOnline } from '@/lib/online';
import { useReturnFocus } from '@/lib/return-focus';
import { ACTION_FOUR_EYES_OFF, type Settings } from '@/types';
import { Check } from './check';
import { ConfirmDialog } from './confirm-dialog';
import { HelpLink } from './page';
import { DEFAULT_ROLE } from './settings-form';
import { ChangeError } from './states';

/**
 * The switch of four eyes (F4d) under "Einrichten": state, an open request
 * to switch off on top, the warning about a second person with the way to
 * give one the right (always shown, before switching on too), who confirms
 * what, and "Einschalten" or "Ausschalten", each after a question.
 * Switching on takes effect at once, but only after ticking that nobody
 * can switch it off alone; switching off is an approval FOUR_EYES_OFF
 * (202) another person confirms. While one is open (GET
 * /api/approvals?state=PENDING, or the 202 just answered) the card shows
 * that instead of the button, with a link to "Freigaben". PUT
 * /api/settings needs small_business and resets a missing notify_role to
 * the default, so the body repeats both as loaded; only four_eyes
 * changes. onDone gets the message and whether it waits for approval.
 */
export function FourEyesCard({ settings, onDone }: { settings: Settings; onDone: (message: string, waiting: boolean) => void }) {
  const { t } = useTranslation();
  const online = useOnline();
  const focus = useReturnFocus();
  const heading = useRef<HTMLHeadingElement>(null);
  const [asking, setAsking] = useState(false);
  const [requested, setRequested] = useState(false);
  const [understood, setUnderstood] = useState(false);
  const on = settings.four_eyes;
  const notice = useApprovalNotice();
  const pending = usePendingApprovals(on);
  const waiting = on && (requested || (pending.data ?? []).some((a) => a.action === ACTION_FOUR_EYES_OFF));
  const save = useChange(
    (next: boolean) =>
      api.putSettings({
        small_business: settings.small_business,
        notify_role: settings.notify_role === DEFAULT_ROLE ? null : settings.notify_role,
        four_eyes: next,
      }),
    [keys.settings, keys.me, keys.approvals],
  );
  const close = () => {
    setAsking(false);
    save.reset();
    focus.restore(() => heading.current);
  };
  const send = () => {
    if (save.isPending) return;
    save.mutate(!on, {
      onSuccess: (result) => {
        setAsking(false);
        const asked = 'approval' in result;
        setRequested(asked);
        onDone(
          asked ? t('settings.fourEyes.offRequested', { notice: t(noticeKey(result.notified)) }) : t(on ? 'settings.fourEyes.offDone' : 'settings.fourEyes.onDone'),
          asked,
        );
        focus.restore(() => heading.current);
      },
    });
  };
  const verb = on ? 'off' : 'on';
  const who = (['reverse', 'closeYear', 'cashBox', 'accounts', 'count', 'notifyRole', 'off'] as const).map((k) => [t(`settings.fourEyes.who.${k}`), t(`settings.fourEyes.who.${k}Rights`)] as const);
  return (
    <section aria-labelledby="four-eyes-title" className="bg-surface-container-low border-outline-variant flex flex-col gap-3 rounded-medium border p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="four-eyes-title" ref={heading} tabIndex={-1} className="text-title-large outline-none">
          {t('settings.fourEyes.title')}
        </h2>
        <HelpLink href="/hilfe/finanzen-einrichten#vier-augen" />
      </div>
      <p className="text-body-large flex items-center gap-2">
        {on ? <CircleCheck aria-hidden="true" className="text-primary size-5 shrink-0" /> : <CircleSlash aria-hidden="true" className="text-on-surface-variant size-5 shrink-0" />}
        <span>
          {t('settings.fourEyes.state')}: <strong>{t(on ? 'settings.fourEyes.on' : 'settings.fourEyes.off')}</strong>
        </span>
      </p>
      {waiting && (
        <div className="flex flex-col items-start gap-2">
          <p className="text-body-medium flex items-start gap-2">
            <Hourglass aria-hidden="true" className="text-tertiary mt-0.5 size-5 shrink-0" />
            <span>{t('settings.fourEyes.waiting', { notice })}</span>
          </p>
          <Button asChild variant="outline">
            <Link to="/approvals">{t('settings.fourEyes.toApprovals')}</Link>
          </Button>
        </div>
      )}
      <Alert>
        <TriangleAlert aria-hidden="true" />
        <AlertDescription className="flex min-w-0 flex-col items-start gap-2">
          <p>{t('settings.fourEyes.warning')}</p>
          <p>{t('settings.fourEyes.how')}</p>
          <HelpLink href="/hilfe/rollen" label={t('settings.fourEyes.rolesHelp')} className="-ms-3" />
        </AlertDescription>
      </Alert>
      <div className="flex flex-col gap-1">
        <h3 className="text-title-small">{t('settings.fourEyes.whoTitle')}</h3>
        <dl className="text-body-medium flex flex-col gap-1">
          {who.map(([what, rights]) => (
            <div key={what} className="flex flex-wrap gap-x-2">
              <dt className="text-on-surface-variant">{what}:</dt>
              <dd>{rights}</dd>
            </div>
          ))}
        </dl>
        <p className="text-body-medium text-on-surface-variant">{t('settings.fourEyes.whoRead')}</p>
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('settings.fourEyes.text', { notice })}</p>
      {!waiting && (
        <Button
          variant={on ? 'outline' : 'default'}
          className="self-start"
          disabled={!online}
          onClick={(e) => {
            focus.remember(e.currentTarget);
            save.reset();
            setUnderstood(false);
            setAsking(true);
          }}
        >
          {t(on ? 'settings.fourEyes.turnOff' : 'settings.fourEyes.turnOn')}
        </Button>
      )}
      <ConfirmDialog
        open={asking}
        title={t(`settings.fourEyes.${verb}Title`)}
        text={t(`settings.fourEyes.${verb}Text`, { notice })}
        confirm={t(on ? 'settings.fourEyes.requestOff' : 'settings.fourEyes.onConfirm')}
        tone="default"
        busy={save.isPending}
        hold
        ready={on || understood}
        onCancel={close}
        onConfirm={send}
      >
        {!on && (
          <div className="mb-4 flex flex-col items-start gap-1">
            <p className="text-body-medium">{t('settings.fourEyes.onConsequence')}</p>
            <HelpLink href="/hilfe/rollen" label={t('settings.fourEyes.rolesHelp')} className="-ms-3" />
            <Check label={t('settings.fourEyes.onUnderstood')} checked={understood} onChange={setUnderstood} />
          </div>
        )}
        {save.error !== null && (
          <div className="mb-4">
            <ChangeError error={save.error} context="fourEyes" />
          </div>
        )}
      </ConfirmDialog>
    </section>
  );
}
