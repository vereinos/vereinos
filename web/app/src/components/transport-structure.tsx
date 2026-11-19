import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { TriangleAlert } from 'lucide-react';
import { rightShortKey } from '@/lib/roles';
import { roleName } from '@/lib/transport';

/** A line of a group rule, by keys. */
export interface StructureRuleLine {
  department: string;
  subtree: boolean;
  feeType: string;
}

/**
 * A step of the club structure as the plan and the terminal confirmation
 * have it, or a role_update with a reach (a sensitive right for a role
 * bound to a rule group). Keys only, the name from the stand file, and the
 * reach and confirm key from the core; never a person.
 */
export interface StructureChange {
  kind: string;
  department: string;
  feeType: string;
  group: string;
  parent: string;
  groupKind: string;
  role: string;
  name: string;
  rule: readonly StructureRuleLine[] | null;
  reach: number | null;
  confirm: string;
  /** The sensitive rights the role gets through this step; [] if none or unknown. */
  sensitive: readonly string[];
}

/** Whether every step with a reach is ticked. */
export function allConfirmed(steps: readonly StructureChange[], checked: ReadonlySet<string>): boolean {
  return steps.every((s) => s.reach === null || checked.has(s.confirm));
}

function ruleText(t: TFunction, rule: readonly StructureRuleLine[]): string {
  if (rule.length === 0) return t('transport.structure.ruleEmpty');
  return rule
    .map((l) => {
      const parts = [l.department];
      if (l.subtree) parts.push(t('transport.structure.subtree'));
      if (l.feeType) parts.push(t('transport.structure.feeType', { feeType: l.feeType }));
      return parts.join(' ');
    })
    .join('; ');
}

function headText(t: TFunction, s: StructureChange): string {
  const v = { name: roleName(s.name), department: s.department, feeType: s.feeType, group: s.group, role: s.role, parent: s.parent };
  switch (s.kind) {
    case 'department_create':
      return t(s.parent ? 'transport.structure.departmentCreateBelow' : 'transport.structure.departmentCreate', v);
    case 'department_update':
      return t('transport.structure.departmentUpdate', v);
    case 'fee_type_create':
      return t('transport.structure.feeTypeCreate', v);
    case 'fee_type_update':
      return t('transport.structure.feeTypeUpdate', v);
    case 'group_create':
      return t(s.groupKind === 'rule' ? 'transport.structure.groupCreateRule' : 'transport.structure.groupCreateManual', v);
    case 'group_update':
      return t(s.name ? 'transport.structure.groupRename' : 'transport.structure.groupUpdate', v);
    case 'role_group_bind':
      return t('transport.structure.bind', v);
    case 'role_update':
      return t('transport.structure.roleSensitive', v);
  }
  return t('transport.structure.unknown');
}

/**
 * The structure steps of a transport in the order of the plan, each with
 * its keys and, for one that hands out roles through a group, a labelled
 * checkbox with the number of people from the core ("Wirkt für N Personen
 * – bestätigt") and the sensitive rights in the colour of a warning, as
 * the reach confirmation of the role editor. checked holds the confirm
 * keys ticked; the parent clears it with every new plan.
 */
export function TransportStructure({
  steps,
  checked,
  onCheck,
  labelledBy,
  disabled = false,
}: {
  steps: readonly StructureChange[];
  checked: ReadonlySet<string>;
  onCheck: (confirm: string, on: boolean) => void;
  labelledBy: string;
  disabled?: boolean;
}) {
  return (
    <ol aria-labelledby={labelledBy} className="flex list-decimal flex-col gap-3 ps-6" data-transport-structure="">
      {steps.map((s, i) => (
        <StructureItem key={`${i} ${s.kind} ${s.confirm}`} step={s} checked={checked.has(s.confirm)} onCheck={onCheck} disabled={disabled} />
      ))}
    </ol>
  );
}

function StructureItem({
  step,
  checked,
  onCheck,
  disabled,
}: {
  step: StructureChange;
  checked: boolean;
  onCheck: (confirm: string, on: boolean) => void;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const warningId = useId();
  const sensitive = step.reach !== null && step.sensitive.length > 0;
  return (
    <li className="text-body-large wrap-anywhere" data-kind={step.kind} data-confirm={step.confirm || undefined}>
      <div className="flex flex-col gap-1">
        <span>{headText(t, step)}</span>
        {step.rule && (step.kind === 'group_update' || step.groupKind === 'rule') && (
          <span className="text-body-medium text-on-surface-variant" data-structure-rule="">
            {t('transport.structure.rule', { rule: ruleText(t, step.rule) })}
          </span>
        )}
        {sensitive && (
          <p id={warningId} className="flex items-start gap-2 rounded-medium bg-error-container p-3 text-body-medium text-on-error-container" data-structure-warning="">
            <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
            <span>
              {t('transport.structure.sensitive', { rights: step.sensitive.map((r) => t(rightShortKey(r) ?? r)).join(', ') })}
            </span>
          </p>
        )}
        {step.reach !== null && (
          <label className="flex min-h-12 cursor-pointer items-center gap-3 text-body-large">
            <input
              type="checkbox"
              name={`vos-confirm-${step.confirm}`}
              checked={checked}
              disabled={disabled}
              aria-describedby={sensitive ? warningId : undefined}
              onChange={(e) => onCheck(step.confirm, e.target.checked)}
              className="size-5 shrink-0 accent-primary"
              data-structure-reach={step.reach}
            />
            <span>{step.reach === 0 ? t('transport.structure.reachNone') : t('transport.structure.reach', { count: step.reach })}</span>
          </label>
        )}
      </div>
    </li>
  );
}
