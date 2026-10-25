import { useCallback, useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Bell } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { PageHeading } from '@/components/page-heading';
import { PushDevices } from '@/components/push';
import { wrapButtonClass } from '@/components/wrap-button';
import { getSettings, inLang, NOTIFICATIONS_PATH, saveSource, type SourceSetting } from '@/lib/notifications';

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; sources: SourceSetting[] };

const switchRow = 'flex min-h-12 cursor-pointer items-center justify-between gap-3 rounded-small px-2 hover:bg-on-surface/8';
const switchInput = 'size-5 shrink-0 accent-primary';

/**
 * What the account wants to get: per module one switch, below it one per
 * kind. Every switch saves at once; a failed save puts it back.
 */
export function NotificationSettingsPage() {
  const { t } = useTranslation();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [saving, setSaving] = useState<string | null>(null);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');

  const reload = useCallback(async (signal?: AbortSignal) => {
    setLoad({ state: 'loading' });
    try {
      const sources = await getSettings(signal);
      if (!signal?.aborted) setLoad({ state: 'ready', sources });
    } catch {
      if (!signal?.aborted) setLoad({ state: 'error' });
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void reload(controller.signal);
    return () => controller.abort();
  }, [reload]);

  async function change(next: SourceSetting) {
    if (load.state !== 'ready' || saving) return;
    const before = load.sources;
    setSaving(next.source);
    setStatus('');
    setError('');
    setLoad({ state: 'ready', sources: before.map((s) => (s.source === next.source ? next : s)) });
    try {
      setLoad({ state: 'ready', sources: await saveSource(next) });
      setStatus(t('notifications.settings.saved'));
    } catch {
      setLoad({ state: 'ready', sources: before });
      setError(t('notifications.settings.saveError'));
    } finally {
      setSaving(null);
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('notifications.settings.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('notifications.settings.intro')}</p>
      </header>

      <Link to={NOTIFICATIONS_PATH} className={cn(buttonVariants({ variant: 'ghost' }), wrapButtonClass, 'self-start')}>
        <Bell aria-hidden="true" />
        {t('notifications.settings.toList')}
      </Link>

      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>

      {load.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('notifications.settings.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-body-large text-error">
            {t('notifications.settings.loadError')}
          </p>
          <Button variant="outline" onClick={() => void reload()}>
            {t('notifications.retry')}
          </Button>
        </div>
      )}
      {load.state === 'ready' && load.sources.length === 0 && (
        <p className="text-body-large text-on-surface-variant">{t('notifications.settings.empty')}</p>
      )}
      {load.state === 'ready' &&
        load.sources.map((s) => <SourceCard key={s.source} source={s} busy={saving !== null} onChange={(next) => void change(next)} />)}

      <PushDevices />
    </div>
  );
}

function SourceCard({ source: s, busy, onChange }: { source: SourceSetting; busy: boolean; onChange: (next: SourceSetting) => void }) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const hintId = useId();
  const name = inLang(s.name, i18n.language) || s.source;
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2 rounded-large bg-surface-container-low p-4">
      <h2 id={titleId} className="text-title-large wrap-anywhere">
        {name}
      </h2>
      <label className={switchRow}>
        <span className="text-body-large wrap-anywhere">{t('notifications.settings.source', { name })}</span>
        <input
          type="checkbox"
          role="switch"
          checked={!s.muted}
          aria-describedby={s.muted ? hintId : undefined}
          aria-disabled={busy || undefined}
          onChange={() => {
            if (!busy) onChange({ ...s, muted: !s.muted });
          }}
          className={switchInput}
        />
      </label>
      {s.muted && (
        <p id={hintId} className="px-2 text-body-medium text-on-surface-variant">
          {t('notifications.settings.offHint', { name })}
        </p>
      )}
      {s.kinds.length > 0 && (
        <fieldset className="flex flex-col gap-1 border-t border-outline-variant pt-2 ps-4" disabled={s.muted}>
          <legend className="sr-only">{t('notifications.settings.kinds')}</legend>
          {s.kinds.map((k) => (
            <label key={k.kind} className={cn(switchRow, s.muted && 'cursor-default text-on-surface-variant')}>
              <span className="text-body-large wrap-anywhere">{inLang(k.name, i18n.language) || k.kind}</span>
              <input
                type="checkbox"
                role="switch"
                checked={!s.muted && !k.muted}
                aria-disabled={busy || undefined}
                onChange={() => {
                  if (!busy) onChange({ ...s, kinds: s.kinds.map((o) => (o.kind === k.kind ? { ...o, muted: !o.muted } : o)) });
                }}
                className={switchInput}
              />
            </label>
          ))}
        </fieldset>
      )}
    </section>
  );
}
