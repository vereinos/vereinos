import * as React from 'react';
import { cn } from '../lib/utils';
import { fieldClass } from './input';

// M3 outlined select field: the native <select> with the look of Input
// (48px high, outline, error when aria-invalid), and the arrow as an inline
// SVG in the colour of the text, so it follows the theme, dimmed like the
// field when it is disabled (peer). The native element keeps keyboard,
// screen reader and the picker of the phone.
function Select({ className, children, ...props }: React.ComponentProps<'select'>) {
  return (
    <span data-slot="select-wrapper" className="relative grid w-full">
      <select
        data-slot="select"
        className={cn(fieldClass, 'peer min-h-12 cursor-pointer appearance-none py-2 pr-12', className)}
        {...props}
      >
        {children}
      </select>
      <svg
        aria-hidden="true"
        viewBox="0 0 24 24"
        className="pointer-events-none absolute top-1/2 right-3 size-6 -translate-y-1/2 fill-current text-on-surface-variant peer-disabled:opacity-38"
      >
        <path d="M7 10l5 5 5-5z" />
      </svg>
    </span>
  );
}

export { Select };
