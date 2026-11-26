import { type FormEvent, type RefObject, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { keys, useChange } from '@/api/hooks';
import { api, ApiError } from '@/lib/api';
import { useOnline } from '@/lib/online';
import { ROLE } from '@/lib/setup';
import type { Settings, SettingsInput } from '@/types';
import { Field } from './field';
import { HelpLink } from './page';
import { ChangeError } from './states';
import { focusFirstError, YesNo } from './yes-no';

/** The role notified when notify_role is empty; the field shows it as placeholder (as in web/spenden). */
export const DEFAULT_ROLE = 'vorstand';

/** The body of PUT /api/settings: an empty role is the default role (null). */
export function settingsBody(smallBusiness: boolean, role: string): SettingsInput {
  const r = role.trim();
  return { small_business: smallBusiness, notify_role: r === '' ? null : r };
}

/** The form inside the setup wizard: no heading and no button of its own; "Weiter" submits it through formRef. */
export interface SettingsFormInWizard {
  formRef: RefObject<HTMLFormElement | null>;
  /** Told whenever the save starts or ends, to lock the buttons of the wizard. */
  onBusy: (busy: boolean) => void;
}

/**
 * The settings: small business (yes/no, with what it means) and the role
 * of the notifications. unknown_role stands at the field and takes the
 * focus; any other failure (core_unavailable, say) as a message. onDone
 * gets the message of the save.
 */
export function SettingsForm({ settings, onDone, wizard }: { settings: Settings; onDone: (message: string) => void; wizard?: SettingsFormInWizard }) {
  const { t } = useTranslation();
  const online = useOnline();
  const ownRef = useRef<HTMLFormElement>(null);
  const formRef = wizard?.formRef ?? ownRef;
  const [smallBusiness, setSmallBusiness] = useState(settings.small_business);
  const [role, setRole] = useState(settings.notify_role === DEFAULT_ROLE ? '' : settings.notify_role);
  const [roleError, setRoleError] = useState<string | undefined>();
  const save = useChange((body: SettingsInput) => api.putSettings(body), [keys.settings, keys.overview]);
  const roleUnknown = save.error instanceof ApiError && save.error.code === 'unknown_role';
  const onBusy = wizard?.onBusy;
  useEffect(() => onBusy?.(save.isPending), [onBusy, save.isPending]);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (save.isPending) return;
    const r = role.trim();
    const problem = r !== '' && !ROLE.test(r) ? t('settings.form.roleInvalid') : undefined;
    setRoleError(problem);
    if (problem) {
      focusFirstError(formRef.current);
      return;
    }
    save.mutate(settingsBody(smallBusiness, role), {
      onSuccess: () => onDone(t('settings.form.saved')),
      onError: (error) => {
        if (error instanceof ApiError && error.code === 'unknown_role') focusFirstError(formRef.current);
      },
    });
  };
  return (
    <form
      ref={formRef}
      noValidate
      onSubmit={submit}
      className="flex flex-col gap-4"
      aria-labelledby={wizard ? undefined : 'settings-title'}
      aria-label={wizard ? t('settings.form.title') : undefined}
    >
      {!wizard && (
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 id="settings-title" className="text-title-large">
            {t('settings.form.title')}
          </h2>
          <HelpLink href="/hilfe/finanzen-einrichten#einstellungen" />
        </div>
      )}
      <YesNo question={t('settings.form.smallBusiness')} hint={t('settings.form.smallBusinessHint')} value={smallBusiness} onChange={setSmallBusiness} />
      <Field label={t('settings.form.role')} hint={t('settings.form.roleHint', { role: DEFAULT_ROLE })} error={roleError ?? (roleUnknown ? t('error.code.unknown_role') : undefined)}>
        <Input
          value={role}
          placeholder={DEFAULT_ROLE}
          maxLength={32}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          onChange={(e) => {
            setRole(e.target.value);
            setRoleError(undefined);
          }}
        />
      </Field>
      {!roleUnknown && <ChangeError error={save.error} />}
      {wizard ? (
        // Enter in a field means "Weiter"; the visible buttons are those of the wizard.
        <button type="submit" hidden tabIndex={-1} aria-hidden="true" />
      ) : (
        <Button type="submit" className="self-start" disabled={save.isPending || !online}>
          {t('action.save')}
        </Button>
      )}
    </form>
  );
}
