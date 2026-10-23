import { useEffect } from 'react';
import { useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { callbackError } from './external';

/**
 * Shows the text for ?fehler= once in the live region given by show and
 * removes the parameter from the address. Only codes from a fixed list
 * pick a text; the value itself is never shown.
 */
export function useCallbackError(show: (message: string) => void) {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const code = params.get('fehler');
  useEffect(() => {
    if (code === null) return;
    show(t(`auth.external.errors.${callbackError(code)}`));
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        next.delete('fehler');
        return next;
      },
      { replace: true },
    );
  }, [code, show, setParams, t]);
}
