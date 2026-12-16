import { zodResolver } from '@hookform/resolvers/zod';
import type { LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { cn } from '@vereinos/ui/lib/utils';
import { today } from '@/lib/schedule';
import { MAX_NOTES } from '@/types';
import { Field } from './field';
import { useOfflineReason } from './offline-reason';

const DAY = /^\d{4}-\d{2}-\d{2}$/;

/** Day and, when planning, a note. The day is today or later, in the local calendar. */
export const daySchema = z
  .object({ day: z.string(), notes: z.string().max(MAX_NOTES, 'validation.tooLong') })
  .superRefine((v, ctx) => {
    if (!DAY.test(v.day)) ctx.addIssue({ code: 'custom', path: ['day'], message: 'validation.date' });
    else if (v.day < today()) ctx.addIssue({ code: 'custom', path: ['day'], message: 'validation.notPast' });
  });

export type DayValues = z.infer<typeof daySchema>;

/**
 * The form of a day to plan or move to. layout: in a dialog the buttons
 * stand on the right with the closing one first, in a card on the left
 * with the submitting one first.
 */
export function DayForm({
  initialDay,
  hint,
  withNotes,
  submitLabel,
  submitIcon: SubmitIcon,
  closeLabel,
  layout,
  busy,
  error,
  onSubmit,
  onClose,
}: {
  initialDay: string;
  hint?: string;
  withNotes: boolean;
  submitLabel: string;
  submitIcon?: LucideIcon;
  /** Default: action.cancel. */
  closeLabel?: string;
  layout: 'dialog' | 'card';
  busy: boolean;
  error: ReactNode;
  onSubmit: (v: DayValues) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  // Without network the day waits in the offline queue.
  const offline = useOfflineReason({ queue: true });
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<DayValues>({ resolver: zodResolver(daySchema), defaultValues: { day: initialDay, notes: '' } });
  const close = (
    <Button key="close" type="button" variant="ghost" onClick={onClose}>
      {closeLabel ?? t('action.cancel')}
    </Button>
  );
  const submit = (
    <Button key="submit" type="submit" disabled={busy || !offline.online} aria-describedby={offline.describedBy}>
      {SubmitIcon && <SubmitIcon aria-hidden="true" />}
      {submitLabel}
    </Button>
  );
  return (
    <form noValidate className="flex flex-col gap-4" onSubmit={(e) => void handleSubmit(onSubmit)(e)}>
      <Field label={t('planning.field.day')} hint={hint} error={errors.day}>
        <Input type="date" min={today()} {...register('day')} />
      </Field>
      {withNotes && (
        <Field label={t('planning.field.notes')} error={errors.notes}>
          <Textarea maxLength={MAX_NOTES} {...register('notes')} />
        </Field>
      )}
      {error}
      {offline.reason}
      <div className={cn('flex flex-wrap gap-2', layout === 'dialog' && 'justify-end')}>
        {layout === 'dialog' ? [close, submit] : [submit, close]}
      </div>
    </form>
  );
}
