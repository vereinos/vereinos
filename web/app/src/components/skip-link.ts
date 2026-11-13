/**
 * A skip link: visually hidden until it has the focus, then a filled pill
 * at least 48 px high (touch target of the factory). The padding comes with
 * the focus only: it would win over the padding 0 of sr-only and leave a
 * hidden box of 48 × 24 px.
 */
export const skipLinkClass =
  'sr-only z-50 rounded-full bg-primary text-label-large text-primary-foreground focus:not-sr-only focus:inline-flex focus:px-6 focus:min-h-12 focus:items-center focus:outline-3 focus:outline-solid focus:outline-offset-2 focus:outline-ring';
