import { useCallback, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { useTranslation } from 'react-i18next';
import { TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { Dialog } from '@/components/dialog';
import { HelpLink } from '@/components/help-link';
import { wrapButtonClass } from '@/components/wrap-button';
import { helpHref } from '@/lib/help';
import { isSensitiveRight, reachToConfirm, rightShortKey } from '@/lib/roles';

/** The person cancelled the confirmation of the reach; nothing was sent again. */
export class ReachCancelled extends Error {
  constructor() {
    super('reach confirmation cancelled');
    this.name = 'ReachCancelled';
  }
}

interface Pending {
  reach: number;
  rights: string[];
  confirm: () => Promise<void>;
  cancel: () => void;
}

/**
 * The highlighted confirmation of the reach (docs/rollen.md, "Rollen über
 * Gruppen"): when the core answers a write with 409 confirmation_required,
 * a dialog in the colour of a warning names how many people the role then
 * reaches and its sensitive rights. Confirming sends the same request
 * again with the reach the core named, never a number of the client; a
 * new 409 shows the new reach. The core decides when to ask.
 */
export function useReachConfirm(): {
  /** Runs send(); on 409 confirmation_required asks and runs send(reach). Rejects with ReachCancelled on Cancel. */
  withReach: <T>(send: (confirmReach?: number) => Promise<T>, rights: readonly string[]) => Promise<T>;
  dialog: ReactNode;
} {
  const [pending, setPending] = useState<Pending | null>(null);

  const withReach = useCallback(async <T,>(send: (confirmReach?: number) => Promise<T>, rights: readonly string[]): Promise<T> => {
    let reach: number;
    try {
      return await send();
    } catch (err) {
      const n = reachToConfirm(err);
      if (n === null) throw err;
      reach = n;
    }
    return new Promise<T>((resolve, reject) => {
      const ask = (n: number): void =>
        setPending({
          reach: n,
          rights: rights.filter(isSensitiveRight),
          confirm: async (): Promise<void> => {
            try {
              const value = await send(n);
              setPending(null);
              resolve(value);
            } catch (err) {
              const next = reachToConfirm(err);
              if (next !== null) {
                ask(next);
                return;
              }
              setPending(null);
              reject(err);
            }
          },
          cancel: () => {
            setPending(null);
            reject(new ReachCancelled());
          },
        });
      ask(reach);
    });
  }, []);

  // In body: the pages that use it may hold it inside a form of their own.
  const dialog = createPortal(<ReachConfirmDialog pending={pending} />, document.body);
  return { withReach, dialog };
}

function ReachConfirmDialog({ pending }: { pending: Pending | null }) {
  const { t } = useTranslation();
  const cancel = useRef<HTMLButtonElement>(null);
  const [busy, setBusy] = useState(false);
  const count = pending?.reach ?? 0;

  async function submit(e: FormEvent) {
    e.preventDefault();
    // React passes the event on through the portal: the form of the role editor must not see it.
    e.stopPropagation();
    if (!pending || busy) return;
    setBusy(true);
    try {
      await pending.confirm();
    } finally {
      setBusy(false);
    }
    // A new reach keeps the dialog open: Cancel takes the focus again, so Enter never confirms the new number unread.
    cancel.current?.focus();
  }

  return (
    <Dialog open={pending !== null} title={t('roles.reach.title')} role="alertdialog" initialFocus={cancel} onClose={() => pending?.cancel()}>
      {pending && (
        <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4" data-reach-confirm="">
          <div className="flex flex-col gap-2 rounded-medium bg-error-container p-4 text-on-error-container" data-reach-warning="">
            <p aria-live="polite" aria-atomic="true" className="flex items-start gap-2 text-title-medium" data-reach-count="">
              <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
              <span>{t('roles.reach.count', { count })}</span>
            </p>
            <p className="text-body-medium">{t('roles.reach.why')}</p>
            {pending.rights.length > 0 && (
              <p className="text-body-medium" data-reach-rights="">
                {t('roles.reach.rights', { rights: pending.rights.map((r) => t(rightShortKey(r) ?? r)).join(', ') })}
              </p>
            )}
          </div>
          <HelpLink href={helpHref('rollen', 'gruppen')}>{t('roles.reach.help')}</HelpLink>
          <div className="flex flex-wrap justify-end gap-2">
            <Button ref={cancel} type="button" variant="ghost" className={wrapButtonClass} onClick={pending.cancel}>
              {t('roles.reach.cancel')}
            </Button>
            <Button type="submit" variant="destructive" className={wrapButtonClass} aria-disabled={busy || undefined}>
              {t('roles.reach.confirm', { count })}
            </Button>
          </div>
        </form>
      )}
    </Dialog>
  );
}
