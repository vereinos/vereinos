import { cn } from '@vereinos/ui/lib/utils';

/** A choice card of the assistant (radio or checkbox inside a label), as in the groups assistant. */
export function cardClass(chosen: boolean, blocked: boolean): string {
  return cn(
    'flex items-start gap-3 rounded-large border p-4 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-offset-2 has-focus-visible:outline-ring',
    chosen ? 'border-primary bg-secondary-container text-on-secondary-container' : 'border-outline-variant bg-surface-container-low',
    blocked ? 'cursor-default' : 'cursor-pointer hover:bg-on-surface/8',
  );
}

export const choiceInputClass = 'mt-1 size-5 shrink-0 accent-primary';

export const noteClass = 'rounded-medium bg-secondary-container p-3 text-body-medium text-on-secondary-container';
