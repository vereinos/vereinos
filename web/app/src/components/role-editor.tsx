import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { DialogButtons, DialogError } from '@/components/department-dialogs';
import { Dialog } from '@/components/dialog';
import { HelpLink } from '@/components/help-link';
import { TextField } from '@/components/text-field';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import { helpHref } from '@/lib/help';
import {
  CORE_GROUP,
  createRole,
  localText,
  RESERVED_ROLE_ID,
  rightLabelKey,
  rightsGrantable,
  ROLE_ID_PATTERN,
  ROLE_NAME_MAX,
  setRoleRights,
  suggestRoleId,
  type Grants,
  type RightGroup,
  type Role,
} from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';
import { ReauthCancelled } from './reauth-dialog';

/** Fields of a role a write can fail on. */
export type RoleField = 'id' | 'name';

/**
 * What a failed write of the role API means for the dialog: i18n keys for
 * fields and for the whole form, whether "try again" helps and what to
 * load again. Never the input or the raw code.
 */
export interface RoleProblem {
  fields: Partial<Record<RoleField, string>>;
  message?: string;
  retry?: boolean;
  /** roles: the role is gone (404); catalog: a right is gone (unknown_right). */
  stale?: 'roles' | 'catalog';
}

const FIELD_CODES: Record<RoleField, readonly string[]> = {
  id: ['required', 'invalid', 'reserved', 'exists'],
  name: ['required', 'too_long', 'invalid_chars'],
};

const fieldKey = (field: RoleField, code: string) =>
  `roles.field.${field}.${FIELD_CODES[field].includes(code) ? code : field === 'id' ? 'invalid' : 'invalid_chars'}`;

/** Maps an error of the role API to a RoleProblem (docs/rollen.md, "Fehler"). */
export function roleProblem(err: unknown): RoleProblem {
  if (err instanceof ApiError) {
    if (err.status === 409 && err.code === 'exists') return { fields: { id: fieldKey('id', 'exists') } };
    if (err.status === 409 && err.code === 'builtin') return { fields: {}, message: 'roles.editor.error.builtin' };
    if (err.status === 403 && err.code === 'forbidden') return { fields: {}, message: 'roles.editor.error.forbidden' };
    if (err.status === 404) return { fields: {}, message: 'roles.error.roleGone', stale: 'roles' };
    if (err.status === 400 && err.code === 'invalid') {
      const p: RoleProblem = { fields: {} };
      for (const field of ['id', 'name'] as const) {
        const code = err.fields[field];
        if (code) p.fields[field] = fieldKey(field, code);
      }
      if (err.fields.rights === 'unknown_right') {
        p.message = 'roles.editor.error.unknownRight';
        p.stale = 'catalog';
      }
      if (Object.keys(p.fields).length > 0 || p.message) return p;
    }
  }
  return { fields: {}, message: 'roles.error.general', retry: true };
}

/** Checks the fields like the core does, so most mistakes need no request. */
export function checkRoleFields(fields: { id?: string; name?: string }): Partial<Record<RoleField, string>> {
  const out: Partial<Record<RoleField, string>> = {};
  if (fields.id !== undefined) {
    if (fields.id === '') out.id = fieldKey('id', 'required');
    else if (!ROLE_ID_PATTERN.test(fields.id)) out.id = fieldKey('id', 'invalid');
    else if (fields.id === RESERVED_ROLE_ID) out.id = fieldKey('id', 'reserved');
  }
  if (fields.name !== undefined) {
    const name = fields.name.trim();
    if (name === '') out.name = fieldKey('name', 'required');
    else if ([...name].length > ROLE_NAME_MAX) out.name = fieldKey('name', 'too_long');
  }
  return out;
}

/**
 * Runs a write of the role API and turns its failure into a RoleProblem;
 * null when it worked, was cancelled at the confirmation or the session
 * is gone (the guard then sends to the sign-in page).
 */
export function useRoleWrite(withReauth: <T>(action: () => Promise<T>) => Promise<T>) {
  const handleError = useApiError();
  return async function run<T>(action: () => Promise<T>): Promise<{ ok: T } | { problem: RoleProblem | null }> {
    try {
      return { ok: await withReauth(action) };
    } catch (err) {
      if (err instanceof ReauthCancelled || handleError(err) === 'unauthenticated') return { problem: null };
      return { problem: roleProblem(err) };
    }
  };
}

/** The name of a right: the core text, the name from the manifest, or null for the bare id. */
export function rightName(right: string, groups: readonly RightGroup[], t: TFunction, lang: string): string | null {
  const key = rightLabelKey(right);
  if (key) return t(key);
  for (const g of groups) {
    const r = g.rights.find((x) => x.id === right);
    if (r) return localText(r.name, lang) ?? null;
  }
  return null;
}

/** The id of a right in small monospace, under its name or in its place. */
function RightId({ right, small }: { right: string; small?: boolean }) {
  return (
    <code translate="no" className={cn('font-mono wrap-anywhere', small && 'text-body-small text-on-surface-variant')}>
      {right}
    </code>
  );
}

/**
 * A right as text, or as its id where it has no name. A module right with
 * a name shows its id below it, so a module cannot pass its right off as
 * one of the core.
 */
export function RightLabel({ right, groups }: { right: string; groups: readonly RightGroup[] }) {
  const { t, i18n } = useTranslation();
  const name = rightName(right, groups, t, i18n.language);
  if (name === null) return <RightId right={right} />;
  if (rightLabelKey(right)) return name;
  return (
    <span className="inline-flex min-w-0 flex-col">
      <span className="wrap-anywhere">{name}</span>
      <RightId right={right} small />
    </span>
  );
}

/** The heading of a group: the core, or the module name in the current language with the module id. */
export function groupTitle(group: RightGroup, t: TFunction, lang: string): string {
  if (group.module === CORE_GROUP) return t('roles.editor.coreGroup');
  const name = localText(group.name, lang);
  return name ? t('roles.editor.moduleGroup', { name, id: group.module }) : group.module;
}

export type EditorTarget = { kind: 'create' } | { kind: 'edit'; role: Role };

/**
 * Creates a role or sets the rights of one. The rights are checkboxes by
 * group; rights the account does not hold itself are disabled with the
 * reason (the core decides, this only explains). Stored rights outside
 * the catalogue stay as they are and are sent again unchanged.
 */
export function RoleEditor({
  target,
  groups,
  grants,
  withReauth,
  onClose,
  onSaved,
  onStale,
}: {
  target: EditorTarget | null;
  groups: readonly RightGroup[];
  grants: Grants;
  withReauth: <T>(action: () => Promise<T>) => Promise<T>;
  onClose: () => void;
  onSaved: (role: Role) => void;
  onStale: (what: 'roles' | 'catalog') => void;
}) {
  const { t, i18n } = useTranslation();
  const baseId = useId();
  const nameInput = useRef<HTMLInputElement>(null);
  const idInput = useRef<HTMLInputElement>(null);
  const run = useRoleWrite(withReauth);
  const [name, setName] = useState('');
  const [id, setId] = useState('');
  const [idEdited, setIdEdited] = useState(false);
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
  const [fields, setFields] = useState<Partial<Record<RoleField, string>>>({});
  const [message, setMessage] = useState('');
  const [retry, setRetry] = useState(false);
  const [busy, setBusy] = useState(false);
  const inFlight = useRef(false);

  const open = target !== null;
  const editing = target?.kind === 'edit' ? target.role : null;
  useEffect(() => {
    if (!open) return;
    setName('');
    setId('');
    setIdEdited(false);
    setChosen(new Set(editing?.rights ?? []));
    setFields({});
    setMessage('');
    setRetry(false);
    // Only a new target resets the form, not new props of the same one.
  }, [open, editing?.id]);

  const catalog = new Set(groups.flatMap((g) => g.rights.map((r) => r.id)));
  const removed = (editing?.rights ?? []).filter((r) => !catalog.has(r));
  const ordered = () => [...groups.flatMap((g) => g.rights.map((r) => r.id).filter((r) => chosen.has(r))), ...removed];

  function toggle(right: string) {
    setChosen((prev) => {
      const next = new Set(prev);
      if (next.has(right)) next.delete(right);
      else next.add(right);
      return next;
    });
  }

  async function submit(e?: FormEvent) {
    e?.preventDefault();
    if (inFlight.current || !target) return;
    setMessage('');
    setRetry(false);
    if (target.kind === 'create') {
      const found = checkRoleFields({ id, name });
      setFields(found);
      if (found.name) return nameInput.current?.focus();
      if (found.id) return idInput.current?.focus();
    }
    inFlight.current = true;
    setBusy(true);
    const rights = ordered();
    const result = await run(() =>
      target.kind === 'create' ? createRole(id, name.trim(), rights) : setRoleRights(target.role.id, rights),
    );
    inFlight.current = false;
    setBusy(false);
    if ('ok' in result) {
      onSaved(result.ok);
      return;
    }
    const p = result.problem;
    if (!p) return;
    if (p.stale) onStale(p.stale);
    if (p.stale === 'roles') return;
    setFields(p.fields);
    setMessage(p.message ? t(p.message) : '');
    setRetry(p.retry === true);
    if (p.fields.name) nameInput.current?.focus();
    else if (p.fields.id) idInput.current?.focus();
  }

  const title = editing ? t('roles.editor.editTitle', { name: editing.name }) : t('roles.editor.createTitle');

  return (
    <Dialog open={open} title={title} onClose={onClose} initialFocus={editing ? undefined : nameInput}>
      {open && (
        <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
          {!editing && (
            <>
              <TextField
                ref={nameInput}
                label={t('roles.editor.name')}
                hint={t('roles.editor.nameHint')}
                error={fields.name ? t(fields.name) : undefined}
                name="name"
                autoComplete="off"
                maxLength={ROLE_NAME_MAX}
                value={name}
                onChange={(e) => {
                  setName(e.target.value);
                  if (!idEdited) setId(suggestRoleId(e.target.value));
                  setFields((f) => ({ ...f, name: undefined }));
                }}
              />
              <TextField
                ref={idInput}
                label={t('roles.editor.id')}
                hint={t('roles.editor.idHint')}
                error={fields.id ? t(fields.id) : undefined}
                name="id"
                translate="no"
                autoComplete="off"
                autoCapitalize="none"
                spellCheck={false}
                maxLength={32}
                value={id}
                onChange={(e) => {
                  setId(e.target.value);
                  setIdEdited(true);
                  setFields((f) => ({ ...f, id: undefined }));
                }}
              />
            </>
          )}
          <div className="flex flex-col gap-2">
            <h3 className="text-title-medium">{t('roles.editor.rights')}</h3>
            <p className="text-body-medium text-on-surface-variant">{t('roles.editor.rightsIntro')}</p>
            {groups.map((g) => (
              <RightGroupBox
                key={g.module}
                group={g}
                title={groupTitle(g, t, i18n.language)}
                chosen={chosen}
                grantable={(r) => rightsGrantable(grants, r)}
                onToggle={toggle}
              />
            ))}
            {removed.length > 0 && (
              <section aria-labelledby={`${baseId}-removed`} className="flex flex-col gap-1 rounded-medium bg-surface-container p-3">
                <h4 id={`${baseId}-removed`} className="text-title-small">
                  {t('roles.editor.removedTitle')}
                </h4>
                <p className="text-body-small text-on-surface-variant">{t('roles.editor.removedText')}</p>
                <ul className="flex list-disc flex-col gap-1 pl-5 text-body-medium">
                  {removed.map((r) => (
                    <li key={r}>
                      <code translate="no" className="font-mono wrap-anywhere">
                        {r}
                      </code>
                    </li>
                  ))}
                </ul>
              </section>
            )}
            <HelpLink href={helpHref('rollen', 'ausweitung')}>{t('roles.editor.helpEscalation')}</HelpLink>
          </div>
          <DialogError message={message} />
          {/* The buttons stay in view while the rights scroll. */}
          <div className="sticky -bottom-6 -mx-6 -mb-6 flex flex-col gap-2 border-t border-outline-variant bg-surface-container-high px-6 py-4">
            <DialogButtons submitLabel={t('roles.editor.save')} onCancel={onClose} busy={busy}>
              {retry && (
                <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => void submit()}>
                  {t('roles.error.retry')}
                </Button>
              )}
            </DialogButtons>
          </div>
        </form>
      )}
    </Dialog>
  );
}

const summaryClass =
  'flex min-h-12 cursor-pointer items-center justify-between gap-2 rounded-small px-3 text-title-small hover:bg-on-surface/8 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';

/** One group as a collapsible list of checkboxes; open from the start. */
function RightGroupBox({
  group,
  title,
  chosen,
  grantable,
  onToggle,
}: {
  group: RightGroup;
  title: string;
  chosen: ReadonlySet<string>;
  grantable: (right: string) => boolean;
  onToggle: (right: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const baseId = useId();
  const count = group.rights.filter((r) => chosen.has(r.id)).length;
  return (
    <details open className="rounded-medium bg-surface-container-low" data-right-group={group.module}>
      <summary className={summaryClass}>
        <span className="wrap-anywhere">{title}</span>
        <span className="shrink-0 text-body-small text-on-surface-variant">{t('roles.editor.chosen', { count })}</span>
      </summary>
      <fieldset className="flex flex-col px-1 pb-2">
        <legend className="sr-only">{title}</legend>
        {group.rights.map((r, i) => {
          const allowed = grantable(r.id);
          const reasonId = `${baseId}-${i}`;
          const label = (group.module === CORE_GROUP ? rightName(r.id, [], t, i18n.language) : localText(r.name, i18n.language)) ?? null;
          return (
            <label
              key={r.id}
              className={cn(
                'flex min-h-12 items-center gap-3 rounded-small px-2 py-1 text-body-large has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring',
                allowed ? 'cursor-pointer hover:bg-on-surface/8' : 'cursor-default',
              )}
            >
              <input
                type="checkbox"
                name="rights"
                value={r.id}
                checked={chosen.has(r.id)}
                disabled={!allowed}
                aria-describedby={allowed ? undefined : reasonId}
                onChange={() => onToggle(r.id)}
                className="size-5 shrink-0 accent-primary"
              />
              <span className="flex min-w-0 flex-col">
                <span className={cn('flex min-w-0 flex-col', !allowed && 'opacity-38')}>
                  {label === null ? (
                    <RightId right={r.id} />
                  ) : (
                    <>
                      <span className="wrap-anywhere">{label}</span>
                      {group.module !== CORE_GROUP && <RightId right={r.id} small />}
                    </>
                  )}
                </span>
                {!allowed && (
                  <span id={reasonId} className="text-body-small text-on-surface-variant">
                    {t('roles.editor.missing')}
                  </span>
                )}
              </span>
            </label>
          );
        })}
      </fieldset>
    </details>
  );
}
