import { useEffect, useRef, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

/**
 * Frame of the pages before sign-in: no navigation, one card. The heading
 * gets the focus, so screen readers announce the new page.
 */
export function AuthLayout({ title, children }: { title: string; children: ReactNode }) {
  const { t } = useTranslation();
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    heading.current?.focus();
  }, []);

  useEffect(() => {
    document.title = `${title} – ${t('app.name')}`;
  }, [title, t]);

  return (
    <div className="flex min-h-dvh items-start justify-center bg-background px-4 py-8 text-foreground medium:items-center">
      <main
        id="main"
        className="flex w-full max-w-lg flex-col gap-6 rounded-extra-large bg-surface-container-low p-6 medium:p-8"
      >
        <p className="flex items-center gap-3 text-title-medium text-primary">
          {/* Decorative: the name stands right next to it. */}
          <img src="/icon.svg" alt="" width={32} height={32} className="size-8 shrink-0 rounded-small" />
          {t('app.name')}
        </p>
        <h1
          ref={heading}
          tabIndex={-1}
          className="text-headline-small focus:outline-hidden medium:text-headline-medium"
        >
          {title}
        </h1>
        {children}
      </main>
    </div>
  );
}
