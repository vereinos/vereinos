import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Plus, X } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { Tooltip } from '@vereinos/ui/components/tooltip';
import { cn } from '@vereinos/ui/lib/utils';
import { Select } from '@vereinos/ui/components/select';
import { wrapButtonClass } from '@/components/wrap-button';
import { buildTree, flatten, pathText, type Department, type TreeNode } from '@/lib/departments';
import { MAX_RULE_LINES, previewRule, useGroupErrorText, type RuleLine } from '@/lib/groups';

/** One line while it is edited; key only tells the lines apart. */
export interface DraftLine {
  key: number;
  departmentId: string;
  subtree: boolean;
  feeTypeId: string;
}

let nextKey = 1;

export function draftLine(line?: RuleLine): DraftLine {
  return {
    key: nextKey++,
    departmentId: line?.departmentId ?? '',
    subtree: line?.subtree ?? false,
    feeTypeId: line?.feeTypeId ?? '',
  };
}

/** The rule of the draft lines, or null while a line has no department. */
export function ruleOf(lines: readonly DraftLine[]): RuleLine[] | null {
  if (lines.length === 0 || lines.some((l) => !l.departmentId)) return null;
  return lines.map((l) => ({ departmentId: l.departmentId, subtree: l.subtree, feeTypeId: l.subtree || !l.feeTypeId ? null : l.feeTypeId }));
}

/** How long typing has to rest before the preview asks the core. */
export const PREVIEW_DELAY_MS = 400;

export type Preview = { state: 'idle' } | { state: 'loading' } | { state: 'ready'; count: number } | { state: 'error'; message: string };

/**
 * The number of members a rule gives today, asked from the core
 * (POST /api/v1/groups/preview) PREVIEW_DELAY_MS after the last change;
 * idle while a line lacks its department.
 */
export function useRulePreview(rule: RuleLine[] | null): Preview {
  const errorText = useGroupErrorText();
  const key = rule ? JSON.stringify(rule) : '';
  const [result, setResult] = useState<{ key: string; preview: Preview }>({ key: '', preview: { state: 'idle' } });
  useEffect(() => {
    if (!key) return;
    const controller = new AbortController();
    const timer = setTimeout(() => {
      previewRule(JSON.parse(key) as RuleLine[], controller.signal).then(
        (count) => !controller.signal.aborted && setResult({ key, preview: { state: 'ready', count } }),
        (err: unknown) => !controller.signal.aborted && setResult({ key, preview: { state: 'error', message: errorText(err) } }),
      );
    }, PREVIEW_DELAY_MS);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [key, errorText]);
  if (!key) return { state: 'idle' };
  return result.key === key ? result.preview : { state: 'loading' };
}

/** "Applies to N members today", read out politely when it changes. */
export function PreviewLine({ preview }: { preview: Preview }) {
  const { t } = useTranslation();
  const text =
    preview.state === 'ready'
      ? t('groups.rule.preview', { count: preview.count })
      : preview.state === 'loading'
        ? t('groups.rule.previewLoading')
        : preview.state === 'error'
          ? preview.message
          : t('groups.rule.previewIdle');
  return (
    <p
      aria-live="polite"
      aria-atomic="true"
      className={cn('text-body-large', preview.state === 'error' ? 'text-error' : preview.state === 'ready' ? 'text-on-surface' : 'text-on-surface-variant')}
      data-rule-preview={preview.state}
    >
      {text}
    </p>
  );
}

/**
 * The rule of a group: lines, each a department of the tree (indented by
 * level, with its path), "with sub-departments" and optionally a fee
 * type, which can only be chosen without sub-departments (as the core
 * demands). A member is in the group when one line matches. At most
 * MAX_RULE_LINES lines; then "Add line" is disabled and says why. Native
 * selects and checkboxes, so the tree works with the keyboard.
 */
export function GroupRuleEditor({
  departments,
  lines,
  onChange,
  errors = {},
}: {
  departments: readonly Department[];
  lines: DraftLine[];
  onChange: (lines: DraftLine[]) => void;
  /** Error text per line key. */
  errors?: Record<number, string>;
}) {
  const { t, i18n } = useTranslation();
  const reasonId = useId();
  const nodes = useMemo(() => flatten(buildTree(departments, i18n.language)), [departments, i18n.language]);
  const focusKey = useRef<number | null>(null);
  const [removed, setRemoved] = useState('');
  const full = lines.length >= MAX_RULE_LINES;

  useEffect(() => {
    if (focusKey.current === null) return;
    document.querySelector<HTMLSelectElement>(`[data-rule-line="${focusKey.current}"] select`)?.focus();
    focusKey.current = null;
  }, [lines]);

  function update(key: number, change: Partial<DraftLine>) {
    setRemoved('');
    onChange(lines.map((l) => (l.key === key ? { ...l, ...change } : l)));
  }

  function add() {
    if (full) return;
    const line = draftLine();
    focusKey.current = line.key;
    setRemoved('');
    onChange([...lines, line]);
  }

  function remove(key: number) {
    const i = lines.findIndex((l) => l.key === key);
    focusKey.current = lines[i + 1]?.key ?? lines[i - 1]?.key ?? null;
    // The focus moves to the next line, so the removal itself is announced.
    setRemoved(t('groups.rule.removed', { n: i + 1 }));
    onChange(lines.filter((l) => l.key !== key));
  }

  return (
    <div className="flex flex-col gap-4" data-rule-editor="">
      <p aria-live="polite" aria-atomic="true" className="sr-only" data-rule-removed="">
        {removed}
      </p>
      <ol className="flex flex-col gap-3">
        {lines.map((l, i) => (
          <li key={l.key}>
            <RuleLineFields
              line={l}
              n={i + 1}
              nodes={nodes}
              error={errors[l.key]}
              removable={lines.length > 1}
              onChange={(change) => update(l.key, change)}
              onRemove={() => remove(l.key)}
            />
          </li>
        ))}
      </ol>
      <div className="flex flex-col items-start gap-1">
        <Button
          type="button"
          variant="outline"
          className={wrapButtonClass}
          disabled={full}
          aria-describedby={full ? reasonId : undefined}
          onClick={add}
        >
          <Plus aria-hidden="true" />
          {t('groups.rule.add')}
        </Button>
        {full && (
          <p id={reasonId} className="text-body-small text-on-surface-variant">
            {t('groups.rule.full', { max: MAX_RULE_LINES })}
          </p>
        )}
      </div>
    </div>
  );
}

function RuleLineFields({
  line,
  n,
  nodes,
  error,
  removable,
  onChange,
  onRemove,
}: {
  line: DraftLine;
  n: number;
  nodes: TreeNode[];
  error?: string;
  removable: boolean;
  onChange: (change: Partial<DraftLine>) => void;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  const id = useId();
  const node = nodes.find((x) => x.department.id === line.departmentId);
  const fees = node?.department.feeTypes ?? [];
  const feeBlocked = line.subtree ? t('groups.rule.feeSubtree') : node && fees.length === 0 ? t('groups.rule.feeNone') : '';
  return (
    <div className="relative rounded-medium border border-outline-variant p-3" data-rule-line={line.key}>
      <fieldset className="flex flex-col gap-3" aria-describedby={error ? `${id}-error` : undefined}>
        <legend className="mb-1 flex min-h-10 items-center pe-12 text-title-small">{t('groups.rule.line', { n })}</legend>
        <div className="flex flex-col gap-1">
          <label htmlFor={`${id}-department`} className="text-body-medium text-on-surface-variant">
            {t('groups.rule.department')}
          </label>
          <Select
            id={`${id}-department`}
            name={`rule_${n}_department`}
            value={line.departmentId}
            aria-invalid={error && !line.departmentId ? true : undefined}
            onChange={(e) => onChange({ departmentId: e.target.value, feeTypeId: '' })}
          >
            <option value="">{t('groups.rule.chooseDepartment')}</option>
            {nodes.map((x) => (
              <option key={x.department.id} value={x.department.id}>
                {/* Indented by level; the path keeps equal names apart when read out. */}
                {' '.repeat(x.depth - 1) + pathText(x.path)}
              </option>
            ))}
          </Select>
        </div>
        <label className="flex min-h-12 cursor-pointer items-center gap-3 text-body-large">
          <input
            type="checkbox"
            name={`rule_${n}_subtree`}
            checked={line.subtree}
            onChange={(e) => onChange({ subtree: e.target.checked, feeTypeId: e.target.checked ? '' : line.feeTypeId })}
            className="size-5 shrink-0 accent-primary"
          />
          {t('groups.rule.subtree')}
        </label>
        <div className="flex flex-col gap-1">
          <label htmlFor={`${id}-fee`} className="text-body-medium text-on-surface-variant">
            {t('groups.rule.feeType')}
          </label>
          <Select
            id={`${id}-fee`}
            name={`rule_${n}_fee_type`}
            value={line.subtree ? '' : line.feeTypeId}
            disabled={feeBlocked !== ''}
            aria-describedby={feeBlocked ? `${id}-fee-reason` : undefined}
            onChange={(e) => onChange({ feeTypeId: e.target.value })}
          >
            <option value="">{t('groups.rule.anyFee')}</option>
            {fees.map((f) => (
              <option key={f.id} value={f.id}>
                {f.name}
              </option>
            ))}
          </Select>
          {feeBlocked && (
            <p id={`${id}-fee-reason`} className="text-body-small text-on-surface-variant">
              {feeBlocked}
            </p>
          )}
        </div>
        {error && (
          <p id={`${id}-error`} className="text-body-small text-error">
            {error}
          </p>
        )}
      </fieldset>
      {removable && (
        <Tooltip mode="label">
          <Button type="button" variant="ghost" size="icon" className="absolute end-1 top-1" aria-label={t('groups.rule.remove', { n })} onClick={onRemove}>
            <X aria-hidden="true" />
          </Button>
        </Tooltip>
      )}
    </div>
  );
}

/**
 * Error texts of a failed save per line: a field rule.N.* goes to line N
 * (its key), anything else to the whole rule.
 */
export function lineErrors(fields: Record<string, string>, lines: readonly DraftLine[], text: string): { byLine: Record<number, string>; general: string } {
  const field = Object.keys(fields)[0] ?? '';
  const m = /^rule\.(\d+)/.exec(field);
  const line = m ? lines[Number(m[1])] : undefined;
  return line ? { byLine: { [line.key]: text }, general: '' } : { byLine: {}, general: text };
}
