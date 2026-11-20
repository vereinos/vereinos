// The switch "Fällige Aufgaben als Benachrichtigung" of the own account
// (off by default). Push on the phone is a setting of the core.
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { useMe } from '@/api/hooks';
import { usePutTaskSettings, useTaskSettings } from '@/api/task-hooks';
import { coreOrigin } from '@/lib/topbar';
import { useOfflineReason } from './offline-reason';
import { MutationError } from './states';

export function TaskNotifySwitch() {
  const { t } = useTranslation();
  const id = useId();
  const offline = useOfflineReason();
  const settings = useTaskSettings(offline.online);
  const put = usePutTaskSettings();
  const core = coreOrigin(useMe().data?.coreUrl ?? '');
  if (!offline.online || settings.isPending) return null;
  if (settings.isError) {
    return (
      <div role="alert" className="flex flex-wrap items-center gap-2">
        <p className="text-body-medium text-error">{t('tasks.notifyFailed')}</p>
        <Button type="button" variant="outline" onClick={() => void settings.refetch()}>
          {t('action.retry')}
        </Button>
      </div>
    );
  }
  const on = put.isPending && put.variables !== undefined ? put.variables : settings.data.notify;
  return (
    <div className="flex flex-col gap-2">
      <label htmlFor={id} className="bg-surface-container-low flex min-h-12 cursor-pointer items-center justify-between gap-4 rounded-large p-4">
        <span className="text-body-large">{t('tasks.notify')}</span>
        <input
          id={id}
          type="checkbox"
          role="switch"
          className="accent-primary size-6 shrink-0"
          checked={on}
          disabled={put.isPending}
          aria-describedby={`${id}-text`}
          onChange={(e) => put.mutate(e.target.checked)}
        />
      </label>
      <p id={`${id}-text`} className="text-body-medium text-on-surface-variant">
        {t('tasks.notifyPush')}{' '}
        {core && (
          <a href={`${core}/einstellungen/benachrichtigungen`} className="text-primary inline-flex min-h-12 items-center underline underline-offset-4">
            {t('tasks.notifySettings')}
          </a>
        )}
      </p>
      <p role="status" className="text-body-medium empty:hidden">
        {put.isSuccess ? t(put.data.notify ? 'tasks.notifyOn' : 'tasks.notifyOff') : ''}
      </p>
      <MutationError error={put.error} />
    </div>
  );
}
