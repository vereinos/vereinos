// The open tasks of the hives (W3), after the to-do list of Home Assistant:
// open or done, a due day, moved by changing the day. A row names the hive
// and the kind as text; "Erledigt" closes it, "Ändern" moves it or marks it
// "Nicht nötig"; closing offers "Rückgängig" for a while. Online only.
import { Check, Pencil } from 'lucide-react';
import { useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Label } from '@vereinos/ui/components/label';
import { useOpenTasks, useUpdateTask } from '@/api/task-hooks';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/permissions';
import { addDays, today } from '@/lib/schedule';
import { formatDay } from '@/lib/stock-units';
import { MAX_TASK_AHEAD, type Task, TASK_KINDS } from '@/types';
import { Modal } from './modal';
import { ErrorView, Loading, MutationError } from './states';
import { TaskNotifySwitch } from './task-settings';

/** The text of a kind; a kind of a later version reads as "Aufgabe". */
export function useKindText() {
  const { t } = useTranslation();
  return (kind: string) => ((TASK_KINDS as readonly string[]).includes(kind) ? t(`tasks.kind.${kind}`) : t('tasks.kind.other'));
}

/** How long the message of a change and its "Rückgängig" stay. */
export const MESSAGE_MS = 10_000;

/** The day of a task (yyyy-mm-dd) in the words of the language. */
function dayText(day: string, lang: string) {
  return formatDay(`${day}T00:00:00.000Z`, lang);
}

/** Move to another day (shortcuts tomorrow and in a week) or mark it not needed; onDone gets the task to bring back, if any. */
function TaskMenu({
  task,
  label,
  onClose,
  onDone,
}: {
  task: Task | null;
  label: string;
  onClose: () => void;
  onDone: (text: string, undo: Task | null) => void;
}) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const dayId = useId();
  const errorId = useId();
  const update = useUpdateTask();
  const kindText = useKindText();
  const start = today();
  const last = addDays(start, MAX_TASK_AHEAD);
  const [day, setDay] = useState(task?.dueDate && task.dueDate > start ? task.dueDate : addDays(start, 1));
  const valid = /^\d{4}-\d{2}-\d{2}$/.test(day) && day >= start && day <= last;
  const close = () => {
    update.reset();
    onClose();
  };
  if (!task) return <Modal open={false} labelledBy={titleId} onClose={onClose}>{null}</Modal>;
  const what = { hive: task.hiveName, kind: kindText(task.kind) };
  return (
    <Modal open labelledBy={titleId} onClose={close}>
      <h2 id={titleId} className="text-headline-small mb-4">
        {label}
      </h2>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (!valid) return;
          update.mutate(
            { taskId: task.id, change: { dueDate: day } },
            { onSuccess: () => onDone(t('tasks.moved', { ...what, date: dayText(day, i18n.language) }), null) },
          );
        }}
      >
        <div className="flex flex-col gap-1.5">
          <Label htmlFor={dayId}>{t('tasks.newDay')}</Label>
          <Input
            id={dayId}
            type="date"
            min={start}
            max={last}
            value={day}
            aria-invalid={!valid || undefined}
            aria-describedby={valid ? undefined : errorId}
            onChange={(e) => setDay(e.target.value)}
            data-autofocus
          />
          {!valid && (
            <p id={errorId} className="text-body-small text-error">
              {t('tasks.dayInvalid')}
            </p>
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="outline" onClick={() => setDay(addDays(start, 1))}>
            {t('tasks.tomorrow')}
          </Button>
          <Button type="button" variant="outline" onClick={() => setDay(addDays(start, 7))}>
            {t('tasks.inAWeek')}
          </Button>
        </div>
        <MutationError error={update.error} />
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="ghost" onClick={close}>
            {t('action.cancel')}
          </Button>
          <Button
            type="button"
            variant="outline"
            disabled={update.isPending}
            onClick={() =>
              update.mutate({ taskId: task.id, change: { status: 'DISMISSED' } }, { onSuccess: () => onDone(t('tasks.dismissed', what), task) })
            }
          >
            {t('tasks.notNeeded')}
          </Button>
          <Button type="submit" disabled={update.isPending || !valid}>
            {t('tasks.move')}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function TaskRow({
  task,
  canEdit,
  showApiary,
  onDone,
  onMenu,
  busy,
}: {
  task: Task;
  canEdit: boolean;
  showApiary?: string;
  onDone: () => void;
  onMenu: () => void;
  busy: boolean;
}) {
  const { t, i18n } = useTranslation();
  const kindText = useKindText();
  const kind = kindText(task.kind);
  const overdue = task.dueDate < today();
  return (
    <li className="flex flex-col gap-2 px-4 py-3">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span className="text-body-large font-medium break-words">{kind}</span>
        <span className="text-body-medium break-words">{showApiary ? t('tasks.hiveAt', { hive: task.hiveName, apiary: showApiary }) : task.hiveName}</span>
        <span className="text-body-medium text-on-surface-variant">{t('tasks.due', { date: dayText(task.dueDate, i18n.language) })}</span>
        {overdue && <Badge variant="destructive">{t('tasks.overdue')}</Badge>}
      </div>
      {canEdit && (
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="outline" disabled={busy} aria-label={t('tasks.doneNamed', { kind, hive: task.hiveName })} onClick={onDone}>
            <Check aria-hidden="true" />
            {t('tasks.done')}
          </Button>
          <Button
            type="button"
            variant="ghost"
            aria-haspopup="dialog"
            aria-label={t('tasks.changeNamed', { kind, hive: task.hiveName })}
            onClick={onMenu}
          >
            <Pencil aria-hidden="true" />
            {t('tasks.change')}
          </Button>
        </div>
      )}
    </li>
  );
}

/**
 * The open tasks of apiaryId, or of every apiary with the names of
 * apiaryNames. Without network only the note that tasks need it.
 */
export function TaskList({
  apiaryId,
  apiaryNames,
  labelledBy,
}: {
  apiaryId?: string;
  apiaryNames?: ReadonlyMap<string, string>;
  /** The heading the list belongs to. */
  labelledBy?: string;
}) {
  const { t } = useTranslation();
  const network = useOnline();
  const tasks = useOpenTasks(network);
  const update = useUpdateTask();
  const { editHives } = usePermissions();
  const kindText = useKindText();
  const [menuFor, setMenuFor] = useState<Task | null>(null);
  const [message, setMessage] = useState('');
  const [undo, setUndo] = useState<Task | null>(null);
  // A new message starts the time again.
  const [shown, setShown] = useState(0);
  const show = (text: string, task: Task | null) => {
    setMessage(text);
    setUndo(task);
    setShown((n) => n + 1);
  };
  useEffect(() => {
    if (shown === 0) return;
    const timer = setTimeout(() => {
      setMessage('');
      setUndo(null);
    }, MESSAGE_MS);
    return () => clearTimeout(timer);
  }, [shown]);

  if (!network) return <p className="text-body-medium text-on-surface-variant">{t('tasks.offline')}</p>;
  if (tasks.isPending) return <Loading />;
  if (tasks.isError) return <ErrorView error={tasks.error} retry={() => void tasks.refetch()} />;
  const list = tasks.data.filter((x) => !apiaryId || x.apiaryId === apiaryId);

  const done = (task: Task) => {
    update.mutate(
      { taskId: task.id, change: { status: 'DONE' } },
      {
        onSuccess: () => show(t('tasks.doneMessage', { kind: kindText(task.kind), hive: task.hiveName }), task),
      },
    );
  };

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <p role="status" className="text-body-medium empty:hidden">
          {message}
        </p>
        {undo && (
          <Button
            type="button"
            variant="ghost"
            disabled={update.isPending}
            onClick={() =>
              update.mutate(
                { taskId: undo.id, change: { status: 'OPEN' } },
                { onSuccess: () => show(t('tasks.undone', { kind: kindText(undo.kind), hive: undo.hiveName }), null) },
              )
            }
          >
            {t('tasks.undo')}
          </Button>
        )}
      </div>
      <MutationError error={update.error} />
      {list.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('tasks.none')}</p>
      ) : (
        <ul aria-labelledby={labelledBy} className="divide-outline-variant bg-surface-container flex flex-col divide-y rounded-medium">
          {list.map((task) => (
            <TaskRow
              key={task.id}
              task={task}
              canEdit={editHives(task.role)}
              showApiary={apiaryNames?.get(task.apiaryId)}
              busy={update.isPending}
              onDone={() => done(task)}
              onMenu={() => setMenuFor(task)}
            />
          ))}
        </ul>
      )}
      <TaskMenu
        key={menuFor?.id ?? 'none'}
        task={menuFor}
        label={menuFor ? t('tasks.menuTitle', { kind: kindText(menuFor.kind), hive: menuFor.hiveName }) : ''}
        onClose={() => setMenuFor(null)}
        onDone={(text, task) => {
          setMenuFor(null);
          show(text, task);
        }}
      />
    </div>
  );
}

/** The tasks of an apiary on its card of "Heute", under "Fällig". */
export function ApiaryTasks({ apiaryId, network }: { apiaryId: string; network: boolean }) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <div className="flex flex-col gap-2">
      <h3 id={id} className="text-title-small">
        {t('tasks.title')}
      </h3>
      {network ? <TaskList apiaryId={apiaryId} labelledBy={id} /> : <p className="text-body-medium text-on-surface-variant">{t('tasks.offline')}</p>}
    </div>
  );
}

/** "Aufgaben" of the overview: every apiary, with the switch of notifications for keepers. */
export function TasksSection({ apiaries }: { apiaries: readonly { id: string; name: string }[] }) {
  const { t } = useTranslation();
  const id = useId();
  const { write } = usePermissions();
  const names = new Map(apiaries.map((a) => [a.id, a.name]));
  return (
    <section className="flex flex-col gap-3" aria-labelledby={id}>
      <h2 id={id} className="text-title-large">
        {t('tasks.title')}
      </h2>
      <TaskList apiaryNames={names} labelledBy={id} />
      {write && <TaskNotifySwitch />}
    </section>
  );
}
