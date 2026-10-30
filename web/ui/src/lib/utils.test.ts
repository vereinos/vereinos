import { describe, expect, it } from 'vitest';
import { cn } from './utils';

describe('cn', () => {
  it('keeps an M3 type style next to a colour', () => {
    expect(cn('text-label-large text-on-surface')).toBe('text-label-large text-on-surface');
    expect(cn('text-title-medium', 'text-primary-foreground')).toBe('text-title-medium text-primary-foreground');
  });

  it('lets a later type style or colour win', () => {
    expect(cn('text-body-large', 'text-body-small')).toBe('text-body-small');
    expect(cn('text-on-surface', 'text-error')).toBe('text-error');
  });
});
