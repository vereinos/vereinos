import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { roleName } from '@/lib/transport';

/** A role step of a transport, as the plan and the terminal confirmation have it. */
export interface RoleChange {
  kind: string;
  role: string;
  /** The name of a new role or the new name; '' if it stays. */
  name: string;
  add: readonly string[];
  remove: readonly string[];
  /** For a role that loses rights: how many accounts hold it; null otherwise. */
  holders: number | null;
}

/**
 * The role steps of a transport: per role whether it is new or changed,
 * the rights it gains and, apart in the colour of a warning, the rights
 * it loses with the number of accounts that hold it. Names come from the
 * stand file and are shown with hidden characters escaped.
 */
export function TransportRoles({ steps, labelledBy }: { steps: readonly RoleChange[]; labelledBy: string }) {
  return (
    <ul aria-labelledby={labelledBy} className="flex flex-col gap-3" data-transport-roles="">
      {steps.map((s) => (
        <RoleItem key={s.role} step={s} />
      ))}
    </ul>
  );
}

function RoleItem({ step }: { step: RoleChange }) {
  const { t } = useTranslation();
  const ids = { add: useId(), remove: useId() };
  const v = { role: step.role, name: roleName(step.name) };
  const head =
    step.kind === 'role_create' ? t('transport.roles.create', v) : step.name ? t('transport.roles.rename', v) : t('transport.roles.update', v);
  return (
    <li className="flex flex-col gap-1 wrap-anywhere" data-role={step.role} data-kind={step.kind}>
      <span className="text-body-large">{head}</span>
      {step.add.length > 0 && (
        <>
          <span id={ids.add} className="text-body-medium text-on-surface-variant">
            {t('transport.roles.addTitle')}
          </span>
          <ul aria-labelledby={ids.add} className="list-disc ps-6 text-body-medium" data-role-add="">
            {step.add.map((r) => (
              <li key={r}>
                <code className="font-mono">{r}</code>
              </li>
            ))}
          </ul>
        </>
      )}
      {step.remove.length > 0 && (
        <div className="flex flex-col gap-1 rounded-medium bg-error-container p-3 text-on-error-container" data-role-remove="">
          <span id={ids.remove} className="text-body-medium">
            {t('transport.roles.removeTitle')}
          </span>
          <ul aria-labelledby={ids.remove} className="list-disc ps-6 text-body-medium">
            {step.remove.map((r) => (
              <li key={r}>
                <code className="font-mono">{r}</code>
              </li>
            ))}
          </ul>
          <p className="text-body-medium" data-role-holders={step.holders ?? 0}>
            {t('transport.roles.lost', { count: step.holders ?? 0 })}
          </p>
        </div>
      )}
    </li>
  );
}
