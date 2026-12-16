import { type ApiaryRole, RIGHT_HELP, RIGHT_WRITE } from '@/types';

// Only the server decides; these just steer what the UI offers and keeps.

/** Whether the rights let a person change hives and inspections anywhere. */
export function mayEdit(rights: readonly string[]): boolean {
  return rights.includes(RIGHT_WRITE) || rights.includes(RIGHT_HELP);
}

/**
 * Whether rights and the role at an apiary let a person change its hives
 * and inspections: at an own apiary (OWNER) with the write right, at a
 * shared one as EDITOR with the write right or the help right (which the
 * server lets work only at shared apiaries).
 */
export function canEditAt(rights: readonly string[], role: ApiaryRole | string | undefined): boolean {
  if (role === 'OWNER') return rights.includes(RIGHT_WRITE);
  if (role === 'EDITOR') return mayEdit(rights);
  return false;
}
