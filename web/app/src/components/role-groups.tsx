import { useCallback, useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { createPortal } from 'react-dom';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ChevronDown, Plus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Select } from '@vereinos/ui/components/select';
import { ConfirmDialog, DialogButtons, DialogError } from '@/components/department-dialogs';
import { Dialog } from '@/components/dialog';
import { HelpLink } from '@/components/help-link';
import { ReachCancelled } from '@/components/reach-confirm-dialog';
import { ReauthCancelled } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { Hint } from '@/components/hint';
import { ApiError } from '@/lib/auth';
import { GROUPS_PATH, listGroups, type Group } from '@/lib/groups';
import { helpHref } from '@/lib/help';
import { bindGroup, roleGroups, unbindGroup, type Role, type RoleGroupBinding } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { KindChip } from '@/pages/admin-groups';
import { Description } from './description';

type Data = { state: 'loading' } | { state: 'error' } | { state: 'ready'; bindings: RoleGroupBinding[]; groups: Map<string, Group> | null };

const headerClass =
  'flex min-h-12 w-full cursor-pointer items-center justify-between gap-3 rounded-medium px-4 py-2 text-left hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';
const linkClass =
  'flex min-h-12 items-center rounded-small text-body-large text-on-surface wrap-anywhere underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/**
 * The text for a failed bind or unbind: admin_not_allowed, forbidden,
 * not_found and too_many have their own; anything else the general one.
 * '' when there is nothing to show (cancelled, signed out).
 */
export function useBindErrorText(): (err: unknown) => string {
  const { t } = useTranslation();
  const handleError = useApiError();
  return useCallback(
    (err: unknown) => {
      if (err instanceof ReauthCancelled || err instanceof ReachCancelled) return '';
      if (handleError(err) === 'unauthenticated') return '';
      if (err instanceof ApiError) {
        if (err.status === 400 && err.code === 'admin_not_allowed') return t('roles.groups.error.adminNotAllowed');
        if (err.status === 400 && err.fields.group === 'too_many') return t('roles.groups.error.tooMany');
        if (err.status === 403 && err.code === 'forbidden') return t('roles.groups.error.forbidden');
        if (err.status === 404) return t('roles.groups.error.notFound');
      }
      return t('roles.groups.error.general');
    },
    [handleError, t],
  );
}

/**
 * "Groups" of the role editor: the groups the role is bound to, with kind,
 * reach and a link, and binding and unbinding at once (each with the
 * confirmation of the person and, for a rule group and a sensitive right,
 * of the reach). Folded like the groups of rights. Without
 * core.groups.read only the number of bindings shows; binding needs the
 * names, so it is not offered. Never for admin: the core refuses it.
 */
export function RoleGroupsSection({
  role,
  canReadGroups,
  open,
  onToggleOpen,
  withReauth,
  withReach,
  onChanged,
}: {
  role: Role;
  canReadGroups: boolean;
  open: boolean;
  onToggleOpen: () => void;
  withReauth: <T>(action: () => Promise<T>) => Promise<T>;
  withReach: <T>(send: (confirmReach?: number) => Promise<T>) => Promise<T>;
  onChanged: () => void;
}) {
  const { t } = useTranslation();
  const handleError = useApiError();
  const errorText = useBindErrorText();
  const panel = useId();
  const baseId = useId();
  const [data, setData] = useState<Data>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [adding, setAdding] = useState(false);
  const [unbinding, setUnbinding] = useState<RoleGroupBinding | null>(null);
  const [notice, setNotice] = useState('');

  const load = useCallback(
    async (signal?: AbortSignal): Promise<Data> => {
      try {
        const [bindings, groups] = await Promise.all([roleGroups(role.id, signal), canReadGroups ? listGroups(signal) : Promise.resolve(null)]);
        return { state: 'ready', bindings, groups: groups && new Map(groups.map((g) => [g.id, g])) };
      } catch (err) {
        handleError(err);
        return { state: 'error' };
      }
    },
    [role.id, canReadGroups, handleError],
  );

  useEffect(() => {
    const controller = new AbortController();
    setData({ state: 'loading' });
    void load(controller.signal).then((d) => !controller.signal.aborted && setData(d));
    return () => controller.abort();
  }, [load, attempt]);

  const reload = async () => setData(await load());
  const name = (id: string) => (data.state === 'ready' && data.groups?.get(id)?.name) || t('roles.groups.unknownGroup');
  const bound = data.state === 'ready' ? new Set(data.bindings.map((b) => b.groupId)) : new Set<string>();
  const candidates = data.state === 'ready' && data.groups ? [...data.groups.values()].filter((g) => !bound.has(g.id)) : [];

  const countText =
    data.state === 'ready'
      ? data.bindings.length === 0
        ? t('roles.groups.countNone')
        : t('roles.groups.count', { count: data.bindings.length })
      : data.state === 'loading'
        ? t('roles.groups.loading')
        : t('roles.groups.loadErrorShort');

  async function bind(groupId: string): Promise<string> {
    setNotice('');
    try {
      await withReauth(() => withReach((n) => bindGroup(role.id, groupId, n)));
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) void reload();
      return errorText(err);
    }
    setAdding(false);
    await reload();
    setNotice(t('roles.groups.notice.bound', { name: name(groupId) }));
    onChanged();
    return '';
  }

  async function unbind(b: RoleGroupBinding): Promise<string> {
    setNotice('');
    try {
      await withReauth(() => unbindGroup(role.id, b.groupId));
    } catch (err) {
      return errorText(err);
    }
    setUnbinding(null);
    await reload();
    setNotice(t('roles.groups.notice.unbound', { name: name(b.groupId) }));
    onChanged();
    return '';
  }

  return (
    <section className="rounded-medium bg-surface-container-low" data-role-groups="">
      <h3 className="text-title-small">
        <button type="button" aria-expanded={open} aria-controls={panel} onClick={onToggleOpen} className={headerClass}>
          <span className="flex min-w-0 flex-col">
            <span>{t('roles.groups.title')}</span>
            <span className="text-body-small text-on-surface-variant" data-role-groups-count="">
              {countText}
            </span>
          </span>
          <ChevronDown aria-hidden="true" className={cn('size-5 shrink-0 transition-transform', open && 'rotate-180')} />
        </button>
      </h3>
      <div id={panel} hidden={!open} className="flex flex-col gap-3 px-4 pb-4">
        <Description className="text-body-medium text-on-surface-variant">{t('roles.groups.intro')}</Description>
        {data.state === 'loading' && (
          <p role="status" className="text-body-medium">
            {t('roles.groups.loading')}
          </p>
        )}
        {data.state === 'error' && (
          <div className="flex flex-col items-start gap-2">
            <p role="alert" className="text-body-medium">
              {t('roles.groups.loadError')}
            </p>
            <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
              {t('roles.groups.retry')}
            </Button>
          </div>
        )}
        {data.state === 'ready' && !data.groups && (
          <p role="note" className="text-body-medium" data-role-groups-hidden="">
            {t('roles.groups.noRead', { count: data.bindings.length })}
          </p>
        )}
        {data.state === 'ready' && data.groups && (
          <>
            {data.bindings.length === 0 ? (
              <p className="text-body-medium">{t('roles.groups.empty')}</p>
            ) : (
              <ul className="flex flex-col">
                {data.bindings.map((b) => (
                  <li
                    key={b.groupId}
                    className="flex flex-wrap items-center justify-between gap-2 border-b border-outline-variant py-1 last:border-b-0"
                    data-role-group={b.groupId}
                  >
                    <span className="flex min-w-0 flex-col">
                      <Link to={`${GROUPS_PATH}/${encodeURIComponent(b.groupId)}`} id={`${baseId}-${b.groupId}`} className={linkClass}>
                        {name(b.groupId)}
                      </Link>
                      <span className="flex flex-wrap items-center gap-2">
                        <KindChip kind={b.kind} />
                        <span className="text-body-medium text-on-surface-variant" data-reach="">
                          {t('roles.groups.reach', { count: b.reach })}
                        </span>
                      </span>
                    </span>
                    <Hint name="roles.unbindGroup">
                      <Button
                        type="button"
                        variant="ghost"
                        className={wrapButtonClass}
                        aria-describedby={`${baseId}-${b.groupId}`}
                        onClick={() => {
                          setNotice('');
                          setUnbinding(b);
                        }}
                      >
                        {t('roles.groups.unbind')}
                      </Button>
                    </Hint>
                  </li>
                ))}
              </ul>
            )}
            <Button
              type="button"
              variant="outline"
              className={cn('self-start', wrapButtonClass)}
              onClick={() => {
                setNotice('');
                setAdding(true);
              }}
            >
              <Plus aria-hidden="true" />
              {t('roles.groups.add')}
            </Button>
          </>
        )}
        <p role="status" aria-live="polite" className="text-body-medium empty:sr-only">
          {notice}
        </p>
        <HelpLink href={helpHref('rollen', 'gruppen')}>{t('roles.groups.help')}</HelpLink>
      </div>
      {/* In body: the section sits inside the form of the editor. React still passes events on
          through the portal, so a submit of these dialogs stops here. */}
      {createPortal(
        <div className="contents" onSubmit={(e) => e.stopPropagation()}>
          <AddGroupDialog open={adding} candidates={candidates} onClose={() => setAdding(false)} onBind={bind} />
          <ConfirmDialog
            open={unbinding !== null}
            title={t('roles.groups.unbindTitle')}
            text={unbinding ? t('roles.groups.unbindText', { group: name(unbinding.groupId), role: role.name }) : ''}
            confirmLabel={t('roles.groups.unbind')}
            onClose={() => setUnbinding(null)}
            onConfirm={() => (unbinding ? unbind(unbinding) : Promise.resolve(''))}
          />
        </div>,
        document.body,
      )}
    </section>
  );
}

/** Choose a group the role is not bound to yet; binding resolves to an error text or ''. */
function AddGroupDialog({
  open,
  candidates,
  onClose,
  onBind,
}: {
  open: boolean;
  candidates: Group[];
  onClose: () => void;
  onBind: (groupId: string) => Promise<string>;
}) {
  const { t } = useTranslation();
  const selectId = useId();
  const select = useRef<HTMLSelectElement>(null);
  const [chosen, setChosen] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open) {
      setChosen('');
      setError('');
    }
  }, [open]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (!chosen) {
      setError(t('roles.groups.chooseRequired'));
      select.current?.focus();
      return;
    }
    setBusy(true);
    try {
      setError(await onBind(chosen));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={t('roles.groups.addTitle')} onClose={onClose} initialFocus={candidates.length > 0 ? select : undefined}>
      {candidates.length === 0 ? (
        <>
          <p className="text-body-medium">{t('roles.groups.noCandidates')}</p>
          <div className="flex justify-end">
            <Button type="button" variant="ghost" className={wrapButtonClass} onClick={onClose}>
              {t('departments.dialog.cancel')}
            </Button>
          </div>
        </>
      ) : (
        <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
          <p className="text-body-medium">{t('roles.groups.addIntro')}</p>
          <label htmlFor={selectId} className="text-body-medium text-on-surface-variant">
            {t('roles.groups.choose')}
          </label>
          <Select
            ref={select}
            id={selectId}
            name="group"
            value={chosen}
            aria-invalid={error ? true : undefined}
            onChange={(e) => {
              setChosen(e.target.value);
              setError('');
            }}
          >
            <option value="">{t('roles.groups.choosePlaceholder')}</option>
            {candidates.map((g) => (
              <option key={g.id} value={g.id}>
                {t(`roles.groups.option.${g.kind}`, { name: g.name })}
              </option>
            ))}
          </Select>
          <DialogError message={error} />
          <DialogButtons submitLabel={t('roles.groups.bind')} onCancel={onClose} busy={busy} />
        </form>
      )}
    </Dialog>
  );
}
