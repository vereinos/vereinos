import * as React from 'react';
import { cn } from '../lib/utils';

// A plain <label>, without Radix: Radix adds <style> elements, which the
// default CSP of the ingress blocks. htmlFor comes with the props.
function Label({ className, ...props }: React.ComponentProps<'label'>) {
  return <label data-slot="label" className={cn('text-label-large text-on-surface', className)} {...props} />;
}

export { Label };
