import { useCallback, useEffect, useId, useReducer, useRef, useState, useSyncExternalStore, type FormEvent, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { useTranslation } from 'react-i18next';
import { Monitor } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { DialogButtons } from '@/components/department-dialogs';
import { Dialog } from '@/components/dialog';
import { HelpLink } from '@/components/help-link';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { hasDesktopView, isPhone, openDesktopView, watchPhone, type DesktopOnlyArea } from '@/lib/desktop-only';
import { helpHref } from '@/lib/help';
import { useApiError } from '@/lib/use-api-error';

export interface DesktopOnly {
  /** On a phone without the exception: the page leaves out its writing controls. */
  blocked: boolean;
  /** The notice to show once at the top while blocked; null otherwise. */
  notice: ReactNode;
  /**
   * The same as one short line, for a page that says in place what waits
   * for a computer; null otherwise. A page shows either this or notice.
   */
  line: ReactNode;
}

interface Exception {
  asking: boolean;
  setAsking: (asking: boolean) => void;
  busy: boolean;
  error: string;
  open: () => Promise<void>;
}

/**
 * Critical administration only on a computer (lib/desktop-only.ts): on a
 * phone area is blocked until the person opens it anyway for this tab.
 * The rule is read again when the device turns. The state of the question
 * lives here, not in the notice, so it outlasts a notice that unmounts for
 * a moment (a window that changes its size).
 */
export function useDesktopOnly(area: DesktopOnlyArea): DesktopOnly {
  const { t } = useTranslation();
  const handleError = useApiError();
  const { auth } = useAuth();
  const accountId = auth.state === 'ready' ? auth.status.account?.id : undefined;
  const phone = useSyncExternalStore(watchPhone, isPhone, () => false);
  // Read again from sessionStorage after the exception was granted.
  const [, bump] = useReducer((n: number) => n + 1, 0);
  const justOpened = useRef(false);
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const blocked = phone && !hasDesktopView(area, accountId);

  const open = useCallback(async () => {
    if (busy || !accountId) return;
    setBusy(true);
    setError('');
    try {
      await openDesktopView(area, accountId);
      justOpened.current = true;
      setAsking(false);
      bump();
    } catch (err) {
      setAsking(false);
      if (handleError(err) === 'unauthenticated') return;
      setError(t(err instanceof ApiError && err.status === 429 ? 'desktopOnly.error.tooMany' : 'desktopOnly.error.failed'));
    } finally {
      setBusy(false);
    }
  }, [accountId, area, busy, handleError, t]);

  // The notice with the focused dialog is gone: the focus goes to the page heading.
  useEffect(() => {
    if (blocked || !justOpened.current) return;
    justOpened.current = false;
    document.querySelector<HTMLElement>('h1[tabindex="-1"]')?.focus();
  }, [blocked]);

  const exception: Exception = { asking, setAsking, busy, error, open };
  return {
    blocked,
    notice: blocked ? <DesktopOnlyNotice area={area} exception={exception} /> : null,
    line: blocked ? <DesktopOnlyNotice area={area} exception={exception} short /> : null,
  };
}

function DesktopOnlyNotice({ area, exception, short = false }: { area: DesktopOnlyArea; exception: Exception; short?: boolean }) {
  const { t } = useTranslation();
  const titleId = useId();
  const cancel = useRef<HTMLButtonElement>(null);
  const { asking, setAsking, busy, error, open } = exception;

  function submit(e: FormEvent) {
    e.preventDefault();
    // React passes the event on through the portal: a page that holds the
    // notice inside its own form (the transport) must not see this submit.
    e.stopPropagation();
    void open();
  }

  // In body, so its form never sits inside a form of the page.
  const dialog = createPortal(
    <Dialog open={asking} title={t('desktopOnly.confirm.title')} role="alertdialog" initialFocus={cancel} onClose={() => setAsking(false)}>
      <form noValidate onSubmit={submit} className="flex flex-col gap-4">
        <p className="text-body-medium">{t('desktopOnly.confirm.text')}</p>
        <DialogButtons submitLabel={t('desktopOnly.confirm.submit')} onCancel={() => setAsking(false)} busy={busy} cancelRef={cancel} />
      </form>
    </Dialog>,
    document.body,
  );

  if (short) {
    return (
      <div className="flex flex-col items-start gap-1" data-desktop-only={area} data-desktop-only-line="">
        <p className="flex items-start gap-2 text-body-medium text-on-surface-variant">
          <Monitor aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          {t('desktopOnly.short')}
        </p>
        <HelpLink href={helpHref('am-computer')}>{t('desktopOnly.help')}</HelpLink>
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-desktop-only-error="">
          {error}
        </div>
        <Button type="button" variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => (error ? void open() : setAsking(true))}>
          {t(error ? 'desktopOnly.retry' : 'desktopOnly.open')}
        </Button>
        {dialog}
      </div>
    );
  }

  return (
    <section aria-labelledby={titleId} data-desktop-only={area} className="flex flex-col items-start gap-3 rounded-large border border-outline-variant bg-surface-container-low p-4 medium:p-6">
      <h2 id={titleId} className="flex items-center gap-2 text-title-large">
        <Monitor aria-hidden="true" className="size-6 shrink-0 text-primary" />
        {t('desktopOnly.title')}
      </h2>
      <p className="text-body-large">{t(area === 'terminal' ? 'desktopOnly.textTerminal' : 'desktopOnly.text')}</p>
      <HelpLink href={helpHref('am-computer')}>{t('desktopOnly.help')}</HelpLink>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-desktop-only-error="">
        {error}
      </div>
      {/* One button, so the focus stays on it when it turns into "try again". */}
      <Button type="button" variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => (error ? void open() : setAsking(true))}>
        {t(error ? 'desktopOnly.retry' : 'desktopOnly.open')}
      </Button>
      {dialog}
    </section>
  );
}
