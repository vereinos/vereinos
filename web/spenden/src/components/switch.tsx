import { Check } from 'lucide-react';
import type { ReactNode } from 'react';

/**
 * A Material 3 switch: a native checkbox with role="switch" over a drawn
 * track, so keyboard, form and screen readers work as with any checkbox.
 * The whole row (at least 48 px high) toggles it. Besides the colour the
 * thumb moves, grows and shows a tick when on.
 */
export function Switch({
  checked,
  onChange,
  label,
  describedBy,
  disabled,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  label: ReactNode;
  describedBy?: string;
  disabled?: boolean;
}) {
  return (
    <label className="hover:bg-on-surface/8 flex min-h-12 cursor-pointer items-center gap-4 rounded-small py-2 has-disabled:cursor-default has-disabled:opacity-38">
      <span className="relative inline-flex h-8 w-13 shrink-0 items-center">
        <input
          type="checkbox"
          role="switch"
          checked={checked}
          disabled={disabled}
          aria-describedby={describedBy}
          onChange={(e) => onChange(e.target.checked)}
          className="peer absolute inset-0 z-10 m-0 size-full cursor-pointer appearance-none rounded-full disabled:cursor-default"
        />
        <span
          aria-hidden="true"
          className="border-outline bg-surface-container-highest peer-checked:border-primary peer-checked:bg-primary peer-focus-visible:outline-ring absolute inset-0 rounded-full border-2 transition-colors peer-focus-visible:outline-3 peer-focus-visible:outline-offset-2"
        />
        <span
          aria-hidden="true"
          className="bg-outline peer-checked:bg-on-primary peer-checked:text-primary absolute start-2 flex size-4 items-center justify-center rounded-full transition-all peer-checked:start-6 peer-checked:size-6 [&>svg]:hidden peer-checked:[&>svg]:block"
        >
          <Check className="size-4" strokeWidth={3} />
        </span>
      </span>
      <span className="text-body-large">{label}</span>
    </label>
  );
}
