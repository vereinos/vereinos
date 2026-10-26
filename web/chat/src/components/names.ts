import { useTranslation } from 'react-i18next';
import type { Name } from '@/lib/chat';
import { useChat } from '@/lib/context';

/** Text for a person: the name, or why there is none. */
export function useNameText(): (subject: string | null) => string {
  const { t } = useTranslation();
  const [, store] = useChat(); // renders again when the names arrive
  return (subject) => nameText(store.nameOf(subject), t);
}

export function nameText(name: Name, t: (key: string) => string): string {
  switch (name.kind) {
    case 'name':
      return name.name;
    case 'former':
      return t('names.former');
    case 'unavailable':
      return t('names.unavailable');
    case 'loading':
      return t('names.loading');
  }
}
