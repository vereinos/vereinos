import { clsx, type ClassValue } from 'clsx';
import { extendTailwindMerge } from 'tailwind-merge';

// The M3 type scale of tokens.css (text-title-medium …) is a font size. Without
// this, tailwind-merge takes it for a colour and drops it next to
// text-on-surface or text-primary-foreground.
const M3_TYPE = ['display', 'headline', 'title', 'body', 'label'].flatMap((role) =>
  ['large', 'medium', 'small'].map((size) => `${role}-${size}`),
);

const twMerge = extendTailwindMerge({ extend: { theme: { text: M3_TYPE } } });

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}
