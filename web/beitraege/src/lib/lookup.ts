import type { FeeType } from '@/types';

export interface Department {
  id: string;
  name: string;
}

/** The departments of the fee types, by name: the filter of the lists. */
export function departmentsOf(feeTypes: readonly FeeType[]): Department[] {
  const seen = new Map<string, string>();
  for (const f of feeTypes) if (!seen.has(f.department_id)) seen.set(f.department_id, f.department_name || f.department_id);
  return [...seen].map(([id, name]) => ({ id, name })).sort((a, b) => a.name.localeCompare(b.name));
}

/** The fee types grouped by department, in the order of departmentsOf. */
export function byDepartment(feeTypes: readonly FeeType[]): { department: Department; feeTypes: FeeType[] }[] {
  return departmentsOf(feeTypes).map((department) => ({
    department,
    feeTypes: feeTypes.filter((f) => f.department_id === department.id).sort((a, b) => a.name.localeCompare(b.name)),
  }));
}
