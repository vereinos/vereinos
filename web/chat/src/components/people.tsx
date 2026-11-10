import { type Ref, useId, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import type { Person } from '@/lib/api';
import { useChat } from '@/lib/context';

/** Folds case and accents, so "zoe" finds "Zoë". */
function fold(text: string, lang: string): string {
  return text.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLocaleLowerCase(lang);
}

const NOBODY: ReadonlySet<string> = new Set();

/**
 * The people of the directory one may pick, without oneself and without
 * the subjects in exclude: all of them (others) and those whose name
 * contains query (list), by name. The directory stays in memory only.
 */
export function usePeopleSearch(query: string, exclude: ReadonlySet<string> = NOBODY) {
  const { i18n } = useTranslation();
  const [{ people, me }] = useChat();
  return useMemo(() => {
    if (people.status !== 'ok') return { others: [] as Person[], list: [] as Person[] };
    const collator = new Intl.Collator(i18n.language, { sensitivity: 'base' });
    const q = fold(query.trim(), i18n.language);
    const others = people.list
      .filter((p) => p.subject !== me?.subject && !exclude.has(p.subject))
      .sort((a, b) => collator.compare(a.name, b.name));
    return { others, list: q === '' ? others : others.filter((p) => fold(p.name, i18n.language).includes(q)) };
  }, [people, me, query, exclude, i18n.language]);
}

/** The search field over a list of people. */
export function PeopleSearchField({
  value,
  onChange,
  label,
  inputRef,
}: {
  value: string;
  onChange: (value: string) => void;
  label: string;
  inputRef?: Ref<HTMLInputElement>;
}) {
  const id = useId();
  return (
    <>
      <label htmlFor={id} className="text-label-large">
        {label}
      </label>
      <input
        id={id}
        ref={inputRef}
        type="search"
        value={value}
        autoComplete="off"
        onChange={(e) => onChange(e.target.value)}
        className="bg-surface-container-highest text-on-surface text-body-large min-h-12 rounded-extra-small px-4 outline-none focus-visible:outline-2 focus-visible:outline-solid focus-visible:outline-ring"
      />
    </>
  );
}
