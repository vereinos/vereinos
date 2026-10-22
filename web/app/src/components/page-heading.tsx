import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';

/**
 * The h1 of a page in the app shell. It takes the focus when the page opens,
 * so screen readers announce the page change, and names the browser tab.
 * The title must never hold personal data: it ends up in the browser history.
 */
export function PageHeading({ children }: { children: string }) {
  const { t } = useTranslation();
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    heading.current?.focus();
  }, []);

  useEffect(() => {
    document.title = `${children} – ${t('app.name')}`;
    return () => {
      document.title = t('app.name');
    };
  }, [children, t]);

  return (
    <h1
      ref={heading}
      tabIndex={-1}
      className="text-headline-medium wrap-anywhere focus:outline-hidden medium:text-headline-large"
    >
      {children}
    </h1>
  );
}
