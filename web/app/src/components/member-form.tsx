import { useCallback, useEffect, useId, useRef, useState, type FormEvent, type RefObject } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { TextField } from '@/components/text-field';
import { ApiError } from '@/lib/auth';
import { FIELD_NAMES, type MemberInput } from '@/lib/members';
import { useApiError, type ApiProblem } from '@/lib/use-api-error';

type Field = keyof MemberInput | 'leftOn';
/** Field → error code of the API (required, too_long, invalid_chars, …). */
export type FieldErrors = Partial<Record<Field, string>>;

/** What a submit handler reports back to the form. */
export type SubmitResult = { fields?: FieldErrors; message?: string } | void;

/** Maps the API's field codes ({"family_name": "invalid_chars"}) to form fields. */
export function fieldErrors(apiFields: Record<string, string>): FieldErrors {
  const out: FieldErrors = {};
  for (const [name, code] of Object.entries(apiFields)) {
    const field = FIELD_NAMES[name as keyof typeof FIELD_NAMES];
    if (field) out[field] = code;
  }
  return out;
}

/**
 * Turns a failed save into what the form shows: field errors, or one message.
 * The message comes from i18n and never repeats the input.
 */
export function useSubmitError(): (err: unknown) => { problem: ApiProblem; result: SubmitResult } {
  const { t } = useTranslation();
  const handleError = useApiError();
  return useCallback(
    (err: unknown) => {
      const problem = handleError(err);
      switch (problem) {
        case 'invalid':
          return {
            problem,
            result: {
              fields: fieldErrors(err instanceof ApiError ? err.fields : {}),
              message: t('members.form.checkFields'),
            },
          };
        case 'forbidden':
          return { problem, result: { message: t('members.form.forbidden') } };
        case 'notFound':
          return { problem, result: { message: t('members.notFound.title') } };
        case 'unauthenticated':
          return { problem, result: undefined };
        case 'error':
          return { problem, result: { message: t('members.form.error') } };
      }
    },
    [handleError, t],
  );
}

function useFieldErrorText() {
  const { t } = useTranslation();
  return (code: string | undefined) =>
    code ? t(`members.fieldErrors.${code}`, t('members.fieldErrors.unknown')) : undefined;
}

/** Moves the focus to the first invalid field after the errors were rendered. */
function useFocusFirstInvalid(form: RefObject<HTMLElement | null>) {
  const [request, setRequest] = useState(0);
  useEffect(() => {
    if (request > 0) form.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [request, form]);
  return () => setRequest((n) => n + 1);
}

const nameProps = {
  // The browser must neither suggest the admin's own name nor store members' names.
  autoComplete: 'off',
  // Enhanced spell checkers send the text to a cloud service.
  spellCheck: false,
  required: true,
} as const;

interface MemberFormProps {
  initial: MemberInput;
  submitLabel: string;
  /** Edit mode: saving is only possible after a change. */
  requireChange?: boolean;
  /** Where "Cancel" leads. */
  cancelTo: string;
  onSubmit: (values: MemberInput) => Promise<SubmitResult>;
}

/** Given name, family name and joining date; shared by "new" and "edit". */
export function MemberForm({ initial, submitLabel, requireChange, cancelTo, onSubmit }: MemberFormProps) {
  const { t } = useTranslation();
  const errorText = useFieldErrorText();
  const formRef = useRef<HTMLFormElement>(null);
  const focusFirstInvalid = useFocusFirstInvalid(formRef);
  const [values, setValues] = useState(initial);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);

  // A saved change becomes the new starting point.
  useEffect(() => {
    setValues(initial);
  }, [initial]);

  const changed = (Object.keys(initial) as (keyof MemberInput)[]).some((k) => values[k] !== initial[k]);
  const unchanged = Boolean(requireChange && !changed);

  function set(field: keyof MemberInput, value: string) {
    setValues((v) => ({ ...v, [field]: value }));
    if (errors[field]) setErrors((e) => ({ ...e, [field]: undefined }));
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || unchanged) return;
    const missing: FieldErrors = {};
    if (!values.givenName.trim()) missing.givenName = 'required';
    if (!values.familyName.trim()) missing.familyName = 'required';
    if (!values.joinedOn) missing.joinedOn = 'required';
    if (Object.keys(missing).length > 0) {
      setErrors(missing);
      setMessage(t('members.form.checkFields'));
      focusFirstInvalid();
      return;
    }
    setBusy(true);
    setMessage('');
    try {
      const result = await onSubmit(values);
      if (result?.fields && Object.keys(result.fields).length > 0) {
        setErrors(result.fields);
        focusFirstInvalid();
      } else {
        setErrors({});
      }
      setMessage(result?.message ?? '');
    } finally {
      setBusy(false);
    }
  }

  return (
    <form ref={formRef} noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
      <TextField
        label={t('members.form.givenName')}
        name="given_name"
        error={errorText(errors.givenName)}
        value={values.givenName}
        onChange={(e) => set('givenName', e.target.value)}
        {...nameProps}
      />
      <TextField
        label={t('members.form.familyName')}
        name="family_name"
        error={errorText(errors.familyName)}
        value={values.familyName}
        onChange={(e) => set('familyName', e.target.value)}
        {...nameProps}
      />
      <TextField
        label={t('members.form.joinedOn')}
        name="joined_on"
        type="date"
        required
        error={errorText(errors.joinedOn)}
        value={values.joinedOn}
        onChange={(e) => set('joinedOn', e.target.value)}
        className="medium:max-w-xs"
      />
      {/* empty:sr-only, not empty:hidden: a live region with display:none is not in the
          accessibility tree, and some screen readers miss text that appears together with it. */}
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:sr-only">
        {message}
      </div>
      <div className="flex flex-wrap gap-2">
        {/* aria-disabled instead of disabled: the button keeps the focus after saving. */}
        <Button
          type="submit"
          aria-disabled={busy || unchanged || undefined}
          className={cn(unchanged && 'opacity-38')}
        >
          {submitLabel}
        </Button>
        <Button asChild variant="ghost">
          <Link to={cancelTo}>{t('members.form.cancel')}</Link>
        </Button>
      </div>
    </form>
  );
}

interface LeaveSectionProps {
  /** Current leaving date, if any. */
  leftOn: string | null;
  onLeave: (leftOn: string) => Promise<SubmitResult>;
}

/**
 * Records or changes the leaving date. The hint about the automatic erasure
 * stands before the button, so it is read before confirming.
 */
export function LeaveSection({ leftOn, onLeave }: LeaveSectionProps) {
  const { t } = useTranslation();
  const errorText = useFieldErrorText();
  const titleId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const focusFirstInvalid = useFocusFirstInvalid(formRef);
  const [date, setDate] = useState(leftOn ?? '');
  const [error, setError] = useState<string>();
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    setDate(leftOn ?? '');
  }, [leftOn]);

  const unchanged = leftOn !== null && date === leftOn;

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || unchanged) return;
    if (!date) {
      setError('required');
      focusFirstInvalid();
      return;
    }
    setBusy(true);
    setMessage('');
    try {
      const result = await onLeave(date);
      setError(result?.fields?.leftOn);
      if (result?.fields?.leftOn) focusFirstInvalid();
      setMessage(result?.message ?? '');
    } finally {
      setBusy(false);
    }
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4 rounded-large bg-surface-container-low p-4">
      <h2 id={titleId} className="text-title-large">
        {t('members.leave.title')}
      </h2>
      <form ref={formRef} noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        <TextField
          label={t('members.leave.date')}
          name="left_on"
          type="date"
          required
          error={errorText(error)}
          value={date}
          onChange={(e) => {
            setDate(e.target.value);
            setError(undefined);
          }}
          className="medium:max-w-xs"
        />
        <p className="text-body-medium text-on-surface-variant">{t('members.leave.hint')}</p>
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:sr-only">
          {message}
        </div>
        <div>
          <Button
            type="submit"
            variant="outline"
            aria-disabled={busy || unchanged || undefined}
            className={cn(unchanged && 'opacity-38')}
          >
            {leftOn ? t('members.leave.change') : t('members.leave.submit')}
          </Button>
        </div>
      </form>
    </section>
  );
}
