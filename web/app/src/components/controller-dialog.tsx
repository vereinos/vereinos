import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { CLUB_PATH } from '@/lib/admin';
import { ApiError } from '@/lib/auth';
import { putController, type ControllerDetails } from '@/lib/records';
import { useApiError } from '@/lib/use-api-error';
import { Dialog } from './dialog';
import { TextAreaField, TextField } from './text-field';
import { wrapButtonClass } from './wrap-button';

type Field = 'address' | 'representation' | 'contact' | 'dpoAppointed' | 'dpoContact';
type FieldErrors = Partial<Record<Field, string>>;

/** API field name → form field. */
const API_FIELDS: Record<string, Field> = {
  address: 'address',
  representation: 'representation',
  contact: 'contact',
  dpo_appointed: 'dpoAppointed',
  dpo_contact: 'dpoContact',
};

const optionClass =
  'flex min-h-12 cursor-pointer items-center gap-3 rounded-small px-3 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring';

// Names and contacts of persons: the browser neither suggests nor keeps them,
// and enhanced spell checkers would send them to a cloud service.
const personalProps = { autoComplete: 'off', spellCheck: false } as const;

interface ControllerDialogProps {
  open: boolean;
  initial: ControllerDetails;
  onClose: () => void;
  /** Called with what the core stored; the dialog has closed by then. */
  onSaved: (saved: ControllerDetails) => void;
}

/**
 * The details of the controller for the record of processing activities:
 * address, representation, contact and data protection officer. "Cancel"
 * closes without saving. Field errors come from the codes of the core.
 */
export function ControllerDialog({ open, initial, onClose, onSaved }: ControllerDialogProps) {
  const { t } = useTranslation();
  const handleError = useApiError();
  const formRef = useRef<HTMLFormElement>(null);
  const dpoErrorId = useId();
  const [values, setValues] = useState(initial);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [focusRequest, setFocusRequest] = useState(0);

  // Every opening starts from what is stored.
  useEffect(() => {
    if (open) {
      setValues(initial);
      setErrors({});
      setMessage('');
    }
  }, [open, initial]);

  useEffect(() => {
    if (focusRequest > 0) formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [focusRequest]);

  const errorText = (code: string | undefined) =>
    code ? t(`records.controller.errors.${code}`, t('records.controller.errors.unknown')) : undefined;

  function set<K extends Field>(field: K, value: ControllerDetails[K]) {
    setValues((v) => ({ ...v, [field]: value }));
    if (errors[field]) setErrors((e) => ({ ...e, [field]: undefined }));
  }

  function showErrors(fields: FieldErrors) {
    setErrors(fields);
    // Only point at marked fields when there is one to see.
    const marked = Object.values(fields).some(Boolean);
    setMessage(t(marked ? 'records.controller.checkFields' : 'records.controller.invalid'));
    if (marked) setFocusRequest((n) => n + 1);
  }

  const dpoError = errorText(errors.dpoAppointed);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (values.dpoAppointed === true && values.dpoContact.trim() === '') {
      showErrors({ dpoContact: 'required' });
      return;
    }
    setBusy(true);
    setMessage('');
    try {
      const saved = await putController(values);
      onSaved(saved);
    } catch (err) {
      switch (handleError(err)) {
        case 'invalid': {
          const fields: FieldErrors = {};
          for (const [name, code] of Object.entries(err instanceof ApiError ? err.fields : {})) {
            const field = API_FIELDS[name];
            if (field) fields[field] = code;
          }
          showErrors(fields);
          break;
        }
        case 'forbidden':
          setMessage(t('records.controller.forbidden'));
          break;
        case 'unauthenticated':
          break;
        default:
          setMessage(t('records.controller.saveError'));
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={t('records.controller.dialogTitle')} onClose={onClose}>
      <form ref={formRef} noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4 print:hidden">
        <p className="text-body-medium text-on-surface-variant">
          {t('records.controller.dialogIntro')}{' '}
          <Link to={CLUB_PATH} className="underline">
            {t('records.controller.toClub')}
          </Link>
        </p>
        <TextAreaField
          label={t('records.controller.address')}
          hint={t('records.controller.addressHint')}
          name="address"
          rows={3}
          autoComplete="off"
          error={errorText(errors.address)}
          value={values.address}
          onChange={(e) => set('address', e.target.value)}
        />
        <TextAreaField
          label={t('records.controller.representation')}
          hint={t('records.controller.representationHint')}
          name="representation"
          rows={3}
          error={errorText(errors.representation)}
          value={values.representation}
          onChange={(e) => set('representation', e.target.value)}
          {...personalProps}
        />
        <TextField
          label={t('records.controller.contact')}
          hint={t('records.controller.contactHint')}
          name="contact"
          error={errorText(errors.contact)}
          value={values.contact}
          onChange={(e) => set('contact', e.target.value)}
          {...personalProps}
        />
        <fieldset className="flex flex-col gap-1" aria-describedby={dpoError ? dpoErrorId : undefined}>
          <legend className="mb-1 text-title-small text-on-surface-variant">{t('records.controller.dpo')}</legend>
          {([true, false] as const).map((appointed) => (
            <label key={String(appointed)} className={optionClass}>
              <input
                type="radio"
                name="dpo_appointed"
                checked={values.dpoAppointed === appointed}
                onChange={() => set('dpoAppointed', appointed)}
                aria-invalid={dpoError ? true : undefined}
                className="size-5 accent-primary"
              />
              {t(appointed ? 'records.controller.dpoAppointed' : 'records.controller.dpoNotAppointed')}
            </label>
          ))}
          {dpoError && (
            <p id={dpoErrorId} className="px-3 text-body-small text-error">
              {dpoError}
            </p>
          )}
        </fieldset>
        {values.dpoAppointed === true && (
          <TextAreaField
            label={t('records.controller.dpoContact')}
            hint={t('records.controller.dpoContactHint')}
            name="dpo_contact"
            rows={2}
            required
            error={errorText(errors.dpoContact)}
            value={values.dpoContact}
            onChange={(e) => set('dpoContact', e.target.value)}
            {...personalProps}
          />
        )}
        {/* empty:sr-only, not empty:hidden: a live region with display:none is not in the
            accessibility tree, and some screen readers miss text that appears together with it. */}
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:sr-only">
          {message}
        </div>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="ghost" className={wrapButtonClass} onClick={onClose}>
            {t('records.controller.cancel')}
          </Button>
          {/* aria-disabled instead of disabled: the button keeps the focus while saving. */}
          <Button type="submit" aria-disabled={busy || undefined} className={cn(wrapButtonClass, busy && 'opacity-38')}>
            {t(busy ? 'records.controller.saving' : 'records.controller.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
