import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Select } from '@vereinos/ui/components/select';
import { ChoiceList, DialogButtons, DialogError } from '@/components/department-dialogs';
import { Dialog } from '@/components/dialog';
import { TextAreaField, TextField } from '@/components/text-field';
import { listAccounts } from '@/lib/accounts';
import { ApiError } from '@/lib/auth';
import { addDays, isoDay, parseDay, type ClubEvent, type ClubEventInput } from '@/lib/calendar';
import { listRoles } from '@/lib/roles';

/** Length limits of the core (calendar.check, desk.MaxTitleLen, desk.MaxTextLen). */
const MAX_TITLE = 120;
const MAX_TEXT = 300;
const MAX_LOCATION = 200;

type Kind = 'all' | 'role' | 'account';
type Field = 'titleDe' | 'titleEn' | 'text' | 'location' | 'start' | 'end' | 'audience';
type Errors = Partial<Record<Field, string>>;

export interface ClubEventForm {
  titleDe: string;
  titleEn: string;
  text: string;
  location: string;
  allDay: boolean;
  /** All-day: first and last day (inclusive), YYYY-MM-DD. */
  firstDay: string;
  lastDay: string;
  /** Timed: local date and time, YYYY-MM-DDTHH:mm. */
  start: string;
  end: string;
  kind: Kind;
  role: string;
  account: string;
}

function localDateTime(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${isoDay(d)}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** The form for a new event on day, or for event. */
export function formOf(day: Date, event?: ClubEvent): ClubEventForm {
  const evening = new Date(day.getFullYear(), day.getMonth(), day.getDate(), 19, 0);
  const f: ClubEventForm = {
    titleDe: '',
    titleEn: '',
    text: '',
    location: '',
    allDay: false,
    firstDay: isoDay(day),
    lastDay: isoDay(day),
    start: localDateTime(evening),
    end: localDateTime(new Date(evening.getTime() + 2 * 3600_000)),
    kind: 'all',
    role: '',
    account: '',
  };
  if (!event) return f;
  f.titleDe = event.title.de ?? '';
  f.titleEn = event.title.en ?? '';
  f.text = event.text ? (event.text.de ?? Object.values(event.text)[0] ?? '') : '';
  f.location = event.location ?? '';
  f.allDay = event.allDay;
  if (event.allDay && event.startDate && event.endDate) {
    f.firstDay = event.startDate;
    f.lastDay = isoDay(addDays(parseDay(event.endDate) ?? day, -1));
  } else if (event.start && event.end) {
    f.start = localDateTime(event.start);
    f.end = localDateTime(event.end);
    f.firstDay = f.lastDay = isoDay(event.start);
  }
  if ('role' in event.to) {
    f.kind = 'role';
    f.role = event.to.role;
  } else if ('account' in event.to) {
    f.kind = 'account';
    f.account = event.to.account;
  }
  return f;
}

/** The body for the core, or the errors found in the browser. */
export function inputOf(f: ClubEventForm): { input?: ClubEventInput; errors: Errors } {
  const errors: Errors = {};
  const titleDe = f.titleDe.trim();
  const titleEn = f.titleEn.trim();
  if (!titleDe) errors.titleDe = 'title.required';
  else if ([...titleDe].length > MAX_TITLE) errors.titleDe = 'title.invalid';
  if ([...titleEn].length > MAX_TITLE) errors.titleEn = 'title.invalid';
  if ([...f.text.trim()].length > MAX_TEXT) errors.text = 'text.invalid';
  if ([...f.location.trim()].length > MAX_LOCATION) errors.location = 'location.invalid';
  if (f.kind === 'role' && !f.role) errors.audience = 'role.required';
  if (f.kind === 'account' && !f.account) errors.audience = 'account.required';
  const input: ClubEventInput = {
    to: f.kind === 'role' ? { role: f.role } : f.kind === 'account' ? { account: f.account } : { all: true },
    title: titleEn ? { de: titleDe, en: titleEn } : { de: titleDe },
    allDay: f.allDay,
  };
  if (f.text.trim()) input.text = { de: f.text.trim() };
  if (f.location.trim()) input.location = f.location.trim();
  if (f.allDay) {
    const first = parseDay(f.firstDay);
    const last = parseDay(f.lastDay);
    if (!first) errors.start = 'start.required';
    if (!last) errors.end = 'end.required';
    else if (first && last < first) errors.end = 'end.before_start';
    if (first && last) {
      input.startDate = isoDay(first);
      input.endDate = isoDay(addDays(last, 1));
    }
  } else {
    const start = new Date(f.start);
    const end = new Date(f.end);
    if (!f.start || Number.isNaN(start.getTime())) errors.start = 'start.required';
    if (!f.end || Number.isNaN(end.getTime())) errors.end = 'end.required';
    else if (!errors.start && end <= start) errors.end = 'end.before_start';
    if (!errors.start && !errors.end) {
      input.start = start.toISOString();
      input.end = end.toISOString();
    }
  }
  return Object.keys(errors).length > 0 ? { errors } : { input, errors };
}

/** Field of the form for a field of the core's answer. */
const FIELD_OF: Record<string, Field> = {
  title: 'titleDe',
  text: 'text',
  location: 'location',
  start: 'start',
  startDate: 'start',
  end: 'end',
  endDate: 'end',
  to: 'audience',
  'to.role': 'audience',
  'to.account': 'audience',
  'to.all': 'audience',
};

/** Message keys under calendar.event.errors; others fall back to "invalid". */
const MESSAGES = new Set([
  'title.required',
  'title.invalid',
  'text.invalid',
  'location.invalid',
  'start.required',
  'start.too_late',
  'end.required',
  'end.before_start',
  'end.too_long',
  'role.required',
  'account.required',
  'audience.unknown',
]);

/** The error key of a field of the core's answer. */
export function errorKey(field: string, code: string): { field: Field; key: string } | undefined {
  const f = FIELD_OF[field];
  if (!f) return undefined;
  const name = f === 'titleDe' ? 'title' : f === 'audience' ? 'audience' : f;
  const key = `${name}.${code}`;
  return { field: f, key: MESSAGES.has(key) ? key : 'invalid' };
}

interface Choice {
  id: string;
  label: string;
}

/**
 * Creates or changes a club event: title (German, English optional), text,
 * place, all day or from/to, and who sees it. A person can be chosen only
 * with core.accounts.read, a role only with core.roles.read (the lists
 * come from there). onSave resolves once the core took it; it throws the
 * ApiError of the core otherwise.
 */
export function ClubEventDialog({
  open,
  event,
  day,
  canRoles,
  canAccounts,
  onClose,
  onSave,
}: {
  open: boolean;
  /** The event to change; a new one without. */
  event?: ClubEvent;
  /** The day a new event starts on. */
  day: Date;
  canRoles: boolean;
  canAccounts: boolean;
  onClose: () => void;
  onSave: (input: ClubEventInput) => Promise<void>;
}) {
  const { t } = useTranslation();
  const titleRef = useRef<HTMLInputElement>(null);
  const [form, setForm] = useState(() => formOf(day, event));
  const [errors, setErrors] = useState<Errors>({});
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [roles, setRoles] = useState<Choice[]>([]);
  const [accounts, setAccounts] = useState<Choice[]>([]);

  useEffect(() => {
    if (!open) return;
    setForm(formOf(day, event));
    setErrors({});
    setMessage('');
    // day and event count when the dialog opens.
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const controller = new AbortController();
    if (canRoles) {
      listRoles(controller.signal).then(
        (list) => setRoles(list.map((r) => ({ id: r.id, label: r.name }))),
        () => {},
      );
    }
    if (canAccounts) {
      listAccounts(controller.signal).then(
        (list) =>
          setAccounts(
            list
              .filter((a) => a.kind === 'regular' && !a.disabledAt)
              .map((a) => ({ id: a.id, label: a.displayName }))
              .sort((a, b) => a.label.localeCompare(b.label)),
          ),
        () => {},
      );
    }
    return () => controller.abort();
  }, [open, canRoles, canAccounts]);

  const change = (patch: Partial<ClubEventForm>) => {
    setForm((f) => ({ ...f, ...patch }));
    setErrors({});
  };
  const text = (key: string | undefined) => (key ? t(`calendar.event.errors.${key}`) : undefined);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    const { input, errors: found } = inputOf(form);
    setErrors(found);
    setMessage('');
    if (!input) {
      if (found.titleDe) titleRef.current?.focus();
      return;
    }
    setBusy(true);
    try {
      await onSave(input);
    } catch (err) {
      const fields: Errors = {};
      if (err instanceof ApiError && err.status === 400 && err.code === 'invalid') {
        for (const [name, code] of Object.entries(err.fields)) {
          const found = errorKey(name, code);
          if (found && !fields[found.field]) fields[found.field] = found.key;
        }
      }
      if (Object.keys(fields).length > 0) setErrors(fields);
      else if (err instanceof ApiError && err.status === 403) setMessage(t(form.kind === 'account' ? 'calendar.event.forbiddenAccount' : 'calendar.event.forbidden'));
      else if (err instanceof ApiError && err.code === 'too_many') setMessage(t('calendar.event.tooMany'));
      else if (err instanceof ApiError && err.status === 404) setMessage(t('calendar.event.gone'));
      else setMessage(t('calendar.event.saveError'));
    } finally {
      setBusy(false);
    }
  }

  // A role or person the lists do not know (no right to read them) stays as it is.
  const roleChoices = form.role && !roles.some((r) => r.id === form.role) ? [{ id: form.role, label: form.role }, ...roles] : roles;
  const accountChoices =
    form.account && !accounts.some((a) => a.id === form.account) ? [{ id: form.account, label: t('calendar.event.somebody') }, ...accounts] : accounts;
  // Without the right to read the list an audience stays visible, blocked with the reason.
  const options = [
    { value: 'all', label: t('calendar.event.toAll') },
    { value: 'role', label: t('calendar.event.toRole'), ...(canRoles ? {} : { blocked: t('calendar.event.rolesNeeded') }) },
    { value: 'account', label: t('calendar.event.toAccount'), ...(canAccounts ? {} : { blocked: t('calendar.event.accountsNeeded') }) },
  ];

  return (
    <Dialog open={open} title={t(event ? 'calendar.event.editTitle' : 'calendar.event.newTitle')} onClose={onClose} initialFocus={titleRef}>
      <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4" data-club-event>
        <TextField
          ref={titleRef}
          label={t('calendar.event.titleDe')}
          error={text(errors.titleDe)}
          name="titleDe"
          autoComplete="off"
          required
          maxLength={MAX_TITLE + 1}
          value={form.titleDe}
          onChange={(e) => change({ titleDe: e.target.value })}
        />
        <TextField
          label={t('calendar.event.titleEn')}
          hint={t('calendar.event.titleEnHint')}
          error={text(errors.titleEn)}
          name="titleEn"
          autoComplete="off"
          lang="en"
          maxLength={MAX_TITLE + 1}
          value={form.titleEn}
          onChange={(e) => change({ titleEn: e.target.value })}
        />
        <TextAreaField
          label={t('calendar.event.text')}
          error={text(errors.text)}
          name="text"
          maxLength={MAX_TEXT + 1}
          value={form.text}
          onChange={(e) => change({ text: e.target.value })}
        />
        <TextField
          label={t('calendar.event.location')}
          error={text(errors.location)}
          name="location"
          autoComplete="off"
          maxLength={MAX_LOCATION + 1}
          value={form.location}
          onChange={(e) => change({ location: e.target.value })}
        />
        <label className="flex min-h-12 cursor-pointer items-center gap-3 rounded-small px-3 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring">
          <input
            type="checkbox"
            name="allDay"
            checked={form.allDay}
            onChange={(e) => change({ allDay: e.target.checked })}
            className="size-5 shrink-0 accent-primary"
          />
          {t('calendar.event.allDay')}
        </label>
        {form.allDay ? (
          <div className="flex flex-col gap-4 medium:flex-row">
            <TextField
              className="flex-1"
              type="date"
              label={t('calendar.event.firstDay')}
              error={text(errors.start)}
              name="firstDay"
              required
              value={form.firstDay}
              onChange={(e) => change({ firstDay: e.target.value })}
            />
            <TextField
              className="flex-1"
              type="date"
              label={t('calendar.event.lastDay')}
              error={text(errors.end)}
              name="lastDay"
              required
              value={form.lastDay}
              onChange={(e) => change({ lastDay: e.target.value })}
            />
          </div>
        ) : (
          <div className="flex flex-col gap-4 medium:flex-row">
            <TextField
              className="flex-1"
              type="datetime-local"
              label={t('calendar.event.start')}
              error={text(errors.start)}
              name="start"
              required
              value={form.start}
              onChange={(e) => change({ start: e.target.value })}
            />
            <TextField
              className="flex-1"
              type="datetime-local"
              label={t('calendar.event.end')}
              error={text(errors.end)}
              name="end"
              required
              value={form.end}
              onChange={(e) => change({ end: e.target.value })}
            />
          </div>
        )}
        <ChoiceList legend={t('calendar.event.audience')} name="kind" value={form.kind} onChange={(k) => change({ kind: k as Kind })} options={options} />
        {form.kind === 'role' && (
          <ChoiceSelect
            label={t('calendar.event.role')}
            name="role"
            value={form.role}
            choices={roleChoices}
            error={text(errors.audience)}
            onChange={(role) => change({ role })}
          />
        )}
        {form.kind === 'account' && (
          <ChoiceSelect
            label={t('calendar.event.account')}
            name="account"
            value={form.account}
            choices={accountChoices}
            error={text(errors.audience)}
            onChange={(account) => change({ account })}
          />
        )}
        {form.kind === 'all' && errors.audience && <p className="text-body-small text-error">{text(errors.audience)}</p>}
        <DialogError message={message} />
        <DialogButtons submitLabel={t(event ? 'calendar.event.save' : 'calendar.event.create')} onCancel={onClose} busy={busy} />
      </form>
    </Dialog>
  );
}

function ChoiceSelect({
  label,
  name,
  value,
  choices,
  error,
  onChange,
}: {
  label: string;
  name: string;
  value: string;
  choices: Choice[];
  error?: string;
  onChange: (v: string) => void;
}) {
  const { t } = useTranslation();
  const id = `club-event-${name}`;
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="text-body-medium text-on-surface-variant">
        {label}
      </label>
      <Select
        id={id}
        name={name}
        value={value}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${id}-error` : undefined}
        onChange={(e) => onChange(e.target.value)}
      >
        <option value="">{t('calendar.event.choose')}</option>
        {choices.map((c) => (
          <option key={c.id} value={c.id}>
            {c.label}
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
