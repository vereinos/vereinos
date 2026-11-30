import { CircleCheck, CircleSlash, TriangleAlert } from 'lucide-react';
import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { keys, useChange } from '@/api/hooks';
import { api } from '@/lib/api';
import { useOnline } from '@/lib/online';
import { useReturnFocus } from '@/lib/return-focus';
import type { Settings } from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { HelpLink } from './page';
import { DEFAULT_ROLE } from './settings-form';
import { ChangeError } from './states';

/**
 * The switch of four eyes (F4d) under "Einrichten": state, what it does,
 * the warning about a second person (always shown) and "Einschalten" or
 * "Ausschalten", each after a question. PUT /api/settings needs
 * small_business and resets a missing notify_role to the default, so the
 * body repeats both as loaded; only four_eyes changes. onDone gets the
 * message.
 */
export function FourEyesCard({ settings, onDone }: { settings: Settings; onDone: (message: string) => void }) {
  const { t } = useTranslation();
  const online = useOnline();
  const focus = useReturnFocus();
  const heading = useRef<HTMLHeadingElement>(null);
  const [asking, setAsking] = useState(false);
  const on = settings.four_eyes;
  const save = useChange(
    (next: boolean) =>
      api.putSettings({
        small_business: settings.small_business,
        notify_role: settings.notify_role === DEFAULT_ROLE ? null : settings.notify_role,
        four_eyes: next,
      }),
    [keys.settings, keys.me],
  );
  const close = () => {
    setAsking(false);
    save.reset();
    focus.restore(() => heading.current);
  };
  const send = () => {
    if (save.isPending) return;
    save.mutate(!on, {
      onSuccess: () => {
        setAsking(false);
        onDone(t(on ? 'settings.fourEyes.offDone' : 'settings.fourEyes.onDone'));
        focus.restore(() => heading.current);
      },
    });
  };
  const verb = on ? 'off' : 'on';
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
      <p className="text-body-medium text-on-surface-variant">{t('settings.fourEyes.text')}</p>
      <Alert>
        <TriangleAlert aria-hidden="true" />
        <AlertDescription>{t('settings.fourEyes.warning')}</AlertDescription>
      </Alert>
      <Button
        variant={on ? 'outline' : 'default'}
        className="self-start"
        disabled={!online}
        onClick={(e) => {
          focus.remember(e.currentTarget);
          save.reset();
          setAsking(true);
        }}
      >
        {t(on ? 'settings.fourEyes.turnOff' : 'settings.fourEyes.turnOn')}
      </Button>
      <ConfirmDialog
        open={asking}
        title={t(`settings.fourEyes.${verb}Title`)}
        text={t(`settings.fourEyes.${verb}Text`)}
        confirm={t(on ? 'settings.fourEyes.turnOff' : 'settings.fourEyes.turnOn')}
        tone="default"
        busy={save.isPending}
        hold
        onCancel={close}
        onConfirm={send}
      >
        {save.error !== null && (
          <div className="mb-4">
            <ChangeError error={save.error} />
          </div>
        )}
      </ConfirmDialog>
    </section>
  );
}
