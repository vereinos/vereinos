import * as React from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '../lib/utils';

// A message in the page: neutral on surface-container-high, errors on
// error-container. role="alert" or "status" comes from the caller.
const alertVariants = cva(
  'flex w-full items-start gap-3 rounded-medium px-4 py-3 text-body-medium [&>svg]:mt-0.5 [&>svg]:size-5 [&>svg]:shrink-0',
  {
    variants: {
      variant: {
        default: 'bg-surface-container-high text-on-surface',
        destructive: 'bg-error-container text-on-error-container',
      },
    },
    defaultVariants: { variant: 'default' },
  },
);

function Alert({ className, variant, ...props }: React.ComponentProps<'div'> & VariantProps<typeof alertVariants>) {
  return <div data-slot="alert" className={cn(alertVariants({ variant }), className)} {...props} />;
}

function AlertTitle({ className, ...props }: React.ComponentProps<'div'>) {
  return <div data-slot="alert-title" className={cn('text-title-small', className)} {...props} />;
}

function AlertDescription({ className, ...props }: React.ComponentProps<'div'>) {
  return <div data-slot="alert-description" className={cn('text-body-medium', className)} {...props} />;
}

export { Alert, AlertDescription, AlertTitle };
