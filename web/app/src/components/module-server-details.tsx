import { useTranslation } from 'react-i18next';

/**
 * "For the person who runs the server ▸": the technical part of a reason
 * (commands, paths, Docker), folded away below the everyday sentence.
 * Nothing when modules.server.<code> has no text.
 */
export function ServerDetails({ code }: { code: string }) {
  const { t, i18n } = useTranslation();
  const key = `modules.server.${code}`;
  if (!i18n.exists(key)) return null;
  return (
    <details className="text-body-medium" data-server-details={code}>
      <summary className="min-h-12 cursor-pointer content-center underline-offset-4 hover:underline">
        {t('modules.server.title')}
      </summary>
      <p className="wrap-anywhere">{t(key)}</p>
    </details>
  );
}
