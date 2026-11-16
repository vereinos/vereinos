import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { DialogButtons, DialogError } from '@/components/department-dialogs';
import { Dialog } from '@/components/dialog';
import { HelpLink } from '@/components/help-link';
import { TextField } from '@/components/text-field';
import { wrapButtonClass } from '@/components/wrap-button';
import { helpHref } from '@/lib/help';
import { deleteRole, principalsOf, renameRole, ROLE_NAME_MAX, type Role } from '@/lib/roles';
import { checkRoleFields, useRoleWrite } from './role-editor';

type WithReauth = <T>(action: () => Promise<T>) => Promise<T>;

/** A new name for a role (PATCH); the id stays. */
export function RenameRoleDialog({
  role,
  withReauth,
  onClose,
  onSaved,
  onStale,
}: {
  role: Role | null;
  withReauth: WithReauth;
  onClose: () => void;
  onSaved: (role: Role) => void;
  onStale: () => void;
}) {
  const { t } = useTranslation();
  const input = useRef<HTMLInputElement>(null);
  const run = useRoleWrite(withReauth);
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [retry, setRetry] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!role) return;
    setName(role.name);
    setError('');
    setMessage('');
    setRetry(false);
  }, [role?.id]);

  async function submit(e?: FormEvent) {
    e?.preventDefault();
    if (busy || !role) return;
    setMessage('');
    setRetry(false);
    const found = checkRoleFields({ name });
    if (found.name) {
      setError(t(found.name));
      input.current?.focus();
      return;
    }
    setBusy(true);
    const result = await run(() => renameRole(role.id, name.trim()));
    setBusy(false);
    if ('ok' in result) return onSaved(result.ok);
    const p = result.problem;
    if (!p) return;
    if (p.stale === 'roles') return onStale();
    setError(p.fields.name ? t(p.fields.name) : '');
    setMessage(p.message ? t(p.message) : '');
    setRetry(p.retry === true);
    if (p.fields.name) input.current?.focus();
  }

  return (
    <Dialog open={role !== null} title={t('roles.rename.title')} onClose={onClose} initialFocus={input}>
      {role && (
        <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
          <TextField
            ref={input}
            label={t('roles.editor.name')}
            hint={t('roles.rename.hint', { id: role.id })}
            error={error || undefined}
            name="name"
            autoComplete="off"
            maxLength={ROLE_NAME_MAX}
            value={name}
            onChange={(e) => {
              setName(e.target.value);
              setError('');
            }}
          />
          <DialogError message={message} />
          <DialogButtons submitLabel={t('roles.rename.confirm')} onCancel={onClose} busy={busy}>
            {retry && (
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => void submit()}>
                {t('roles.error.retry')}
              </Button>
            )}
          </DialogButtons>
        </form>
      )}
    </Dialog>
  );
}

type Count = { state: 'loading' } | { state: 'ready'; count: number } | { state: 'error' };

/**
 * Asks before a role is deleted, with the number of accounts that hold it
 * (never who). Cancel has the focus. own: the signed-in account holds it.
 */
export function DeleteRoleDialog({
  role,
  own,
  withReauth,
  onClose,
  onDeleted,
  onStale,
  returnFocus,
}: {
  role: Role | null;
  own: boolean;
  withReauth: WithReauth;
  onClose: () => void;
  onDeleted: (role: Role) => void;
  onStale: () => void;
  returnFocus?: () => void;
}) {
  const { t } = useTranslation();
  const cancel = useRef<HTMLButtonElement>(null);
  const run = useRoleWrite(withReauth);
  const [count, setCount] = useState<Count>({ state: 'loading' });
  const [message, setMessage] = useState('');
  const [retry, setRetry] = useState(false);
  const [busy, setBusy] = useState(false);
  const deleted = useRef(false);

  useEffect(() => {
    if (!role) return;
    deleted.current = false;
    setMessage('');
    setRetry(false);
    setCount({ state: 'loading' });
    const controller = new AbortController();
    principalsOf(role.id, controller.signal).then(
      (ps) => !controller.signal.aborted && setCount({ state: 'ready', count: ps.length }),
      () => !controller.signal.aborted && setCount({ state: 'error' }),
    );
    return () => controller.abort();
  }, [role?.id]);

  async function submit(e?: FormEvent) {
    e?.preventDefault();
    if (busy || !role) return;
    setMessage('');
    setRetry(false);
    setBusy(true);
    const result = await run(() => deleteRole(role.id));
    setBusy(false);
    if ('ok' in result) {
      deleted.current = true;
      return onDeleted(role);
    }
    const p = result.problem;
    if (!p) return;
    if (p.stale === 'roles') return onStale();
    setMessage(p.message ? t(p.message) : t('roles.error.general'));
    setRetry(p.retry === true);
  }

  return (
    <Dialog
      open={role !== null}
      title={t('roles.delete.title')}
      onClose={onClose}
      role="alertdialog"
      initialFocus={cancel}
      // The button that opened the dialog is gone with the role.
      returnFocus={deleted.current ? returnFocus : undefined}
    >
      {role && (
        <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
          <p className="text-body-medium">{t('roles.delete.text', { role: role.name })}</p>
          <p className="text-body-medium" aria-live="polite">
            {count.state === 'loading'
              ? t('roles.delete.counting')
              : count.state === 'error'
                ? t('roles.delete.countError')
                : count.count === 0
                  ? t('roles.delete.none')
                  : t('roles.delete.holders', { count: count.count })}
          </p>
          {own && (
            <p role="note" className="rounded-medium bg-error-container p-3 text-body-medium text-on-error-container">
              {t('roles.delete.own')}
            </p>
          )}
          <HelpLink href={helpHref('rollen', 'loeschen')}>{t('roles.delete.help')}</HelpLink>
          <DialogError message={message} />
          <DialogButtons submitLabel={t('roles.delete.confirm')} onCancel={onClose} busy={busy} cancelRef={cancel}>
            {retry && (
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => void submit()}>
                {t('roles.error.retry')}
              </Button>
            )}
          </DialogButtons>
        </form>
      )}
    </Dialog>
  );
}
