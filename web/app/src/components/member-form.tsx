import { useCallback, useEffect, useId, useMemo, useRef, useState, type FormEvent, type ReactNode, type RefObject } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Select } from '@vereinos/ui/components/select';
import { Dialog } from '@/components/dialog';
import { Hint } from '@/components/hint';
import { TextField } from '@/components/text-field';
import { ApiError } from '@/lib/auth';
import { countryOptions } from '@/lib/countries';
import { isDetailField, type DetailField, type Details } from '@/lib/member-fields';
import { FIELD_NAMES, formatDate, today, type MemberInput, type MemberStatus } from '@/lib/members';
import { useApiError, type ApiProblem } from '@/lib/use-api-error';

type Field = Exclude<keyof MemberInput, 'details'> | 'leftOn' | DetailField | DepartmentField;
/** The department of a new member and its fee type. */
export type DepartmentField = 'departmentId' | 'feeTypeId';
/** Field → error code of the API (required, too_long, invalid_chars, …). */
export type FieldErrors = Partial<Record<Field, string>>;

/** What a submit handler reports back to the form. */
export type SubmitResult = { fields?: FieldErrors; message?: string } | void;

/** Maps the API's field codes ({"family_name": "invalid_chars"}) to form fields. */
export function fieldErrors(apiFields: Record<string, string>): FieldErrors {
  const out: FieldErrors = {};
  for (const [name, code] of Object.entries(apiFields)) {
    const field = isDetailField(name) ? name : FIELD_NAMES[name as keyof typeof FIELD_NAMES];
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
  return (code: string | undefined, field?: DetailField) => {
    if (!code) return undefined;
    const general = t(`members.fieldErrors.${code}`, t('members.fieldErrors.unknown'));
    // The optional fields have their own rules, so their texts say them.
    return field ? t(`memberFields.errors.${field}.${code}`, general) : general;
  };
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
  /** Optional fields to show after the joining date, in this order. */
  detailFields?: readonly DetailField[];
  /**
   * Department and fee type of a new member, with their errors: after the
   * names (first) or after the further fields. clear drops an error on change.
   */
  departments?: {
    first: boolean;
    render: (errors: FieldErrors, clear: (field: DepartmentField) => void) => ReactNode;
  };
  /** Field errors found before sending, besides the required names and date. */
  validate?: () => FieldErrors;
}

/** Given name, family name and joining date; shared by "new" and "edit". */
export function MemberForm({
  initial,
  submitLabel,
  requireChange,
  cancelTo,
  onSubmit,
  detailFields = [],
  departments,
  validate,
}: MemberFormProps) {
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

  const changed =
    (['givenName', 'familyName', 'joinedOn'] as const).some((k) => values[k] !== initial[k]) ||
    detailFields.some((f) => (values.details?.[f] ?? '') !== (initial.details?.[f] ?? ''));
  const unchanged = Boolean(requireChange && !changed);

  function set(field: Exclude<keyof MemberInput, 'details'>, value: string) {
    setValues((v) => ({ ...v, [field]: value }));
    if (errors[field]) setErrors((e) => ({ ...e, [field]: undefined }));
  }

  function setDetail(field: DetailField, value: string) {
    setValues((v) => ({ ...v, details: { ...v.details, [field]: value } }));
    if (errors[field]) setErrors((e) => ({ ...e, [field]: undefined }));
  }

  const clear = (field: DepartmentField) => {
    if (errors[field]) setErrors((e) => ({ ...e, [field]: undefined }));
  };
  const departmentFields = departments?.render(errors, clear);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || unchanged) return;
    const missing: FieldErrors = validate?.() ?? {};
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
      // Only the fields of the form go to the core; others are off for this account.
      const details: Details = {};
      for (const f of detailFields) details[f] = values.details?.[f] ?? '';
      const result = await onSubmit({ ...values, details });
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
      {departments?.first && departmentFields}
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
      {detailFields.map((f) => (
        <DetailInput
          key={f}
          field={f}
          value={values.details?.[f] ?? ''}
          error={errorText(errors[f], f)}
          onChange={(v) => setDetail(f, v)}
        />
      ))}
      {departments && !departments.first && departmentFields}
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

/** Input attributes per optional field; none suggests or stores values in the browser. */
const DETAIL_INPUTS: Record<Exclude<DetailField, 'country'>, { type?: string; inputMode?: 'email' | 'tel' | 'numeric'; narrow?: boolean }> = {
  member_number: { narrow: true },
  email: { type: 'email', inputMode: 'email' },
  phone: { type: 'tel', inputMode: 'tel', narrow: true },
  street: {},
  postal_code: { narrow: true },
  city: {},
  birth_date: { type: 'date', narrow: true },
};

/** One optional field of the member form; the country is a select. */
function DetailInput({
  field,
  value,
  error,
  onChange,
}: {
  field: DetailField;
  value: string;
  error?: string;
  onChange: (v: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const options = useMemo(() => (field === 'country' ? countryOptions(i18n.language) : []), [field, i18n.language]);
  const label = t(`memberFields.label.${field}`);
  if (field === 'country') {
    return (
      <div className="flex flex-col gap-1 medium:max-w-md">
        <label htmlFor={id} className="text-body-medium text-on-surface-variant">
          {label}
        </label>
        <Select
          id={id}
          name={field}
          value={value}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
          onChange={(e) => onChange(e.target.value)}
        >
          <option value="">{t('memberFields.noCountry')}</option>
          {/* A stored code the list does not know stays selectable. */}
          {value && !options.some((o) => o.code === value) && <option value={value}>{value}</option>}
          {options.map((o) => (
            <option key={o.code} value={o.code}>
              {o.name}
            </option>
          ))}
        </Select>
        {error && (
          <p id={`${id}-error`} className="text-body-small text-error">
            {error}
          </p>
        )}
      </div>
    );
  }
  const input = DETAIL_INPUTS[field];
  return (
    <TextField
      label={label}
      name={field}
      type={input.type ?? 'text'}
      inputMode={input.inputMode}
      max={field === 'birth_date' ? today() : undefined}
      autoComplete="off"
      spellCheck={false}
      error={error}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      className={cn(input.narrow && 'medium:max-w-xs')}
    />
  );
}

interface LeaveSectionProps {
  /** Current leaving date, if any. */
  leftOn: string | null;
  status: MemberStatus;
  onLeave: (leftOn: string) => Promise<SubmitResult>;
  /**
   * Removes a leaving date that lies ahead; offered only while the member is
   * active. Resolves once leftOn and status show the result.
   */
  onCancelLeave?: () => Promise<SubmitResult>;
  /**
   * The member has an account, as far as the person may see accounts;
   * undefined while that is still loading. Until then the leaving cannot be
   * cancelled, so the question always names the account if there is one.
   */
  hasAccount: boolean | undefined;
}

/**
 * Records, changes or (before the leaving day) cancels the leaving date. The
 * hint about the automatic erasure stands before the button, so it is read
 * before confirming.
 */
export function LeaveSection({ leftOn, status, onLeave, onCancelLeave, hasAccount }: LeaveSectionProps) {
  const { t, i18n } = useTranslation();
  const errorText = useFieldErrorText();
  const titleId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const focusFirstInvalid = useFocusFirstInvalid(formRef);
  const [date, setDate] = useState(leftOn ?? '');
  const [error, setError] = useState<string>();
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [refocus, setRefocus] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    setDate(leftOn ?? '');
  }, [leftOn]);

  const unchanged = leftOn !== null && date === leftOn;
  const cancellable = leftOn !== null && status === 'active' && onCancelLeave !== undefined;
  const cancelBlocked = busy || hasAccount === undefined;

  // The button that had the focus is gone once the leaving is cancelled or
  // has taken effect; the section keeps the focus. onCancelLeave resolves
  // only once the member shown is up to date (also after 409 member_left).
  useEffect(() => {
    if (!refocus) return;
    setRefocus(false);
    if (!cancellable) heading.current?.focus();
  }, [refocus, cancellable]);

  async function cancelLeave() {
    if (busy || !onCancelLeave) return;
    setConfirming(false);
    setBusy(true);
    setMessage('');
    try {
      const result = await onCancelLeave();
      setError(undefined);
      setMessage(result?.message ?? '');
    } finally {
      setBusy(false);
      setRefocus(true);
    }
  }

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
      <h2 ref={heading} id={titleId} tabIndex={-1} className="text-title-large focus:outline-hidden">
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
        <div className="flex flex-wrap gap-2">
          <Hint name="members.leave">
            <Button
              type="submit"
              variant="outline"
              aria-disabled={busy || unchanged || undefined}
              className={cn(unchanged && 'opacity-38')}
            >
              {leftOn ? t('members.leave.change') : t('members.leave.submit')}
            </Button>
          </Hint>
          {cancellable && (
            <Hint name="members.cancelLeave">
              <Button
                type="button"
                variant="ghost"
                aria-disabled={cancelBlocked || undefined}
                onClick={() => {
                  if (!cancelBlocked) setConfirming(true);
                }}
              >
                {t('members.leave.cancel')}
              </Button>
            </Hint>
          )}
        </div>
      </form>
      <CancelLeaveDialog
        leftOn={confirming && leftOn ? formatDate(leftOn, i18n.language) : null}
        hasAccount={hasAccount === true}
        onClose={() => setConfirming(false)}
        onConfirm={() => void cancelLeave()}
      />
    </section>
  );
}

/** Asks before a leaving date is removed and names the result; Cancel has the focus. */
function CancelLeaveDialog({
  leftOn,
  hasAccount,
  onClose,
  onConfirm,
}: {
  /** The formatted leaving date while the dialog is open, null otherwise. */
  leftOn: string | null;
  hasAccount: boolean;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  const cancel = useRef<HTMLButtonElement>(null);
  const isOpen = leftOn !== null;

  // Runs after Dialog has focused its heading (child effects run first).
  useEffect(() => {
    if (isOpen) cancel.current?.focus();
  }, [isOpen]);

  return (
    <Dialog open={isOpen} title={t('members.leave.cancelTitle')} onClose={onClose}>
      {isOpen && (
        <>
          <p className="text-body-medium">
            {t(hasAccount ? 'members.leave.cancelTextAccount' : 'members.leave.cancelText', { date: leftOn })}
          </p>
          <div className="flex flex-wrap justify-end gap-2">
            <Button ref={cancel} variant="ghost" onClick={onClose}>
              {t('auth.cancel')}
            </Button>
            <Button onClick={onConfirm}>{t('members.leave.cancelConfirm')}</Button>
          </div>
        </>
      )}
    </Dialog>
  );
}
