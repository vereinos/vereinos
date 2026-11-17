import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { ChoiceList, DialogButtons, DialogError } from '@/components/department-dialogs';
import { Dialog } from '@/components/dialog';
import { TextField } from '@/components/text-field';
import { wrapButtonClass } from '@/components/wrap-button';
import { MAX_KEY, MAX_NAME, suggestKey, uniqueKey, validKey, type GroupKind } from '@/lib/groups';

export interface GroupFields {
  name: string;
  key: string;
}

/**
 * Name and key of a group. The key follows the name (as the core would
 * suggest it) until it is changed by hand; it sits behind "More", since
 * most clubs never need it. errors maps "name" and "key" to a text.
 */
export function NameKeyFields({
  value,
  onChange,
  taken,
  errors = {},
  nameRef,
  followName,
}: {
  value: GroupFields;
  onChange: (v: GroupFields) => void;
  /** Keys of the other groups, so the suggestion is free. */
  taken: ReadonlySet<string>;
  errors?: { name?: string; key?: string };
  nameRef?: React.Ref<HTMLInputElement>;
  /** Whether the key still follows the name. */
  followName: boolean;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(Boolean(errors.key));
  useEffect(() => {
    if (errors.key) setOpen(true);
  }, [errors.key]);
  return (
    <div className="flex flex-col gap-3">
      <TextField
        ref={nameRef}
        label={t('groups.dialog.name')}
        hint={t('groups.dialog.nameHint')}
        error={errors.name}
        name="name"
        autoComplete="off"
        spellCheck={false}
        maxLength={MAX_NAME + 1}
        required
        value={value.name}
        onChange={(e) => {
          const name = e.target.value;
          onChange({ name, key: followName ? uniqueKey(suggestKey(name), taken) : value.key });
        }}
      />
      <details open={open} onToggle={(e) => setOpen(e.currentTarget.open)} className="flex flex-col gap-2">
        <summary className="flex min-h-12 cursor-pointer items-center rounded-small px-2 text-label-large text-primary hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring">
          {t('groups.dialog.more')}
        </summary>
        <div className="flex flex-col gap-2 pt-2">
          <TextField
            label={t('groups.dialog.key')}
            hint={t('groups.dialog.keyHint')}
            error={errors.key}
            name="key"
            autoComplete="off"
            spellCheck={false}
            autoCapitalize="none"
            maxLength={MAX_KEY + 1}
            value={value.key}
            onChange={(e) => onChange({ name: value.name, key: e.target.value })}
          />
          <Button
            type="button"
            variant="ghost"
            className={`self-start ${wrapButtonClass}`}
            onClick={() => onChange({ name: value.name, key: uniqueKey(suggestKey(value.name), taken) })}
          >
            {t('groups.dialog.suggestKey')}
          </Button>
        </div>
      </details>
    </div>
  );
}

/** Checks name and key in the browser as the core will: the error text per field. */
export function checkNameKey(v: GroupFields, t: (k: string) => string): { name?: string; key?: string } {
  const out: { name?: string; key?: string } = {};
  const name = v.name.trim();
  if (!name) out.name = t('groups.errors.field.name.required');
  else if ([...name].length > MAX_NAME) out.name = t('groups.errors.field.name.too_long');
  const key = v.key.trim();
  if (!key) out.key = t('groups.errors.field.key.required');
  else if (key.length > MAX_KEY) out.key = t('groups.errors.field.key.too_long');
  else if (!validKey(key)) out.key = t('groups.errors.field.key.invalid_chars');
  return out;
}

/**
 * Asks for name, key and, for a new group, its kind. onSubmit resolves to
 * an error text (with the field it belongs to), or '' when done; the owner
 * closes the dialog.
 */
export function GroupDialog({
  open,
  title,
  initial,
  withKind,
  taken,
  ruleBlocked,
  submitLabel,
  onClose,
  onSubmit,
}: {
  open: boolean;
  title: string;
  initial: GroupFields;
  /** A new group: ask whether by hand or by rule. */
  withKind: boolean;
  taken: ReadonlySet<string>;
  /** Why a rule group is not possible now (no departments). */
  ruleBlocked?: string;
  submitLabel: (kind: GroupKind) => string;
  onClose: () => void;
  onSubmit: (v: GroupFields, kind: GroupKind) => Promise<{ field?: 'name' | 'key'; message: string }>;
}) {
  const { t } = useTranslation();
  const input = useRef<HTMLInputElement>(null);
  const [value, setValue] = useState(initial);
  const [follow, setFollow] = useState(withKind);
  const [kind, setKind] = useState<GroupKind>('manual');
  const [errors, setErrors] = useState<{ name?: string; key?: string }>({});
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    setValue(initial);
    setFollow(withKind);
    setKind('manual');
    setErrors({});
    setMessage('');
  }, [open, initial, withKind]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    const found = checkNameKey(value, t);
    setErrors(found);
    if (found.name || found.key) {
      if (found.name) input.current?.focus();
      return;
    }
    setBusy(true);
    try {
      const { field, message: text } = await onSubmit({ name: value.name.trim(), key: value.key.trim() }, kind);
      if (field) {
        setErrors({ [field]: text });
        setMessage('');
      } else setMessage(text);
      if (text && field !== 'key') input.current?.focus();
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={title} onClose={onClose} initialFocus={input}>
      <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        <NameKeyFields
          value={value}
          onChange={(v) => {
            if (v.key !== value.key && v.name === value.name) setFollow(false);
            setValue(v);
            setErrors({});
          }}
          taken={taken}
          errors={errors}
          nameRef={input}
          followName={follow}
        />
        {withKind && (
          <ChoiceList
            legend={t('groups.dialog.kind')}
            name="kind"
            value={kind}
            onChange={(k) => setKind(k as GroupKind)}
            options={[
              { value: 'manual', label: t('groups.kind.manualLong') },
              { value: 'rule', label: t('groups.kind.ruleLong'), blocked: ruleBlocked },
            ]}
          />
        )}
        <DialogError message={message} />
        <DialogButtons submitLabel={submitLabel(kind)} onCancel={onClose} busy={busy} />
      </form>
    </Dialog>
  );
}
