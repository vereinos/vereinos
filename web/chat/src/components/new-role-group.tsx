import { ArrowLeft } from 'lucide-react';
import { type FormEvent, useEffect, useId, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Label } from '@vereinos/ui/components/label';
import { Textarea } from '@vereinos/ui/components/textarea';
import { length, MAX_DESCRIPTION, MAX_NAME } from '@/lib/api';
import { useChat } from '@/lib/context';
import { errorKey } from './errors';

/** Errors with a text of their own; anything else is errors.generic. */
const ERRORS = new Set(['role_taken', 'not_in_role', 'invalid_role', 'roles_unavailable', 'rate_limited', 'network']);
/** Errors after which the roles of the person load anew. */
const RELOAD = new Set(['not_in_role', 'invalid_role']);

/**
 * Creates the group of one of the own roles: one form, no wizard. A role
 * with a group already offers to open it instead. Rights are the server's
 * to check; this page only leaves out what cannot work.
 */
export function NewRoleGroup({ compact }: { compact: boolean }) {
  const { t, i18n } = useTranslation();
  const [{ roles }, store] = useChat();
  const navigate = useNavigate();
  const heading = useRef<HTMLHeadingElement>(null);
  const ids = { role: useId(), name: useId(), description: useId(), hint: useId() };
  const [chosen, setChosen] = useState<string | null>(null);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [busy, setBusy] = useState(false);
  // Guards against a second submit before the disabled button renders.
  const sending = useRef(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    heading.current?.focus();
    void store.loadRoles();
  }, [store]);

  const list = useMemo(() => {
    if (roles.status !== 'ok') return [];
    const collator = new Intl.Collator(i18n.language, { sensitivity: 'base' });
    return [...roles.list].sort((a, b) => collator.compare(a.name, b.name));
  }, [roles, i18n.language]);

  // A role that is gone or got its group meanwhile cannot be chosen anymore.
  const role = list.find((r) => r.id === chosen && r.conversation === null) ?? null;

  // The name follows the role only while the person has not changed it.
  const [prefilled, setPrefilled] = useState('');
  const choose = (id: string, roleName: string) => {
    const next = [...roleName].slice(0, MAX_NAME).join('');
    setChosen(id);
    if (name === prefilled || name.trim() === '') setName(next);
    setPrefilled(next);
    setError(null);
  };

  const trimmed = name.trim();
  const nameOK = trimmed !== '' && length(trimmed) <= MAX_NAME;
  const descriptionOK = length(description.trim()) <= MAX_DESCRIPTION;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!role || !nameOK || !descriptionOK || sending.current) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    const res = await store.createRoleGroup(role.id, trimmed, description.trim());
    sending.current = false;
    setBusy(false);
    if ('id' in res) {
      navigate(`/c/${res.id}`);
      return;
    }
    if (res.error === 'role_taken' && res.conversation !== undefined) {
      navigate(`/c/${res.conversation}`);
      return;
    }
    setError(ERRORS.has(res.error) ? res.error : 'generic');
    if (RELOAD.has(res.error)) void store.loadRoles();
  };

  const cancel = () => navigate('/neu');

  return (
    <section aria-labelledby="role-group-title" className="flex min-h-0 flex-1 flex-col" data-new-role-group>
      <header className="border-outline-variant flex min-h-16 items-center gap-1 border-b px-2">
        {compact && (
          <Button variant="ghost" size="icon" aria-label={t('roleGroup.back')} onClick={cancel}>
            <ArrowLeft aria-hidden="true" />
          </Button>
        )}
        <h2 id="role-group-title" ref={heading} tabIndex={-1} className="text-title-large min-w-0 truncate px-2 outline-none">
          {t('roleGroup.title')}
        </h2>
      </header>
      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
        {roles.status === 'loading' && (
          <p role="status" className="text-body-medium text-on-surface-variant">
            {t('app.loading')}
          </p>
        )}
        {roles.status === 'unavailable' && <p className="text-body-large">{t('roleGroup.unavailable')}</p>}
        {roles.status === 'ok' && list.length === 0 && <p className="text-body-large">{t('roleGroup.none')}</p>}
        {list.length > 0 && (
          <form className="flex flex-col gap-4" onSubmit={(e) => void submit(e)} noValidate>
            <fieldset className="flex flex-col gap-1">
              <legend className="text-title-small mb-1">{t('roleGroup.roles')}</legend>
              {list.map((r) =>
                r.conversation === null ? (
                  <label key={r.id} className="text-body-large flex min-h-12 cursor-pointer items-center gap-3">
                    <input
                      type="radio"
                      name={ids.role}
                      value={r.id}
                      checked={chosen === r.id}
                      onChange={() => choose(r.id, r.name)}
                      className="accent-primary size-5 shrink-0"
                    />
                    <span className="min-w-0 break-words">{r.name}</span>
                  </label>
                ) : (
                  <div key={r.id} className="flex min-h-12 items-center gap-3" data-role-bound={r.id}>
                    <span className="text-body-large min-w-0 flex-1 break-words">{r.name}</span>
                    <Button asChild variant="outline" className="shrink-0">
                      <Link to={`/c/${r.conversation}`} aria-label={t('roleGroup.openNamed', { role: r.name })}>
                        {t('roleGroup.open')}
                      </Link>
                    </Button>
                  </div>
                ),
              )}
            </fieldset>
            {role && (
              <>
                <div className="flex flex-col gap-1">
                  <Label htmlFor={ids.name}>{t('roleGroup.name')}</Label>
                  <Input
                    id={ids.name}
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
                      {t(trimmed === '' ? 'roleGroup.nameEmpty' : 'roleGroup.nameTooLong', { max: MAX_NAME })}
                    </p>
                  )}
                </div>
                <div className="flex flex-col gap-1">
                  <Label htmlFor={ids.description}>{t('roleGroup.description')}</Label>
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
                      {t('roleGroup.descriptionTooLong', { max: MAX_DESCRIPTION })}
                    </p>
                  )}
                </div>
                <p id={ids.hint} className="text-body-medium text-on-surface-variant break-words" data-role-hint>
                  {t('roleGroup.hint', { role: role.name })}
                </p>
              </>
            )}
            {error && (
              <p role="alert" className="text-error text-body-medium" data-role-group-error>
                {t(errorKey(error, 'roleGroup'))}
              </p>
            )}
            <div className="flex flex-wrap gap-2">
              <Button type="submit" disabled={!role || !nameOK || !descriptionOK || busy} aria-describedby={role ? ids.hint : undefined}>
                {t(busy ? 'roleGroup.creating' : 'roleGroup.create')}
              </Button>
              <Button type="button" variant="ghost" onClick={cancel}>
                {t('roleGroup.cancel')}
              </Button>
            </div>
          </form>
        )}
        {list.length === 0 && roles.status !== 'loading' && (
          <div>
            <Button type="button" variant="outline" onClick={cancel}>
              {t('roleGroup.cancel')}
            </Button>
          </div>
        )}
      </div>
    </section>
  );
}
