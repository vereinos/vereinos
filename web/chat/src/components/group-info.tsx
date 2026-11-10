import { ArrowLeft, LogOut, Pencil, UserPlus } from 'lucide-react';
import { type FormEvent, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, Navigate, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Label } from '@vereinos/ui/components/label';
import { Textarea } from '@vereinos/ui/components/textarea';
import { type Conversation, length, MAX_DESCRIPTION, MAX_NAME } from '@/lib/api';
import { useChat } from '@/lib/context';
import { ConfirmDialog } from './confirm-dialog';
import { errorKey } from './errors';
import { useNameText } from './names';

/**
 * The name of the role a group is bound to, from the own roles (loaded
 * once). Null while they load, without the role directory, or when the
 * person no longer holds the role and the reconciliation has not taken
 * her out yet.
 */
export function useRoleName(role: string | null): string | null {
  const [{ roles }, store] = useChat();
  useEffect(() => {
    if (role !== null) store.ensureRoles();
  }, [store, role]);
  if (role === null || roles.status !== 'ok') return null;
  return roles.list.find((r) => r.id === role)?.name ?? null;
}

/** Errors of the group info with a text of their own; anything else is errors.generic. */
const ERRORS = new Set(['forbidden', 'unknown_subject', 'directory_unavailable', 'rate_limited', 'network']);

/** The text key of a failed call on the group info and its pages. */
export function infoErrorKey(code: string): string {
  return errorKey(ERRORS.has(code) ? code : 'generic', 'groupInfo');
}

/** Whether the person leads the plain group c: only then she may change it. */
export function leads(c: Conversation, me: string | undefined): boolean {
  return c.role === null && c.members.some((m) => m.subject === me && m.role === 'lead');
}

/**
 * The group of a page under /c/:id/info: while the list loads, the
 * loading text; a conversation that is not there, "not found".
 */
export function GroupMissing({ loaded }: { loaded: boolean }) {
  const { t } = useTranslation();
  if (!loaded) {
    return (
      <p role="status" className="text-body-medium text-on-surface-variant p-4">
        {t('app.loading')}
      </p>
    );
  }
  return (
    <div className="flex flex-col items-start gap-4 p-4">
      <p className="text-body-large">{t('history.notFound')}</p>
      <Button asChild variant="outline">
        <Link to="/">{t('history.back')}</Link>
      </Button>
    </div>
  );
}

type Asking = { kind: 'remove'; subject: string; name: string } | { kind: 'leave' } | null;

/**
 * Information on a group: name, description and members, with the lead
 * marked. In a plain group the lead changes name and description, adds
 * and removes members; everyone may leave. A role group says that its
 * members come and go with the role and offers none of this. Rights are
 * the server's to check; the page only leaves out what cannot work.
 */
export function GroupInfo({ id }: { id: number }) {
  const { t, i18n } = useTranslation();
  const [state, store] = useChat();
  const navigate = useNavigate();
  const name = useNameText();
  const heading = useRef<HTMLHeadingElement>(null);
  const membersHeading = useRef<HTMLHeadingElement>(null);
  const editButton = useRef<HTMLButtonElement>(null);
  const conv = state.conversations.find((c) => c.id === id);
  const roleName = useRoleName(conv?.role ?? null);
  const me = state.me?.subject;
  const [editing, setEditing] = useState(false);
  const [asking, setAsking] = useState<Asking>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [announce, setAnnounce] = useState('');

  // Back to "Bearbeiten" once the form is gone.
  const wasEditing = useRef(false);
  useEffect(() => {
    if (wasEditing.current && !editing) editButton.current?.focus();
    wasEditing.current = editing;
  }, [editing]);

  const shown = conv?.kind === 'group';
  useEffect(() => {
    if (shown) heading.current?.focus();
  }, [id, shown]);

  if (!conv) return <GroupMissing loaded={state.conversationsLoaded} />;
  if (conv.kind !== 'group') return <Navigate to={`/c/${id}`} replace />;

  const plain = conv.role === null;
  const lead = leads(conv, me);

  // The own person first, then the others by name.
  const collator = new Intl.Collator(i18n.language, { sensitivity: 'base' });
  const members = conv.members
    .map((m) => ({ ...m, self: m.subject === me, label: m.subject === me ? t('history.you') : name(m.subject) }))
    .sort((a, b) => Number(b.self) - Number(a.self) || collator.compare(a.label, b.label));
  const leadCount = conv.members.filter((m) => m.role === 'lead').length;
  const leaveText =
    conv.members.length <= 1
      ? t('groupInfo.leaveTextLast')
      : lead && leadCount === 1
        ? t('groupInfo.leaveTextLead')
        : t('groupInfo.leaveText');

  const confirm = async () => {
    if (!asking || busy) return;
    setBusy(true);
    setError(null);
    const subject = asking.kind === 'leave' ? (me ?? '') : asking.subject;
    const failed = await store.removeMember(id, subject);
    setBusy(false);
    if (asking.kind === 'leave' && failed === null) {
      navigate('/');
      return;
    }
    setAsking(null);
    if (failed !== null) setError(failed);
    else if (asking.kind === 'remove') setAnnounce(t('groupInfo.removed', { name: asking.name }));
  };

  return (
    <section aria-labelledby="group-info-title" className="flex min-h-0 flex-1 flex-col" data-group-info={id}>
      <header className="border-outline-variant flex min-h-16 items-center gap-1 border-b px-2">
        <Button variant="ghost" size="icon" aria-label={t('groupInfo.back')} onClick={() => navigate(`/c/${id}`)}>
          <ArrowLeft aria-hidden="true" />
        </Button>
        <h2 id="group-info-title" ref={heading} tabIndex={-1} className="text-title-large min-w-0 truncate ps-2 outline-none">
          {t('groupInfo.title')}
        </h2>
      </header>
      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
        <p role="status" className="sr-only" data-announce>
          {announce}
        </p>
        {error && (
          <p role="alert" className="text-error text-body-medium" data-group-info-error>
            {t(infoErrorKey(error))}
          </p>
        )}
        {editing && lead ? (
          <GroupEdit
            conv={conv}
            onDone={(saved) => {
              setEditing(false);
              if (saved) setAnnounce(t('groupInfo.saved'));
            }}
            onError={setError}
          />
        ) : (
          <div className="flex flex-col items-start gap-2">
            <div className="flex w-full flex-col gap-1">
              <p className="text-headline-small break-words" data-group-name>
                {conv.name}
              </p>
              {conv.description !== '' && (
                <p className="text-body-large text-on-surface-variant break-words whitespace-pre-wrap" data-group-description>
                  {conv.description}
                </p>
              )}
            </div>
            {lead && (
              <Button
                ref={editButton}
                variant="outline"
                onClick={() => {
                  setError(null);
                  setEditing(true);
                }}
              >
                <Pencil aria-hidden="true" />
                {t('groupInfo.edit')}
              </Button>
            )}
          </div>
        )}
        {conv.role && (
          <p className="bg-secondary-container text-on-secondary-container text-body-medium rounded-medium break-words px-4 py-3" data-role-note>
            {roleName === null ? t('groupInfo.roleNoteUnnamed') : t('groupInfo.roleNote', { role: roleName })}
          </p>
        )}
        <section aria-labelledby="group-members-title" className="flex flex-col gap-1">
          <h3 id="group-members-title" ref={membersHeading} tabIndex={-1} className="text-title-medium outline-none">
            {t('groupInfo.members', { count: members.length })}
          </h3>
          {lead && (
            <Button asChild variant="ghost" className="self-start">
              <Link to={`/c/${id}/info/neu`} data-add-members>
                <UserPlus aria-hidden="true" />
                {t('groupInfo.add')}
              </Link>
            </Button>
          )}
          <ul data-members>
            {members.map((m) => (
              <li key={m.subject} className="flex min-h-12 items-center gap-3" data-member={m.subject}>
                <span className="text-body-large min-w-0 flex-1 truncate" data-member-name>
                  {m.label}
                </span>
                {m.role === 'lead' && (
                  <span className="text-label-medium text-on-surface-variant shrink-0" data-lead>
                    {t('groupInfo.lead')}
                  </span>
                )}
                {lead && !m.self && (
                  <Button
                    variant="ghost"
                    className="shrink-0"
                    aria-label={t('groupInfo.removeNamed', { name: m.label })}
                    onClick={() => {
                      setError(null);
                      setAsking({ kind: 'remove', subject: m.subject, name: m.label });
                    }}
                  >
                    {t('groupInfo.remove')}
                  </Button>
                )}
              </li>
            ))}
          </ul>
        </section>
        {plain && (
          <div className="border-outline-variant border-t pt-4">
            <Button
              variant="ghost"
              className="text-error hover:bg-error/8"
              onClick={() => {
                setError(null);
                setAsking({ kind: 'leave' });
              }}
            >
              <LogOut aria-hidden="true" />
              {t('groupInfo.leave')}
            </Button>
          </div>
        )}
      </div>
      <ConfirmDialog
        open={asking !== null}
        title={
          asking?.kind === 'remove' ? t('groupInfo.removeTitle', { name: asking.name }) : t('groupInfo.leaveTitle')
        }
        text={asking?.kind === 'remove' ? t('groupInfo.removeText', { name: asking.name }) : leaveText}
        confirm={asking?.kind === 'remove' ? t('groupInfo.remove') : t('groupInfo.leaveConfirm')}
        cancel={t('groupInfo.cancel')}
        busy={busy}
        onConfirm={() => void confirm()}
        onCancel={() => setAsking(null)}
        fallback={() => membersHeading.current}
      />
    </section>
  );
}

/** Name and description of a plain group in place, for its lead. */
function GroupEdit({
  conv,
  onDone,
  onError,
}: {
  conv: Conversation;
  onDone: (saved: boolean) => void;
  onError: (code: string | null) => void;
}) {
  const { t } = useTranslation();
  const [, store] = useChat();
  const ids = { name: useId(), description: useId() };
  const field = useRef<HTMLInputElement>(null);
  const [name, setName] = useState(conv.name);
  const [description, setDescription] = useState(conv.description);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    field.current?.focus();
  }, []);

  const trimmed = name.trim();
  const nameOK = trimmed !== '' && length(trimmed) <= MAX_NAME;
  const descriptionOK = length(description.trim()) <= MAX_DESCRIPTION;

  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (!nameOK || !descriptionOK || busy) return;
    // Only what changed; nothing changed needs no call.
    const change: { name?: string; description?: string } = {};
    if (trimmed !== conv.name) change.name = trimmed;
    if (description.trim() !== conv.description) change.description = description.trim();
    if (change.name === undefined && change.description === undefined) {
      onDone(false);
      return;
    }
    setBusy(true);
    onError(null);
    const failed = await store.updateGroup(conv.id, change);
    setBusy(false);
    if (failed === null) onDone(true);
    else onError(failed);
  };

  return (
    <form className="flex flex-col gap-4" onSubmit={(e) => void save(e)} noValidate data-group-edit>
      <div className="flex flex-col gap-1">
        <Label htmlFor={ids.name}>{t('newGroup.name')}</Label>
        <Input
          id={ids.name}
          ref={field}
          value={name}
          maxLength={MAX_NAME * 2}
          autoComplete="off"
          required
          aria-invalid={!nameOK || undefined}
          aria-describedby={nameOK ? undefined : `${ids.name}-error`}
          onChange={(e) => setName(e.target.value)}
        />
        {!nameOK && (
          <p id={`${ids.name}-error`} className="text-error text-body-small">
            {t(trimmed === '' ? 'newGroup.nameEmpty' : 'newGroup.nameTooLong', { max: MAX_NAME })}
          </p>
        )}
      </div>
      <div className="flex flex-col gap-1">
        <Label htmlFor={ids.description}>{t('newGroup.description')}</Label>
        <Textarea
          id={ids.description}
          value={description}
          maxLength={MAX_DESCRIPTION * 2}
          aria-invalid={!descriptionOK || undefined}
          aria-describedby={descriptionOK ? undefined : `${ids.description}-error`}
          onChange={(e) => setDescription(e.target.value)}
        />
        {!descriptionOK && (
          <p id={`${ids.description}-error`} className="text-error text-body-small">
            {t('newGroup.descriptionTooLong', { max: MAX_DESCRIPTION })}
          </p>
        )}
      </div>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={!nameOK || !descriptionOK || busy}>
          {t('groupInfo.save')}
        </Button>
        <Button type="button" variant="ghost" onClick={() => onDone(false)}>
          {t('groupInfo.cancel')}
        </Button>
      </div>
    </form>
  );
}
