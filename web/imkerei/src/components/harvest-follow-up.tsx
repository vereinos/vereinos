// "Wie geht es weiter?" after a harvest is finished: the follow-ups as
// tasks for the hives of the harvest, each preselected with its day.
// "Später" asks again the next time this harvest opens (lib/follow-up.ts),
// "Jetzt nicht" not by itself any more; "Folgeschritte planen" on the
// page of the harvest offers it again (plannableFollowUp).
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Label } from '@vereinos/ui/components/label';
import { useCreateHarvestTasks } from '@/api/task-hooks';
import { offeredFollowUp, writeFollowUp } from '@/lib/follow-up';
import { addDays, today } from '@/lib/schedule';
import { type Harvest, HARVEST_FOLLOW_UPS, MAX_TASK_AHEAD, type TaskKind } from '@/types';
import { Modal } from './modal';
import { useOfflineReason } from './offline-reason';
import { MutationError } from './states';

/** The hives of a harvest that still exist. */
const hivesOf = (harvest: Harvest) => harvest.harvestHives.flatMap((h) => (h.hiveId ? [h.hiveId] : []));

/** Whether follow-ups can be planned for harvest: completed, with a hive that still exists. */
export function plannableFollowUp(harvest: Harvest) {
  return harvest.status === 'COMPLETED' && hivesOf(harvest).length > 0;
}

/**
 * The wizard for a completed harvest while its mark says "pending".
 * onAccepted runs after "Übernehmen" added the tasks.
 */
export function HarvestFollowUp({ harvest, onAccepted }: { harvest: Harvest; onAccepted?: () => void }) {
  const { t } = useTranslation();
  const titleId = useId();
  const textId = useId();
  const noneId = useId();
  // Closed by "Später" for as long as the page shows; the mark decides on the next visit.
  const [closed, setClosed] = useState(false);
  const open = !closed && plannableFollowUp(harvest) && offeredFollowUp(harvest.id);
  const start = today();
  const [chosen, setChosen] = useState(() => Object.fromEntries(HARVEST_FOLLOW_UPS.map((f) => [f.kind, true])) as Record<TaskKind, boolean>);
  const [days, setDays] = useState(() => Object.fromEntries(HARVEST_FOLLOW_UPS.map((f) => [f.kind, addDays(start, f.days)])) as Record<TaskKind, string>);
  const create = useCreateHarvestTasks();
  const offline = useOfflineReason();
  const hives = hivesOf(harvest);
  const last = addDays(start, MAX_TASK_AHEAD);
  const valid = HARVEST_FOLLOW_UPS.every((f) => !chosen[f.kind] || (days[f.kind] >= start && days[f.kind] <= last));
  const any = HARVEST_FOLLOW_UPS.some((f) => chosen[f.kind]);

  const later = () => setClosed(true);
  const never = () => {
    writeFollowUp(harvest.id, 'done');
    setClosed(true);
  };
  const accept = () => {
    const inputs = HARVEST_FOLLOW_UPS.filter((f) => chosen[f.kind]).flatMap((f) =>
      hives.map((hiveId) => ({ hiveId, kind: f.kind, dueDate: days[f.kind], source: 'harvest' as const, sourceId: harvest.id })),
    );
    create.mutate(inputs, {
      onSuccess: () => {
        never();
        onAccepted?.();
      },
    });
  };

  return (
    <Modal open={open} labelledBy={titleId} describedBy={textId} onClose={later}>
      <h2 id={titleId} className="text-headline-small mb-2">
        {t('tasks.followUp.title')}
      </h2>
      <p id={textId} className="text-body-medium text-on-surface-variant mb-4">
        {t('tasks.followUp.text', { count: hives.length })}
      </p>
      <fieldset className="mb-4 flex flex-col gap-3">
        <legend className="sr-only">{t('tasks.followUp.legend')}</legend>
        {HARVEST_FOLLOW_UPS.map((f) => (
          <div key={f.kind} className="flex flex-wrap items-center justify-between gap-2">
            <label className="flex min-h-12 items-center gap-3">
              <input
                type="checkbox"
                className="accent-primary size-6 shrink-0"
                checked={chosen[f.kind]}
                onChange={(e) => setChosen({ ...chosen, [f.kind]: e.target.checked })}
              />
              <span className="text-body-large">{t(`tasks.followUp.${f.kind}`)}</span>
            </label>
            <div className="flex items-center gap-2">
              <Label htmlFor={`${titleId}-${f.kind}`} className="sr-only">
                {t('tasks.followUp.dayOf', { what: t(`tasks.followUp.${f.kind}`) })}
              </Label>
              <Input
                id={`${titleId}-${f.kind}`}
                type="date"
                className="w-auto"
                min={start}
                max={last}
                value={days[f.kind]}
                disabled={!chosen[f.kind]}
                onChange={(e) => setDays({ ...days, [f.kind]: e.target.value })}
              />
            </div>
          </div>
        ))}
      </fieldset>
      {!valid && <p className="text-body-small text-error mb-2">{t('tasks.dayInvalid')}</p>}
      {!any && (
        <p id={noneId} className="text-body-small text-on-surface-variant mb-2">
          {t('tasks.followUp.none')}
        </p>
      )}
      <MutationError error={create.error} />
      {offline.reason}
      <div className="mt-4 flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={never}>
          {t('tasks.followUp.notNow')}
        </Button>
        <Button type="button" variant="outline" onClick={later}>
          {t('tasks.followUp.later')}
        </Button>
        <Button
          type="button"
          disabled={!valid || !any || create.isPending || !offline.online}
          aria-describedby={!any ? noneId : offline.describedBy}
          onClick={accept}
          data-autofocus
        >
          {t('tasks.followUp.accept')}
        </Button>
      </div>
    </Modal>
  );
}
