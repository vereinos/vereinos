import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { keys, useChange, useCostCenters, useDepartments } from '@/api/hooks';
import { api } from '@/lib/api';
import { MAX_NAME, validName } from '@/lib/setup';
import type { CostCenter, CostCenterInput, CostCenterPatch } from '@/types';
import { Check } from './check';
import { ConfirmDialog } from './confirm-dialog';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { ChangeError } from './states';
import { focusFirstError } from './yes-no';

/** The body of PATCH /api/cost-centers/{id}: only what differs from c. */
export function costCenterPatch(c: CostCenter, name: string, department: string): CostCenterPatch {
  const p: CostCenterPatch = {};
  if (name.trim() !== c.name) p.name = name.trim();
  const dep = department === '' ? null : department;
  if (dep !== c.department_id) p.department_id = dep;
  return p;
}

/**
 * Creates a cost centre (without costCenter) or changes one: a name, a
 * department of the core or none (a project), and whether it is active.
 * The departments come from GET /api/departments; without the core only
 * "keine" stays, with a note, and a project can still be saved.
 * Departments other cost centres have are off. "Deaktivieren" or "Wieder
 * aktivieren" ask first. Each call goes out once; onDone gets the message.
 */
export function CostCenterDialog({ costCenter, onClose, onDone }: { costCenter?: CostCenter; onClose: () => void; onDone: (message: string) => void }) {
  const { t } = useTranslation();
  const isNew = !costCenter;
  const [name, setName] = useState(costCenter?.name ?? '');
  const [department, setDepartment] = useState(costCenter?.department_id ?? '');
  const [active, setActive] = useState(true);
  const [nameError, setNameError] = useState<string | undefined>();
  const [asking, setAsking] = useState(false);
  const sent = useRef(false);
  const box = useRef<HTMLDivElement>(null);
  const departments = useDepartments(true);
  const others = useCostCenters();
  const create = useChange((body: CostCenterInput) => api.createCostCenter(body), [keys.costCenters, keys.overview]);
  const patch = useChange((p: CostCenterPatch) => api.patchCostCenter(costCenter!.id, p), [keys.costCenters, keys.overview]);
  const change = isNew ? create : patch;
  const once = (run: (reset: () => void) => void) => {
    if (sent.current) return;
    sent.current = true;
    run(() => (sent.current = false));
  };
  const taken = new Set((others.data ?? []).filter((c) => c.id !== costCenter?.id && c.department_id).map((c) => c.department_id!));
  const list = departments.data ?? [];
  // A department the core does not name (any more, or not now) still shows by its ID.
  const own = costCenter?.department_id && !list.some((d) => d.id === costCenter.department_id) ? costCenter.department_id : null;

  const submit = () => {
    if (!validName(name)) {
      setNameError(t('costCenters.form.nameInvalid', { max: MAX_NAME }));
      focusFirstError(box.current);
      return;
    }
    if (isNew) {
      const body: CostCenterInput = { name: name.trim(), department_id: department === '' ? null : department, active };
      once((reset) => create.mutate(body, { onSuccess: () => onDone(t('costCenters.created', { name: body.name })), onError: reset }));
      return;
    }
    const p = costCenterPatch(costCenter, name, department);
    if (Object.keys(p).length === 0) {
      onClose();
      return;
    }
    once((reset) => patch.mutate(p, { onSuccess: () => onDone(t('costCenters.saved', { name: name.trim() })), onError: reset }));
  };
  const toggle = () => {
    if (!costCenter) return;
    const next = !costCenter.active;
    once((reset) =>
      patch.mutate({ active: next }, { onSuccess: () => onDone(t(next ? 'costCenters.reactivated' : 'costCenters.deactivated', { name: costCenter.name })), onError: reset }),
    );
  };

  if (costCenter && asking) {
    const verb = costCenter.active ? 'deactivate' : 'reactivate';
    return (
      <ConfirmDialog
        open
        title={t(`costCenters.${verb}Title`, { name: costCenter.name })}
        text={t(`costCenters.${verb}Text`)}
        confirm={t(costCenter.active ? 'action.deactivate' : 'action.reactivate')}
        tone={costCenter.active ? 'destructive' : 'default'}
        busy={patch.isPending}
        hold
        onCancel={onClose}
        onConfirm={toggle}
      >
        {patch.error !== null && (
          <div className="mb-4">
            <ChangeError error={patch.error} />
          </div>
        )}
      </ConfirmDialog>
    );
  }
  return (
    <FormDialog
      open
      title={isNew ? t('costCenters.form.createTitle') : t('costCenters.form.editTitle', { name: costCenter.name })}
      submit={isNew ? t('costCenters.form.create') : t('action.save')}
      busy={change.isPending}
      error={change.error}
      hold
      onSubmit={submit}
      onClose={onClose}
      extra={
        costCenter && (
          <Button
            type="button"
            variant="outline"
            disabled={change.isPending}
            onClick={() => {
              patch.reset();
              setAsking(true);
            }}
          >
            {t(costCenter.active ? 'action.deactivate' : 'action.reactivate')}
          </Button>
        )
      }
    >
      <div ref={box} className="flex flex-col gap-4">
        <Field label={t('costCenters.form.name')} hint={t('costCenters.form.nameHint')} error={nameError}>
          <Input
            value={name}
            maxLength={MAX_NAME}
            autoComplete="off"
            onChange={(e) => {
              setName(e.target.value);
              setNameError(undefined);
            }}
          />
        </Field>
        <Field label={t('costCenters.form.department')} hint={departments.isError ? t('costCenters.form.coreHint') : t('costCenters.form.departmentHint')}>
          <Select value={department} disabled={departments.isPending} onChange={(e) => setDepartment(e.target.value)}>
            <option value="">{t('costCenters.none')}</option>
            {own && <option value={own}>{t('costCenters.departmentId', { id: own })}</option>}
            {list.map((d) => (
              <option key={d.id} value={d.id} disabled={taken.has(d.id)}>
                {taken.has(d.id) ? t('costCenters.taken', { name: d.name }) : d.name}
              </option>
            ))}
          </Select>
        </Field>
        {isNew && <Check label={t('costCenters.form.active')} checked={active} onChange={setActive} />}
      </div>
    </FormDialog>
  );
}
