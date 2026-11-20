import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { fieldErrors, type FieldErrors } from '@/components/member-form';
import { TextField } from '@/components/text-field';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { createSelfMember, type MemberInput } from '@/lib/members';
import { useApiError } from '@/lib/use-api-error';

const switchRow = 'flex min-h-12 cursor-pointer items-center justify-between gap-3 rounded-small px-2 hover:bg-on-surface/8';

const nameProps = {
  // The browser must not store names, and enhanced spell checkers send the text away.
  autoComplete: 'off',
  spellCheck: false,
  required: true,
} as const;

/** Given and family name from a display name, split at its last space. */
export function splitName(displayName: string): { givenName: string; familyName: string } {
  const name = displayName.trim();
  const at = name.lastIndexOf(' ');
  if (at < 0) return { givenName: name, familyName: '' };
  return { givenName: name.slice(0, at).trim(), familyName: name.slice(at + 1) };
}

export interface MemberStep {
  /** "I am a member of the club myself"; off by default. */
  on: boolean;
  setOn: (on: boolean) => void;
  values: MemberInput;
  set: (field: Exclude<keyof MemberInput, 'details'>, value: string) => void;
  errors: FieldErrors;
  message: string;
  busy: boolean;
  /**
   * "Next" of the step: with the switch off it does nothing; on, it checks
   * the fields and creates the member for the own account (POST
   * /members/self). True: go on to the next step.
   */
  submit: () => Promise<boolean>;
}

/** State of the wizard step "You in the club"; the names start from displayName. */
export function useMemberStep(displayName: string): MemberStep {
  const { t } = useTranslation();
  const { refresh } = useAuth();
  const onError = useApiError();
  const [on, setOn] = useState(false);
  const [values, setValues] = useState<MemberInput>(() => ({ ...splitName(displayName), joinedOn: '' }));
  const [errors, setErrors] = useState<FieldErrors>({});
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);

  function set(field: Exclude<keyof MemberInput, 'details'>, value: string) {
    setValues((v) => ({ ...v, [field]: value }));
    if (errors[field]) setErrors((e) => ({ ...e, [field]: undefined }));
  }

  async function submit(): Promise<boolean> {
    if (busy) return false;
    setMessage('');
    if (!on) return true;
    const missing: FieldErrors = {};
    if (!values.givenName.trim()) missing.givenName = 'required';
    if (!values.familyName.trim()) missing.familyName = 'required';
    if (!values.joinedOn) missing.joinedOn = 'required';
    if (Object.keys(missing).length > 0) {
      setErrors(missing);
      setMessage(t('clubWizard.member.checkFields'));
      return false;
    }
    setBusy(true);
    try {
      await createSelfMember({ givenName: values.givenName.trim(), familyName: values.familyName.trim(), joinedOn: values.joinedOn });
      setErrors({});
      await refresh();
      return true;
    } catch (err) {
      if (err instanceof ApiError && err.status === 409 && err.code === 'account_has_member') {
        // Bound meanwhile (another tab): the step then only says so.
        await refresh();
        setMessage(t('clubWizard.member.alreadyLinked'));
        return false;
      }
      const problem = onError(err);
      if (problem === 'invalid' && err instanceof ApiError) {
        setErrors(fieldErrors(err.fields));
        setMessage(t('clubWizard.member.checkFields'));
      } else if (problem === 'forbidden') {
        setMessage(t('clubWizard.member.forbidden'));
      } else if (problem !== 'unauthenticated') {
        setMessage(t('clubWizard.error'));
      }
      return false;
    } finally {
      setBusy(false);
    }
  }

  return { on, setOn, values, set, errors, message, busy, submit };
}

/**
 * The fields of the step "You in the club": a switch, off by default, and
 * with it on given name, family name and joining date. With linked the
 * account belongs to a member already and the step only says so.
 */
export function MemberStepFields({ step, linked }: { step: MemberStep; linked: boolean }) {
  const { t } = useTranslation();
  const ref = useRef<HTMLDivElement>(null);
  const errorText = (code: string | undefined) =>
    code ? t(`members.fieldErrors.${code}`, t('members.fieldErrors.unknown')) : undefined;

  // After a failed "Next" the focus goes to the first marked field.
  useEffect(() => {
    if (Object.values(step.errors).some(Boolean)) ref.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [step.errors]);

  if (linked) {
    return <p className="rounded-large bg-surface-container-low p-4 text-body-large">{t('clubWizard.member.linked')}</p>;
  }
  return (
    <div ref={ref} className="flex flex-col gap-4">
      <label className={switchRow}>
        <span className="text-body-large">{t('clubWizard.member.switch')}</span>
        <input
          type="checkbox"
          role="switch"
          name="self_member"
          checked={step.on}
          onChange={(e) => step.setOn(e.target.checked)}
          className="size-5 shrink-0 accent-primary"
        />
      </label>
      {step.on && (
        <>
          <TextField
            label={t('members.form.givenName')}
            name="given_name"
            error={errorText(step.errors.givenName)}
            value={step.values.givenName}
            onChange={(e) => step.set('givenName', e.target.value)}
            {...nameProps}
          />
          <TextField
            label={t('members.form.familyName')}
            name="family_name"
            error={errorText(step.errors.familyName)}
            value={step.values.familyName}
            onChange={(e) => step.set('familyName', e.target.value)}
            {...nameProps}
          />
          <TextField
            label={t('members.form.joinedOn')}
            name="joined_on"
            type="date"
            required
            error={errorText(step.errors.joinedOn)}
            value={step.values.joinedOn}
            onChange={(e) => step.set('joinedOn', e.target.value)}
            className="medium:max-w-xs"
          />
          <p className="text-body-medium text-on-surface-variant">{t('clubWizard.member.consequences')}</p>
        </>
      )}
    </div>
  );
}
