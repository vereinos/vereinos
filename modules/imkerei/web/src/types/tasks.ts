// Tasks per hive (W3): from the flags of an inspection, the end of a
// withdrawal period and the follow-ups of a harvest (internal/api/tasks.go).
import type { ApiaryRole } from './index';

export const TASK_KINDS = [
  'ADD_SUPER',
  'TREAT',
  'FEED',
  'CHECK_QUEEN',
  'WINTER_PREP',
  'WITHDRAWAL_END',
  'REMOVE_SUPERS',
  'PLAN_FEEDING',
  'PLAN_TREATMENT',
] as const;
export type TaskKind = (typeof TASK_KINDS)[number];

/** The follow-ups of a harvest, in the order of the wizard, with their days after today. */
export const HARVEST_FOLLOW_UPS = [
  { kind: 'REMOVE_SUPERS', days: 0 },
  { kind: 'PLAN_FEEDING', days: 3 },
  { kind: 'PLAN_TREATMENT', days: 7 },
] as const satisfies readonly { kind: TaskKind; days: number }[];

export type TaskStatus = 'OPEN' | 'DONE' | 'DISMISSED';

export interface Task {
  id: string;
  hiveId: string;
  hiveName: string;
  apiaryId: string;
  /** A kind of TASK_KINDS; a later version may send others. */
  kind: string;
  source: string;
  sourceId: string | null;
  /** yyyy-mm-dd in the time zone of the club. */
  dueDate: string;
  status: TaskStatus;
  closedAt: string | null;
  overdue: boolean;
  role: ApiaryRole;
}

export interface TaskChange {
  status?: TaskStatus;
  dueDate?: string;
}

export interface HarvestTaskInput {
  hiveId: string;
  kind: TaskKind;
  dueDate: string;
  source: 'harvest';
  sourceId: string;
}

/** The furthest a task may be moved, in days from today. */
export const MAX_TASK_AHEAD = 365;
