import * as React from 'react';
import { cn } from '../lib/utils';

// M3 outlined text field without floating label: 48px high, outline in
// the outline role, primary when focused, error when aria-invalid.
const field =
  'border-outline bg-transparent text-on-surface placeholder:text-on-surface-variant w-full min-w-0 rounded-extra-small border px-4 text-body-large transition-colors focus-visible:border-primary focus-visible:outline-2 focus-visible:outline-solid focus-visible:outline-offset-0 focus-visible:outline-primary disabled:cursor-not-allowed disabled:opacity-38 aria-invalid:border-error';

function Input({ className, type, ...props }: React.ComponentProps<'input'>) {
  return <input type={type} data-slot="input" className={cn(field, 'min-h-12 py-2', className)} {...props} />;
}

export { field as fieldClass, Input };
