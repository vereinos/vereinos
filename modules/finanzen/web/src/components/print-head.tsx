import { useEffect, useState } from 'react';
import { flushSync } from 'react-dom';
import { useTranslation } from 'react-i18next';
import { useMe } from '@/api/hooks';
import { formatTime } from '@/lib/format';

/** The name of the club from the core, on paper only, at the top of the sheet; nothing without one. */
export function ClubName() {
  const name = useMe().data?.clubName;
  if (!name) return null;
  return (
    <p data-print-club="" className="text-title-medium hidden font-semibold break-words print:block">
      {name}
    </p>
  );
}

/** "Printed on …", on paper only, with the time the browser prints at. */
export function PrintedAt() {
  const { t, i18n } = useTranslation();
  const [at, setAt] = useState(() => new Date());
  useEffect(() => {
    // Synchronously, so the sheet carries the new time before the browser lays it out.
    const update = () => flushSync(() => setAt(new Date()));
    window.addEventListener('beforeprint', update);
    return () => window.removeEventListener('beforeprint', update);
  }, []);
  return (
    <p data-printed-at="" className="text-body-medium hidden print:block">
      {t('closing.proof.printedAt', { at: formatTime(at.toISOString(), i18n.language) })}
    </p>
  );
}
