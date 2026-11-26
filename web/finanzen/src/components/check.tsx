import { useId } from 'react';
import { cn } from '@vereinos/ui/lib/utils';

/**
 * A checkbox with its label, a target of 48 px; disabled greys it out.
 * note stands beside the label and describes the box (why it is off),
 * without becoming part of its name.
 */
export function Check({
  label,
  checked,
  onChange,
  disabled = false,
  note,
}: {
  label: string;
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
  note?: string;
}) {
  const noteId = useId();
  const box = (
    <label className={cn('text-body-large flex min-h-12 items-center gap-3', disabled && 'text-on-surface-variant')}>
      <input
        type="checkbox"
        className="accent-primary size-5 shrink-0"
        checked={checked}
        disabled={disabled}
        aria-describedby={note ? noteId : undefined}
        onChange={(e) => onChange(e.target.checked)}
      />
      {label}
    </label>
  );
  if (!note) return box;
  return (
    <div className="flex flex-wrap items-center gap-x-3">
      {box}
      <span id={noteId} className="text-body-small text-on-surface-variant">
        {note}
      </span>
    </div>
  );
}
