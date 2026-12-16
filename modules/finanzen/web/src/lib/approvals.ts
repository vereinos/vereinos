import { ACTION_CLOSE_YEAR, ACTION_REVERSE } from '@/types';

/**
 * The tone of "Bestätigen" for an approval of action, the same on the
 * card and in the dialog: red only where the confirmation undoes a
 * booking or closes a year for good; every other one is the primary
 * button.
 */
export function confirmTone(action: string): 'destructive' | 'default' {
  return action === ACTION_REVERSE || action === ACTION_CLOSE_YEAR ? 'destructive' : 'default';
}
