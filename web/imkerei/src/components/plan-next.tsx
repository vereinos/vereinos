// After a planned inspection was recorded: one card on the page of the hive
// that suggests the next one (day recorded plus the frequency, as
// suggestDay of Stockkarte). A small form of its own instead of PlanDialog
// of planning.tsx, until the two are merged. Planning goes the same way:
// planCreateCommand through useSubmit, without network into the offline
// queue in the group of the hive, SCHEDULED and all day.
import { zodResolver } from '@hookform/resolvers/zod';
import { CalendarPlus } from 'lucide-react';
import { useEffect, useId, useRef } from 'react';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useInspections, useLocalPlans, useSubmit } from '@/api/hooks';
import { formatDate, localDay, toInstant } from '@/lib/format';
import { isQueued, planCreateCommand } from '@/lib/save';
import { addDays, frequencyOf, nextDay, today } from '@/lib/schedule';
import type { Hive } from '@/types';
import { Field } from './field';
import { useOfflineReason } from './offline-reason';
import { MutationError } from './states';

const OPEN = new Set(['SCHEDULED', 'OVERDUE']);
const DAY = /^\d{4}-\d{2}-\d{2}$/;

const schema = z.object({ day: z.string() }).superRefine((v, ctx) => {
  if (!DAY.test(v.day)) ctx.addIssue({ code: 'custom', path: ['day'], message: 'validation.date' });
  else if (v.day < today()) ctx.addIssue({ code: 'custom', path: ['day'], message: 'validation.notPast' });
});

/** What the page of the hive passes on after recording: the day recorded and the inspection. */
export interface PlanNextState {
  day: string;
  recorded?: string;
}

/**
 * Whether an open plan of the hive lies after day, other than the one
 * recorded: from the module, or without network from the device.
 * undefined while that is not known yet.
 */
function useLaterPlan(hive: Hive, day: string, recorded: string | undefined): boolean | undefined {
  const online = !hive.offlineAt;
  const inspections = useInspections(online ? hive.id : undefined);
  const fromDevice = !online || inspections.isError;
  // Called unconditionally to keep the hook order stable; disabled (and ignored) with network.
  const plans = useLocalPlans(hive.apiaryId, fromDevice);
  const later = (p: { id: string; hiveId: string; date: string }) => p.hiveId === hive.id && p.id !== recorded && localDay(p.date) > day;
  if (!fromDevice) return inspections.data?.some((i) => OPEN.has(i.status) && later(i));
  if (plans.isPending) return undefined;
  return (plans.data ?? []).some(later);
}

/**
 * The card "Nächste Durchsicht planen". Without the frequency on the device
 * (snapshot from before 2b-iii-c) the day starts at today, never at 7 days.
 * onDone closes it, with what to announce. Nothing while an open plan lies
 * after the day recorded.
 */
export function PlanNext({
  hive,
  apiaryName,
  next,
  onDone,
}: {
  hive: Hive;
  apiaryName: string;
  next: PlanNextState;
  onDone: (announcement: string) => void;
}) {
  const later = useLaterPlan(hive, next.day, next.recorded);
  if (later !== false) return null;
  return <Card hive={hive} apiaryName={apiaryName} day={next.day} onDone={onDone} />;
}

function Card({ hive, apiaryName, day, onDone }: { hive: Hive; apiaryName: string; day: string; onDone: (announcement: string) => void }) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const heading = useRef<HTMLHeadingElement>(null);
  const offline = useOfflineReason({ queue: true });
  const plan = useSubmit();
  const frequency = hive.offlineAt ? hive.settings?.inspection?.frequencyDays : frequencyOf(hive);
  const due = frequency === undefined ? undefined : addDays(day, frequency);
  const hint =
    frequency === undefined
      ? t('planNext.unknown')
      : due! < today()
        ? t('planning.suggestOverdue', { date: formatDate(toInstant(due!, ''), i18n.language) })
        : t('planNext.suggest', { count: frequency });
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<z.infer<typeof schema>>({
    resolver: zodResolver(schema),
    defaultValues: { day: frequency === undefined ? today() : nextDay(day, frequency) },
  });
  // The form saved a moment ago: the card is what comes next.
  useEffect(() => heading.current?.focus(), []);
  return (
    <section className="bg-surface-container-low flex flex-col gap-4 rounded-large p-4" aria-labelledby={titleId}>
      <h2 id={titleId} ref={heading} tabIndex={-1} className="text-title-large focus-visible:outline-none">
        {t('planNext.title')}
      </h2>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) =>
          void handleSubmit((v) => {
            const input = { hiveId: hive.id, date: toInstant(v.day, ''), isAllDay: true };
            plan.send(
              'plan-next',
              input,
              () => planCreateCommand(input),
              {
                onSuccess: (r) =>
                  onDone(
                    isQueued(r)
                      ? t('planning.queued.plan', { name: hive.name })
                      : t('planNext.planned', { date: formatDate(input.date, i18n.language) }),
                  ),
              },
              { hiveId: hive.id, hiveName: hive.name, apiaryName, apiaryId: hive.apiaryId },
            );
          })(e)
        }
      >
        <Field label={t('planning.field.day')} hint={hint} error={errors.day}>
          <Input type="date" min={today()} {...register('day')} />
        </Field>
        <MutationError error={plan.error} saving />
        {offline.reason}
        <div className="flex flex-wrap gap-2">
          <Button type="submit" disabled={plan.isPending || !offline.online} aria-describedby={offline.describedBy}>
            <CalendarPlus aria-hidden="true" />
            {t('planNext.plan')}
          </Button>
          <Button type="button" variant="ghost" onClick={() => onDone('')}>
            {t('planNext.notNow')}
          </Button>
        </div>
      </form>
    </section>
  );
}
