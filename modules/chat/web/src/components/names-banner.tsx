import { useTranslation } from 'react-i18next';
import { useChat } from '@/lib/context';

/** Says that names are missing because the directory of the core is not reachable. */
export function NamesBanner() {
  const { t } = useTranslation();
  const [{ people }] = useChat();
  if (people.status !== 'unavailable') return null;
  return (
    <p role="status" className="bg-secondary-container text-on-secondary-container text-body-medium m-2 rounded-medium px-4 py-3">
      {t('names.banner')}
    </p>
  );
}
