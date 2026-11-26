import type { Category } from '@/types';

/** The name of a category in the language of the page: name_en in English if there is one, else name_de. */
export function categoryName(c: Pick<Category, 'name_de' | 'name_en'>, lang: string): string {
  return lang.startsWith('en') && c.name_en ? c.name_en : c.name_de;
}
