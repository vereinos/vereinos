import { cn } from '@vereinos/ui/lib/utils';

/** A checkbox with its label, a target of 48 px; disabled greys it out. */
export function Check({
  label,
  checked,
  onChange,
  disabled = false,
}: {
  label: string;
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
}) {
  return (
    <label className={cn('text-body-large flex min-h-12 items-center gap-3', disabled && 'text-on-surface-variant')}>
      <input
        type="checkbox"
        className="accent-primary size-5 shrink-0"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
      />
      {label}
    </label>
  );
}
