import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { CircleCheck, TriangleAlert, X } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { helpHref } from '@/lib/help';
import { hintName, openRoleHints, preselectedRoleHints, roleHintChoices, type RoleHint, type RoleHintChoice } from '@/lib/modules';
import { ROLES_PATH } from '@/lib/roles';
import { Checking } from './checking';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { Hint } from './hint';
import { wrapButtonClass } from './wrap-button';

/** The selection of suggested roles, preselected for hints; starts anew when the hints change. */
export function useRoleHintSelection(hints: readonly RoleHint[]): [string[], (next: string[]) => void] {
  const key = openRoleHints(hints)
    .map((h) => `${h.role}:${h.state}:${h.allowed}`)
    .join(',');
  const [state, setState] = useState(() => ({ key, selected: preselectedRoleHints(hints) }));
  if (state.key !== key) setState({ key, selected: preselectedRoleHints(hints) });
  const selected = state.key === key ? state.selected : preselectedRoleHints(hints);
  return [selected, (next) => setState({ key, selected: next })];
}

/**
 * "Suggested roles" in the consent of adding or updating a module: one
 * row with a checkbox per role that would change something. Every
 * suggestion the person may take over is preselected; extending an
 * existing role is highlighted and says for how many people it changes. A
 * suggestion the
 * person may not take over is disabled with the reason. Names come from
 * the manifest and are text only, with the ID below. Nothing when no
 * suggestion would change anything.
 */
export function RoleHintsSection({
  hints,
  selected,
  onChange,
  ids = true,
}: {
  hints: readonly RoleHint[];
  selected: readonly string[];
  onChange: (next: string[]) => void;
  /** false: names only; the IDs stand under "Details" elsewhere (the assistant). */
  ids?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const introId = useId();
  const shown = openRoleHints(hints);
  if (shown.length === 0) return null;
  const lang = i18n.language;
  return (
    <fieldset className="flex flex-col gap-2" aria-describedby={introId} data-role-hints="">
      <legend className="mb-1 text-label-large text-on-surface-variant">{t('modules.roleHints.title')}</legend>
      <p id={introId} className="text-body-medium text-on-surface-variant">
        {t('modules.roleHints.intro')}
      </p>
      <ul className="flex flex-col gap-2">
        {shown.map((h) => (
          <li key={h.role}>
            <RoleHintRow
              hint={h}
              lang={lang}
              ids={ids}
              checked={h.allowed && selected.includes(h.role)}
              onToggle={(on) => onChange(on ? [...selected, h.role] : selected.filter((r) => r !== h.role))}
            />
          </li>
        ))}
      </ul>
      <HelpLink href={helpHref('module', 'vorgeschlagene-rollen')}>{t('modules.roleHints.help')}</HelpLink>
    </fieldset>
  );
}

function RoleHintRow({
  hint: h,
  lang,
  ids,
  checked,
  onToggle,
}: {
  hint: RoleHint;
  lang: string;
  ids: boolean;
  checked: boolean;
  onToggle: (on: boolean) => void;
}) {
  const { t } = useTranslation();
  const detailId = useId();
  const extend = h.state === 'extend';
  // Without IDs a name the manifest lacks becomes a phrase; the ID stays under "Details".
  const name = extend ? h.roleName : ids ? hintName(h.name, h.role, lang) : hintName(h.name, '', lang) || t('modules.wizard.otherRole');
  const rights = extend ? h.missing : h.rights;
  return (
    <div
      className={cn(
        'flex flex-col gap-2 rounded-small px-3 py-2',
        extend ? 'bg-tertiary-container text-on-tertiary-container' : 'bg-surface-container',
      )}
      data-role-hint={h.role}
      data-state={h.state}
    >
      <label
        className={cn(
          'flex min-h-12 items-start gap-3 text-body-large',
          h.allowed ? 'cursor-pointer' : 'cursor-not-allowed opacity-38',
          'has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring',
        )}
      >
        <input
          type="checkbox"
          checked={checked}
          disabled={!h.allowed}
          onChange={(e) => onToggle(e.target.checked)}
          aria-describedby={detailId}
          className="mt-1 size-5 shrink-0 accent-primary"
        />
        <span className="flex min-w-0 flex-col">
          <span className="wrap-anywhere">{name}</span>
          {ids && <code className="text-body-small wrap-anywhere opacity-80">{h.role}</code>}
        </span>
      </label>
      <div id={detailId} className="flex flex-col gap-1 ps-8 text-body-medium">
        <p data-role-hint-text="">
          {extend
            ? `${t('modules.roleHints.extend', { name, count: h.missing.length })} ${t('modules.roleHints.holders', { count: h.holders })}`
            : t('modules.roleHints.create', { count: h.rights.length })}
        </p>
        <ul className="list-disc ps-5" data-role-hint-rights="">
          {rights.map((r) => (
            <li key={r}>
              <span className="flex flex-col">
                <span>{ids ? hintName(h.rightNames[r], r, lang) : hintName(h.rightNames[r], '', lang) || t('modules.wizard.otherRight')}</span>
                {ids && h.rightNames[r] && <code className="text-body-small wrap-anywhere opacity-80">{r}</code>}
              </span>
            </li>
          ))}
        </ul>
        {!h.allowed && (
          <p className="flex items-start gap-2" data-role-hint-reason={h.reason}>
            <TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
            {t(`modules.roleHints.reason.${h.reason || 'escalation'}`)}
          </p>
        )}
      </div>
    </div>
  );
}

/**
 * The suggested roles once more, after the roles changed while the module
 * was being added: the fresh state, the same choice, "Take over" and
 * "Continue without roles".
 */
export function RoleHintsDialog({
  open,
  name,
  hints,
  onApply,
  onClose,
}: {
  open: boolean;
  /** Name of the module. */
  name: string;
  hints: readonly RoleHint[];
  onApply: (choices: RoleHintChoice[]) => Promise<void>;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [selected, setSelected] = useRoleHintSelection(hints);
  const [busy, setBusy] = useState(false);
  const inFlight = useRef(false);
  const choices = roleHintChoices(hints, selected);

  async function apply() {
    if (inFlight.current || choices.length === 0) return;
    inFlight.current = true;
    setBusy(true);
    try {
      await onApply(choices);
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={t('modules.roleHints.dialogTitle', { name })} onClose={onClose}>
      <p className="text-body-medium" data-role-hints-changed="">
        {t('modules.roleHints.changed')}
      </p>
      <RoleHintsSection hints={hints} selected={selected} onChange={setSelected} />
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" className={wrapButtonClass} onClick={onClose} data-role-hints-skip="">
          {t('modules.roleHints.skip')}
        </Button>
        <Button
          className={wrapButtonClass}
          aria-disabled={busy || choices.length === 0 || undefined}
          onClick={() => void apply()}
          data-role-hints-apply=""
        >
          {busy ? <Checking /> : t('modules.roleHints.apply')}
        </Button>
      </div>
    </Dialog>
  );
}

/** How taking over the suggested roles ended. */
export type RoleHintsResult = { kind: 'applied'; count: number } | { kind: 'failed' };

/**
 * The result of taking over suggested roles, next to the end of the job:
 * the module stays installed either way; after a failure a link leads to
 * the roles.
 */
export function RoleHintsOutcome({ result, onDismiss }: { result: RoleHintsResult; onDismiss: () => void }) {
  const { t } = useTranslation();
  const failed = result.kind === 'failed';
  const Icon = failed ? TriangleAlert : CircleCheck;
  return (
    <section
      className={cn(
        'flex items-start gap-3 rounded-medium p-4',
        failed ? 'bg-error-container text-on-error-container' : 'bg-secondary-container text-on-secondary-container',
      )}
      data-role-hints-outcome={result.kind}
    >
      <Icon aria-hidden="true" className="mt-0.5 size-6 shrink-0" />
      <div className="flex min-w-0 grow flex-col items-start gap-2">
        <p className="text-body-large">
          {failed ? t('modules.roleHints.failed') : t('modules.roleHints.applied', { count: result.count })}
        </p>
        {failed && (
          <Link
            to={ROLES_PATH}
            className="inline-flex min-h-12 items-center rounded-small underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
            data-role-hints-roles=""
          >
            {t('modules.roleHints.toRoles')}
          </Link>
        )}
      </div>
      <Hint name="modules.dismiss">
        <Button variant="ghost" size="icon" aria-label={t('modules.job.dismiss')} onClick={onDismiss}>
          <X aria-hidden="true" />
        </Button>
      </Hint>
    </section>
  );
}
