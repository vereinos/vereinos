// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/apiaries/components/sharing-tab.tsx, as a section
// "Helfer" instead of a tab: the person comes from the own helpers ("Meine
// Helfer" of the core, guests too) or the member directory, and the share
// holds at once, so there is no e-mail invitation and nothing to accept.
import { LogOut, Trash2, UserPlus } from 'lucide-react';
import { type FormEvent, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useAddMember, useDirectory, useLeaveApiary, useMe, useMembers, useRemoveMember, useUpdateMember } from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field, selectClass } from '@/components/field';
import { Modal } from '@/components/modal';
import { useOfflineReason } from '@/components/offline-reason';
import { MutationError, statusOf } from '@/components/states';
import { formatDate } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';
import { coreOrigin } from '@/lib/topbar';
import type { Apiary, ApiaryMember, HelperEntry } from '@/types';

type Role = ApiaryMember['role'];
const ROLES: Role[] = ['VIEWER', 'EDITOR'];
/** At most this many people show in the dialog (both sections together); more ask to narrow the search. */
export const MAX_SHOWN = 50;

/** The section "Helfer" of an apiary page with network: managing for the owner, leaving for a helper. */
export function ApiarySharing({ apiary }: { apiary: Apiary }) {
  const { manageApiary } = usePermissions();
  if (manageApiary(apiary.role)) return <Members apiary={apiary} />;
  if (apiary.isShared && apiary.role !== 'OWNER') return <Leave apiary={apiary} />;
  return null;
}

function Members({ apiary }: { apiary: Apiary }) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const members = useMembers(apiary.id);
  const update = useUpdateMember(apiary.id);
  const remove = useRemoveMember(apiary.id);
  const offline = useOfflineReason({ text: t('sharing.offline') });
  const [adding, setAdding] = useState(false);
  const [removing, setRemoving] = useState<ApiaryMember | null>(null);
  const [pending, setPending] = useState<Record<string, Role>>({});
  const [status, setStatus] = useState('');
  const nameOf = (m: { userName: string | null }) => m.userName ?? t('sharing.unknown');

  const heading = (
    <h2 id={titleId} className="text-title-large">
      {t('sharing.title')}
    </h2>
  );
  if (members.isPending) {
    return (
      <section className="flex flex-col gap-3" aria-labelledby={titleId}>
        {heading}
        <p role="status" className="text-body-medium text-on-surface-variant">
          {t('state.loading')}
        </p>
      </section>
    );
  }
  if (members.isError) {
    return (
      <section className="flex flex-col gap-3" aria-labelledby={titleId}>
        {heading}
        <Alert role="alert" variant="destructive" className="flex-col">
          <AlertDescription>{t(statusOf(members.error) === 0 ? 'error.offline' : 'sharing.loadError')}</AlertDescription>
          <Button variant="outline" onClick={() => void members.refetch()}>
            {t('action.retry')}
          </Button>
        </Alert>
      </section>
    );
  }

  const list = members.data;
  const changeRole = (m: ApiaryMember, role: Role) => {
    setPending((p) => ({ ...p, [m.id]: role }));
    setStatus('');
    update.mutate(
      { memberId: m.id, role },
      {
        onSuccess: () => setStatus(t('sharing.roleSaved', { name: nameOf(m), role: t(`sharing.role.${role}`) })),
        onSettled: () =>
          setPending((p) => {
            const { [m.id]: _, ...rest } = p;
            return rest;
          }),
      },
    );
  };

  return (
    <section className="flex flex-col gap-3" aria-labelledby={titleId}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        {heading}
        <Button
          type="button"
          variant="outline"
          onClick={() => {
            setStatus('');
            setAdding(true);
          }}
          disabled={!offline.online}
          aria-describedby={offline.describedBy}
        >
          <UserPlus aria-hidden="true" />
          {t('sharing.add')}
        </Button>
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('sharing.intro')}</p>
      {offline.reason}
      <p role="status" className="text-body-medium empty:hidden">
        {status}
      </p>
      {list.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('sharing.empty')}</p>
      ) : (
        <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large">
          {list.map((m) => (
            <li key={m.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-2">
              <div className="flex min-w-0 flex-col">
                <span className="text-body-large break-words">{nameOf(m)}</span>
                <span className="text-body-medium text-on-surface-variant">
                  {t('sharing.since', { date: formatDate(m.joinedAt, i18n.language) })}
                </span>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <select
                  className={selectClass('w-auto')}
                  aria-label={t('sharing.roleOf', { name: nameOf(m) })}
                  value={pending[m.id] ?? m.role}
                  onChange={(e) => changeRole(m, e.target.value as Role)}
                  disabled={!offline.online || m.id in pending}
                  aria-describedby={offline.describedBy}
                >
                  {ROLES.map((r) => (
                    <option key={r} value={r}>
                      {t(`sharing.role.${r}`)}
                    </option>
                  ))}
                </select>
                <Button
                  type="button"
                  variant="outline"
                  aria-label={t('sharing.removeOne', { name: nameOf(m) })}
                  onClick={() => {
                    setStatus('');
                    remove.reset();
                    setRemoving(m);
                  }}
                  disabled={!offline.online}
                  aria-describedby={offline.describedBy}
                >
                  <Trash2 aria-hidden="true" />
                  {t('sharing.remove')}
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}
      <MutationError error={update.error ?? remove.error} />

      <AddDialog
        apiaryId={apiary.id}
        open={adding}
        shared={new Set(list.map((m) => m.userId))}
        onClose={() => setAdding(false)}
        onAdded={(name) => {
          setAdding(false);
          setStatus(t('sharing.added', { name }));
        }}
      />
      <ConfirmDialog
        open={removing !== null}
        title={t('sharing.removeTitle', { name: removing ? nameOf(removing) : '' })}
        text={t('sharing.removeText', { name: removing ? nameOf(removing) : '' })}
        confirm={t('sharing.remove')}
        busy={remove.isPending}
        offlineText={t('sharing.offline')}
        onCancel={() => setRemoving(null)}
        onConfirm={() => {
          if (!removing) return;
          const name = nameOf(removing);
          remove.mutate(removing.id, {
            onSuccess: () => setStatus(t('sharing.removed', { name })),
            onSettled: () => setRemoving(null),
          });
        }}
      />
    </section>
  );
}

function AddDialog({
  apiaryId,
  open,
  shared,
  onClose,
  onAdded,
}: {
  apiaryId: string;
  open: boolean;
  shared: Set<string>;
  onClose: () => void;
  onAdded: (name: string) => void;
}) {
  const { t } = useTranslation();
  const titleId = useId();
  return (
    <Modal open={open} labelledBy={titleId} onClose={onClose}>
      <h2 id={titleId} className="text-headline-small mb-4">
        {t('sharing.addTitle')}
      </h2>
      <AddForm apiaryId={apiaryId} shared={shared} onClose={onClose} onAdded={onAdded} />
    </Modal>
  );
}

/** Mounted only while the dialog is open: the directory loads then and leaves memory after it closes. */
function AddForm({
  apiaryId,
  shared,
  onClose,
  onAdded,
}: {
  apiaryId: string;
  shared: Set<string>;
  onClose: () => void;
  onAdded: (name: string) => void;
}) {
  const { t } = useTranslation();
  const id = useId();
  const directory = useDirectory(true);
  const add = useAddMember(apiaryId);
  const offline = useOfflineReason({ text: t('sharing.offline') });
  const [search, setSearch] = useState('');
  const [selected, setSelected] = useState('');
  const [role, setRole] = useState<Role>('VIEWER');
  const [missing, setMissing] = useState(false);

  const cancel = (
    <Button type="button" variant="ghost" onClick={onClose}>
      {t('action.cancel')}
    </Button>
  );
  if (directory.isPending) {
    return (
      <div className="flex flex-col gap-4">
        <p role="status" className="text-body-medium text-on-surface-variant">
          {t('state.loading')}
        </p>
        <div className="flex justify-end">{cancel}</div>
      </div>
    );
  }
  if (directory.isError) {
    const status = statusOf(directory.error);
    return (
      <div className="flex flex-col gap-4">
        <Alert role="alert" variant="destructive" className="flex-col">
          <AlertDescription>
            {t(status === 503 ? 'sharing.directoryUnavailable' : status === 0 ? 'error.offline' : 'sharing.directoryError')}
          </AlertDescription>
          <Button variant="outline" onClick={() => void directory.refetch()}>
            {t('action.retry')}
          </Button>
        </Alert>
        <div className="flex justify-end">{cancel}</div>
      </div>
    );
  }

  const helpers: HelperEntry[] = directory.data.helpers.filter((p) => !shared.has(p.userId));
  const others = directory.data.members.filter((p) => !shared.has(p.userId));
  const hint = directory.data.helpers.length === 0 ? <NoHelpers /> : null;
  if (helpers.length === 0 && others.length === 0) {
    return (
      <div className="flex flex-col gap-4">
        <p className="text-body-large text-on-surface-variant">{t('sharing.nobodyToAdd')}</p>
        {hint}
        <div className="flex justify-end">{cancel}</div>
      </div>
    );
  }
  const needle = search.trim().toLocaleLowerCase();
  const fits = (p: { name: string }) => needle === '' || p.name.toLocaleLowerCase().includes(needle);
  const helperMatches = helpers.filter(fits);
  const otherMatches = others.filter(fits);
  const matches = [...helperMatches, ...otherMatches];
  // The own helpers come first; together at most MAX_SHOWN.
  const shownHelpers = helperMatches.slice(0, MAX_SHOWN);
  const shownOthers = otherMatches.slice(0, MAX_SHOWN - shownHelpers.length);
  const chosen = matches.find((p) => p.userId === selected);
  const addStatus = statusOf(add.error);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!chosen) {
      setMissing(true);
      return;
    }
    add.mutate({ userId: chosen.userId, role }, { onSuccess: () => onAdded(chosen.name) });
  };
  const option = (p: { userId: string; name: string; guest?: boolean }) => (
    <label key={p.userId} className="text-body-large flex min-h-12 items-center gap-3">
      <input
        type="radio"
        name={`${id}-person`}
        value={p.userId}
        checked={selected === p.userId}
        onChange={() => {
          setSelected(p.userId);
          setMissing(false);
        }}
        className="accent-primary size-5 shrink-0"
      />
      <span className="min-w-0 break-words">{p.name}</span>
      {p.guest && <Badge variant="secondary">{t('sharing.guest')}</Badge>}
    </label>
  );

  return (
    <form noValidate className="flex flex-col gap-4" onSubmit={submit}>
      <Field label={t('sharing.search')}>
        {/* The directory loads after the dialog opened (focus on "Abbrechen" then): autoFocus moves it here once ready. */}
        <Input type="search" autoComplete="off" autoFocus value={search} onChange={(e) => setSearch(e.target.value)} />
      </Field>
      {/* One radio group over both sections: one person is chosen, wherever they stand. */}
      <fieldset
        className="flex flex-col gap-1"
        aria-invalid={missing && !chosen ? true : undefined}
        aria-describedby={missing && !chosen ? `${id}-person` : undefined}
      >
        <legend className="text-title-small mb-2">{t('sharing.person')}</legend>
        {(helpers.length > 0 || hint) && (
          <>
            <h3 id={`${id}-helpers`} className="text-label-large text-on-surface-variant mt-1">
              {t('sharing.myHelpers')}
            </h3>
            {hint}
            <div role="group" aria-labelledby={`${id}-helpers`} className="flex flex-col gap-1">
              {shownHelpers.map(option)}
            </div>
          </>
        )}
        {others.length > 0 && (
          <>
            <h3 id={`${id}-others`} className="text-label-large text-on-surface-variant mt-3">
              {t('sharing.otherMembers')}
            </h3>
            <div role="group" aria-labelledby={`${id}-others`} className="flex flex-col gap-1">
              {shownOthers.map(option)}
            </div>
          </>
        )}
        {shownHelpers.some((p) => p.guest) && <p className="text-body-medium text-on-surface-variant">{t('sharing.guestHint')}</p>}
        {matches.length === 0 && <p className="text-body-medium text-on-surface-variant">{t('sharing.noMatch')}</p>}
        {matches.length > MAX_SHOWN && (
          <p className="text-body-medium text-on-surface-variant">{t('sharing.narrow', { count: MAX_SHOWN })}</p>
        )}
        {missing && !chosen && (
          <p id={`${id}-person`} className="text-body-small text-error">
            {t('sharing.pick')}
          </p>
        )}
      </fieldset>
      <fieldset className="flex flex-col gap-1">
        <legend className="text-title-small mb-2">{t('sharing.roleTitle')}</legend>
        {ROLES.map((r) => (
          <label key={r} className="text-body-large flex min-h-12 items-center gap-3">
            <input
              type="radio"
              name={`${id}-role`}
              value={r}
              checked={role === r}
              onChange={() => setRole(r)}
              className="accent-primary size-5 shrink-0"
            />
            {t(`sharing.role.${r}`)}
          </label>
        ))}
      </fieldset>
      {add.error !== null &&
        (addStatus === 503 || addStatus === 409 ? (
          <Alert role="alert" variant="destructive">
            <AlertDescription>{t(addStatus === 503 ? 'sharing.directoryUnavailable' : 'sharing.taken')}</AlertDescription>
          </Alert>
        ) : (
          <MutationError error={add.error} />
        ))}
      {offline.reason}
      <div className="flex flex-wrap justify-end gap-2">
        {cancel}
        <Button type="submit" disabled={add.isPending || !offline.online} aria-describedby={offline.describedBy}>
          {t('sharing.addConfirm')}
        </Button>
      </div>
    </form>
  );
}

/** Without own helpers: where to invite them in the core (also guests without membership). */
function NoHelpers() {
  const { t } = useTranslation();
  const me = useMe();
  const core = me.isSuccess ? coreOrigin(me.data.coreUrl) : null;
  return (
    <p className="text-body-medium text-on-surface-variant">
      {t('sharing.noHelpers')}{' '}
      {core && (
        <a href={`${core}/konto/helfer`} className="text-primary underline underline-offset-4">
          {t('sharing.myHelpersLink')}
        </a>
      )}
    </p>
  );
}

/** A helper at an apiary of someone else: the own role and "Stand verlassen". */
function Leave({ apiary }: { apiary: Apiary }) {
  const { t } = useTranslation();
  const titleId = useId();
  const navigate = useNavigate();
  const leave = useLeaveApiary(apiary.id);
  const offline = useOfflineReason({ text: t('sharing.offline') });
  const [confirming, setConfirming] = useState(false);
  return (
    <section className="flex flex-col items-start gap-3" aria-labelledby={titleId}>
      <h2 id={titleId} className="text-title-large">
        {t('sharing.sharedTitle')}
      </h2>
      <p className="text-body-large">{t('sharing.shared', { role: t(`sharing.role.${apiary.role}`) })}</p>
      <Button
        type="button"
        variant="outline"
        onClick={() => {
          leave.reset();
          setConfirming(true);
        }}
        disabled={!offline.online}
        aria-describedby={offline.describedBy}
      >
        <LogOut aria-hidden="true" />
        {t('sharing.leave')}
      </Button>
      {offline.reason}
      <MutationError error={leave.error} />
      <ConfirmDialog
        open={confirming}
        title={t('sharing.leaveTitle', { name: apiary.name })}
        text={t('sharing.leaveText')}
        confirm={t('sharing.leave')}
        busy={leave.isPending}
        offlineText={t('sharing.offline')}
        onCancel={() => setConfirming(false)}
        onConfirm={() =>
          leave.mutate(undefined, {
            onSuccess: () => navigate('/apiaries', { replace: true }),
            onSettled: () => setConfirming(false),
          })
        }
      />
    </section>
  );
}
