import { useEffect, useId, useRef, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Dialog } from '@/components/dialog';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { CLUB_PATH } from '@/lib/admin';
import { useAuth } from '@/lib/auth-context';
import { helpHref } from '@/lib/help';
import { DETAIL_FIELDS, getMemberFields, setMemberFields, type DetailField } from '@/lib/member-fields';
import { useApiError } from '@/lib/use-api-error';
import { Description } from '@/components/description';

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; saved: DetailField[] };

/** What the confirmation asks before fields are turned off. */
interface Pending {
  next: DetailField[];
  disabled: DetailField[];
  affected: number;
}

/**
 * Verwaltung → Verein → Angaben zu Mitgliedern: one switch per optional
 * field with purpose and retention, none on by default. Turning a field off
 * erases its values for every member; the dialog names how many members
 * that hits, and the core wants a fresh confirmation.
 */
export function AdminMemberFieldsPage() {
  const { t } = useTranslation();
  const handleError = useApiError();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog: reauthDialog } = useReauth(totp);
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [chosen, setChosen] = useState<DetailField[]>([]);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const [pending, setPending] = useState<Pending | null>(null);
  const confirmCancel = useRef<HTMLButtonElement>(null);
  const titleId = useId();

  useEffect(() => {
    const controller = new AbortController();
    setLoad({ state: 'loading' });
    getMemberFields(controller.signal).then(
      (cfg) => {
        if (controller.signal.aborted) return;
        setLoad({ state: 'ready', saved: cfg.fields });
        setChosen(cfg.fields);
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        if (handleError(err) !== 'unauthenticated') setLoad({ state: 'error' });
      },
    );
    return () => controller.abort();
  }, [attempt, handleError]);

  const saved = load.state === 'ready' ? load.saved : [];
  const unchanged = load.state === 'ready' && chosen.length === saved.length && chosen.every((f) => saved.includes(f));

  function toggle(field: DetailField, on: boolean) {
    setStatus('');
    setChosen((c) => DETAIL_FIELDS.filter((f) => (f === field ? on : c.includes(f))));
  }

  function fail(err: unknown) {
    if (err instanceof ReauthCancelled) {
      setError(t('memberFields.settings.reauthCancelled'));
      return;
    }
    const problem = handleError(err);
    if (problem === 'unauthenticated') return;
    setError(t(problem === 'forbidden' ? 'memberFields.settings.forbidden' : 'memberFields.settings.error'));
  }

  async function apply(next: DetailField[]) {
    setBusy(true);
    try {
      const result = await withReauth(() => setMemberFields(next, false));
      setLoad({ state: 'ready', saved: result.fields });
      setChosen(result.fields);
      setStatus(
        result.affected > 0
          ? t('memberFields.settings.savedErased', { count: result.affected })
          : t('memberFields.settings.saved'),
      );
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  }

  async function save() {
    if (busy || unchanged || load.state !== 'ready') return;
    setStatus('');
    setError('');
    const disabled = saved.filter((f) => !chosen.includes(f));
    if (disabled.length === 0) {
      await apply(chosen);
      return;
    }
    setBusy(true);
    try {
      const preview = await setMemberFields(chosen, true);
      setPending({ next: chosen, disabled: preview.disabled, affected: preview.affected });
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  }

  const fieldNames = (fields: DetailField[]) => fields.map((f) => t(`memberFields.label.${f}`)).join(', ');

  return (
    <div className="flex max-w-2xl flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('memberFields.settings.title')}</PageHeading>
        <Description className="text-body-large text-on-surface-variant">{t('memberFields.settings.intro')}</Description>
      </header>

      {load.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('admin.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('memberFields.settings.loadError')}
          </p>
          <Button onClick={() => setAttempt((n) => n + 1)}>{t('members.list.retry')}</Button>
        </div>
      )}

      {load.state === 'ready' && (
        <section aria-labelledby={titleId} className="flex flex-col gap-4">
          <h2 id={titleId} className="sr-only">
            {t('memberFields.settings.title')}
          </h2>
          <ul className="flex flex-col gap-2">
            {DETAIL_FIELDS.map((f) => (
              <FieldSwitch key={f} field={f} on={chosen.includes(f)} onChange={(on) => toggle(f, on)} />
            ))}
          </ul>
          <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:sr-only">
            {status}
          </div>
          <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:sr-only">
            {error}
          </div>
          <div className="flex flex-wrap gap-2">
            {/* aria-disabled instead of disabled: the button keeps the focus after saving. */}
            <Button
              type="button"
              aria-disabled={busy || unchanged || undefined}
              className={cn(wrapButtonClass, unchanged && 'opacity-38')}
              onClick={() => void save()}
            >
              {t('memberFields.settings.save')}
            </Button>
            <Button asChild variant="ghost" className={wrapButtonClass}>
              <Link to={CLUB_PATH}>{t('memberFields.settings.back')}</Link>
            </Button>
          </div>
          <HelpLink href={helpHref('mitglieder-angaben')}>{t('memberFields.settings.help')}</HelpLink>
        </section>
      )}

      <Dialog
        open={pending !== null}
        title={t(pending?.affected === 0 ? 'memberFields.confirm.titleNone' : 'memberFields.confirm.title')}
        role="alertdialog"
        initialFocus={confirmCancel}
        onClose={() => setPending(null)}
      >
        {pending && (
          <>
            <p className="text-body-medium">
              {pending.affected === 0
                ? t('memberFields.confirm.textNone', { fields: fieldNames(pending.disabled) })
                : t('memberFields.confirm.text', { count: pending.affected, fields: fieldNames(pending.disabled) })}
            </p>
            <div className="flex flex-wrap justify-end gap-2">
              <Button ref={confirmCancel} variant="ghost" className={wrapButtonClass} onClick={() => setPending(null)}>
                {t('auth.cancel')}
              </Button>
              <Button
                variant="destructive"
                className={wrapButtonClass}
                onClick={() => {
                  const next = pending.next;
                  setPending(null);
                  void apply(next);
                }}
              >
                {t(pending.affected === 0 ? 'memberFields.confirm.submitNone' : 'memberFields.confirm.submit')}
              </Button>
            </div>
          </>
        )}
      </Dialog>
      {reauthDialog}
    </div>
  );
}

/** One switch with the field's name, purpose (for the date of birth also its right) and retention. */
function FieldSwitch({ field, on, onChange }: { field: DetailField; on: boolean; onChange: (on: boolean) => void }) {
  const { t } = useTranslation();
  const hintId = useId();
  return (
    <li className="flex flex-col gap-1 rounded-large bg-surface-container-low p-4">
      <label className="flex min-h-12 cursor-pointer items-center justify-between gap-3">
        <span className="text-body-large">{t(`memberFields.label.${field}`)}</span>
        <input
          type="checkbox"
          role="switch"
          name={field}
          checked={on}
          aria-describedby={hintId}
          onChange={(e) => onChange(e.target.checked)}
          className="size-5 shrink-0 accent-primary"
        />
      </label>
      <p id={hintId} className="text-body-medium text-on-surface-variant">
        {t(`memberFields.purpose.${field}`)} {t('memberFields.settings.retention')}
      </p>
    </li>
  );
}
