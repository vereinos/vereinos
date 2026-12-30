import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';

/**
 * The h1 of a page in the app shell. It takes the focus when the page opens,
 * so screen readers announce the page change, and names the browser tab.
 * The title must never hold personal data: it ends up in the browser history.
 * A heading with a name passes a documentTitle without it. describedBy is
 * the ID of a sentence to read out with it, such as a result.
 */
export function PageHeading({ children, documentTitle, id, describedBy }: { children: string; documentTitle?: string; id?: string; describedBy?: string }) {
  const { t } = useTranslation();
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    heading.current?.focus();
  }, []);

  useEffect(() => {
    document.title = `${documentTitle ?? children} – ${t('app.name')}`;
    return () => {
      document.title = t('app.name');
    };
  }, [children, documentTitle, t]);

  return (
    <h1
      ref={heading}
      id={id}
      tabIndex={-1}
      aria-describedby={describedBy}
      className="text-headline-medium wrap-anywhere focus:outline-hidden medium:text-headline-large"
    >
      {children}
    </h1>
  );
}
